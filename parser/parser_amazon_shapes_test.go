package parser

import (
	"net/netip"
	"strings"
	"testing"
)

// TestAmazonParserReadsEveryListShape checks the shapes of the lists the
// pages of Amazon carry.
//
// The vendor does not name its prefixes the same way in every list: the list
// of the user crawler carries them under "ipv4Prefix", the list of the search
// crawler under "ip_prefix", and the IPv6 counterpart of each under its own
// key.
func TestAmazonParserReadsEveryListShape(t *testing.T) {
	p := &AmazonParser{}

	tests := []struct {
		name     string
		input    string
		expected []netip.Prefix
	}{
		{
			name:     "the list of the user crawler names its addresses",
			input:    `<html><script>{"prefixes":[{"ipv4Prefix":"100.24.86.21"}]}</script></html>`,
			expected: []netip.Prefix{netip.MustParsePrefix("100.24.86.21/32")},
		},
		{
			name:     "the list of the search crawler names its prefixes",
			input:    `<html><script>{"prefixes":[{"ip_prefix":"3.82.67.224/32"}]}</script></html>`,
			expected: []netip.Prefix{netip.MustParsePrefix("3.82.67.224/32")},
		},
		{
			name:     "the list names its IPv6 prefixes",
			input:    `<html><script>{"prefixes":[{"ipv6Prefix":"2600::/32"}]}</script></html>`,
			expected: []netip.Prefix{netip.MustParsePrefix("2600::/32")},
		},
		{
			name:     "the list names its IPv6 prefixes the other way",
			input:    `<html><script>{"prefixes":[{"ipv6_prefix":"2600::/32"}]}</script></html>`,
			expected: []netip.Prefix{netip.MustParsePrefix("2600::/32")},
		},
		{
			name:  "a document carries both spellings of the search list",
			input: `<html><script>{"prefixes":[{"ip_prefix":"3.82.67.224/32"},{"ipv6_prefix":"2600:1::/32"},{"ip_prefix":"3.82.67.225/32"}]}</script></html>`,
			expected: []netip.Prefix{
				netip.MustParsePrefix("3.82.67.224/32"),
				netip.MustParsePrefix("2600:1::/32"),
				netip.MustParsePrefix("3.82.67.225/32"),
			},
		},
		{
			name:  "a document carries both spellings of the user list",
			input: `<html><script>{"prefixes":[{"ipv4Prefix":"100.24.86.21"},{"ipv6Prefix":"2600:2::/32"},{"ipv4Prefix":"100.24.86.22"}]}</script></html>`,
			expected: []netip.Prefix{
				netip.MustParsePrefix("100.24.86.21/32"),
				netip.MustParsePrefix("2600:2::/32"),
				netip.MustParsePrefix("100.24.86.22/32"),
			},
		},
		{
			name:     "a malformed entry is skipped",
			input:    `<html><script>{"prefixes":[{"ip_prefix":"not-a-prefix"},{"ipv6_prefix":"2600::/32"}]}</script></html>`,
			expected: []netip.Prefix{netip.MustParsePrefix("2600::/32")},
		},
		{
			name:     "the page carries the list of the vendor",
			input:    `<html><script>{"meta": {"version": "1.2"}, "prefixes": [{"ipv4Prefix":"3.81.245.0/24"}]}</script></html>`,
			expected: []netip.Prefix{netip.MustParsePrefix("3.81.245.0/24")},
		},
		{
			name:     "the page lists its addresses as literals",
			input:    `<html><body>the addresses are 3.81.245.78 and 3.81.245.78</body></html>`,
			expected: []netip.Prefix{netip.MustParsePrefix("3.81.245.78/32")},
		},
		{
			name:     "the page holds no address at all",
			input:    `<html><body>the version is 5.0 and the date is 2026.01.01</body></html>`,
			expected: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := p.Parse(strings.NewReader(tt.input))
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if len(result) != len(tt.expected) {
				t.Fatalf("expected %d prefixes, got %d: %v", len(tt.expected), len(result), result)
			}

			for i, exp := range tt.expected {
				if result[i] != exp {
					t.Errorf("expected prefix %d to be %v, got %v", i, exp, result[i])
				}
			}
		})
	}
}
