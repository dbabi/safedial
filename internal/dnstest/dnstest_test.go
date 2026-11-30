package dnstest

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"slices"
	"strings"
	"testing"
)

// TestFirst: a server takes the first port in the test range where it can listen, from the bottom or from the top,
// never one outside it, and a full range is an error that names the range.
func TestFirst(t *testing.T) {
	var busy int
	listen := func(_, addr string) (string, error) {
		if busy > 0 {
			busy--
			return "", errors.New("address already in use")
		}
		return addr, nil
	}
	for _, c := range []struct {
		start, step int
		want        string
	}{{firstPort, 1, "127.0.0.1:18132"}, {lastPort, -1, "127.0.0.1:18137"}} {
		busy = 2
		if got, err := first("tcp", c.start, c.step, listen); got != c.want || err != nil {
			t.Errorf("from %d, 2 ports busy: %q, %v; want %s", c.start, got, err, c.want)
		}
		busy = 10
		if _, err := first("udp", c.start, c.step, listen); err == nil || busy != 0 || !strings.Contains(err.Error(), "127.0.0.1:18130-18139") {
			t.Errorf("from %d, every port busy: %v, with %d not tried; want an error that names the range", c.start, err, busy)
		}
	}
}

func TestServer(t *testing.T) {
	s, err := Start()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	r := s.Resolver()
	ctx := context.Background()
	v4, v6, mapped := netip.MustParseAddr("192.0.2.1"), netip.MustParseAddr("2001:db8::1"), netip.MustParseAddr("::ffff:127.0.0.1")
	s.Set("both.test", v4, v6, mapped)
	got, err := r.LookupNetIP(ctx, "ip", "both.test")
	if err != nil {
		t.Fatal(err)
	}
	// Go's resolver keeps an A answer as 4 bytes and an IPv4-mapped AAAA answer as mapped: the two stay apart
	want := []netip.Addr{mapped, v4, v6}
	slices.SortFunc(got, netip.Addr.Compare)
	slices.SortFunc(want, netip.Addr.Compare)
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if n := s.Queries("both.test"); n != 2 {
		t.Errorf("queries = %d, want 2 (A and AAAA)", n)
	}

	_, err = r.LookupNetIP(ctx, "ip", "missing.test")
	var de *net.DNSError
	if !errors.As(err, &de) || !de.IsNotFound {
		t.Errorf("missing name: %v, want not found", err)
	}

	s.Handle("rebind.test", func(_ uint16, n int) []netip.Addr {
		if n <= 2 {
			return []netip.Addr{v4}
		}
		return []netip.Addr{netip.MustParseAddr("127.0.0.1")}
	})
	first, _ := r.LookupNetIP(ctx, "ip4", "rebind.test")
	_, _ = r.LookupNetIP(ctx, "ip4", "rebind.test")
	third, _ := r.LookupNetIP(ctx, "ip4", "rebind.test")
	if !slices.Equal(first, []netip.Addr{v4}) || third[0] != netip.MustParseAddr("127.0.0.1") {
		t.Errorf("rebind: first %v third %v", first, third)
	}
}

func TestParseQuery(t *testing.T) {
	for _, m := range [][]byte{nil, make([]byte, 11), {0, 1, 0x80, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0, 1, 0, 1},
		{0, 1, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 64}, {0, 1, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 1, 'a', 0, 0}} {
		if _, err := ParseQuery(m); err == nil {
			t.Errorf("ParseQuery(%x) accepted", m)
		}
	}
	q, err := ParseQuery([]byte{0, 7, 1, 0, 0, 1, 0, 0, 0, 0, 0, 0, 1, 'A', 4, 't', 'E', 's', 't', 0, 0, 28, 0, 1})
	if err != nil || q.ID != 7 || q.Name != "a.test" || q.Type != TypeAAAA || q.Class != 1 {
		t.Errorf("got %+v, %v", q, err)
	}
}

func FuzzParseQuery(f *testing.F) {
	f.Add([]byte{0, 7, 1, 0, 0, 1, 0, 0, 0, 0, 0, 0, 1, 'a', 0, 0, 1, 0, 1})
	f.Fuzz(func(t *testing.T, m []byte) {
		q, err := ParseQuery(m)
		if err != nil {
			return
		}
		r := Response(q, true, []netip.Addr{netip.MustParseAddr("192.0.2.1")})
		if _, err := ParseQuery(r); err == nil {
			t.Fatal("a response parsed as a query")
		}
	})
}
