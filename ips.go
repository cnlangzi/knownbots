package knownbots

import (
	"bufio"
	"context"
	"fmt"
	"log"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/cnlangzi/knownbots/parser"
)

// initIPs loads the address space of the bot from the cache of a previous run.
//
// The cache is read for every bot, also for the bots that are backed by a
// published list: a bot that starts cold fails every request until the first
// refresh succeeds. A file that is missing or unreadable leaves the bot cold
// and is not an error.
func (b *Bot) initIPs(path string) {
	data, err := os.ReadFile(path)
	if err != nil {
		if EnableLog && !os.IsNotExist(err) {
			log.Printf("[knownbots] initIPs: failed to read IP prefixes from %q: %v", path, err)
		}
		return
	}

	var prefixes []netip.Prefix
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		prefix, err := netip.ParsePrefix(line)
		if err != nil {
			continue
		}
		prefixes = append(prefixes, prefix)
	}

	if len(prefixes) == 0 {
		return
	}

	b.mergePrefixes(prefixes)
}

// refreshIPs downloads the published list of the bot and stores the result.
//
// The declared ranges of the bot survive the refresh: the address space is
// the union of the ranges the definition declares and the ranges the list
// holds. A list that yields nothing leaves the address space of the bot
// intact — the failure is logged, the bot keeps what it had.
func (b *Bot) refreshIPs(ctx context.Context, httpClient *http.Client, root string) {
	prefixes := downloadIPs(ctx, httpClient, b)
	if len(prefixes) == 0 {
		if EnableLog {
			log.Printf("[knownbots] the published list of %q holds no usable prefix; the address space is kept", b.Name)
		}
		return
	}

	before := len(b.prefixList())
	b.mergePrefixes(prefixes)
	after := len(b.prefixList())

	// The cache holds the ranges the list holds, not the union with the
	// declared ranges: a range that is taken out of the definition must not
	// stay in the address space of the bot for ever.
	writeIPs(filepath.Join(root, b.Name, "ips.txt"), dedupPrefixes(prefixes))

	if EnableLog && after != before {
		log.Printf("[knownbots] the address space of %q holds %d prefixes now, %d before", b.Name, after, before)
	}
}

// downloadIPs fetches IP ranges from URLs and parses using the bot's registered parser.
func downloadIPs(ctx context.Context, httpClient *http.Client, bot *Bot) []netip.Prefix {
	var allPrefixes []netip.Prefix
	p := parser.Get(bot.Parser)

	for _, url := range bot.URLs {
		prefixes := fetchAndParse(ctx, httpClient, p, url)
		allPrefixes = append(allPrefixes, prefixes...)
	}
	return allPrefixes
}

// fetchAndParse fetches IP ranges from a single URL and parses them.
func fetchAndParse(ctx context.Context, httpClient *http.Client, p parser.Parser, url string) []netip.Prefix {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		if EnableLog {
			log.Printf("[knownbots] failed to build the request for %s: %v", url, err)
		}
		return nil
	}

	resp, err := httpClient.Do(req)
	if err != nil {
		if EnableLog {
			log.Printf("[knownbots] failed to fetch %s: %v", url, err)
		}
		return nil
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		if EnableLog {
			log.Printf("[knownbots] %s answered with status %d", url, resp.StatusCode)
		}
		return nil
	}

	prefixes, err := p.Parse(resp.Body)
	if err != nil {
		if EnableLog {
			log.Printf("[knownbots] failed to parse IPs from %s: %v", url, err)
		}
		return nil
	}
	return prefixes
}

// writeIPs persists IP ranges to file (failure is OK).
func writeIPs(path string, prefixes []netip.Prefix) {
	err := os.MkdirAll(filepath.Dir(path), 0755)
	if err != nil {
		return
	}
	f, err := os.Create(path)
	if err != nil {
		return
	}
	defer f.Close()

	w := bufio.NewWriter(f)
	for _, prefix := range prefixes {
		if _, err := fmt.Fprintln(w, prefix.String()); err != nil {
			return
		}
	}
	w.Flush()
}

// dedupPrefixes drops the duplicates of a list of prefixes and sorts it.
func dedupPrefixes(prefixes []netip.Prefix) []netip.Prefix {
	seen := make(map[netip.Prefix]struct{}, len(prefixes))
	unique := make([]netip.Prefix, 0, len(prefixes))

	for _, prefix := range prefixes {
		if _, ok := seen[prefix]; ok {
			continue
		}
		seen[prefix] = struct{}{}
		unique = append(unique, prefix)
	}

	sort.Slice(unique, func(i, j int) bool {
		if unique[i].Addr() != unique[j].Addr() {
			return unique[i].Addr().Less(unique[j].Addr())
		}
		return unique[i].Bits() < unique[j].Bits()
	})

	return unique
}
