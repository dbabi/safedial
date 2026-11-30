package safedial

import (
	"context"
	"errors"
	"net/netip"
	"testing"
)

func addrFrom(b []byte) (netip.Addr, bool) {
	switch {
	case len(b) >= 16:
		return netip.AddrFrom16([16]byte(b[:16])), true
	case len(b) >= 4:
		return netip.AddrFrom4([4]byte(b[:4])), true
	}
	return netip.Addr{}, false
}

func nat64Of(v4 netip.Addr) netip.Addr {
	b, w := v4.As4(), wellKnownNAT64.Addr().As16()
	copy(w[12:], b[:])
	return netip.AddrFrom16(w)
}

func sixToFourOf(v4 netip.Addr, low [10]byte) netip.Addr {
	b := v4.As4()
	var w [16]byte
	w[0], w[1] = 0x20, 0x02
	copy(w[2:6], b[:])
	copy(w[6:], low[:])
	return netip.AddrFrom16(w)
}

// FuzzCheck holds the checks to properties an independent reading of the RFCs gives, using the standard library's
// own predicates as a second opinion.
func FuzzCheck(f *testing.F) {
	for _, s := range []string{"8.8.8.8", "127.0.0.1", "169.254.169.254", "::ffff:1.2.3.4", "64:ff9b::808:808",
		"2002:a9fe:a9fe::", "2001::1", "fd00:ec2::254", "2606:4700::1", "100.100.100.200", "fe80::1"} {
		f.Add(netip.MustParseAddr(s).AsSlice())
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		a, ok := addrFrom(b)
		if !ok {
			return
		}
		err := Check(a)
		var re *RefusedError
		if err != nil {
			if !errors.As(err, &re) || re.Reason == 0 || re.Reason >= numReasons || re.Addr != a || !errors.Is(err, re.Reason) {
				t.Fatalf("%s: malformed refusal %#v", a, err)
			}
		}
		if err == nil {
			// what passes is unicast, global and not private by the standard library too, and is IPv4 or 2000::/3
			// (or NAT64 of an address that passes)
			if !a.IsGlobalUnicast() || a.IsPrivate() || a.IsLoopback() || a.IsMulticast() || a.IsLinkLocalUnicast() ||
				a.IsUnspecified() || a.IsInterfaceLocalMulticast() || a.Is4In6() {
				t.Fatalf("%s passed but the standard library calls it special", a)
			}
			if a.Is6() && !globalUnicast6.Contains(a) && !wellKnownNAT64.Contains(a) {
				t.Fatalf("%s passed outside 2000::/3", a)
			}
		}
		if !a.Is4() {
			return
		}
		// wrapping never launders: NAT64 and 6to4 of an address pass exactly when it does, and refuse with it as
		// the inner reason; mapped is always refused
		var low [10]byte
		if len(b) >= 14 {
			copy(low[:], b[4:14])
		}
		for _, w := range []struct {
			a netip.Addr
			r Reason
		}{{nat64Of(a), NAT64}, {sixToFourOf(a, low), SixToFour}} {
			werr := Check(w.a)
			if (werr == nil) != (err == nil) {
				t.Fatalf("%s: %v, but %s: %v", a, err, w.a, werr)
			}
			if err != nil && (!errors.As(werr, &re) || re.Reason != w.r || re.Inner != a || !errors.Is(werr, err.(*RefusedError).Reason)) {
				t.Fatalf("%s: %v, want %s wrapping %v", w.a, werr, w.r, err)
			}
		}
		if merr := Check(netip.AddrFrom16(a.As16())); !errors.Is(merr, Mapped) {
			t.Fatalf("mapped %s: %v", a, merr)
		}
	})
}

// FuzzResolve feeds arbitrary host strings and resolver answers to Resolve: it never panics, and what it returns is
// exactly the answers, each passing Check, with no own address among them.
func FuzzResolve(f *testing.F) {
	f.Add("example.com", []byte{8, 8, 8, 8}, []byte{127, 0, 0, 1})
	f.Add("[::1]", []byte{}, []byte{})
	f.Add("10.0.0.1", []byte{1, 1, 1, 1}, []byte{})
	f.Fuzz(func(t *testing.T, host string, a1, a2 []byte) {
		var answers []netip.Addr
		for _, b := range [][]byte{a1, a2} {
			if a, ok := addrFrom(b); ok {
				answers = append(answers, a)
			}
		}
		own := netip.MustParsePrefix("81.2.69.10/24")
		d := &Dialer{Resolver: fixed(answers), OwnAddrs: func() ([]netip.Prefix, error) { return []netip.Prefix{own}, nil }}
		got, err := d.Resolve(context.Background(), "tcp", host)
		if err != nil {
			return
		}
		for _, a := range got {
			if Check(a) != nil || own.Contains(a) {
				t.Fatalf("%q: resolved %v, which fails a check", host, got)
			}
			if _, lit := netip.ParseAddr(host); lit != nil && !contains(answers, a) {
				t.Fatalf("%q: %s is not an answer", host, a)
			}
		}
	})
}

type fixed []netip.Addr

func (f fixed) LookupNetIP(context.Context, string, string) ([]netip.Addr, error) { return f, nil }
