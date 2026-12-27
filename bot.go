package knownbots

import (
	"log"
	"net/netip"
	"sync/atomic"

	"github.com/cnlangzi/knownbots/asn"
)

type BotKind string

const (
	KindSearchEngine BotKind = "SearchEngine"
	KindSocialMedia  BotKind = "SocialMedia"
	KindAITraining   BotKind = "AITraining"
	KindAIAssist     BotKind = "AIAssist"
	KindAIMixed      BotKind = "AIMixed"
	KindSEO          BotKind = "SEO"
	KindMonitor      BotKind = "Monitor"
	KindSecurity     BotKind = "Security"
	KindScraper      BotKind = "Scraper"
	KindUnknown      BotKind = "Unknown"
)

// Bot is a bot of the registry.
//
// The address space of the bot — the prefixes that belong to it — lives
// behind an atomic pointer, so that the background refresh can swap it
// without blocking the readers of the request path.
type Bot struct {
	Name     string   `yaml:"name"`
	Kind     BotKind  `yaml:"kind"`
	Parser   string   `yaml:"parser"`
	UA       string   `yaml:"ua"`
	URLs     []string `yaml:"urls"`
	ips      *atomic.Pointer[IPTree]
	prefixes *atomic.Pointer[[]netip.Prefix]
	asns     *atomic.Pointer[ASN]
	ASN      []int    `yaml:"asn"`
	Domains  []string `yaml:"domains"`
	RDNS     bool     `yaml:"rdns"`
	rdns     *RDNS
	fail     *LRU
	// custom holds the ranges the definition declares. They survive every
	// refresh: the address space of a bot is the union of the ranges its
	// definition declares and the ranges its published list holds.
	custom []netip.Prefix
}

// storePrefixes replaces the address space of the bot with the given prefixes.
//
// The duplicates are dropped: the cache of a previous run holds the declared
// ranges of the bot as well, so the set would grow with every restart.
func (b *Bot) storePrefixes(prefixes []netip.Prefix) {
	if len(prefixes) == 0 {
		return
	}

	unique := dedupPrefixes(prefixes)

	tree := NewIPTree()
	for _, prefix := range unique {
		tree.Add(prefix)
	}

	if b.ips == nil {
		b.ips = &atomic.Pointer[IPTree]{}
	}
	b.ips.Store(tree)

	if b.prefixes == nil {
		b.prefixes = &atomic.Pointer[[]netip.Prefix]{}
	}
	b.prefixes.Store(&unique)
}

// mergePrefixes stores the union of the declared ranges of the bot and the
// given ones.
//
// The declared ranges are a statement of the vendor that has to survive every
// refresh, so the address space of a bot is never smaller than its
// definition. A refresh that yields nothing leaves the address space intact.
func (b *Bot) mergePrefixes(downloaded []netip.Prefix) {
	if len(downloaded) == 0 && len(b.custom) == 0 {
		return
	}

	merged := make([]netip.Prefix, 0, len(b.custom)+len(downloaded))
	merged = append(merged, b.custom...)
	merged = append(merged, downloaded...)

	b.storePrefixes(merged)
}

// prefixList returns the prefixes of the address space of the bot.
func (b *Bot) prefixList() []netip.Prefix {
	if b.prefixes == nil {
		return nil
	}

	p := b.prefixes.Load()
	if p == nil {
		return nil
	}

	return *p
}

func (b *Bot) initRDNS(path string) {
	if b.RDNS {
		rdnscache, err := NewRDNS(path)
		if err != nil {
			if EnableLog {
				log.Printf("[knownbots] failed to create rdns cache for %s: %v", path, err)
			}
			return
		}
		b.rdns = rdnscache
	}
}

func (b *Bot) refreshRDNS() {
	if b.RDNS && b.rdns != nil {
		rdnscache := b.rdns
		rdnscache.Prune(b.Domains)

		if err := rdnscache.Persist(); err != nil {
			if EnableLog {
				log.Printf("[knownbots] failed to persist cache for %s: %v", b.Name, err)
			}
		}
	}
}

func (b *Bot) initASN(store *asn.Store) {
	if len(b.ASN) == 0 {
		return
	}

	if b.asns == nil {
		b.asns = &atomic.Pointer[ASN]{}
	}

	cache := NewASN()
	for _, asnNum := range b.ASN {
		prefixes := store.Load(b.Name, asnNum)
		if len(prefixes) == 0 {
			continue
		}
		cache.Add(asnNum, prefixes)
	}
	b.asns.Store(cache)
}

func (b *Bot) refreshASN(store *asn.Store) {
	if len(b.ASN) == 0 {
		return
	}

	newASN := NewASN()
	for _, asnNum := range b.ASN {
		prefixes := store.Refresh(b.Name, asnNum)
		if len(prefixes) == 0 {
			continue
		}
		newASN.Add(asnNum, prefixes)
	}

	if b.asns == nil {
		b.asns = &atomic.Pointer[ASN]{}
	}
	b.asns.Store(newASN)
}

func (b *Bot) ContainsIP(ipStr string) bool {
	ip, err := netip.ParseAddr(ipStr)
	if err != nil {
		return false
	}

	if b.ips != nil {
		tree := b.ips.Load()
		if tree != nil && tree.Contains(ip) {
			return true
		}
	}
	return false
}

// VerifyRDNS reports the state of the reverse DNS cache of the bot for an
// address.
//
// The lookup itself never happens here: the request path must not wait for
// the network. A cold cache answers "pending", and the caller queues the
// lookup for the background pool.
func (b *Bot) VerifyRDNS(ipStr string) ResultStatus {
	if b.fail != nil && b.fail.Contains(ipStr) {
		return StatusFailed
	}

	if b.rdns == nil {
		return StatusPending
	}

	if hostname, ok := b.rdns.Get(ipStr); ok {
		if matchDomain(hostname, b.Domains) {
			return StatusVerified
		}
		return StatusFailed
	}

	return StatusPending
}
