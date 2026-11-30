package safedial

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"testing"
)

func BenchmarkCheck(b *testing.B) {
	for _, s := range []string{"8.8.8.8", "192.168.1.1", "2606:4700:4700::1111", "64:ff9b::808:808", "fd00:ec2::254"} {
		a := netip.MustParseAddr(s)
		b.Run(s, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				_ = Check(a)
			}
		})
	}
}

func BenchmarkInterfacePrefixes(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		if _, err := InterfacePrefixes(); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkResolve compares a bare lookup against the test DNS server with Resolve's lookup and checks, with and
// without reading the interface addresses.
func BenchmarkResolve(b *testing.B) {
	env(b)
	dns.Set("bench.test", netip.MustParseAddr("8.8.8.8"), netip.MustParseAddr("2001:4860:4860::8888"))
	r := dns.Resolver()
	ctx := context.Background()
	b.Run("net.Resolver", func(b *testing.B) {
		for b.Loop() {
			if _, err := r.LookupNetIP(ctx, "ip", "bench.test"); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("safedial", func(b *testing.B) {
		d := &Dialer{Resolver: r}
		for b.Loop() {
			if _, err := d.Resolve(ctx, "tcp", "bench.test"); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("safedial-no-own", func(b *testing.B) {
		d := &Dialer{Resolver: r, OwnAddrs: noOwn}
		for b.Loop() {
			if _, err := d.Resolve(ctx, "tcp", "bench.test"); err != nil {
				b.Fatal(err)
			}
		}
	})
}

// noTimeWait closes connections with a reset, so the benchmarks leave no TIME_WAIT sockets behind: tens of
// thousands of them run a shared machine out of ephemeral ports.
func noTimeWait(dial func(context.Context, string, string) (net.Conn, error)) func(context.Context, string, string) (net.Conn, error) {
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		c, err := dial(ctx, network, addr)
		if tc, ok := c.(*net.TCPConn); ok {
			_ = tc.SetLinger(0)
		}
		return c, err
	}
}

// BenchmarkDial is a TCP connect to the loopback upstream and close, by IP literal (no lookup).
func BenchmarkDial(b *testing.B) {
	env(b)
	addr := fmt.Sprintf("127.0.0.1:%d", httpPort)
	for _, tc := range []struct {
		name string
		dial func(context.Context, string, string) (net.Conn, error)
	}{
		{"net.Dialer", noTimeWait(new(net.Dialer).DialContext)},
		{"safedial", noTimeWait((&Dialer{Allow: loopback}).DialContext)},
	} {
		b.Run(tc.name, func(b *testing.B) {
			for b.Loop() {
				c, err := tc.dial(context.Background(), "tcp", addr)
				if err != nil {
					b.Fatal(err)
				}
				c.Close()
			}
		})
	}
}

// BenchmarkHTTPGet is one GET on a new connection per request (keep-alives off), so every request pays the dial.
func BenchmarkHTTPGet(b *testing.B) {
	env(b)
	dns.Set("get.test", netip.MustParseAddr("127.0.0.1"))
	url := fmt.Sprintf("http://get.test:%d/", httpPort)
	plain := http.DefaultTransport.(*http.Transport).Clone()
	plain.DialContext = noTimeWait((&net.Dialer{Resolver: dns.Resolver()}).DialContext)
	safe := (&Dialer{Resolver: dns.Resolver(), Allow: loopback}).Transport()
	safe.DialContext = noTimeWait(safe.DialContext)
	for _, tc := range []struct {
		name string
		tr   *http.Transport
	}{{"net/http", plain}, {"safedial", safe}} {
		tc.tr.DisableKeepAlives = true
		c := &http.Client{Transport: tc.tr}
		b.Run(tc.name, func(b *testing.B) {
			for b.Loop() {
				resp, err := c.Get(url)
				if err != nil {
					b.Fatal(err)
				}
				io.Copy(io.Discard, resp.Body)
				resp.Body.Close()
			}
		})
	}
}
