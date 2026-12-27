package knownbots

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// TestRefreshDownloadsTheListsConcurrently checks that the published lists are
// downloaded at the same time, and that a vendor which fails does not stop
// the others.
func TestRefreshDownloadsTheListsConcurrently(t *testing.T) {
	var mu sync.Mutex
	var inFlight, peak int

	list := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/fail" {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}

		mu.Lock()
		inFlight++
		if inFlight > peak {
			peak = inFlight
		}
		mu.Unlock()

		time.Sleep(20 * time.Millisecond)

		mu.Lock()
		inFlight--
		mu.Unlock()

		_, _ = w.Write([]byte("192.0.2.0/24\n"))
	}))
	defer list.Close()

	root := t.TempDir()

	const bots = 20
	for i := 0; i < bots; i++ {
		name := fmt.Sprintf("a-refresh-%02d", i)
		writeConfig(t, root, name, "name: "+name+"\nua: \""+name+"\"\nparser: txt\nurls:\n  - \""+list.URL+"/ips.txt\"\n")
	}

	// A vendor that answers with an error: its bot keeps the address space it
	// had.
	writeConfig(t, root, "a-refresh-fail", "name: a-refresh-fail\nua: \"ARefreshFail\"\nparser: txt\nurls:\n  - \""+list.URL+"/fail\"\n")

	failDir := filepath.Join(root, "a-refresh-fail")
	if err := os.MkdirAll(failDir, 0755); err != nil {
		t.Fatalf("failed to create %s: %v", failDir, err)
	}
	if err := os.WriteFile(filepath.Join(failDir, "ips.txt"), []byte("198.51.100.0/24\n"), 0644); err != nil {
		t.Fatalf("failed to write the cache: %v", err)
	}

	v, err := New(WithRoot(root))
	if err != nil {
		t.Fatalf("failed to create the validator: %v", err)
	}
	defer v.Close()

	waitFor(t, 60*time.Second, func() bool {
		for i := 0; i < bots; i++ {
			name := fmt.Sprintf("a-refresh-%02d", i)
			bot := v.botByName(name)
			if bot == nil || !bot.ContainsIP("192.0.2.5") {
				return false
			}
		}
		return true
	})

	failed := v.botByName("a-refresh-fail")
	if failed == nil {
		t.Fatal("the bot of the failing vendor is missing")
	}
	if !failed.ContainsIP("198.51.100.5") {
		t.Error("the bot of the failing vendor lost its address space")
	}

	mu.Lock()
	defer mu.Unlock()
	if peak > refreshConcurrency {
		t.Errorf("%d downloads ran at the same time, want at most %d", peak, refreshConcurrency)
	}
	if peak < 2 {
		t.Errorf("the downloads ran one after the other, the peak was %d", peak)
	}
}
