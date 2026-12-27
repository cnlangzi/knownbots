package knownbots

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cnlangzi/knownbots/parser"
)

// confDir is the directory the configurations of the registry live in.
const confDir = "bots/conf.d"

// registrySize is the number of configurations the registry holds: the
// reference registry plus the configurations only this module knows.
const registrySize = 104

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

		bot, err := buildBot(data, name)
		if err != nil {
			t.Errorf("%s does not load: %v", name, err)
			continue
		}
		if bot == nil {
			t.Errorf("%s loads into no bot", name)
		}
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

		bot, err := buildBot(data, name)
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
	err := fs.WalkDir(embeddedFS, ".", func(path string, d fs.DirEntry, err error) error {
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
