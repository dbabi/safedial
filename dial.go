package safedial

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"time"
)

// DefaultBudget is the time a Dialer with no Budget gives one dial: resolution and every connection attempt.
const DefaultBudget = 10 * time.Second

// Resolver looks names up. *net.Resolver satisfies it.
type Resolver interface {
	LookupNetIP(ctx context.Context, network, host string) ([]netip.Addr, error)
}

// Dialer is pinned, checked dialing. The zero value is ready to use: net.DefaultResolver, a zero net.Dialer, the
// interface addresses read at each dial, and DefaultBudget. A Dialer is safe for concurrent use; don't change its
// fields while it is in use.
type Dialer struct {
	// Resolver looks names up; nil is net.DefaultResolver.
	Resolver Resolver
	// Dialer makes each connection, always to an IP literal, so its Resolver is never used; nil is a zero
	// net.Dialer. Its KeepAlive, LocalAddr and Control apply, and its Timeout and Deadline, if set, limit each attempt
	// on top of Budget.
	Dialer *net.Dialer
	// Budget is the time one dial gets, resolution included; the addresses share what resolution leaves, each
	// attempt getting an even share of the remainder. Zero is DefaultBudget.
	Budget time.Duration
	// Allow lists prefixes that skip every check, own-address check included: a known internal service, or a test
	// upstream on loopback. Keep it as narrow as you can.
	Allow []netip.Prefix
	// NAT64Prefixes are the network's own NAT64 prefixes (RFC 6052 lengths /32-/96; see DiscoverNAT64). Addresses
	// under them are unwrapped and their IPv4 address checked, as under 64:ff9b::/96, which is always unwrapped. A
	// prefix inside a refused range (a ULA NAT64 prefix) stays refused under that range's reason.
	NAT64Prefixes []netip.Prefix
	// OwnAddrs lists the host's addresses with their prefix lengths; it is called once per dial. Nil is
	// InterfacePrefixes.
	OwnAddrs func() ([]netip.Prefix, error)
}

func (d *Dialer) allowed(a netip.Addr) bool {
	for _, p := range d.Allow {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

// check is the full check of one address: Allow, then the static checks, then the own-address check of the address
// and of the IPv4 address it wraps.
func (d *Dialer) check(host string, a netip.Addr, own []netip.Prefix) *RefusedError {
	if d.allowed(a) {
		return nil
	}
	v := classify(a, d.NAT64Prefixes)
	if v.reason != 0 {
		return v.err(host, a)
	}
	if r := ownCheck(a, own); r != 0 {
		return &RefusedError{Host: host, Addr: a, Reason: r}
	}
	if v.inner.IsValid() {
		if r := ownCheck(v.inner, own); r != 0 {
			return &RefusedError{Host: host, Addr: a, Reason: v.wrap, Inner: v.inner, InnerReason: r}
		}
	}
	return nil
}

func family(network string) (lookup string, keep func(netip.Addr) bool, err error) {
	switch network {
	case "tcp", "udp":
		return "ip", func(netip.Addr) bool { return true }, nil
	case "tcp4", "udp4":
		return "ip4", func(a netip.Addr) bool { return a.Is4() }, nil
	case "tcp6", "udp6":
		return "ip6", func(a netip.Addr) bool { return a.Is6() }, nil
	}
	return "", nil, fmt.Errorf("%w %q", ErrNetwork, network)
}

// Resolve looks host up once and checks every answer. It returns the answers in the resolver's order, duplicates
// dropped, or a *RefusedError for the first answer that fails: one bad answer refuses the name. An IP literal is
// checked without a lookup. network is as for DialContext; it picks the address family.
func (d *Dialer) Resolve(ctx context.Context, network, host string) ([]netip.Addr, error) {
	lnet, keep, err := family(network)
	if err != nil {
		return nil, err
	}
	var addrs []netip.Addr
	name := host
	if a, err := netip.ParseAddr(host); err == nil {
		addrs, name = []netip.Addr{a}, ""
	} else {
		r := d.Resolver
		if r == nil {
			r = net.DefaultResolver
		}
		if addrs, err = r.LookupNetIP(ctx, lnet, host); err != nil {
			return nil, err
		}
	}
	ownf := d.OwnAddrs
	if ownf == nil {
		ownf = InterfacePrefixes
	}
	own, err := ownf()
	if err != nil {
		return nil, fmt.Errorf("safedial: own addresses: %w", err)
	}
	out := make([]netip.Addr, 0, len(addrs))
	for _, a := range addrs {
		if e := d.check(name, a, own); e != nil {
			return nil, e
		}
		if keep(a) && !contains(out, a) {
			out = append(out, a)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%w for %s", ErrNoAddress, host)
	}
	return out, nil
}

func contains(as []netip.Addr, a netip.Addr) bool {
	for _, b := range as {
		if a == b {
			return true
		}
	}
	return false
}

// DialContext has net.Dialer's signature and never lets the system resolve address's host: it resolves it once
// (Resolve), and dials only the checked addresses, in order, each with an even share of what is left of the budget.
// It returns a *RefusedError when the checks refuse the name and a *DialError when no address answers.
func (d *Dialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	host, ps, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	port, err := strconv.ParseUint(ps, 10, 16)
	if err != nil {
		return nil, fmt.Errorf("safedial: dial %s: bad port", address)
	}
	budget := d.Budget
	if budget <= 0 {
		budget = DefaultBudget
	}
	ctx, cancel := context.WithTimeout(ctx, budget)
	defer cancel()
	addrs, err := d.Resolve(ctx, network, host)
	if err != nil {
		return nil, err
	}
	nd := d.Dialer
	if nd == nil {
		nd = &net.Dialer{}
	}
	end, _ := ctx.Deadline()
	var last error
	for i, a := range addrs {
		actx, acancel := context.WithDeadline(ctx, time.Now().Add(time.Until(end)/time.Duration(len(addrs)-i)))
		c, err := nd.DialContext(actx, network, netip.AddrPortFrom(a, uint16(port)).String()) // an IP literal: no lookup
		acancel()
		if err == nil {
			return c, nil
		}
		last = err
		if ctx.Err() != nil {
			break
		}
	}
	return nil, &DialError{Host: host, Addrs: addrs, Err: last}
}

// Dial is DialContext with context.Background.
func (d *Dialer) Dial(network, address string) (net.Conn, error) {
	return d.DialContext(context.Background(), network, address)
}

// Transport is a new http.Transport with http.DefaultTransport's default settings, whose every connection is a
// pinned dial. It is built fresh rather than cloned, so no hook a program set on http.DefaultTransport carries over:
// a DialTLSContext, DialTLS or TLSNextProto there would let HTTPS connect without the checks. It uses no proxy: a
// proxy would resolve the name itself, after the check. TLS is the Transport's own, so SNI, the certificate check and
// the Host header keep the URL's host name. Redirects are dialed through it too, so each hop is checked. Change its
// settings as you need, but don't set DialTLSContext, DialTLS, TLSNextProto or Proxy on it.
func (d *Dialer) Transport() *http.Transport {
	return &http.Transport{ // the settings of Go's http.DefaultTransport
		DialContext:           d.DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          100,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}
}
