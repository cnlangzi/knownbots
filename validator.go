package knownbots

import (
	"context"
	"fmt"
	"io/fs"
	"log"
	"net/netip"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/cnlangzi/knownbots/asn"
)

// Default settings
const (
	FailLRULimit      = 1000
	SchedulerInterval = 24 * time.Hour
	// refreshConcurrency is the number of published lists that are downloaded
	// at the same time.
	refreshConcurrency = 8
	// closeTimeout bounds the wait of Close for the scheduler.
	closeTimeout = 2 * time.Second
)

// Validator is the core bot verification engine.
type Validator struct {
	root       string
	bots       atomic.Pointer[[]*Bot]          // []*Bot, atomic for lock-free reads
	uaIndex    atomic.Pointer[map[byte][]*Bot] // map[byte][]*Bot, byte-level index for UA lookup
	asnStore   *asn.Store
	cancel     context.CancelFunc
	failLimit  int
	classifyUA bool
	// pool runs the reverse lookups off the request path.
	pool *rdnsPool
	// resolver is the seam through which the reverse lookups reach the
	// network. The tests of the package replace it with a stub.
	resolver atomic.Pointer[resolver]
	// dropped counts the reverse lookups that were dropped because the queue
	// was full.
	dropped atomic.Uint64
	// scheduler waits for the background refresh to end.
	scheduler sync.WaitGroup
}

// getBots returns the current bots slice atomically.
func (v *Validator) getBots() []*Bot {
	return *v.bots.Load()
}

// setBots stores the bots slice atomically and builds the UA index.
func (v *Validator) setBots(bots []*Bot) {
	uaIndex := buildUAIndex(bots)
	v.bots.Store(&bots)
	v.uaIndex.Store(&uaIndex)
}

// botByName returns the bot of the registry that carries the name.
func (v *Validator) botByName(name string) *Bot {
	for _, bot := range v.getBots() {
		if bot.Name == name {
			return bot
		}
	}
	return nil
}

// resolverInstance returns the resolver the reverse lookups use.
func (v *Validator) resolverInstance() resolver {
	if r := v.resolver.Load(); r != nil {
		return *r
	}
	return defaultResolver
}

// New creates a new Validator instance with background scheduler.
func New(opts ...Option) (*Validator, error) {
	return newWithFS(embeddedBots, opts...)
}

// newWithFS creates a validator that reads the embedded definitions of the
// given filesystem.
//
// The tests of the package hand a filesystem that holds a broken definition
// over, to prove that a broken embedded definition is fatal.
func newWithFS(fsys fs.FS, opts ...Option) (*Validator, error) {
	cfg := Config{
		Root:       "./bots",
		FailLimit:  FailLRULimit,
		ClassifyUA: false, // Default: skip classifyUA for performance
	}
	for _, opt := range opts {
		opt(&cfg)
	}

	bots, err := loadWithFS(cfg.Root, fsys)
	if err != nil {
		return nil, err
	}

	// Initialize ASN store first
	asnStore := asn.NewStore(cfg.Root)

	for _, bot := range bots {
		botDir := filepath.Join(cfg.Root, bot.Name)
		if err := os.MkdirAll(botDir, 0755); err != nil {
			return nil, fmt.Errorf("failed to create cache directory: %w", err)
		}

		bot.initIPs(filepath.Join(botDir, "ips.txt"))
		bot.initASN(asnStore)
		bot.initRDNS(filepath.Join(botDir, "rdns.txt"))
		bot.fail = NewLRU(cfg.FailLimit)
	}

	ctx, cancel := context.WithCancel(context.Background())
	v := &Validator{
		root:       cfg.Root,
		asnStore:   asnStore,
		cancel:     cancel,
		failLimit:  cfg.FailLimit,
		classifyUA: cfg.ClassifyUA,
		pool:       newRDNSPool(),
	}
	v.setBots(bots)

	v.scheduler.Add(1)
	go func() {
		defer v.scheduler.Done()
		v.startScheduler(ctx)
	}()

	v.pool.start(ctx, v)

	return v, nil
}

// Validate verifies if the given UserAgent and IP belong to a known bot.
// By default (classifyUA disabled), unknown UAs return IsBot=false for performance.
// When WithClassifyUA() enabled:
//   - IsBot: true if UA matches a known bot or is suspicious, false if it's a legitimate browser
//   - Status: verified (bot confirmed), failed (bot suspected, IP not verified), pending (the
//     reverse DNS of the address is looked up in the background), or unknown
func (v *Validator) Validate(ua, ip string) Result {
	// Step 1: Check if UA matches any known bot (claims to be a known bot)
	if bot := v.findBotByUA(ua); bot != nil {
		result := v.verifyIP(bot, ip)
		result.IsBot = true
		return result
	}

	// Step 2: Classify UA type (single pass)
	if v.classifyUA {
		switch classifyUA(ua) {
		case Browser:
			// Valid browser structure → not a bot
			return Result{Status: StatusUnknown, BotKind: KindUnknown, IsBot: false}
		case Suspicious:
			// Claims to be browser but malformed → suspicious bot
			return Result{Status: StatusUnknown, BotKind: KindUnknown, IsBot: true}
		default:
			// Unknown (not browser-like)
			return Result{Status: StatusUnknown, BotKind: KindUnknown, IsBot: true}
		}
	}

	// classifyUA disabled (default): unknown UA, assume not a bot
	return Result{Status: StatusUnknown, BotKind: KindUnknown, IsBot: false}
}

// verifyIP verifies if the IP belongs to the given bot.
// Verification order: IP ranges → ASN → RDNS (fastest to slowest)
func (v *Validator) verifyIP(bot *Bot, ipStr string) Result {
	// Check IP ranges first (fastest, ~200ns)
	if bot.ContainsIP(ipStr) {
		return Result{BotName: bot.Name, BotKind: bot.Kind, Status: StatusVerified, IsBot: true}
	}

	// ASN verification (fast after cache load, ~100ns)
	if bot.asns != nil {
		cache := bot.asns.Load()
		if cache != nil {
			ip, err := netip.ParseAddr(ipStr)
			if err == nil && cache.Contains(ip) {
				return Result{BotName: bot.Name, BotKind: bot.Kind, Status: StatusVerified, IsBot: true}
			}
		}
	}

	// RDNS verification (the lookup runs in the background, never here)
	if bot.RDNS && bot.rdns != nil {
		if _, err := netip.ParseAddr(ipStr); err != nil {
			// An address that does not parse cannot belong to a bot, and
			// there is nothing to look up.
			return Result{BotName: bot.Name, BotKind: bot.Kind, Status: StatusFailed, IsBot: true}
		}

		switch bot.VerifyRDNS(ipStr) {
		case StatusVerified:
			return Result{BotName: bot.Name, BotKind: bot.Kind, Status: StatusVerified, IsBot: true}
		case StatusPending:
			// The cache is cold: the lookup is queued for the background pool
			// and this request fails closed.
			v.enqueueRDNS(bot, ipStr)
			return Result{BotName: bot.Name, BotKind: bot.Kind, Status: StatusPending, IsBot: true}
		default:
			return Result{BotName: bot.Name, BotKind: bot.Kind, Status: StatusFailed, IsBot: true}
		}
	}

	// No match found
	return Result{BotName: bot.Name, BotKind: bot.Kind, Status: StatusFailed, IsBot: true}
}

// enqueueRDNS queues the reverse lookup of an address for the background pool.
//
// The queue is bounded: a lookup that does not fit in it is dropped, the
// request stays "pending" and a later request retries the lookup.
func (v *Validator) enqueueRDNS(bot *Bot, ip string) {
	if v.pool == nil {
		return
	}

	switch v.pool.enqueue(rdnsJob{botName: bot.Name, ip: ip}) {
	case rdnsDropped:
		overflowWarn(v.dropped.Add(1))
	case rdnsClosed:
		// The validator is shutting down: there is no pool to queue the
		// lookup for.
	}
}

// Close stops the scheduler and the pool of the reverse lookups.
//
// The scheduler is waited for, so that the refresh of the address spaces has
// ended once the call returns. The wait is bounded: a vendor that does not
// answer must not hold the host in its closing. A refresh that is still
// running — the ASN data of a bot, which is fetched without a deadline —
// runs on and is left to finish.
func (v *Validator) Close() error {
	v.cancel()

	stopped := make(chan struct{})
	go func() {
		v.scheduler.Wait()
		close(stopped)
	}()

	select {
	case <-stopped:
	case <-time.After(closeTimeout):
		if EnableLog {
			log.Printf("[knownbots] the scheduler did not stop within %s", closeTimeout)
		}
	}

	if v.pool != nil {
		v.pool.stop()
	}
	return nil
}
