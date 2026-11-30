package safedial

import (
	"context"
	"errors"
	"net/netip"
	"slices"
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
// own predicates as a second opinion. Its seeds are the corpus's addresses, so go test checks them all.
func FuzzCheck(f *testing.F) {
	for _, c := range loadCorpus(f) {
		f.Add(netip.MustParseAddr(c.Addr).AsSlice()) // AsSlice drops the zone: fe80::1%eth0 seeds fe80::1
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

// FuzzResolve feeds arbitrary host strings and resolver answers to Resolve, which must never panic. One answer that
// fails Check, or is or wraps an own address, refuses the name, with a *RefusedError for the first such answer;
// otherwise Resolve returns every answer, in order, duplicates dropped.
func FuzzResolve(f *testing.F) {
	f.Add("example.com", []byte{8, 8, 8, 8}, []byte{127, 0, 0, 1})
	f.Add("[::1]", []byte{}, []byte{})
	f.Add("10.0.0.1", []byte{1, 1, 1, 1}, []byte{})
	f.Add("example.com", []byte{8, 8, 8, 8}, []byte{81, 2, 69, 77})
	f.Add("example.com", []byte{8, 8, 8, 8}, netip.MustParseAddr("64:ff9b::5102:450a").AsSlice())
	f.Add("example.com", []byte{8, 8, 8, 8}, netip.MustParseAddr("2002:5102:450a::1").AsSlice())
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
		if a, lerr := netip.ParseAddr(host); lerr == nil {
			answers = []netip.Addr{a} // a literal is checked without a lookup
		}
		var want []netip.Addr
		for _, a := range answers {
			if Check(a) != nil || ownOrWrapsOwn(own, a) {
				if re := (*RefusedError)(nil); !errors.As(err, &re) || re.Addr != a {
					t.Fatalf("%q, answers %v: got %v, %v; want %s refused", host, answers, got, err, a)
				}
				return
			}
			if !slices.Contains(want, a) {
				want = append(want, a)
			}
		}
		switch {
		case len(want) == 0 && !errors.Is(err, ErrNoAddress):
			t.Fatalf("%q, no answers: got %v, %v; want ErrNoAddress", host, got, err)
		case len(want) > 0 && (err != nil || !slices.Equal(got, want)):
			t.Fatalf("%q, answers %v: got %v, %v; want %v", host, answers, got, err, want)
		}
	})
}

// ownOrWrapsOwn is a in own, or a NAT64 or 6to4 address of one in own: Resolve checks the IPv4 address a wraps too.
func ownOrWrapsOwn(own netip.Prefix, a netip.Addr) bool {
	b := a.As16()
	switch {
	case wellKnownNAT64.Contains(a):
		a = netip.AddrFrom4([4]byte(b[12:]))
	case sixToFour.Contains(a):
		a = netip.AddrFrom4([4]byte(b[2:6]))
	}
	return own.Contains(a)
}

type fixed []netip.Addr

func (f fixed) LookupNetIP(context.Context, string, string) ([]netip.Addr, error) { return f, nil }
