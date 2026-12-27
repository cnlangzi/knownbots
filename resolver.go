package knownbots

import (
	"context"
	"net"
)

// resolver is the seam through which the reverse lookups reach the network.
//
// The default is the resolver of the standard library; the tests of the
// package replace it with a stub that answers without a network.
type resolver interface {
	// LookupAddr returns the names of the address.
	LookupAddr(ctx context.Context, addr string) ([]string, error)
	// LookupHost returns the addresses of the name.
	LookupHost(ctx context.Context, host string) ([]string, error)
}

// defaultResolver is the resolver of the standard library.
var defaultResolver resolver = net.DefaultResolver
