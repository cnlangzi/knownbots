package parser

import (
	"encoding/json"
	"io"
	"net/netip"
	"strings"
)

// AmazonParser reads the published list of the Amazon crawler.
//
// Amazon publishes a page that carries a json document. The document is
// preferred; a page that lists the addresses as literals is the fallback.
//
// The pages of the vendor do not all name their prefixes the same way: the
// list of the search crawler carries them under "ip_prefix", the list of the
// user crawler under "ipv4Prefix". Each of the two spellings carries the two
// address families, so the IPv6 counterpart of each is read as well.
type AmazonParser struct{}

func (p *AmazonParser) Name() string {
	return "amazon"
}

func (p *AmazonParser) Parse(r io.Reader) ([]netip.Prefix, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}

	text := string(data)

	// The page may open more than one object in front of the list, so every
	// one of them is a candidate.
	for _, candidate := range jsonCandidates(text) {
		prefixes := prefixesOfAmazonDocument(candidate)
		if len(prefixes) > 0 {
			return prefixes, nil
		}
	}

	// The page may list the addresses as literals.
	return ipv4Literals(text), nil
}

// prefixesOfAmazonDocument reads the prefixes of the list of a json document.
func prefixesOfAmazonDocument(document string) []netip.Prefix {
	var doc struct {
		Prefixes []struct {
			IPv4Prefix    string `json:"ipv4Prefix"`
			IPPrefix      string `json:"ip_prefix"`
			IPv6Prefix    string `json:"ipv6Prefix"`
			IPv6PrefixAlt string `json:"ipv6_prefix"`
		} `json:"prefixes"`
	}

	if err := json.Unmarshal([]byte(document), &doc); err != nil {
		return nil
	}

	var prefixes []netip.Prefix
	for _, entry := range doc.Prefixes {
		for _, value := range []string{entry.IPv4Prefix, entry.IPPrefix, entry.IPv6Prefix, entry.IPv6PrefixAlt} {
			if value == "" {
				continue
			}
			if prefix, err := netip.ParsePrefix(value); err == nil {
				prefixes = append(prefixes, prefix)
				continue
			}
			// The list of the user crawler states its addresses without a
			// prefix length, so every one of them becomes a single address.
			if addr, err := netip.ParseAddr(value); err == nil {
				prefixes = append(prefixes, netip.PrefixFrom(addr, addr.BitLen()))
			}
		}
	}

	return prefixes
}

// jsonCandidates returns the objects of the page that may hold the list.
//
// The list is the value of the key "prefixes", so the object that holds it
// opens in front of the key. The page may open more than one object there —
// an inline script, a block of structured data — so every one of them is a
// candidate, the nearest first.
func jsonCandidates(text string) []string {
	key := strings.Index(text, `"prefixes"`)
	if key < 0 {
		return nil
	}

	var candidates []string
	for i := strings.LastIndex(text[:key], "{"); i >= 0; i = strings.LastIndex(text[:i], "{") {
		if document, ok := braceMatch(text, i); ok {
			candidates = append(candidates, document)
		}
	}

	return candidates
}

// braceMatch returns the object that opens at the given position of the text
// and the text it ends at.
func braceMatch(text string, start int) (string, bool) {
	depth := 0

	for i := start; i < len(text); i++ {
		switch text[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return text[start : i+1], true
			}
		}
	}

	return "", false
}

// ipv4Literals reads the bare IPv4 addresses of a page.
//
// The page of a vendor holds other dotted numbers — a version, a date. Only
// a full address counts.
func ipv4Literals(text string) []netip.Prefix {
	var prefixes []netip.Prefix
	seen := make(map[netip.Prefix]struct{})

	start := -1
	for i := 0; i < len(text); i++ {
		c := text[i]
		if (c >= '0' && c <= '9') || c == '.' {
			if start < 0 {
				start = i
			}
			continue
		}
		if start >= 0 {
			prefixes = appendLiteral(prefixes, seen, text[start:i])
			start = -1
		}
	}
	if start >= 0 {
		prefixes = appendLiteral(prefixes, seen, text[start:])
	}

	return prefixes
}

// appendLiteral adds the address of a literal, if the literal is an IPv4
// address.
func appendLiteral(prefixes []netip.Prefix, seen map[netip.Prefix]struct{}, value string) []netip.Prefix {
	value = strings.TrimSpace(value)
	if strings.Count(value, ".") != 3 {
		return prefixes
	}

	addr, err := netip.ParseAddr(value)
	if err != nil {
		return prefixes
	}

	prefix := netip.PrefixFrom(addr, 32)
	if _, ok := seen[prefix]; ok {
		return prefixes
	}
	seen[prefix] = struct{}{}

	return append(prefixes, prefix)
}

func init() {
	RegisterParser("amazon", &AmazonParser{})
}
