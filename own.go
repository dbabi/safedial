package safedial

import (
	"net"
	"net/netip"
)

// InterfacePrefixes lists every address on the host's interfaces with its prefix length: the default source of a
// Dialer's own-address check. From agentbox internal/rootd/resolve/check.go OwnAddrs (Apache-2.0, same author).
func InterfacePrefixes() ([]netip.Prefix, error) {
	as, err := net.InterfaceAddrs()
	if err != nil {
		return nil, err
	}
	return ipNetPrefixes(as), nil
}

func ipNetPrefixes(as []net.Addr) []netip.Prefix {
	var out []netip.Prefix
	for _, a := range as {
		n, ok := a.(*net.IPNet)
		if !ok {
			continue
		}
		ip, ok := netip.AddrFromSlice(n.IP)
		if !ok {
			continue
		}
		ip = ip.Unmap() // Go gives IPv4 in its 16-byte form
		ones, bits := n.Mask.Size()
		switch {
		case bits == 0: // a mask that is no prefix: the address alone
			ones = ip.BitLen()
		case ip.Is4() && bits == 128:
			ones -= 96
		}
		if ones < 0 || ones > ip.BitLen() {
			ones = ip.BitLen()
		}
		out = append(out, netip.PrefixFrom(ip, ones))
	}
	return out
}

// ownCheck refuses a when it is one of the host's addresses (OwnAddress) or lies in the network of one of its global
// addresses (OwnPrefix). An IPv6 network counts as at least its /64, so a DHCPv6 /128 or a SLAAC address still covers
// its LAN; a host's own public address often reaches services bound to 0.0.0.0 that loopback checks would miss.
// Zones are dropped: the interface list carries them on link-local addresses, which classify refuses anyway.
func ownCheck(a netip.Addr, own []netip.Prefix) Reason {
	a = a.WithZone("")
	for _, p := range own {
		if p.Addr().WithZone("") == a {
			return OwnAddress
		}
	}
	for _, p := range own {
		pa := p.Addr().WithZone("")
		if !pa.IsGlobalUnicast() || pa.Is4() != a.Is4() {
			continue // loopback and link-local networks: classify refuses their ranges
		}
		bits := p.Bits()
		if pa.Is6() && bits > 64 {
			bits = 64
		}
		if q, err := pa.Prefix(bits); err == nil && q.Contains(a) {
			return OwnPrefix
		}
	}
	return 0
}
