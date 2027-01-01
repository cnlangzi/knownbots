package knownbots

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/cnlangzi/knownbots/parser"
)

// confDir is the directory the configurations of the registry live in.
const confDir = "bots/conf.d"

// registrySize is the number of configurations the registry holds: the
// verbatim copy of the reference registry of knownbots-rust.
const registrySize = 80

// configFiles lists the configuration files of the registry.
func configFiles(t *testing.T) []string {
	t.Helper()

	entries, err := os.ReadDir(confDir)
	if err != nil {
		t.Fatalf("failed to read %s: %v", confDir, err)
	}

	var files []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".yaml") {
			continue
		}
		files = append(files, entry.Name())
	}

	return files
}

// TestRegistryHoldsEveryConfiguration checks the size of the registry and that
// every configuration of it loads into a bot.
func TestRegistryHoldsEveryConfiguration(t *testing.T) {
	files := configFiles(t)

	if len(files) != registrySize {
		t.Errorf("the registry holds %d configurations, want %d", len(files), registrySize)
	}

	for _, name := range files {
		data, err := os.ReadFile(filepath.Join(confDir, name))
		if err != nil {
			t.Errorf("failed to read %s: %v", name, err)
			continue
		}

		bot, err := buildBot(data)
		if err != nil {
			t.Errorf("%s does not load: %v", name, err)
			continue
		}
		if bot == nil {
			t.Errorf("%s loads into no bot", name)
		}
	}
}

// TestEmbeddedDefinitionsLoad checks that every embedded definition loads
// into a bot with a name and a marker, none of them is silently skipped and
// the number of bots equals the number of embedded files.
func TestEmbeddedDefinitionsLoad(t *testing.T) {
	files := 0
	err := fs.WalkDir(embeddedBots, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.HasSuffix(path, ".yaml") {
			files++
		}
		return nil
	})
	if err != nil {
		t.Fatalf("failed to walk the embedded registry: %v", err)
	}
	if files != registrySize {
		t.Errorf("the embedded registry holds %d files, want %d", files, registrySize)
	}

	bots, err := Load(t.TempDir())
	if err != nil {
		t.Fatalf("failed to load the registry: %v", err)
	}
	if len(bots) != files {
		t.Errorf("the registry loads %d bots, want %d, one per embedded file", len(bots), files)
	}

	for _, bot := range bots {
		if bot.Name == "" {
			t.Error("a loaded bot carries no name")
		}
		if bot.UA == "" {
			t.Errorf("the bot %q carries no marker", bot.Name)
		}
	}
}

// TestRustOnlyKeysAreIgnored checks that the keys only the reference registry
// defines (category, vendor, sample) do not stop a definition from loading.
func TestRustOnlyKeysAreIgnored(t *testing.T) {
	data := `kind: AIAssist
category: ai_bot
name: fixturebot
vendor: "Fixture Vendor"
sample: "192.0.2.1"
parser: google
ua: "FixtureBot"
urls:
  - "https://example.com/fixture.json"
domains:
  - "example.com"
rdns: true
`

	path := filepath.Join(t.TempDir(), "fixturebot.yaml")
	if err := os.WriteFile(path, []byte(data), 0644); err != nil {
		t.Fatalf("failed to write the fixture: %v", err)
	}

	bot, err := loadBot(path)
	if err != nil {
		t.Fatalf("the definition with rust-only keys does not load: %v", err)
	}
	if bot == nil {
		t.Fatal("the definition with rust-only keys loads into no bot")
	}

	if bot.Name != "fixturebot" {
		t.Errorf("Name = %q, want fixturebot", bot.Name)
	}
	if bot.UA != "FixtureBot" {
		t.Errorf("UA = %q, want FixtureBot", bot.UA)
	}
	if bot.Kind != KindAIAssist {
		t.Errorf("Kind = %q, want %q", bot.Kind, KindAIAssist)
	}
	if !slices.Equal(bot.URLs, []string{"https://example.com/fixture.json"}) {
		t.Errorf("URLs = %v, want the fixture URL", bot.URLs)
	}
	if !slices.Equal(bot.Domains, []string{"example.com"}) {
		t.Errorf("Domains = %v, want example.com", bot.Domains)
	}
	if !bot.RDNS {
		t.Error("RDNS = false, want true")
	}
}

// TestRemovedGoOnlyDefinitionsAreNotBuiltIn checks that the definitions only
// this module used to carry are no longer part of the built-in registry.
func TestRemovedGoOnlyDefinitionsAreNotBuiltIn(t *testing.T) {
	bots, err := Load(t.TempDir())
	if err != nil {
		t.Fatalf("failed to load the registry: %v", err)
	}
	if len(bots) != registrySize {
		t.Errorf("the registry holds %d bots, want %d", len(bots), registrySize)
	}

	removed := []string{
		"apache-httpclient", "axios", "chrome-lighthouse", "cloudflare-alwaysonline",
		"colly", "github", "go-http-client", "google-extended", "google-special",
		"go-resty", "got", "guzzle", "node-fetch", "okhttp", "php-curl",
		"python-aiohttp", "python-httpx", "python-requests", "ruby-faraday",
		"ruby-net-http", "rust-reqwest", "rust-surf", "scrapy", "stripe", "wget",
	}
	byName := make(map[string]bool, len(bots))
	for _, bot := range bots {
		byName[bot.Name] = true
	}
	for _, name := range removed {
		if byName[name] {
			t.Errorf("the removed definition %q is still built in", name)
		}
	}

	v := &Validator{}
	v.setBots(bots)

	for _, ua := range []string{"python-requests/2.28.0", "Stripe/1.0", "GitHub-Hookshot/abc"} {
		if bot := v.findBotByUA(ua); bot != nil {
			t.Errorf("%q matches the removed bot %q", ua, bot.Name)
		}
	}

	result := v.Validate("python-requests/2.28.0", "1.2.3.4")
	if result.IsBot {
		t.Error("python-requests/2.28.0 is reported as a bot")
	}
	if result.Status != StatusUnknown {
		t.Errorf("python-requests/2.28.0 has status %d, want StatusUnknown", result.Status)
	}
}

// TestRustAlignedDefinitionsTakeTheReferenceContent checks the markers and
// fields of the definitions that differed before the list was aligned with
// the reference registry.
func TestRustAlignedDefinitionsTakeTheReferenceContent(t *testing.T) {
	bots, err := loadEmbeddedFS(embeddedBots)
	if err != nil {
		t.Fatalf("failed to load the embedded definitions: %v", err)
	}

	tests := []struct {
		name    string
		ua      string
		kind    BotKind
		parser  string
		urls    []string
		rdns    bool
		domains []string
	}{
		{
			name:   "chatgpt-user",
			ua:     "ChatGPT-User",
			kind:   KindAIAssist,
			parser: "google",
			urls:   []string{"https://openai.com/chatgpt-user.json"},
		},
		{
			name:    "perplexity-user",
			ua:      "Perplexity-User",
			kind:    KindAIAssist,
			parser:  "google",
			urls:    []string{"https://www.perplexity.ai/perplexity-user.json"},
			rdns:    true,
			domains: []string{"perplexity.ai"},
		},
		{
			name:   "google-inspectiontool",
			ua:     "Google-InspectionTool",
			kind:   KindSearchEngine,
			parser: "google",
			urls:   []string{"https://developers.google.com/static/search/apis/ipranges/googlebot.json"},
		},
		{
			name:    "google-storebot",
			ua:      "Storebot-Google",
			kind:    KindSEO,
			parser:  "google",
			urls:    []string{"https://developers.google.com/static/search/apis/ipranges/googlebot.json"},
			domains: []string{"google.com", "googlebot.com"},
		},
		{
			name:    "meta-externalagent",
			ua:      "meta-externalagent",
			kind:    KindAITraining,
			parser:  "txt",
			rdns:    true,
			domains: []string{"fbsv.net", "tfbnw.net", "facebook.com"},
		},
		{
			name:    "mj12bot",
			ua:      "MJ12bot",
			kind:    KindSEO,
			parser:  "txt",
			rdns:    true,
			domains: []string{"mj12bot.com"},
		},
		{
			name:    "pinterestbot",
			ua:      "Pinterestbot",
			kind:    KindSocialMedia,
			parser:  "txt",
			rdns:    true,
			domains: []string{"pinterest.com", "pinimg.com"},
		},
		{
			name:    "twitterbot",
			ua:      "Twitterbot",
			kind:    KindSocialMedia,
			parser:  "txt",
			rdns:    true,
			domains: []string{"twitter.com", "t.co"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			bot, ok := bots[tt.name]
			if !ok {
				t.Fatalf("the definition %q is missing from the registry", tt.name)
			}
			if bot.UA != tt.ua {
				t.Errorf("UA = %q, want %q", bot.UA, tt.ua)
			}
			if bot.Kind != tt.kind {
				t.Errorf("Kind = %q, want %q", bot.Kind, tt.kind)
			}
			if bot.Parser != tt.parser {
				t.Errorf("Parser = %q, want %q", bot.Parser, tt.parser)
			}
			if !slices.Equal(bot.URLs, tt.urls) {
				t.Errorf("URLs = %v, want %v", bot.URLs, tt.urls)
			}
			if bot.RDNS != tt.rdns {
				t.Errorf("RDNS = %v, want %v", bot.RDNS, tt.rdns)
			}
			if !slices.Equal(bot.Domains, tt.domains) {
				t.Errorf("Domains = %v, want %v", bot.Domains, tt.domains)
			}
		})
	}
}

// TestEmbeddedConfigurationsSatisfyTheContract holds the registry to its rules.
//
// The rules can be broken silently: the loader only warns, the bot then never
// verifies a request, its traffic never reaches the log of the host, and
// nothing on the running host reports an error.
//
// Every violation is collected, so that one run reports every problem instead
// of only the first.
func TestEmbeddedConfigurationsSatisfyTheContract(t *testing.T) {
	var violations []string

	files := configFiles(t)
	seenNames := make(map[string]string, len(files))

	for _, name := range files {
		data, err := os.ReadFile(filepath.Join(confDir, name))
		if err != nil {
			violations = append(violations, fmt.Sprintf("%s: cannot be read: %v", name, err))
			continue
		}

		bot, err := buildBot(data)
		if err != nil {
			violations = append(violations, fmt.Sprintf("%s: does not load: %v", name, err))
			continue
		}
		if bot == nil {
			violations = append(violations, fmt.Sprintf("%s: loads into no bot", name))
			continue
		}

		// The name of a bot is unique across the registry: the loader keeps
		// the last bot of a duplicated name, so one bot would silently
		// replace the other.
		if previous, ok := seenNames[bot.Name]; ok {
			violations = append(violations, fmt.Sprintf("%s: the name %q is already used by %s", name, bot.Name, previous))
		}
		seenNames[bot.Name] = name

		// The marker of a bot is not empty: an empty marker matches no
		// User-Agent, so the bot would never verify a request.
		if bot.UA == "" {
			violations = append(violations, fmt.Sprintf("%s: the bot carries no marker", name))
		}

		// A bot that is backed by a published list uses a parser the module
		// knows: an unknown parser is parsed as plain text, and the list of
		// the vendor is then read as nothing at all.
		if len(bot.URLs) > 0 {
			if p := parser.Get(bot.Parser); p.Name() != bot.Parser {
				violations = append(violations, fmt.Sprintf("%s: the parser %q is unknown", name, bot.Parser))
			}
		}

		// A bot that is verified by its reverse DNS carries a domain a PTR
		// record could match: without one no PTR record ever matches, so the
		// bot is permanently unverified.
		if bot.RDNS && !hasUsableDomain(bot.Domains) {
			violations = append(violations, fmt.Sprintf("%s: the bot is verified by its reverse DNS but carries no usable domain", name))
		}
	}

	// Every file of the directory is part of the embedded registry, and every
	// embedded file is part of the directory: a file that is not embedded
	// does nothing at all.
	embeddedFiles := make(map[string]bool)
	err := fs.WalkDir(embeddedBots, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		embeddedFiles[filepath.Base(path)] = true
		return nil
	})
	if err != nil {
		t.Fatalf("failed to walk the embedded registry: %v", err)
	}

	for _, name := range files {
		if !embeddedFiles[name] {
			violations = append(violations, fmt.Sprintf("%s: the file is not part of the embedded registry", name))
		}
	}
	for name := range embeddedFiles {
		found := false
		for _, file := range files {
			if file == name {
				found = true
				break
			}
		}
		if !found {
			violations = append(violations, fmt.Sprintf("%s: the embedded file is not part of the registry", name))
		}
	}

	if len(violations) > 0 {
		t.Errorf("the configurations of the registry break the contract (%d problem(s)):\n  - %s",
			len(violations), strings.Join(violations, "\n  - "))
	}
}

// hasUsableDomain reports whether one of the domains can match a PTR record.
//
// A domain that is empty after the removal of its trailing dots, or that
// carries whitespace, can never be the suffix of a hostname.
func hasUsableDomain(domains []string) bool {
	for _, domain := range domains {
		d := strings.TrimRight(domain, ".")
		if d == "" || strings.ContainsAny(d, " \t\n\r") {
			continue
		}
		return true
	}
	return false
}
