package knownbots

import (
	"context"
	"net"
	"sync"
	"testing"
	"time"
)

// stubResolver answers the reverse lookups without a network.
type stubResolver struct {
	mu      sync.Mutex
	ptr     map[string][]string
	host    map[string][]string
	err     error
	lookups int
}

func newStubResolver() *stubResolver {
	return &stubResolver{
		ptr:  map[string][]string{},
		host: map[string][]string{},
	}
}

func (s *stubResolver) LookupAddr(ctx context.Context, addr string) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.lookups++
	if s.err != nil {
		return nil, s.err
	}

	names, ok := s.ptr[addr]
	if !ok {
		return nil, &net.DNSError{Err: "no such host", IsNotFound: true}
	}
	return names, nil
}

func (s *stubResolver) LookupHost(ctx context.Context, host string) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	addrs, ok := s.host[host]
	if !ok {
		return nil, &net.DNSError{Err: "no such host", IsNotFound: true}
	}
	return addrs, nil
}

func (s *stubResolver) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lookups
}

// rdnsValidator builds a validator with one bot that is verified by its
// reverse DNS, and the stub that answers its lookups.
func rdnsValidator(t *testing.T) (*Validator, *stubResolver) {
	t.Helper()

	root := t.TempDir()
	writeConfig(t, root, "rdnsbot", "name: rdnsbot\nkind: Monitor\nua: \"RdnsBot\"\nrdns: true\ndomains:\n  - \"example.com\"\n")

	v, err := New(WithRoot(root))
	if err != nil {
		t.Fatalf("failed to create the validator: %v", err)
	}
	t.Cleanup(func() { v.Close() })

	stub := newStubResolver()
	var r resolver = stub
	v.resolver.Store(&r)

	return v, stub
}

// waitFor waits until the condition holds.
func waitFor(t *testing.T, timeout time.Duration, condition func() bool) {
	t.Helper()

	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}

	t.Fatal("the condition did not hold in time")
}

// TestRDNSLookupNeverBlocksTheRequest checks that a cold cache answers
// "pending" and that the lookup runs in the background.
func TestRDNSLookupNeverBlocksTheRequest(t *testing.T) {
	v, stub := rdnsValidator(t)

	stub.mu.Lock()
	stub.ptr["203.0.113.5"] = []string{"crawl.example.com."}
	stub.host["crawl.example.com"] = []string{"203.0.113.5"}
	stub.mu.Unlock()

	result := v.Validate("Mozilla/5.0 (compatible; RdnsBot/1.0)", "203.0.113.5")
	if result.Status != StatusPending {
		t.Fatalf("the cold cache answers %d, want %d", result.Status, StatusPending)
	}
	if stub.count() != 0 {
		t.Errorf("the request path performed %d lookups, want none", stub.count())
	}

	waitFor(t, 5*time.Second, func() bool {
		return v.Validate("Mozilla/5.0 (compatible; RdnsBot/1.0)", "203.0.113.5").Status == StatusVerified
	})

	if stub.count() == 0 {
		t.Error("the background pool did not look the address up")
	}
}

// TestRDNSConfirmsTheNameInTheForwardDirection checks that a name which does
// not resolve back to the address does not verify the bot.
func TestRDNSConfirmsTheNameInTheForwardDirection(t *testing.T) {
	v, stub := rdnsValidator(t)

	stub.mu.Lock()
	stub.ptr["203.0.113.5"] = []string{"crawl.example.com."}
	stub.host["crawl.example.com"] = []string{"198.51.100.9"}
	stub.mu.Unlock()

	result := v.Validate("Mozilla/5.0 (compatible; RdnsBot/1.0)", "203.0.113.5")
	if result.Status != StatusPending {
		t.Fatalf("the cold cache answers %d, want %d", result.Status, StatusPending)
	}

	waitFor(t, 5*time.Second, func() bool {
		return v.Validate("Mozilla/5.0 (compatible; RdnsBot/1.0)", "203.0.113.5").Status == StatusFailed
	})

	bot := v.botByName("rdnsbot")
	if bot == nil || bot.fail == nil || !bot.fail.Contains("203.0.113.5") {
		t.Error("the definitive failure is not remembered in the fail cache")
	}
}

// TestRDNSTimeoutIsNotRemembered checks that a timeout says nothing about the
// address: it is not remembered, and a later request retries the lookup.
func TestRDNSTimeoutIsNotRemembered(t *testing.T) {
	v, stub := rdnsValidator(t)

	stub.mu.Lock()
	stub.err = &net.DNSError{Err: "i/o timeout", IsTimeout: true}
	stub.mu.Unlock()

	v.Validate("Mozilla/5.0 (compatible; RdnsBot/1.0)", "203.0.113.5")

	waitFor(t, 5*time.Second, func() bool {
		return stub.count() > 0
	})

	bot := v.botByName("rdnsbot")
	if bot != nil && bot.fail != nil && bot.fail.Contains("203.0.113.5") {
		t.Fatal("the timeout is remembered in the fail cache")
	}

	before := stub.count()
	v.Validate("Mozilla/5.0 (compatible; RdnsBot/1.0)", "203.0.113.5")

	waitFor(t, 5*time.Second, func() bool {
		return stub.count() > before
	})
}

// TestMatchDomainIgnoresTheCase checks the comparison of a hostname against
// the domains of a bot.
func TestMatchDomainIgnoresTheCase(t *testing.T) {
	tests := []struct {
		hostname string
		domain   string
		want     bool
	}{
		{"CRAWL.GOOGLEBOT.COM", "googlebot.com", true},
		{"crawl.googlebot.com", "googlebot.com", true},
		{"GOOGLEBOT.COM", "googlebot.com", true},
		{"evil-googlebot.com", "googlebot.com", false},
		{"notgooglebot.com", "googlebot.com", false},
		{"googlebot.com.evil.com", "googlebot.com", false},
	}

	for _, tt := range tests {
		if got := matchDomain(tt.hostname, []string{tt.domain}); got != tt.want {
			t.Errorf("matchDomain(%q, [%q]) = %v, want %v", tt.hostname, tt.domain, got, tt.want)
		}
	}
}
