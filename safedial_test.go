package safedial

import (
	"cmp"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/dbabi/safedial/internal/dnstest"
)

// Test listeners, all on 127.0.0.1: the DNS server, a plain HTTP upstream and a TLS upstream. Each takes the first free
// port in the test range, 18130 to 18139, when env starts it; the upstreams' ports are read from the running servers.
var (
	dns                 *dnstest.Server
	upstream            *httptest.Server
	tlsServer           *httptest.Server
	httpPort, httpsPort int
	loopback            = []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}
	noOwn               = func() ([]netip.Prefix, error) { return nil, nil }
)

// listen listens for TCP on 127.0.0.1 in the test range, with dnstest.Listen or dnstest.ListenTop.
func listen(t interface{ Fatal(...any) }, in func() (net.Listener, error)) net.Listener {
	l, err := in()
	if err != nil {
		t.Fatal(err)
	}
	return l
}

// server is httptest.NewUnstartedServer on the first free port in the test range. NewUnstartedServer itself would
// first listen on a port the kernel picks, outside the range.
func server(h http.HandlerFunc) *httptest.Server {
	return &httptest.Server{Listener: listen(fatal{}, dnstest.Listen), Config: &http.Server{Handler: h}}
}

type fatal struct{}

func (fatal) Fatal(a ...any) { fmt.Fprintln(os.Stderr, a...); os.Exit(1) }

// seen records what the TLS upstream saw of each request.
var seen struct {
	sync.Mutex
	sni, host string
}

var envOnce sync.Once

// env starts the test servers on first use. Fuzz workers re-run the test binary but never call it, so they take no
// ports: one worker per CPU would use up the range.
func env(testing.TB) {
	envOnce.Do(func() {
		var err error
		if dns, err = dnstest.Start(); err != nil {
			fatal{}.Fatal(err)
		}
		upstream = server(func(w http.ResponseWriter, r *http.Request) {
			if to := r.URL.Query().Get("to"); to != "" {
				http.Redirect(w, r, to, http.StatusFound)
				return
			}
			io.WriteString(w, "upstream "+r.Host)
		})
		upstream.Start()
		tlsServer = server(func(w http.ResponseWriter, r *http.Request) {
			seen.Lock()
			seen.sni, seen.host = r.TLS.ServerName, r.Host
			seen.Unlock()
			io.WriteString(w, "tls ok")
		})
		tlsServer.Config.ErrorLog = log.New(io.Discard, "", 0) // the bad-certificate test fails a handshake on purpose
		tlsServer.StartTLS()
		httpPort = upstream.Listener.Addr().(*net.TCPAddr).Port
		httpsPort = tlsServer.Listener.Addr().(*net.TCPAddr).Port
	})
}

func TestMain(m *testing.M) {
	code := m.Run()
	if dns != nil {
		upstream.Close()
		tlsServer.Close()
		dns.Close()
	}
	os.Exit(code)
}

type corpusCase struct {
	Addr        string `json:"addr"`
	Reason      string `json:"reason"`
	Inner       string `json:"inner"`
	InnerReason string `json:"inner_reason"`
	LiteralOnly bool   `json:"literal_only"`
	Note        string `json:"note"`
}

func loadCorpus(t testing.TB) []corpusCase {
	b, err := os.ReadFile("testdata/corpus.json")
	if err != nil {
		t.Fatal(err)
	}
	var c struct{ Cases []corpusCase }
	if err := json.Unmarshal(b, &c); err != nil {
		t.Fatal(err)
	}
	if len(c.Cases) < 50 {
		t.Fatalf("corpus has %d cases", len(c.Cases))
	}
	return c.Cases
}

// want checks err against one corpus case.
func want(t *testing.T, c corpusCase, err error) {
	t.Helper()
	if c.Reason == "allowed" {
		if err != nil {
			t.Errorf("%s: refused: %v", c.Addr, err)
		}
		return
	}
	r, ok := ParseReason(c.Reason)
	if !ok {
		t.Fatalf("%s: unknown reason %q", c.Addr, c.Reason)
	}
	var re *RefusedError
	if !errors.As(err, &re) {
		t.Errorf("%s: got %v, want refused %s", c.Addr, err, r)
		return
	}
	if re.Reason != r || !errors.Is(err, r) {
		t.Errorf("%s: reason %s, want %s (%v)", c.Addr, re.Reason, r, err)
	}
	if c.Inner != "" && re.Inner != netip.MustParseAddr(c.Inner) {
		t.Errorf("%s: inner %v, want %s", c.Addr, re.Inner, c.Inner)
	}
	if c.InnerReason != "" {
		ir, _ := ParseReason(c.InnerReason)
		if re.InnerReason != ir || !errors.Is(err, ir) {
			t.Errorf("%s: inner reason %s, want %s", c.Addr, re.InnerReason, ir)
		}
	}
}

func TestCheckCorpus(t *testing.T) {
	env(t)
	for _, c := range loadCorpus(t) {
		a, err := netip.ParseAddr(c.Addr)
		if err != nil {
			t.Fatalf("corpus: %v", err)
		}
		want(t, c, Check(a))
	}
}

// countingDialer counts every connection attempt the Dialer makes; a refused name must make none.
func countingDialer(n *int, mu *sync.Mutex) *net.Dialer {
	return &net.Dialer{ControlContext: func(context.Context, string, string, syscall.RawConn) error {
		mu.Lock()
		*n++
		mu.Unlock()
		return errors.New("test: no connection")
	}}
}

// TestDNSCorpus serves every corpus address from the test DNS server and dials it. Every bad answer is refused before
// any connection attempt; good answers resolve (they are not dialed: tests touch only this machine).
func TestDNSCorpus(t *testing.T) {
	env(t)
	var mu sync.Mutex
	attempts := 0
	d := &Dialer{Resolver: dns.Resolver(), Dialer: countingDialer(&attempts, &mu), OwnAddrs: noOwn}
	refused := 0
	for i, c := range loadCorpus(t) {
		if c.LiteralOnly {
			continue
		}
		a := netip.MustParseAddr(c.Addr)
		name := fmt.Sprintf("c%d.corpus.test", i)
		dns.Set(name, a)
		if c.Reason == "allowed" {
			got, err := d.Resolve(context.Background(), "tcp", name)
			want(t, c, err)
			if err == nil && !slices.Equal(got, []netip.Addr{a}) {
				t.Errorf("%s: resolved %v", c.Addr, got)
			}
			continue
		}
		_, err := d.DialContext(context.Background(), "tcp", net.JoinHostPort(name, "80"))
		want(t, c, err)
		if re := (*RefusedError)(nil); errors.As(err, &re) && re.Host != name {
			t.Errorf("%s: error host %q", c.Addr, re.Host)
		}
		refused++
		// a good answer next to the bad one doesn't save the name
		dns.Set(name, netip.MustParseAddr("8.8.8.8"), a)
		_, err = d.DialContext(context.Background(), "tcp", net.JoinHostPort(name, "443"))
		want(t, c, err)
	}
	if attempts != 0 {
		t.Errorf("%d connection attempts for refused names", attempts)
	}
	t.Logf("%d bad answers served over DNS, all refused with no connection attempt", refused)
}

func TestLiteralCorpus(t *testing.T) {
	env(t)
	var mu sync.Mutex
	attempts := 0
	d := &Dialer{Resolver: dns.Resolver(), Dialer: countingDialer(&attempts, &mu), OwnAddrs: noOwn}
	for _, c := range loadCorpus(t) {
		if c.Reason == "allowed" {
			continue
		}
		_, err := d.DialContext(context.Background(), "tcp", net.JoinHostPort(c.Addr, "80"))
		want(t, c, err)
	}
	if attempts != 0 {
		t.Errorf("%d connection attempts", attempts)
	}
}

// Host spellings that system resolvers (inet_aton) may read as an IPv4 address. Go's own parser refuses them, so they
// reach the resolver, and whatever it makes of them is checked. No connection is made: macOS reads 0177.0.0.1 as
// 177.0.0.1, a public address, where glibc reads 127.0.0.1. The system resolver may send these names to the machine's
// DNS servers, so it is asked only when SAFEDIAL_SYSTEM_RESOLVER=1; by default only the test DNS server is.
func TestIPv4Spellings(t *testing.T) {
	env(t)
	var mu sync.Mutex
	attempts := 0
	resolvers := []Resolver{dns.Resolver()}
	if os.Getenv("SAFEDIAL_SYSTEM_RESOLVER") == "1" {
		resolvers = append(resolvers, nil) // nil is net.DefaultResolver
	}
	for _, h := range []string{"127.1", "0x7f.1", "0x7f000001", "2130706433", "017700000001", "0177.0.0.1", "127.0.0.1.",
		"localhost", "localhost.", "LOCALHOST", "[::1]", "0:0:0:0:0:0:0:1", "::ffff:7f00:1"} {
		for _, r := range resolvers {
			d := &Dialer{Resolver: r, Dialer: countingDialer(&attempts, &mu)}
			// Resolve doesn't read Budget, so the deadline is the context's
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			addrs, err := d.Resolve(ctx, "tcp", strings.Trim(h, "[]"))
			cancel()
			var re *RefusedError
			var de *net.DNSError
			switch {
			case errors.As(err, &re), errors.As(err, &de):
			case err == nil:
				// it resolved to addresses that pass: they must not be loopback
				for _, a := range addrs {
					if a.IsLoopback() {
						t.Errorf("%s: loopback %s passed", h, a)
					}
				}
				err = fmt.Errorf("allowed: %v", addrs)
			default:
				t.Errorf("%s: %v: want a refusal or a failed lookup", h, err)
			}
			if r == nil {
				t.Logf("%s (system resolver): %v", h, err)
			}
		}
	}
	if attempts != 0 {
		t.Errorf("%d connection attempts", attempts)
	}
}

func TestDialPinsCheckedAddress(t *testing.T) {
	env(t)
	d := &Dialer{Resolver: dns.Resolver(), Allow: loopback, OwnAddrs: noOwn}
	dns.Set("up.test", netip.MustParseAddr("127.0.0.1"))
	c := &http.Client{Transport: d.Transport()}
	resp, err := c.Get(fmt.Sprintf("http://up.test:%d/", httpPort))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(b) != fmt.Sprintf("upstream up.test:%d", httpPort) {
		t.Errorf("body %q: Host header not kept", b)
	}
}

// TestRedirectChecked: a permitted upstream redirects to internal addresses; each hop dials through the Transport.
func TestRedirectChecked(t *testing.T) {
	env(t)
	d := &Dialer{Resolver: dns.Resolver(), Allow: loopback, OwnAddrs: noOwn}
	dns.Set("redir.test", netip.MustParseAddr("127.0.0.1"))
	dns.Set("internal.test", netip.MustParseAddr("10.1.2.3"))
	c := &http.Client{Transport: d.Transport()}
	for to, r := range map[string]Reason{"http://169.254.169.254/latest/meta-data/": Metadata,
		"http://internal.test/": Private, "http://[::ffff:127.0.0.1]:80/": Mapped} {
		_, err := c.Get(fmt.Sprintf("http://redir.test:%d/?to=%s", httpPort, to))
		if !errors.Is(err, r) {
			t.Errorf("redirect to %s: %v, want %s", to, err, r)
		}
	}
}

// TestRebinding: the name answers a permitted address on its first resolution and the metadata address after. The
// pinned dial resolves once and connects to what it checked. A check-then-dial-by-name client resolves twice and its
// dial goes to the rebound address, where a ControlContext hook stops it before it connects.
func TestRebinding(t *testing.T) {
	env(t)
	const name = "rebind.test"
	rebind := func(_ uint16, n int) []netip.Addr {
		if n <= 2 { // the first A and AAAA queries
			return []netip.Addr{netip.MustParseAddr("127.0.0.1")}
		}
		return []netip.Addr{netip.MustParseAddr("169.254.169.254")}
	}
	dns.Handle(name, rebind)
	d := &Dialer{Resolver: dns.Resolver(), Allow: loopback, OwnAddrs: noOwn}
	tr := d.Transport()
	tr.DisableKeepAlives = true
	c := &http.Client{Transport: tr}
	resp, err := c.Get(fmt.Sprintf("http://%s:%d/", name, httpPort))
	if err != nil {
		t.Fatalf("first request: %v", err)
	}
	resp.Body.Close()
	if q := dns.Queries(name); q != 2 {
		t.Errorf("pinned dial made %d queries, want 2 (one A, one AAAA)", q)
	}
	// the next connection resolves again, and the rebound answer is refused
	_, err = c.Get(fmt.Sprintf("http://%s:%d/", name, httpPort))
	if !errors.Is(err, Metadata) {
		t.Errorf("second request: %v, want metadata refusal", err)
	}

	// the naive client: check the name's answers, then dial the name
	dns.Handle(name, rebind)
	var dialed string
	naive := func() error {
		addrs, err := dns.Resolver().LookupNetIP(context.Background(), "ip", name)
		if err != nil {
			return err
		}
		for _, a := range addrs {
			if !slices.Contains(loopback, netip.PrefixFrom(a, 32)) {
				if err := Check(a); err != nil {
					return err
				}
			}
		}
		nd := net.Dialer{Resolver: dns.Resolver(), ControlContext: func(_ context.Context, _, addr string, _ syscall.RawConn) error {
			dialed = addr
			return errors.New("test: stopped before connect")
		}}
		_, err = nd.Dial("tcp", net.JoinHostPort(name, fmt.Sprint(httpPort)))
		return err
	}
	_ = naive()
	if want := fmt.Sprintf("169.254.169.254:%d", httpPort); dialed != want {
		t.Errorf("naive client dialed %q; this test expects it to show the rebinding hole (%s)", dialed, want)
	}
	t.Logf("check-then-dial-by-name dialed %s after checking 127.0.0.1 and was stopped before connecting; %d queries",
		dialed, dns.Queries(name))
}

// TestTLSKeepsHostName: the pinned connection goes to 127.0.0.1, yet SNI, the certificate check and Host use the
// URL's name. The test certificate covers example.com, so a name it doesn't cover fails verification.
func TestTLSKeepsHostName(t *testing.T) {
	env(t)
	d := &Dialer{Resolver: dns.Resolver(), Allow: loopback, OwnAddrs: noOwn}
	dns.Set("example.com", netip.MustParseAddr("127.0.0.1"))
	dns.Set("other.test", netip.MustParseAddr("127.0.0.1"))
	pool := x509.NewCertPool()
	pool.AddCert(tlsServer.Certificate())
	tr := d.Transport()
	tr.TLSClientConfig = &tls.Config{RootCAs: pool}
	c := &http.Client{Transport: tr}
	resp, err := c.Get(fmt.Sprintf("https://example.com:%d/", httpsPort))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	seen.Lock()
	sni, host := seen.sni, seen.host
	seen.Unlock()
	if sni != "example.com" || host != fmt.Sprintf("example.com:%d", httpsPort) {
		t.Errorf("SNI %q, Host %q", sni, host)
	}
	_, err = c.Get(fmt.Sprintf("https://other.test:%d/", httpsPort))
	var ce *tls.CertificateVerificationError
	if !errors.As(err, &ce) {
		t.Errorf("other.test: %v, want a certificate verification error", err)
	}
}

func TestOwnAddresses(t *testing.T) {
	env(t)
	own := []netip.Prefix{
		netip.MustParsePrefix("81.2.69.10/24"),
		netip.MustParsePrefix("2a01:4f8:c010:1234::5/64"),  // SLAAC
		netip.MustParsePrefix("2a01:4f8:c010:9999::7/128"), // DHCPv6: its /64 is still the LAN
		netip.PrefixFrom(netip.MustParseAddr("fe80::1%en0"), 64),
		netip.MustParsePrefix("127.0.0.1/8"),
	}
	d := &Dialer{Resolver: dns.Resolver(), OwnAddrs: func() ([]netip.Prefix, error) { return own, nil }}
	for _, tc := range []struct {
		addr          string
		reason, inner Reason
	}{
		{"81.2.69.10", OwnAddress, 0},
		{"81.2.69.77", OwnPrefix, 0},
		{"2a01:4f8:c010:1234::5", OwnAddress, 0},
		{"2a01:4f8:c010:1234:5054:ff:fe12:3456", OwnPrefix, 0},
		{"2a01:4f8:c010:9999::8", OwnPrefix, 0},
		{"64:ff9b::5102:450a", NAT64, OwnAddress},
		{"64:ff9b::5102:4501", NAT64, OwnPrefix},
		{"2002:5102:450a::1", SixToFour, OwnAddress},
		{"81.2.70.1", 0, 0},
		{"2a01:4f8:c010:1235::1", 0, 0},
	} {
		name := "own-" + strings.NewReplacer(":", "-", ".", "-").Replace(tc.addr) + ".test"
		dns.Set(name, netip.MustParseAddr(tc.addr))
		_, err := d.Resolve(context.Background(), "tcp", name)
		var re *RefusedError
		switch {
		case tc.reason == 0 && err != nil:
			t.Errorf("%s: %v", tc.addr, err)
		case tc.reason != 0 && (!errors.As(err, &re) || re.Reason != tc.reason || re.InnerReason != tc.inner):
			t.Errorf("%s: %v, want %s/%s", tc.addr, err, tc.reason, tc.inner)
		}
	}
	bad := &Dialer{Resolver: dns.Resolver(), OwnAddrs: func() ([]netip.Prefix, error) { return nil, errors.New("boom") }}
	if _, err := bad.Resolve(context.Background(), "tcp", "8.8.8.8"); err == nil || !strings.Contains(err.Error(), "boom") {
		t.Errorf("own-address failure: %v", err)
	}
}

// TestOwnAddressesPerDial: each Resolve calls OwnAddrs once, not once per answer, so an address that reaches an
// interface after one dial is refused at the next (DECISIONS 9).
func TestOwnAddressesPerDial(t *testing.T) {
	env(t)
	ctx := context.Background()
	a := netip.MustParseAddr("81.2.69.10")
	dns.Set("per-dial.test", a, netip.MustParseAddr("81.2.69.11")) // a second call, for the second answer, refuses it
	calls := 0
	d := &Dialer{Resolver: dns.Resolver(), OwnAddrs: func() ([]netip.Prefix, error) {
		calls++
		if calls == 1 {
			return nil, nil
		}
		return []netip.Prefix{netip.PrefixFrom(a, 24)}, nil
	}}
	if got, err := d.Resolve(ctx, "tcp", "per-dial.test"); err != nil || len(got) != 2 || calls != 1 {
		t.Errorf("first dial: %v %v after %d OwnAddrs calls, want both answers after 1", got, err, calls)
	}
	if _, err := d.Resolve(ctx, "tcp", a.String()); !errors.Is(err, OwnAddress) || calls != 2 {
		t.Errorf("second dial: %v after %d OwnAddrs calls, want own-address after 2", err, calls)
	}
}

// TestAllowOverOwnAddresses: Allow skips the own-address check too (DECISIONS 10), but an OwnAddrs error fails the dial
// even when Allow covers every answer (DECISIONS 24).
func TestAllowOverOwnAddresses(t *testing.T) {
	env(t)
	ctx := context.Background()
	own := func() ([]netip.Prefix, error) { return []netip.Prefix{netip.MustParsePrefix("81.2.69.10/24")}, nil }
	allow := []netip.Prefix{netip.MustParsePrefix("81.2.69.0/24")}
	plain := &Dialer{Resolver: dns.Resolver(), OwnAddrs: own}
	d := &Dialer{Resolver: dns.Resolver(), Allow: allow, OwnAddrs: own}
	for s, r := range map[string]Reason{"81.2.69.10": OwnAddress, "81.2.69.77": OwnPrefix} {
		if _, err := plain.Resolve(ctx, "tcp", s); !errors.Is(err, r) {
			t.Errorf("%s without Allow: %v, want %s", s, err, r)
		}
		if got, err := d.Resolve(ctx, "tcp", s); err != nil || !slices.Equal(got, []netip.Addr{netip.MustParseAddr(s)}) {
			t.Errorf("%s under Allow: %v %v, want it allowed", s, got, err)
		}
	}
	boom := errors.New("boom")
	bad := &Dialer{Resolver: dns.Resolver(), Allow: allow, OwnAddrs: func() ([]netip.Prefix, error) { return nil, boom }}
	if _, err := bad.Resolve(ctx, "tcp", "81.2.69.10"); !errors.Is(err, boom) || err.Error() != "safedial: own addresses: boom" {
		t.Errorf("OwnAddrs error under Allow: %v, want safedial: own addresses: boom", err)
	}
}

// TestRealInterfaces refuses every address this machine has that passes the static checks, and a neighbour of each in
// its network. SAFEDIAL_MIN_OWN is how many such addresses the machine must have; CI's Linux legs add 2.
func TestRealInterfaces(t *testing.T) {
	env(t)
	need, err := strconv.Atoi(cmp.Or(os.Getenv("SAFEDIAL_MIN_OWN"), "0"))
	if err != nil {
		t.Fatalf("SAFEDIAL_MIN_OWN: %v", err)
	}
	own, err := InterfacePrefixes()
	if err != nil {
		t.Fatal(err)
	}
	isOwn := func(b netip.Addr) bool {
		return slices.ContainsFunc(own, func(p netip.Prefix) bool { return p.Addr().WithZone("") == b })
	}
	d := &Dialer{}
	n, neighbours := 0, 0
	for _, p := range own {
		a := p.Addr().WithZone("")
		if Check(a) != nil {
			continue
		}
		n++
		_, err := d.Resolve(context.Background(), "tcp", a.String())
		if !errors.Is(err, OwnAddress) {
			t.Errorf("own %s: %v", a, err)
		}
		bits := p.Bits()
		if a.Is6() && bits > 64 {
			bits = 64 // as in ownCheck
		}
		lan, _ := a.Prefix(bits)
		for _, b := range []netip.Addr{a.Next(), a.Prev()} {
			if !lan.Contains(b) || Check(b) != nil || isOwn(b) {
				continue // outside the network (a /32 has no neighbour), refused by the static checks, or one of ours
			}
			if _, err := d.Resolve(context.Background(), "tcp", b.String()); errors.Is(err, OwnPrefix) {
				neighbours++
			} else {
				t.Errorf("%s, a neighbour of own %s: %v, want %s", b, p, err, OwnPrefix)
			}
			break
		}
	}
	t.Logf("%d interface prefixes, %d pass the static checks and were refused as own; %d neighbours, as own-prefix",
		len(own), n, neighbours)
	if n < need {
		t.Fatalf("SAFEDIAL_MIN_OWN is %d, but only %d addresses pass the static checks", need, n)
	}
	if n == 0 {
		t.Skip("no interface address passes the static checks, so there is no own address to refuse; " +
			"SAFEDIAL_MIN_OWN sets how many there must be")
	}
}

func TestIPNetPrefixes(t *testing.T) {
	env(t)
	got := ipNetPrefixes([]net.Addr{
		&net.IPNet{IP: net.ParseIP("192.0.2.5"), Mask: net.CIDRMask(24, 32)},
		&net.IPNet{IP: net.ParseIP("192.0.2.6"), Mask: net.CIDRMask(120, 128)}, // IPv4 in 16 bytes with a 128-bit mask
		&net.IPNet{IP: net.ParseIP("2001:db8::1"), Mask: net.IPMask{0xff, 0, 0xff}},
		&net.IPAddr{IP: net.ParseIP("192.0.2.7")},
		&net.IPNet{IP: net.IP{1, 2, 3}},
	})
	want := []netip.Prefix{netip.MustParsePrefix("192.0.2.5/24"), netip.MustParsePrefix("192.0.2.6/24"), netip.MustParsePrefix("2001:db8::1/128")}
	if !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

// TestOrderAndBudget: addresses are tried in the resolver's order; each gets an even share of what is left.
func TestOrderAndBudget(t *testing.T) {
	env(t)
	var mu sync.Mutex
	var tried []string
	var shares []time.Duration
	blackhole := &net.Dialer{ControlContext: func(ctx context.Context, _, addr string, _ syscall.RawConn) error {
		dl, _ := ctx.Deadline()
		mu.Lock()
		tried, shares = append(tried, addr), append(shares, time.Until(dl))
		mu.Unlock()
		if strings.HasPrefix(addr, "127.0.0.1:") {
			return nil
		}
		<-ctx.Done() // a dropped SYN
		return ctx.Err()
	}}
	all := []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}
	d := &Dialer{Resolver: dns.Resolver(), Dialer: blackhole, Allow: all, OwnAddrs: noOwn, Budget: 600 * time.Millisecond}
	dns.Set("order.test", netip.MustParseAddr("127.0.0.5"), netip.MustParseAddr("127.0.0.6"), netip.MustParseAddr("127.0.0.1"),
		netip.MustParseAddr("127.0.0.5"))
	start := time.Now()
	c, err := d.DialContext(context.Background(), "tcp", fmt.Sprintf("order.test:%d", httpPort))
	if err != nil {
		t.Fatal(err)
	}
	c.Close()
	el := time.Since(start)
	want := []string{fmt.Sprintf("127.0.0.5:%d", httpPort), fmt.Sprintf("127.0.0.6:%d", httpPort), fmt.Sprintf("127.0.0.1:%d", httpPort)}
	if !slices.Equal(tried, want) {
		t.Errorf("tried %v, want %v", tried, want)
	}
	// 600 ms over 3 addresses: ~200 ms each, then the third gets what is left (~200 ms)
	for i, s := range shares {
		if s < 120*time.Millisecond || s > 220*time.Millisecond {
			t.Errorf("attempt %d share %v, want ~200ms", i, s)
		}
	}
	if el < 350*time.Millisecond || el > 600*time.Millisecond {
		t.Errorf("took %v", el)
	}

	// all blackholed: the whole dial ends at the budget with a timeout DialError
	dns.Set("hole.test", netip.MustParseAddr("127.0.0.5"), netip.MustParseAddr("127.0.0.6"))
	start = time.Now()
	_, err = d.DialContext(context.Background(), "tcp", "hole.test:80")
	el = time.Since(start)
	var de *DialError
	if !errors.As(err, &de) || !errors.Is(err, context.DeadlineExceeded) || len(de.Addrs) != 2 {
		t.Errorf("hole: %v", err)
	}
	if el < 550*time.Millisecond || el > 900*time.Millisecond {
		t.Errorf("hole took %v, want ~600ms", el)
	}

	// the caller's context ends the dial too
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	start = time.Now()
	_, err = d.DialContext(ctx, "tcp", "hole.test:80")
	if !errors.As(err, &de) || time.Since(start) > 400*time.Millisecond {
		t.Errorf("caller deadline: %v after %v", err, time.Since(start))
	}
}

func TestRefusedPortReportsLastError(t *testing.T) {
	env(t)
	d := &Dialer{Resolver: dns.Resolver(), Allow: loopback, OwnAddrs: noOwn}
	dns.Set("closed.test", netip.MustParseAddr("127.0.0.1"))
	l := listen(t, dnstest.ListenTop) // servers fill the range from the bottom: once this is closed, nothing listens there
	port := l.Addr().(*net.TCPAddr).Port
	l.Close() // shortcut: the dial connects if another run's probe holds the port just then, for a few microseconds
	_, err := d.DialContext(context.Background(), "tcp", fmt.Sprintf("closed.test:%d", port))
	refused := syscall.ECONNREFUSED
	if runtime.GOOS == "windows" {
		refused = 10061 // WSAECONNREFUSED: Go's syscall.ECONNREFUSED there is an invented errno that no connect returns
	}
	var de *DialError
	if !errors.As(err, &de) || !errors.Is(err, refused) || de.Host != "closed.test" {
		t.Errorf("got %v", err)
	}
}

func TestFamilies(t *testing.T) {
	env(t)
	d := &Dialer{Resolver: dns.Resolver(), OwnAddrs: noOwn}
	v4, v6 := netip.MustParseAddr("8.8.8.8"), netip.MustParseAddr("2001:4860:4860::8888")
	dns.Set("dual.test", v6, v4, v6)
	ctx := context.Background()
	for net, want := range map[string][]netip.Addr{"tcp": {v6, v4}, "udp": {v6, v4}, "tcp4": {v4}, "udp4": {v4}, "tcp6": {v6}, "udp6": {v6}} {
		got, err := d.Resolve(ctx, net, "dual.test")
		slices.SortFunc(got, netip.Addr.Compare) // Go's resolver sorts by RFC 6724; only the set matters here
		slices.SortFunc(want, netip.Addr.Compare)
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("%s: %v %v, want %v", net, got, err, want)
		}
	}
	if _, err := d.Resolve(ctx, "tcp6", "8.8.8.8"); !errors.Is(err, ErrNoAddress) {
		t.Errorf("tcp6 to an IPv4 literal: %v", err)
	}
	dns.Set("empty.test")
	if _, err := d.Resolve(ctx, "tcp", "empty.test"); err == nil {
		t.Error("a name with no records resolved")
	}
	for _, bad := range []string{"unix", "ip", "tcp7", ""} {
		if _, err := d.DialContext(ctx, bad, "8.8.8.8:80"); !errors.Is(err, ErrNetwork) {
			t.Errorf("network %q: %v", bad, err)
		}
	}
	for _, bad := range []string{"8.8.8.8", "8.8.8.8:http", "8.8.8.8:65536", "8.8.8.8:-1"} {
		if _, err := d.DialContext(ctx, "tcp", bad); err == nil {
			t.Errorf("address %q accepted", bad)
		}
	}
	if _, err := d.Resolve(ctx, "tcp", "nxdomain.test"); err == nil {
		t.Error("nxdomain resolved")
	}
}

func TestNAT64Prefixes(t *testing.T) {
	env(t)
	nsp := netip.MustParsePrefix("2a00:1098:2c::/96")
	ula := netip.MustParsePrefix("fd00:64::/96") // a ULA NAT64 prefix, inside fc00::/7
	d := &Dialer{Resolver: dns.Resolver(), OwnAddrs: noOwn,
		NAT64Prefixes: []netip.Prefix{nsp, netip.MustParsePrefix("2a00:1098:2d::/64"), ula}}
	plain := &Dialer{Resolver: dns.Resolver(), OwnAddrs: noOwn}
	ctx := context.Background()
	// without the prefixes each address looks like any global address: the network's prefix must be configured
	for _, tc := range []struct {
		addr   string
		reason Reason
	}{
		{"2a00:1098:2c::7f00:1", NAT64},
		{"2a00:1098:2c::a9fe:a9fe", NAT64},
		{"2a00:1098:2c::808:808", 0},
		{"2a00:1098:2d:0:a9:fea9:fe00:0", NAT64}, // /64: bits 64-71 are skipped
		{"2a00:1098:2d:0:8:808:800:0", 0},
	} {
		a := netip.MustParseAddr(tc.addr)
		_, err := d.Resolve(ctx, "tcp", tc.addr)
		if tc.reason == 0 && err != nil || tc.reason != 0 && !errors.Is(err, tc.reason) {
			t.Errorf("%s: %v, want %v", a, err, tc.reason)
		}
		if _, err := plain.Resolve(ctx, "tcp", tc.addr); err != nil {
			t.Errorf("%s without the prefix: %v", a, err)
		}
	}
	// a prefix inside a refused range stays refused under that range's reason: the range table runs before NAT64Prefixes
	_, err := d.Resolve(ctx, "tcp", "fd00:64::808:808")
	var re *RefusedError
	if !errors.As(err, &re) || re.Reason != Private || re.Inner.IsValid() {
		t.Errorf("fd00:64::808:808 under %s: %v, want private, not unwrapped to 8.8.8.8", ula, err)
	}
	// embedded4 accepts only RFC 6052 lengths
	if _, ok := embedded4(netip.MustParseAddr("2a00:1098:2c::1"), netip.MustParsePrefix("2a00:1098:2c::/80")); ok {
		t.Error("a /80 NAT64 prefix was used")
	}
}

func TestErrors(t *testing.T) {
	env(t)
	for r := Reason(1); r < numReasons; r++ {
		p, ok := ParseReason(r.String())
		if !ok || p != r || !strings.Contains(r.Error(), r.String()) {
			t.Errorf("reason %d: %q", r, r)
		}
	}
	if Reason(200).String() != "reason(200)" {
		t.Error(Reason(200).String())
	}
	if _, ok := ParseReason("nope"); ok {
		t.Error("ParseReason(nope)")
	}
	err := error(&RefusedError{Host: "x.test", Addr: netip.MustParseAddr("64:ff9b::7f00:1"), Reason: NAT64,
		Inner: netip.MustParseAddr("127.0.0.1"), InnerReason: Loopback})
	if got := err.Error(); got != "safedial: refused x.test: 64:ff9b::7f00:1 is nat64 of 127.0.0.1 (loopback)" {
		t.Error(got)
	}
	if !errors.Is(err, NAT64) || !errors.Is(err, Loopback) || errors.Is(err, Private) {
		t.Error("errors.Is")
	}
	err = Check(netip.MustParseAddr("::ffff:8.8.8.8"))
	if got := err.Error(); got != "safedial: refused ::ffff:8.8.8.8 is ipv4-mapped of 8.8.8.8" {
		t.Error(got)
	}
	if Check(netip.Addr{}) == nil {
		t.Error("the zero Addr passed")
	}
	de := &DialError{Host: "h", Err: syscall.ECONNREFUSED}
	if !errors.Is(de, syscall.ECONNREFUSED) || !strings.Contains(de.Error(), "h") {
		t.Error(de)
	}
}

func TestPlainDial(t *testing.T) {
	env(t)
	d := &Dialer{Allow: loopback, OwnAddrs: noOwn}
	c, err := d.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", httpPort))
	if err != nil {
		t.Fatal(err)
	}
	if got := c.RemoteAddr().String(); got != fmt.Sprintf("127.0.0.1:%d", httpPort) {
		t.Errorf("remote %s", got)
	}
	c.Close()
	if (&Dialer{}).Transport().Proxy != nil {
		t.Error("Transport uses a proxy")
	}
}
