package safedial

import (
	"context"
	"errors"
	"net"
	"net/netip"
)

// ipv4only.arpa's A records (RFC 7050): a DNS64 resolver answers its AAAA query with them wrapped in its NAT64 prefix.
var wka = [2]netip.Addr{netip.MustParseAddr("192.0.0.170"), netip.MustParseAddr("192.0.0.171")}

// DiscoverNAT64 finds the NAT64 prefixes the network's DNS64 resolver synthesizes (RFC 7050), for
// Dialer.NAT64Prefixes: it asks r (nil is net.DefaultResolver) for ipv4only.arpa's AAAA records and keeps each prefix
// that wraps one of its two well-known IPv4 addresses. A network without DNS64 has none. Adapted from agentbox
// internal/rootd/resolve/nat64.go (Apache-2.0, same author).
func DiscoverNAT64(ctx context.Context, r Resolver) ([]netip.Prefix, error) {
	if r == nil {
		r = net.DefaultResolver
	}
	addrs, err := r.LookupNetIP(ctx, "ip6", "ipv4only.arpa")
	var de *net.DNSError
	if errors.As(err, &de) && de.IsNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []netip.Prefix
	for _, a := range addrs {
		for _, bits := range []int{96, 64, 56, 48, 40, 32} {
			p := netip.PrefixFrom(a, bits).Masked()
			if v4, ok := embedded4(a, p); ok && (v4 == wka[0] || v4 == wka[1]) {
				if !containsPrefix(out, p) {
					out = append(out, p)
				}
				break
			}
		}
	}
	return out, nil
}

func containsPrefix(ps []netip.Prefix, p netip.Prefix) bool {
	for _, q := range ps {
		if q == p {
			return true
		}
	}
	return false
}
