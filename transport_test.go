package safedial

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"sync/atomic"
	"testing"
)

// setDefaultTransport swaps http.DefaultTransport for the test. The tests that call it don't run in parallel.
func setDefaultTransport(t *testing.T, rt http.RoundTripper) {
	saved := http.DefaultTransport
	http.DefaultTransport = rt
	t.Cleanup(func() { http.DefaultTransport = saved })
}

// TestTransportIgnoresDefaultTransportHooks: hooks a program set on http.DefaultTransport must not reach safedial's
// Transport. With them, HTTPS would dial without the checks (DialTLSContext, DialTLS) or share http.DefaultTransport's
// unchecked HTTP/2 pool (TLSNextProto).
func TestTransportIgnoresDefaultTransportHooks(t *testing.T) {
	env(t)
	var hooked atomic.Int32
	def := http.DefaultTransport.(*http.Transport).Clone()
	def.DialTLSContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		hooked.Add(1)
		return (&tls.Dialer{Config: &tls.Config{InsecureSkipVerify: true}}).DialContext(ctx, network, fmt.Sprintf("127.0.0.1:%d", httpsPort)) // an unchecked dial
	}
	//lint:ignore SA1019 the deprecated hook a program may still set
	def.DialTLS = func(network, addr string) (net.Conn, error) {
		hooked.Add(1)
		return nil, errors.New("test: DialTLS used")
	}
	def.TLSNextProto = map[string]func(string, *tls.Conn) http.RoundTripper{
		"h2": func(string, *tls.Conn) http.RoundTripper { hooked.Add(1); return nil },
	}
	setDefaultTransport(t, def)

	d := &Dialer{Resolver: dns.Resolver(), OwnAddrs: noOwn}
	tr := d.Transport()
	//lint:ignore SA1019 the check covers the deprecated hook too
	kept := map[string]bool{"DialTLSContext": tr.DialTLSContext != nil, "DialTLS": tr.DialTLS != nil,
		"TLSNextProto": tr.TLSNextProto != nil, "Proxy": tr.Proxy != nil}
	for name, set := range kept {
		if set {
			t.Errorf("Transport kept http.DefaultTransport's %s", name)
		}
	}
	// metadata.test resolves to the metadata address; over HTTPS the check must still refuse it
	dns.Set("metadata.test", netip.MustParseAddr("169.254.169.254"))
	pool := x509.NewCertPool()
	pool.AddCert(tlsServer.Certificate())
	tr.TLSClientConfig = &tls.Config{RootCAs: pool}
	_, err := (&http.Client{Transport: tr}).Get(fmt.Sprintf("https://metadata.test:%d/", httpsPort))
	if !errors.Is(err, Metadata) {
		t.Errorf("HTTPS to a metadata answer: %v, want a metadata refusal", err)
	}
	if n := hooked.Load(); n != 0 {
		t.Errorf("http.DefaultTransport's hooks ran %d times", n)
	}
}

type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// TestTransportWithReplacedDefaultTransport: a program may replace http.DefaultTransport with any RoundTripper.
// Transport must still work, with the default settings.
func TestTransportWithReplacedDefaultTransport(t *testing.T) {
	env(t)
	setDefaultTransport(t, roundTripperFunc(func(*http.Request) (*http.Response, error) { return nil, errors.New("test: wrapper used") }))
	d := &Dialer{Resolver: dns.Resolver(), Allow: loopback, OwnAddrs: noOwn}
	tr := d.Transport()
	if tr.MaxIdleConns != 100 || tr.IdleConnTimeout == 0 || tr.TLSHandshakeTimeout == 0 || !tr.ForceAttemptHTTP2 {
		t.Errorf("Transport lost the default settings: %+v", tr)
	}
	dns.Set("up2.test", netip.MustParseAddr("127.0.0.1"))
	resp, err := (&http.Client{Transport: tr}).Get(fmt.Sprintf("http://up2.test:%d/", httpPort))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
}
