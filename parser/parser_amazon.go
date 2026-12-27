package parser

import (
	"encoding/json"
	"io"
	"net/netip"
	"strings"
)

// maxCandidates is the number of objects the parser reads in front of a
// "prefixes" key before it gives up on that key.
//
// The list of the vendor sits in the object that opens right in front of the
// key; the objects in front of it are the ones of the page itself.
const maxCandidates = 32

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

	// The page may carry more than one list, and every object that opens in
	// front of a list is a candidate.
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

// jsonCandidates returns the objects of the page that may hold a list.
//
// The list is the value of the key "prefixes", so the object that holds it
// opens in front of the key. The page may open more than one object there —
// an inline script, a block of structured data — so every one of them is a
// candidate, the nearest first.
//
// The page may hold more than one list, so every occurrence of the key is
// looked at.
func jsonCandidates(text string) []string {
	var candidates []string

	for offset := 0; offset < len(text); {
		index := strings.Index(text[offset:], `"prefixes"`)
		if index < 0 {
			break
		}
		key := offset + index

		for i := strings.LastIndex(text[:key], "{"); i >= 0 && len(candidates) < maxCandidates; i = strings.LastIndex(text[:i], "{") {
			if document, ok := braceMatch(text, i); ok {
				candidates = append(candidates, document)
			}
		}

		offset = key + len(`"prefixes"`)
	}

	return candidates
}

// braceMatch returns the object that opens at the given position of the text
// and the text it ends at.
//
// The braces of a quoted string do not count: a string may hold a brace, and
// the object it sits in does not end there.
func braceMatch(text string, start int) (string, bool) {
	depth := 0
	inString := false
	escaped := false

	for i := start; i < len(text); i++ {
		c := text[i]

		if inString {
			switch {
			case escaped:
				escaped = false
			case c == '\\':
				escaped = true
			case c == '"':
				inString = false
			}
			continue
		}

		switch c {
		case '"':
			inString = true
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
// a full address counts, and only outside a quoted string: an address of a
// document — the address of the reader of the page, an address of a script —
// is no address of the crawler.
func ipv4Literals(text string) []netip.Prefix {
	var prefixes []netip.Prefix
	seen := make(map[netip.Prefix]struct{})

	inString := false
	escaped := false
	start := -1

	for i := 0; i < len(text); i++ {
		c := text[i]

		if inString {
			switch {
			case escaped:
				escaped = false
			case c == '\\':
				escaped = true
			case c == '"':
				inString = false
			}
			if start >= 0 {
				prefixes = appendLiteral(prefixes, seen, text[start:i])
				start = -1
			}
			continue
		}

		switch {
		case c == '"':
			inString = true
			if start >= 0 {
				prefixes = appendLiteral(prefixes, seen, text[start:i])
				start = -1
			}
		case (c >= '0' && c <= '9') || c == '.':
			if start < 0 {
				start = i
			}
		default:
			if start >= 0 {
				prefixes = appendLiteral(prefixes, seen, text[start:i])
				start = -1
			}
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
