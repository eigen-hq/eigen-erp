// Package public connects to the internet and to nothing else. An address that somebody typed, or that a mail
// or a page names, must not lead into the cell, the office or the machine this program runs on.
package public

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"syscall"
	"time"
)

// ErrInside says that a name led to an address that is not on the internet.
var ErrInside = errors.New("not on the internet")

var (
	// v6 is all of IPv6 that is given out on the internet.
	v6 = netip.MustParsePrefix("2000::/3")
	// nat64 is how a network that speaks only IPv6 writes the addresses of the others: the last four bytes count.
	nat64 = netip.MustParsePrefix("64:ff9b::/96")
	// special are the ranges with another purpose that Go does not know of (RFC 6890). Those with an IPv4
	// address inside (6to4, Teredo) could lead anywhere.
	special = prefixes("0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "198.18.0.0/15", "240.0.0.0/4", "2001::/23", "2002::/16")
)

func prefixes(list ...string) (out []netip.Prefix) {
	for _, s := range list {
		out = append(out, netip.MustParsePrefix(s))
	}
	return out
}

// Is says whether an address is one on the internet.
func Is(ip netip.Addr) bool {
	if ip = ip.Unmap(); nat64.Contains(ip) {
		b := ip.As16()
		ip = netip.AddrFrom4([4]byte(b[12:]))
	}
	return ip.IsGlobalUnicast() && !ip.IsPrivate() && (ip.Is4() || v6.Contains(ip)) &&
		!slices.ContainsFunc(special, func(p netip.Prefix) bool { return p.Contains(ip) })
}

// Dialer connects only to the internet, and where else says so. It looks at the address a name led to right
// before it connects: neither a redirect nor a name that answers differently the second time gets past it.
func Dialer(timeout time.Duration, or func(ctx context.Context, at netip.AddrPort) bool) *net.Dialer {
	return &net.Dialer{Timeout: timeout, ControlContext: func(ctx context.Context, _, address string, _ syscall.RawConn) error {
		at, err := netip.ParseAddrPort(address)
		if err != nil {
			return err
		}
		if at = netip.AddrPortFrom(at.Addr().Unmap(), at.Port()); Is(at.Addr()) || or != nil && or(ctx, at) {
			return nil
		}
		return fmt.Errorf("%s is %w", at.Addr(), ErrInside)
	}}
}
