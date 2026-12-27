package parser

import (
	"net/netip"
	"strings"
	"testing"
)

// TestTxtParserReadsABareAddress checks that a list which holds a single
// address yields the prefix of that address.
//
// The list of Pingdom holds its addresses without a prefix length.
func TestTxtParserReadsABareAddress(t *testing.T) {
	p := &TxtParser{}

	result, err := p.Parse(strings.NewReader("1.2.3.4"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(result) != 1 {
		t.Fatalf("expected 1 prefix, got %d", len(result))
	}
	if result[0] != netip.MustParsePrefix("1.2.3.4/32") {
		t.Errorf("expected the prefix 1.2.3.4/32, got %v", result[0])
	}
}
