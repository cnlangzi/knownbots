package knownbots

import (
	"context"
	"net/http"
	"sync"
	"time"
)

// startScheduler runs background tasks:
//   - refreshIPs: download and update IP ranges from official URLs
//   - pruneCaches: verify and clean up cached RDNS entries
//   - persistCaches: write valid cache entries to persistent storage
func (v *Validator) startScheduler(ctx context.Context) {
	httpClient := &http.Client{Timeout: 30 * time.Second}
	ticker := time.NewTicker(SchedulerInterval)
	defer ticker.Stop()

	// Run immediately on start
	v.runScheduler(ctx, httpClient)

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			v.runScheduler(ctx, httpClient)
		}
	}
}

// runScheduler refreshes the address spaces of the bots and persists the caches.
//
// The published lists are downloaded concurrently, at most refreshConcurrency
// downloads in flight: the registry holds more crawlers that are backed by a
// document than a serial pass would fetch in a reasonable time. A vendor
// that fails does not stop the others — its bot keeps the address space it
// had.
func (v *Validator) runScheduler(ctx context.Context, httpClient *http.Client) {
	bots := v.getBots()

	var wg sync.WaitGroup
	slots := make(chan struct{}, refreshConcurrency)

	for _, bot := range bots {
		if len(bot.URLs) == 0 {
			continue
		}

		wg.Add(1)
		slots <- struct{}{}

		go func(b *Bot) {
			defer wg.Done()
			defer func() { <-slots }()
			b.refreshIPs(ctx, httpClient, v.root)
		}(bot)
	}
	wg.Wait()

	for _, bot := range bots {
		if ctx.Err() != nil {
			// The validator is closing: the caches are left as they are.
			return
		}

		// Update ASN data  with ASN configured
		bot.refreshASN(v.asnStore)
		// Prune and persist RDNS caches
		bot.refreshRDNS()
	}
}
