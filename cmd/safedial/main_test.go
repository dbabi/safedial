package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/netip"
	"strings"
	"sync"
	"testing"

	"github.com/dbabi/safedial/internal/dnstest"
)

var (
	once   sync.Once
	srv    *dnstest.Server
	srvErr error
)

// dns starts the test DNS server on first use, on the first free port in the test range: go test runs packages in
// parallel, and two runs on one machine may overlap.
func dns(t *testing.T) *dnstest.Server {
	once.Do(func() {
		if srv, srvErr = dnstest.Start(); srvErr != nil {
			return
		}
		srv.Set("public.test", netip.MustParseAddr("8.8.8.8"), netip.MustParseAddr("2001:4860:4860::8888"))
		srv.Set("mixed.test", netip.MustParseAddr("8.8.8.8"), netip.MustParseAddr("10.1.2.3"))
		srv.Set("nat64.test", netip.MustParseAddr("64:ff9b::a9fe:a9fe"))
		srv.Set("v6only.test", netip.MustParseAddr("2001:4860:4860::8888"))
		srv.Set("ipv4only.arpa", netip.MustParseAddr("2a00:1098:2c::c000:aa"))
		srv.Set("nsp.test", netip.MustParseAddr("2a00:1098:2c::7f00:1"))
	})
	if srvErr != nil {
		t.Fatal(srvErr) // in every test that needs the server, not only the first
	}
	return srv
}

func cli(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := run(context.Background(), args, &out, &errb, dns(t).Resolver())
	return code, out.String(), errb.String()
}

func TestCheckText(t *testing.T) {
	for _, tc := range []struct {
		args []string
		code int
		want []string
	}{
		{[]string{"check", "https://public.test/path?q=1"}, 0, []string{"https://public.test/path?q=1 (public.test)", "8.8.8.8", "verdict: allowed"}},
		{[]string{"check", "mixed.test:443"}, 1, []string{"10.1.2.3", "refused: private", "verdict: refused"}},
		{[]string{"check", "nat64.test"}, 1, []string{"refused: nat64 of 169.254.169.254 (metadata)"}},
		{[]string{"check", "[::ffff:127.0.0.1]:80"}, 1, []string{"refused: ipv4-mapped of 127.0.0.1 (loopback)"}},
		{[]string{"check", "public.test", "169.254.169.254"}, 1, []string{"verdict: allowed", "refused: metadata"}},
		{[]string{"check", "-network", "tcp4", "v6only.test"}, 2, []string{"error: lookup v6only.test"}},
		{[]string{"check", "-network", "tcp6", "8.8.8.8"}, 2, []string{"error: no address of the network's family"}},
		{[]string{"check", "missing.test"}, 2, []string{"error: lookup missing.test"}},
		{[]string{"check", "-allow", "10.1.2.0/24", "mixed.test"}, 0, []string{"verdict: allowed"}},
		{[]string{"check", "nsp.test"}, 0, []string{"verdict: allowed"}},
		{[]string{"check", "-nat64", "2a00:1098:2c::/96", "nsp.test"}, 1, []string{"refused: nat64 of 127.0.0.1 (loopback)"}},
		{[]string{"check", "-nat64", "auto", "nsp.test"}, 1, []string{"refused: nat64 of 127.0.0.1 (loopback)"}},
		{[]string{"check", "http://"}, 2, []string{"error: no host in URL"}},
	} {
		code, out, _ := cli(t, tc.args...)
		if code != tc.code {
			t.Errorf("%v: exit %d, want %d\n%s", tc.args, code, tc.code, out)
		}
		for _, w := range tc.want {
			if !strings.Contains(out, w) {
				t.Errorf("%v: output lacks %q:\n%s", tc.args, w, out)
			}
		}
	}
}

func TestCheckJSON(t *testing.T) {
	code, out, _ := cli(t, "check", "-json", "mixed.test", "public.test")
	if code != 1 {
		t.Errorf("exit %d", code)
	}
	var rs []Result
	if err := json.Unmarshal([]byte(out), &rs); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if len(rs) != 2 || rs[0].Allowed || !rs[1].Allowed || rs[0].Host != "mixed.test" {
		t.Fatalf("%+v", rs)
	}
	var refused []Answer
	for _, a := range rs[0].Answers {
		if !a.Allowed {
			refused = append(refused, a)
		}
	}
	if len(refused) != 1 || refused[0].Addr != "10.1.2.3" || refused[0].Reason != "private" {
		t.Errorf("refused answers %+v", refused)
	}
}

func TestUsage(t *testing.T) {
	for _, args := range [][]string{nil, {"nope"}, {"check"}, {"check", "-bogus", "x"}, {"check", "-allow", "nope", "x"},
		{"check", "-nat64", "nope", "x"}} {
		if code, _, errs := cli(t, args...); code != 2 || errs == "" {
			t.Errorf("%v: exit %d, stderr %q", args, code, errs)
		}
	}
	if code, out, _ := cli(t, "version"); code != 0 || !strings.HasPrefix(out, "safedial ") {
		t.Errorf("version: %d %q", code, out)
	}
}

func TestHostOf(t *testing.T) {
	for in, want := range map[string]string{"https://a.test:8443/x": "a.test", "a.test:80": "a.test", "a.test": "a.test",
		"[2001:db8::1]:443": "2001:db8::1", "[2001:db8::1]": "2001:db8::1", "2001:db8::1": "2001:db8::1", "http://[::1]/": "::1"} {
		if got, err := hostOf(in); err != nil || got != want {
			t.Errorf("hostOf(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "[]", "http://", "ht tp://x"} {
		if _, err := hostOf(bad); err == nil {
			t.Errorf("hostOf(%q) accepted", bad)
		}
	}
}
