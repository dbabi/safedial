package safedial

import (
	"context"
	"net/netip"
	"slices"
	"testing"
)

func TestDiscoverNAT64(t *testing.T) {
	env(t)
	ctx := context.Background()
	r := dns.Resolver()
	dns.Set("ipv4only.arpa") // no DNS64: the name has only A records
	if got, err := DiscoverNAT64(ctx, r); err != nil || got != nil {
		t.Errorf("no DNS64: %v %v", got, err)
	}
	dns.Set("ipv4only.arpa", netip.MustParseAddr("192.0.0.170"), netip.MustParseAddr("64:ff9b::c000:aa"),
		netip.MustParseAddr("64:ff9b::c000:ab"), netip.MustParseAddr("2a00:1098:2d:0:c0:0:aa00:0"),
		netip.MustParseAddr("2a00:1098:2c::c000:aa"), netip.MustParseAddr("2001:4860:4860::8888"))
	got, err := DiscoverNAT64(ctx, r)
	want := []netip.Prefix{netip.MustParsePrefix("64:ff9b::/96"), netip.MustParsePrefix("2a00:1098:2d::/64"),
		netip.MustParsePrefix("2a00:1098:2c::/96")}
	slices.SortFunc(got, func(a, b netip.Prefix) int { return a.Addr().Compare(b.Addr()) })
	slices.SortFunc(want, func(a, b netip.Prefix) int { return a.Addr().Compare(b.Addr()) })
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("got %v %v, want %v", got, err, want)
	}
	// the discovered prefixes make the dialer unwrap them
	d := &Dialer{Resolver: r, OwnAddrs: noOwn, NAT64Prefixes: got}
	if _, err := d.Resolve(ctx, "tcp", "2a00:1098:2c::a9fe:a9fe"); err == nil {
		t.Error("metadata under a discovered prefix passed")
	}
}
