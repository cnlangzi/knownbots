package parser

import (
	"net/netip"
	"strings"
	"testing"
)

// TestAmazonParserIgnoresTheAddressesOfThePage checks that the fallback of
// the parser does not read the addresses a page holds for another purpose.
//
// The page of a vendor carries the address of its reader in an inline
// script: that address is no address of the crawler, and it must not become
// one.
func TestAmazonParserIgnoresTheAddressesOfThePage(t *testing.T) {
	p := &AmazonParser{}

	tests := []struct {
		name     string
		input    string
		expected []netip.Prefix
	}{
		{
			name:     "the address of the reader sits in a quoted string",
			input:    `<html><script>{"user": {"ipAddress": "120.41.174.89"}}</script></html>`,
			expected: nil,
		},
		{
			name:     "the list of the crawler is plain text",
			input:    `<html><body>the addresses are 3.81.245.78 and 3.81.245.79</body></html>`,
			expected: []netip.Prefix{netip.MustParsePrefix("3.81.245.78/32"), netip.MustParsePrefix("3.81.245.79/32")},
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

// TestAmazonParserReadsTheListBehindAStrayBrace checks that a brace inside a
// string does not end the object that holds the list.
func TestAmazonParserReadsTheListBehindAStrayBrace(t *testing.T) {
	p := &AmazonParser{}

	input := `{"note":"a {","prefixes":[{"ipv6Prefix":"2600::/32"}]}`

	result, err := p.Parse(strings.NewReader(input))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(result) != 1 {
		t.Fatalf("expected 1 prefix, got %d: %v", len(result), result)
	}
	if result[0] != netip.MustParsePrefix("2600::/32") {
		t.Errorf("expected the prefix 2600::/32, got %v", result[0])
	}
}
