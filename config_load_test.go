package knownbots

import (
	"bytes"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

// TestBrokenOverrideIsSkipped checks that a typo in a file of the host does
// not take the host down: the file is skipped and logged, the rest of the
// registry loads and the validator starts.
func TestBrokenOverrideIsSkipped(t *testing.T) {
	enableLog := EnableLog
	EnableLog = true
	defer func() { EnableLog = enableLog }()

	var logged bytes.Buffer
	log.SetOutput(&logged)
	defer log.SetOutput(os.Stderr)

	root := t.TempDir()
	confDir := filepath.Join(root, "conf.d")
	if err := os.MkdirAll(confDir, 0755); err != nil {
		t.Fatalf("failed to create %s: %v", confDir, err)
	}

	// A file that is not valid YAML.
	if err := os.WriteFile(filepath.Join(confDir, "broken.yaml"), []byte("name: brokenbot\n  ua: [unclosed\n"), 0644); err != nil {
		t.Fatalf("failed to write the broken config: %v", err)
	}
	// A file that names no bot.
	if err := os.WriteFile(filepath.Join(confDir, "nameless.yaml"), []byte("ua: \"Nameless\"\n"), 0644); err != nil {
		t.Fatalf("failed to write the nameless config: %v", err)
	}
	// A file that is a bot.
	writeConfig(t, root, "goodbot", "name: goodbot\nkind: Monitor\nua: \"GoodBot\"\n")

	v, err := New(WithRoot(root))
	if err != nil {
		t.Fatalf("a broken override must not stop the validator: %v", err)
	}
	defer v.Close()

	if v.botByName("brokenbot") != nil {
		t.Error("the bot of the broken override is in the registry")
	}
	if v.botByName("nameless") != nil {
		t.Error("the bot without a name is in the registry")
	}
	if v.botByName("goodbot") == nil {
		t.Error("the bot of the valid override is missing")
	}

	if !strings.Contains(logged.String(), "broken.yaml") {
		t.Errorf("the broken override is not logged: %q", logged.String())
	}
	if !strings.Contains(logged.String(), "nameless.yaml") {
		t.Errorf("the override without a name is not logged: %q", logged.String())
	}
}

// TestBrokenEmbeddedConfigIsFatal checks that a broken embedded configuration
// stops the validator.
//
// A broken embedded configuration is a regression in the repository that holds
// it, not an operator mistake: skipping it would drop the bot from the
// registry without a word.
func TestBrokenEmbeddedConfigIsFatal(t *testing.T) {
	original := embeddedFS
	defer func() { embeddedFS = original }()

	tests := []struct {
		name string
		file fstest.MapFS
	}{
		{
			name: "a malformed definition",
			file: fstest.MapFS{
				"bots/conf.d/broken.yaml": &fstest.MapFile{Data: []byte("name: brokenbot\n  ua: [unclosed\n")},
			},
		},
		{
			name: "a definition without a name",
			file: fstest.MapFS{
				"bots/conf.d/nameless.yaml": &fstest.MapFile{Data: []byte("name: \"\"\nua: \"Nameless\"\n")},
			},
		},
		{
			name: "a definition without a marker",
			file: fstest.MapFS{
				"bots/conf.d/markerless.yaml": &fstest.MapFile{Data: []byte("name: markerless\nkind: Monitor\n")},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			embeddedFS = tt.file

			v, err := New(WithRoot(t.TempDir()))
			if err == nil {
				v.Close()
				t.Fatal("a broken embedded configuration must stop the validator")
			}
		})
	}
}
