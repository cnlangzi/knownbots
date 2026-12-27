package knownbots

import (
	"net/netip"

	"github.com/kentik/patricia"
	"github.com/kentik/patricia/uint_tree"
)

// IPPrefix is a prefix of the address space of a bot.
type IPPrefix = netip.Prefix

// IPTree holds the prefixes of the address space of a bot.
//
// The prefixes live in a radix tree, so that the lookup of an address is a
// walk of the tree and not a scan of the list.
type IPTree struct {
	v4 *uint_tree.TreeV4
	v6 *uint_tree.TreeV6
}

// NewIPTree builds an empty tree.
func NewIPTree() *IPTree {
	return &IPTree{
		v4: uint_tree.NewTreeV4(),
		v6: uint_tree.NewTreeV6(),
	}
}

// Add puts a prefix into the tree.
func (t *IPTree) Add(prefix netip.Prefix) {
	addr := prefix.Addr()
	if addr.Is4() {
		patriciaAddr, _, _ := patricia.ParseFromNetIPPrefix(prefix)
		if patriciaAddr != nil {
			t.v4.Add(*patriciaAddr, 1, nil)
		}
	} else {
		_, patriciaAddr, _ := patricia.ParseFromNetIPPrefix(prefix)
		if patriciaAddr != nil {
			t.v6.Add(*patriciaAddr, 1, nil)
		}
	}
}

// Contains reports whether the address falls into one of the prefixes.
func (t *IPTree) Contains(ip netip.Addr) bool {
	patriciaAddrV4, patriciaAddrV6, _ := patricia.ParseFromNetIPAddr(ip)
	if ip.Is4() && patriciaAddrV4 != nil {
		found, _ := t.v4.FindDeepestTag(*patriciaAddrV4)
		return found
	}
	if patriciaAddrV6 != nil {
		found, _ := t.v6.FindDeepestTag(*patriciaAddrV6)
		return found
	}
	return false
}

// Count returns the number of the prefixes of the tree.
func (t *IPTree) Count() int {
	return t.v4.CountTags() + t.v6.CountTags()
}
