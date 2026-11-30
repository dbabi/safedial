// Package safedial is SSRF-safe, rebinding-safe dialing. A Dialer resolves a name once, checks every answer, refuses
// the whole name if any answer fails, and then dials exactly the checked addresses, in order, within one time budget.
// TLS SNI, the certificate check and the Host header keep the original host name, because the http.Transport it
// returns does TLS itself above the pinned TCP connection.
//
// The checks refuse private, loopback, link-local, cloud metadata, CGNAT, multicast, reserved (240/4) and other
// special-purpose addresses; NAT64 and 6to4 addresses that wrap any of those; IPv4-mapped IPv6; and the host's own
// interface addresses and the networks they sit in (an IPv6 network counts as at least its /64, so SLAAC neighbours
// are covered). Each refusal is a *RefusedError whose Reason is one of the Reason constants, so
// errors.Is(err, safedial.Loopback) works.
package safedial

import (
	"net/netip"
	"strconv"
)

// Reason is why an address is refused. Every Reason is also an error, so errors.Is(err, safedial.Metadata) matches a
// *RefusedError with that Reason (or that InnerReason, for a wrapped address).
type Reason uint8

// The refusal reasons. The zero Reason means allowed.
const (
	_              Reason = iota
	Unspecified           // 0.0.0.0/8, ::
	Loopback              // 127/8, ::1
	Private               // RFC 1918, fc00::/7 (ULA), fec0::/10 (deprecated site-local)
	LinkLocal             // 169.254/16, fe80::/10
	Metadata              // a cloud metadata service: 169.254.169.254, fd00:ec2::254, 100.100.100.200, 168.63.129.16, ...
	CGNAT                 // 100.64/10 (RFC 6598 shared address space)
	Multicast             // 224/4, ff00::/8
	Reserved              // 240/4 (with 255.255.255.255), and IPv6 outside 2000::/3 that no other reason covers
	SpecialPurpose        // other IANA special-purpose ranges: documentation, benchmarking, 192.0.0/24, 2001::/23, ...
	NAT64                 // 64:ff9b:1::/48, or a NAT64 address whose embedded IPv4 address is refused
	SixToFour             // a 6to4 (2002::/16) address whose embedded IPv4 address is refused
	Mapped                // IPv4-mapped IPv6 (::ffff:0:0/96), whatever it maps
	Zoned                 // an address with an IPv6 zone (%eth0): scoped to one link
	OwnAddress            // one of this host's interface addresses
	OwnPrefix             // inside the network of one of this host's global addresses (IPv6: at least its /64)
	numReasons
)

var reasonNames = [numReasons]string{"allowed", "unspecified", "loopback", "private", "link-local", "metadata", "cgnat",
	"multicast", "reserved", "special-purpose", "nat64", "6to4", "ipv4-mapped", "zoned", "own-address", "own-prefix"}

// String is the reason's stable name, as the corpus in testdata uses it.
func (r Reason) String() string {
	if r < numReasons {
		return reasonNames[r]
	}
	return "reason(" + strconv.Itoa(int(r)) + ")"
}

func (r Reason) Error() string { return "safedial: " + r.String() + " address" }

// ParseReason is the inverse of Reason.String.
func ParseReason(s string) (Reason, bool) {
	for i, n := range reasonNames {
		if n == s {
			return Reason(i), true
		}
	}
	return 0, false
}

type rng struct {
	p netip.Prefix
	r Reason
}

func mp(s string, r Reason) rng { return rng{netip.MustParsePrefix(s), r} }

// Cloud metadata endpoints. Most sit in a range refused anyway; they are listed so the reason says what they are.
// Several are outside link-local space, and Azure's WireServer is in public space, so only this list refuses it.
var metadata = []rng{
	mp("169.254.169.254/32", Metadata),     // AWS, GCP, Azure IMDS, OpenStack, DigitalOcean, Oracle, Hetzner, ...
	mp("169.254.170.2/32", Metadata),       // AWS ECS task metadata and credentials
	mp("169.254.170.23/32", Metadata),      // AWS EKS Pod Identity agent
	mp("169.254.0.23/32", Metadata),        // Tencent Cloud
	mp("169.254.42.42/32", Metadata),       // Scaleway (cloud-init's DataSourceScaleway)
	mp("100.100.100.200/32", Metadata),     // Alibaba Cloud
	mp("168.63.129.16/32", Metadata),       // Azure WireServer: public address space, reachable only from inside Azure
	mp("192.0.0.192/32", Metadata),         // Oracle Cloud (legacy)
	mp("fd00:ec2::254/128", Metadata),      // AWS IMDS over IPv6
	mp("fd00:ec2::23/128", Metadata),       // AWS EKS Pod Identity agent over IPv6
	mp("fd20:ce::254/128", Metadata),       // GCP, for IPv6-only instances
	mp("fd00:c1::a9fe:a9fe/128", Metadata), // Oracle Cloud over IPv6 (cloud-init's DataSourceOracle)
	mp("fd00:42::42/128", Metadata),        // Scaleway over IPv6 (cloud-init's DataSourceScaleway)
	mp("fe80::a9fe:a9fe/128", Metadata),    // OpenStack over IPv6; classify refuses a zoned form as Zoned first
}

// IANA IPv4 special-purpose registry entries that are not globally reachable, plus multicast and 240/4. 192.0.0.0/24
// holds two globally reachable /32s (PCP and TURN anycast); the whole /24 is refused, as no fetch needs them.
var table4 = []rng{
	mp("0.0.0.0/8", Unspecified),
	mp("10.0.0.0/8", Private),
	mp("100.64.0.0/10", CGNAT),
	mp("127.0.0.0/8", Loopback),
	mp("169.254.0.0/16", LinkLocal),
	mp("172.16.0.0/12", Private),
	mp("192.0.0.0/24", SpecialPurpose), // IETF protocol assignments, DS-Lite, NAT64 discovery (192.0.0.170/31)
	mp("192.0.2.0/24", SpecialPurpose), // TEST-NET-1
	mp("192.88.99.0/24", SpecialPurpose),
	mp("192.168.0.0/16", Private),
	mp("198.18.0.0/15", SpecialPurpose), // benchmarking
	mp("198.51.100.0/24", SpecialPurpose),
	mp("203.0.113.0/24", SpecialPurpose),
	mp("224.0.0.0/4", Multicast),
	mp("240.0.0.0/4", Reserved), // includes 255.255.255.255
}

// IPv6 ranges checked before the 2000::/3 test. 2001::/23 includes Teredo (2001::/32), which tunnels to an IPv4
// address the client can't check.
var table6 = []rng{
	mp("::/128", Unspecified),
	mp("::1/128", Loopback),
	mp("64:ff9b:1::/48", NAT64), // RFC 8215 local-use translation: its IPv4 side is whatever the local translator says
	mp("100::/64", SpecialPurpose),
	mp("2001::/23", SpecialPurpose),
	mp("2001:db8::/32", SpecialPurpose),
	mp("3fff::/20", SpecialPurpose),
	mp("5f00::/16", SpecialPurpose),
	mp("fc00::/7", Private),
	mp("fec0::/10", Private),
	mp("fe80::/10", LinkLocal),
	mp("ff00::/8", Multicast),
}

var (
	globalUnicast6 = netip.MustParsePrefix("2000::/3")
	wellKnownNAT64 = netip.MustParsePrefix("64:ff9b::/96")
	sixToFour      = netip.MustParsePrefix("2002::/16") // RFC 3056: the IPv4 address is bits 16-47
)

func lookup(a netip.Addr, t []rng) Reason {
	for _, e := range t {
		if e.p.Contains(a) {
			return e.r
		}
	}
	return 0
}

// verdict is one address's check result. inner is the IPv4 address a NAT64, 6to4 or mapped address carries; for an
// allowed address it is what the own-address check must also look at.
type verdict struct {
	reason, innerReason Reason
	wrap                Reason // NAT64 or SixToFour when inner was unwrapped from a
	inner               netip.Addr
}

func check4(a netip.Addr) Reason {
	if r := lookup(a, metadata); r != 0 {
		return r
	}
	return lookup(a, table4)
}

// classify is the static check. nat64 are extra NAT64 prefixes (RFC 6052 lengths) to unwrap like 64:ff9b::/96.
func classify(a netip.Addr, nat64 []netip.Prefix) verdict {
	switch {
	case !a.IsValid():
		return verdict{reason: Unspecified}
	case a.Zone() != "":
		return verdict{reason: Zoned}
	case a.Is4():
		return verdict{reason: check4(a)}
	case a.Is4In6():
		v4 := a.Unmap()
		return verdict{reason: Mapped, inner: v4, innerReason: check4(v4)}
	}
	if r := lookup(a, metadata); r != 0 {
		return verdict{reason: r}
	}
	if r := lookup(a, table6); r != 0 {
		return verdict{reason: r}
	}
	if v4, ok := embedded4(a, wellKnownNAT64); ok {
		return wrapped(NAT64, v4)
	}
	for _, p := range nat64 {
		if v4, ok := embedded4(a, p); ok {
			return wrapped(NAT64, v4)
		}
	}
	if !globalUnicast6.Contains(a) {
		return verdict{reason: Reserved}
	}
	if sixToFour.Contains(a) {
		b := a.As16()
		return wrapped(SixToFour, netip.AddrFrom4([4]byte(b[2:6])))
	}
	return verdict{}
}

func wrapped(r Reason, v4 netip.Addr) verdict {
	if ir := check4(v4); ir != 0 {
		return verdict{reason: r, wrap: r, inner: v4, innerReason: ir}
	}
	return verdict{wrap: r, inner: v4}
}

// embedded4 is the IPv4 address a carries under NAT64 prefix p (RFC 6052 section 2.2: /32, /40, /48, /56, /64 or /96,
// with bits 64-71 skipped). From agentbox internal/rootd/resolve/check.go (Apache-2.0, same author).
func embedded4(a netip.Addr, p netip.Prefix) (netip.Addr, bool) {
	switch p.Bits() {
	case 32, 40, 48, 56, 64, 96:
	default:
		return netip.Addr{}, false
	}
	if !a.Is6() || a.Is4In6() || !p.Contains(a) {
		return netip.Addr{}, false
	}
	b := a.As16()
	var v [4]byte
	for i, o := 0, p.Bits()/8; i < 4; o++ {
		if o != 8 {
			v[i], i = b[o], i+1
		}
	}
	return netip.AddrFrom4(v), true
}

// Check is the static address check under the default policy: nil if a may be dialed, or a *RefusedError. It does
// not know the host's own addresses; a Dialer adds that check.
func Check(a netip.Addr) error {
	if v := classify(a, nil); v.reason != 0 {
		return v.err("", a)
	}
	return nil
}

func (v verdict) err(host string, a netip.Addr) *RefusedError {
	e := &RefusedError{Host: host, Addr: a, Reason: v.reason}
	if v.innerReason != 0 || v.reason == Mapped {
		e.Inner, e.InnerReason = v.inner, v.innerReason
	}
	return e
}
