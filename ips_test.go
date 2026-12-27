package knownbots

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// writeConfig writes a definition of a bot into the override directory of a
// root and returns the root.
func writeConfig(t *testing.T, root, name, content string) {
	t.Helper()

	confDir := filepath.Join(root, "conf.d")
	if err := os.MkdirAll(confDir, 0755); err != nil {
		t.Fatalf("failed to create %s: %v", confDir, err)
	}
	if err := os.WriteFile(filepath.Join(confDir, name+".yaml"), []byte(content), 0644); err != nil {
		t.Fatalf("failed to write the config of %s: %v", name, err)
	}
}

// TestInitIPsReadsTheCacheOfEveryBot checks that a bot that is backed by a
// published list reads the cache of the previous run as well.
//
// Without the cache the bot starts cold: every request of it fails closed
// until the first refresh succeeds.
func TestInitIPsReadsTheCacheOfEveryBot(t *testing.T) {
	root := t.TempDir()

	// The list of the bot answers with an error, so that the refresh leaves
	// the address space of the bot untouched.
	list := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer list.Close()

	writeConfig(t, root, "googlebot", "name: googlebot\nua: \"Googlebot\"\nparser: google\nurls:\n  - \""+list.URL+"/ips.json\"\n")

	botDir := filepath.Join(root, "googlebot")
	if err := os.MkdirAll(botDir, 0755); err != nil {
		t.Fatalf("failed to create %s: %v", botDir, err)
	}
	if err := os.WriteFile(filepath.Join(botDir, "ips.txt"), []byte("66.249.64.0/19\n"), 0644); err != nil {
		t.Fatalf("failed to write the cache: %v", err)
	}

	v, err := New(WithRoot(root))
	if err != nil {
		t.Fatalf("failed to create the validator: %v", err)
	}
	defer v.Close()

	bot := v.botByName("googlebot")
	if bot == nil {
		t.Fatal("the bot is missing from the registry")
	}
	if !bot.ContainsIP("66.249.66.1") {
		t.Error("the cached prefix is not part of the address space of the bot")
	}

	result := v.Validate("Mozilla/5.0 (compatible; Googlebot/2.1)", "66.249.66.1")
	if result.Status != StatusVerified {
		t.Errorf("the bot is not verified, got status %d", result.Status)
	}
}

// TestRefreshUnionsTheDeclaredRanges checks that the ranges a definition
// declares survive a refresh and that the address space holds no duplicates.
func TestRefreshUnionsTheDeclaredRanges(t *testing.T) {
	root := t.TempDir()

	list := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("10.0.0.0/8\n192.0.2.0/24\n"))
	}))
	defer list.Close()

	writeConfig(t, root, "mergebot", "name: mergebot\nua: \"MergeBot\"\nparser: txt\nurls:\n  - \""+list.URL+"/ips.txt\"\ncustom:\n  - \"10.0.0.0/8\"\n")

	v, err := New(WithRoot(root))
	if err != nil {
		t.Fatalf("failed to create the validator: %v", err)
	}
	defer v.Close()

	bot := v.botByName("mergebot")
	if bot == nil {
		t.Fatal("the bot is missing from the registry")
	}

	bot.refreshIPs(context.Background(), http.DefaultClient, root)

	prefixes := bot.prefixList()
	if len(prefixes) != 2 {
		t.Errorf("the address space holds %d prefixes, want 2: %v", len(prefixes), prefixes)
	}
	if !bot.ContainsIP("10.1.2.3") {
		t.Error("the declared range is gone after the refresh")
	}
	if !bot.ContainsIP("192.0.2.5") {
		t.Error("the downloaded range is missing")
	}
}

// TestRefreshKeepsTheAddressSpaceOfAFailingBot checks that a list which
// answers with an error leaves the address space of the bot intact.
func TestRefreshKeepsTheAddressSpaceOfAFailingBot(t *testing.T) {
	root := t.TempDir()

	list := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer list.Close()

	writeConfig(t, root, "failbot", "name: failbot\nua: \"FailBot\"\nparser: txt\nurls:\n  - \""+list.URL+"/ips.txt\"\n")

	botDir := filepath.Join(root, "failbot")
	if err := os.MkdirAll(botDir, 0755); err != nil {
		t.Fatalf("failed to create %s: %v", botDir, err)
	}
	if err := os.WriteFile(filepath.Join(botDir, "ips.txt"), []byte("192.0.2.0/24\n"), 0644); err != nil {
		t.Fatalf("failed to write the cache: %v", err)
	}

	v, err := New(WithRoot(root))
	if err != nil {
		t.Fatalf("failed to create the validator: %v", err)
	}
	defer v.Close()

	bot := v.botByName("failbot")
	if bot == nil {
		t.Fatal("the bot is missing from the registry")
	}

	bot.refreshIPs(context.Background(), http.DefaultClient, root)

	if !bot.ContainsIP("192.0.2.5") {
		t.Error("the address space of the bot is gone after the failed refresh")
	}
	if len(bot.prefixList()) != 1 {
		t.Errorf("the address space holds %d prefixes, want 1", len(bot.prefixList()))
	}
}
