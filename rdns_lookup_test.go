package knownbots

import (
	"fmt"
	"testing"
	"time"
)

// TestForwardConfirmationComparesTheAddresses checks that the confirmation of
// a name in the forward direction holds for every spelling of an address.
//
// The address of the request is not necessarily the canonical spelling of the
// address: "2001:DB8::1" and "2001:db8::1" name the same address, and the
// answer of the resolver is always the canonical one.
func TestForwardConfirmationComparesTheAddresses(t *testing.T) {
	tests := []struct {
		name    string
		request string
		answer  string
	}{
		{"the same spelling", "2001:db8::1", "2001:db8::1"},
		{"another spelling of the same address", "2001:DB8::1", "2001:db8::1"},
		{"the long spelling", "2001:4860:4801:0:0:0:0:1", "2001:4860:4801::1"},
		{"the mapped address", "::ffff:203.0.113.5", "203.0.113.5"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v, stub := rdnsValidator(t)

			stub.mu.Lock()
			stub.ptr[tt.request] = []string{"crawl.example.com."}
			stub.host["crawl.example.com"] = []string{tt.answer}
			stub.mu.Unlock()

			v.Validate("Mozilla/5.0 (compatible; RdnsBot/1.0)", tt.request)

			waitFor(t, 5*time.Second, func() bool {
				return v.Validate("Mozilla/5.0 (compatible; RdnsBot/1.0)", tt.request).Status != StatusPending
			})

			result := v.Validate("Mozilla/5.0 (compatible; RdnsBot/1.0)", tt.request)
			if result.Status != StatusVerified {
				t.Errorf("the bot is %d, want %d", result.Status, StatusVerified)
			}
		})
	}
}

// TestRDNSCacheKeepsEveryAnswer checks that the cache of a bot keeps every
// answer, even when the workers of the pool store them at the same time.
func TestRDNSCacheKeepsEveryAnswer(t *testing.T) {
	v, stub := rdnsValidator(t)

	const addresses = 64

	stub.mu.Lock()
	for i := 0; i < addresses; i++ {
		ip := fmt.Sprintf("203.0.113.%d", i+1)
		name := fmt.Sprintf("crawl-%d.example.com", i+1)
		stub.ptr[ip] = []string{name + "."}
		stub.host[name] = []string{ip}
	}
	stub.mu.Unlock()

	for i := 0; i < addresses; i++ {
		v.Validate("Mozilla/5.0 (compatible; RdnsBot/1.0)", fmt.Sprintf("203.0.113.%d", i+1))
	}

	bot := v.botByName("rdnsbot")
	if bot == nil || bot.rdns == nil {
		t.Fatal("the bot is missing from the registry")
	}

	waitFor(t, 10*time.Second, func() bool {
		return bot.rdns.Size() >= addresses
	})

	if size := bot.rdns.Size(); size != addresses {
		t.Errorf("the cache holds %d answers, want %d", size, addresses)
	}
}
