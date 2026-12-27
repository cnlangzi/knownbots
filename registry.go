package knownbots

import (
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net/netip"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"

	"gopkg.in/yaml.v3"
)

// errIncompleteBot marks a definition that parses but lacks a name or a marker.
//
// The caller decides what an incomplete definition means: it is fatal for an
// embedded definition, skippable for an override of the operator.
var errIncompleteBot = errors.New("the bot definition is incomplete")

// botConfig is the definition of a bot as it is written in a YAML file.
//
// The keys the Go model does not define — "category", "vendor" and "sample"
// of the reference registry — are ignored by the decoder, so that the shared
// files stay identical across the two repositories and the model gains no
// field.
type botConfig struct {
	Name    string   `yaml:"name"`
	Kind    BotKind  `yaml:"kind"`
	Parser  string   `yaml:"parser"`
	UA      string   `yaml:"ua"`
	URLs    []string `yaml:"urls"`
	Custom  []string `yaml:"custom"`
	ASN     []int    `yaml:"asn"`
	Domains []string `yaml:"domains"`
	RDNS    bool     `yaml:"rdns"`
}

// Load reads the registry of the bots.
//
// The embedded definitions are loaded first, then the definitions of the
// operator in "<dir>/conf.d" override the ones of the same name. A file of
// the operator that cannot be read or parsed, or that lacks a name or a
// marker, is skipped and logged: a typo in a file of the host must not take
// the host down.
//
// The registry is sorted by the ascending name of the bots, so that the
// reports of a host are reproducible and the match of a User-Agent does not
// depend on the order the files were read in.
func Load(dir string) ([]*Bot, error) {
	return loadWithFS(dir, embeddedBots)
}

// loadWithFS reads the registry of the bots: the embedded definitions of the
// given filesystem, then the definitions of the operator in "<dir>/conf.d".
func loadWithFS(dir string, fsys fs.FS) ([]*Bot, error) {
	embedded, err := loadEmbeddedFS(fsys)
	if err != nil {
		return nil, err
	}

	bots := make(map[string]*Bot, len(embedded))
	for name, bot := range embedded {
		bots[name] = bot
	}

	customDir := filepath.Join(dir, "conf.d")
	entries, err := os.ReadDir(customDir)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		ext := strings.ToLower(filepath.Ext(entry.Name()))
		if ext != ".yaml" && ext != ".yml" {
			continue
		}

		path := filepath.Join(customDir, entry.Name())
		bot, err := loadBot(path)
		if err != nil {
			if EnableLog {
				log.Printf("[knownbots] skip bot config %q: %v", path, err)
			}
			continue
		}
		if bot == nil {
			continue
		}

		if _, exists := bots[bot.Name]; exists && EnableLog {
			log.Printf("[knownbots] custom config %q overrides built-in bot", bot.Name)
		}
		bots[bot.Name] = bot
	}

	result := make([]*Bot, 0, len(bots))
	for _, bot := range bots {
		result = append(result, bot)
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].Name < result[j].Name
	})

	return result, nil
}

// loadBot reads the definition of a bot from a file.
//
// A file that cannot be read or parsed is an error; a file that lacks a name
// or a marker yields no bot and no error.
func loadBot(path string) (*Bot, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	bot, err := buildBot(data)
	if err != nil {
		if errors.Is(err, errIncompleteBot) {
			if EnableLog {
				log.Printf("[knownbots] skip bot config %q: %v", path, err)
			}
			return nil, nil
		}
		return nil, err
	}

	return bot, nil
}

// buildBot turns the content of a definition file into a bot.
//
// A definition that parses but lacks a name or a marker is incomplete: the
// error says so, and the caller decides whether that is fatal.
func buildBot(data []byte) (*Bot, error) {
	var cfg botConfig

	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, err
	}

	if cfg.Name == "" {
		return nil, fmt.Errorf("%w: missing required 'name' field", errIncompleteBot)
	}
	if cfg.UA == "" {
		return nil, fmt.Errorf("%w: missing required 'ua' field", errIncompleteBot)
	}

	// An absent parser means the plain text format — the vendor publishes a
	// list of CIDR lines and nothing else.
	parser := cfg.Parser
	if parser == "" {
		parser = "txt"
	}

	custom := parseCIDRs(cfg.Custom)

	bot := &Bot{
		Name:     cfg.Name,
		Kind:     cfg.Kind,
		Parser:   parser,
		UA:       cfg.UA,
		URLs:     cfg.URLs,
		ips:      &atomic.Pointer[IPTree]{},
		prefixes: &atomic.Pointer[[]netip.Prefix]{},
		asns:     nil,
		ASN:      cfg.ASN,
		Domains:  cfg.Domains,
		RDNS:     cfg.RDNS,
		rdns:     nil,
		fail:     nil,
		custom:   custom,
	}
	bot.storePrefixes(custom)

	return bot, nil
}

// parseCIDRs reads the ranges a definition declares.
func parseCIDRs(cidrs []string) []IPPrefix {
	var nets []IPPrefix
	for _, cidr := range cidrs {
		prefix, err := netip.ParsePrefix(cidr)
		if err == nil {
			nets = append(nets, prefix)
		}
	}
	return nets
}
