// Package knownbots provides bot verification through UserAgent and IP validation.
package knownbots

import (
	"strings"
)

// EnableLog controls whether knownbots outputs log messages.
// Set to false to disable logging and reduce console pollution.
// Default: true (logging enabled)
var EnableLog = true

// matchDomain checks if the hostname matches any of the given domains.
//
// DNS names are case-insensitive, so the comparison is too: a hostname that
// differs from the domain in its case still matches. A hostname that ends
// with the domain has to sit on a dot boundary, so that "evil-googlebot.com"
// does not match the domain "googlebot.com".
func matchDomain(hostname string, domains []string) bool {
	host := strings.TrimRight(hostname, ".")

	for _, domain := range domains {
		d := strings.TrimRight(domain, ".")
		if d == "" {
			continue
		}

		if strings.EqualFold(host, d) {
			return true
		}

		// The hostname has to end with the domain, and the character in front
		// of it has to be a dot.
		if len(host) > len(d) && host[len(host)-len(d)-1] == '.' && strings.EqualFold(host[len(host)-len(d):], d) {
			return true
		}
	}

	return false
}

// containsWord checks if word appears in text as a standalone word.
//
// The word has to sit on a word boundary: an alphanumeric character in front
// of it or behind it disqualifies the match, a hyphen does not.
func containsWord(text, word string) bool {
	if word == "" {
		return false
	}

	idx := 0
	for idx+len(word) <= len(text) {
		i := strings.Index(text[idx:], word)
		if i == -1 {
			break
		}

		pos := idx + i
		if markerAt(text, pos, word) {
			return true
		}

		idx = pos + 1
	}

	return false
}

// markerAt reports whether the marker sits at the given position of the text,
// on a word boundary.
//
// The boundary is the rule of the marker matching: an alphanumeric character
// disqualifies the match, everything else — a hyphen, a dot, a bracket —
// does not. "AdsBot-Google-Mobile" therefore holds the word "AdsBot", while
// "MyGooglebot" does not hold the word "Googlebot".
func markerAt(text string, pos int, marker string) bool {
	if marker == "" || pos < 0 || pos+len(marker) > len(text) {
		return false
	}

	if text[pos:pos+len(marker)] != marker {
		return false
	}

	beforeOK := pos == 0 || !isAlphaNumeric(text[pos-1])
	afterOK := pos+len(marker) == len(text) || !isAlphaNumeric(text[pos+len(marker)])

	return beforeOK && afterOK
}

// isAlphaNumeric checks if a byte is alphanumeric.
func isAlphaNumeric(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
}

// splitTwo splits a line into two parts at the first space.
// Returns empty strings if the line doesn't contain exactly two parts.
func splitTwo(s string) (string, string) {
	for i, c := range s {
		if c == ' ' {
			if i <= 0 || i >= len(s)-1 {
				return "", ""
			}
			return s[:i], s[i+1:]
		}
	}
	return "", ""
}
