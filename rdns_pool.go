package knownbots

import (
	"context"
	"errors"
	"log"
	"sync"
	"time"
)

const (
	// rdnsQueueSize is the number of reverse lookups that may wait in the
	// queue of the pool.
	rdnsQueueSize = 1024
	// rdnsWorkers is the number of reverse lookups that run at the same time.
	rdnsWorkers = 32
	// rdnsTimeout bounds one reverse lookup.
	rdnsTimeout = 2 * time.Second
)

// rdnsJob is a reverse lookup that waits in the queue of the pool.
type rdnsJob struct {
	botName string
	ip      string
}

// rdnsPool runs the reverse lookups of the requests off the request path.
//
// The pool holds a bounded queue and a fixed number of workers. A request
// that meets a cold cache queues its lookup and answers "pending" — it never
// waits for the network.
type rdnsPool struct {
	jobs chan rdnsJob
	wg   sync.WaitGroup

	mu       sync.Mutex
	inflight map[string]struct{}
	closed   bool
}

// newRDNSPool builds the pool of the reverse lookups.
func newRDNSPool() *rdnsPool {
	return &rdnsPool{
		jobs:     make(chan rdnsJob, rdnsQueueSize),
		inflight: make(map[string]struct{}),
	}
}

// start runs the workers of the pool until the context is done.
func (p *rdnsPool) start(ctx context.Context, v *Validator) {
	for i := 0; i < rdnsWorkers; i++ {
		p.wg.Add(1)
		go func() {
			defer p.wg.Done()
			for {
				select {
				case <-ctx.Done():
					return
				case job := <-p.jobs:
					p.run(ctx, v, job)
				}
			}
		}()
	}
}

// stop ends the pool and waits for its workers.
func (p *rdnsPool) stop() {
	p.mu.Lock()
	p.closed = true
	p.mu.Unlock()

	p.wg.Wait()
}

// enqueueResult says what happened to a queued reverse lookup.
type enqueueResult int

const (
	// rdnsEnqueued says the lookup waits in the queue.
	rdnsEnqueued enqueueResult = iota
	// rdnsDropped says the queue was full: the request stays "pending" and
	// a later request retries the lookup.
	rdnsDropped
	// rdnsClosed says the pool is closed: the validator is shutting down.
	rdnsClosed
)

// enqueue queues the reverse lookup of an address.
func (p *rdnsPool) enqueue(job rdnsJob) enqueueResult {
	key := job.botName + "\x00" + job.ip

	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return rdnsClosed
	}
	if _, ok := p.inflight[key]; ok {
		// The lookup of this address is already on its way.
		p.mu.Unlock()
		return rdnsEnqueued
	}
	p.inflight[key] = struct{}{}
	p.mu.Unlock()

	select {
	case p.jobs <- job:
		return rdnsEnqueued
	default:
		p.mu.Lock()
		delete(p.inflight, key)
		p.mu.Unlock()
		return rdnsDropped
	}
}

// done releases the address, so that a later request may look it up again.
func (p *rdnsPool) done(job rdnsJob) {
	p.mu.Lock()
	delete(p.inflight, job.botName+"\x00"+job.ip)
	p.mu.Unlock()
}

// run performs one reverse lookup and remembers its answer.
func (p *rdnsPool) run(ctx context.Context, v *Validator, job rdnsJob) {
	defer p.done(job)

	bot := v.botByName(job.botName)
	if bot == nil || !bot.RDNS || bot.rdns == nil {
		return
	}

	hostname, err := lookupAndConfirm(ctx, v.resolverInstance(), job.ip)
	if err != nil {
		// A definitive failure is remembered, so that the next request of the
		// address is rejected without another query. A timeout or a transient
		// error says nothing about the address and is not remembered.
		if errors.Is(err, errDefinitive) && bot.fail != nil {
			bot.fail.Add(job.ip)
		}
		return
	}

	if !matchDomain(hostname, bot.Domains) {
		// The name of the address does not belong to the bot: a definitive
		// failure as well.
		if bot.fail != nil {
			bot.fail.Add(job.ip)
		}
		return
	}

	bot.rdns.Set(job.ip, hostname)
}

// overflowWarn reports a queue that overflowed, once for the first drop and
// then for every thousandth.
func overflowWarn(total uint64) {
	if total == 1 || total%1000 == 0 {
		if EnableLog {
			log.Printf("[knownbots] the queue of the reverse lookups overflowed (%d dropped); the verification stays fail-closed", total)
		}
	}
}
