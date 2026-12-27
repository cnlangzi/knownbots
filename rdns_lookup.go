package knownbots

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strings"
)

// errDefinitive marks a lookup failure that says something about the address.
//
// A name that does not exist is a fact about the address; a timeout says
// nothing about it and must not be remembered.
var errDefinitive = errors.New("the reverse lookup failed definitively")

// lookupAndConfirm looks up the name of an address and confirms it in the
// forward direction.
//
// The name of the address is only accepted when the forward lookup of that
// name answers with the same address: a name that does not resolve back to
// the address does not belong to the crawler.
//
// The first name of the answer is used, with the trailing dot removed.
func lookupAndConfirm(ctx context.Context, r resolver, ip string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, rdnsTimeout)
	defer cancel()

	// The address the caller holds is not necessarily the canonical spelling
	// of the address: "2001:DB8::1" and "2001:db8::1" name the same
	// address. The comparison of the forward answer therefore happens on the
	// parsed addresses, not on their text.
	address, err := netip.ParseAddr(ip)
	if err != nil {
		return "", fmt.Errorf("%q is not an address: %w", ip, err)
	}

	names, err := r.LookupAddr(ctx, ip)
	if err != nil {
		if isDefinitive(err) {
			return "", fmt.Errorf("%w: %v", errDefinitive, err)
		}
		return "", err
	}
	if len(names) == 0 {
		return "", fmt.Errorf("%w: the address holds no reverse record", errDefinitive)
	}

	hostname := strings.TrimRight(names[0], ".")

	addrs, err := r.LookupHost(ctx, hostname)
	if err != nil {
		if isDefinitive(err) {
			return "", fmt.Errorf("%w: %v", errDefinitive, err)
		}
		return "", err
	}

	for _, addr := range addrs {
		answer, err := netip.ParseAddr(addr)
		if err != nil {
			continue
		}
		if answer.Unmap() == address.Unmap() {
			return hostname, nil
		}
	}

	return "", fmt.Errorf("%w: the name %q does not resolve back to the address", errDefinitive, hostname)
}

// isDefinitive reports whether the error says something about the address.
//
// A name that does not exist is a fact about it; a timeout or a temporary
// error is not.
func isDefinitive(err error) bool {
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return dnsErr.IsNotFound
	}
	return false
}
