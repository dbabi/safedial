// Command safedial checks URLs, host names and addresses the way a safedial.Dialer would, and prints each answer's
// verdict. It resolves names but never connects.
//
//	safedial check [-json] [-network tcp] [-nat64 off|auto|<prefix>,...] [-allow <prefix>,...] [-timeout 10s] <target>...
//	safedial version
//
// Exit status: 0 when every target is allowed, 1 when any is refused, 2 on a usage or lookup error.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/netip"
	"net/url"
	"os"
	"runtime/debug"
	"strings"
	"time"

	"github.com/dbabi/safedial"
)

func main() {
	os.Exit(run(context.Background(), os.Args[1:], os.Stdout, os.Stderr, nil))
}

const usage = `usage: safedial check [-json] [-network tcp] [-nat64 off|auto|<prefix>,...] [-allow <prefix>,...] [-timeout 10s] <target>...
       safedial version
A target is a URL, host[:port], [ipv6]:port or an IP address. check resolves each name once and never connects.
Exit status: 0 every target allowed, 1 any refused, 2 a usage or lookup error.
`

// Answer is one resolved address and its verdict.
type Answer struct {
	Addr        string `json:"addr"`
	Allowed     bool   `json:"allowed"`
	Reason      string `json:"reason,omitempty"`
	Inner       string `json:"inner,omitempty"`
	InnerReason string `json:"inner_reason,omitempty"`
}

// Result is one target's verdict: Allowed only when every answer is.
type Result struct {
	Target  string   `json:"target"`
	Host    string   `json:"host"`
	Answers []Answer `json:"answers"`
	Allowed bool     `json:"allowed"`
	Error   string   `json:"error,omitempty"`
}

// run is main with its inputs and outputs passed in; r nil is net.DefaultResolver.
func run(ctx context.Context, args []string, stdout, stderr io.Writer, r safedial.Resolver) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	switch args[0] {
	case "version":
		fmt.Fprintln(stdout, version())
		return 0
	case "check":
	default:
		fmt.Fprint(stderr, usage)
		return 2
	}
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	fs.SetOutput(stderr)
	asJSON := fs.Bool("json", false, "print JSON")
	network := fs.String("network", "tcp", "tcp, tcp4, tcp6, udp, udp4 or udp6: the address family to check")
	nat64 := fs.String("nat64", "off", "the network's NAT64 prefixes: off, auto (RFC 7050 discovery) or a comma-separated list")
	allow := fs.String("allow", "", "comma-separated prefixes that skip every check")
	timeout := fs.Duration("timeout", 10*time.Second, "time for each lookup")
	if err := fs.Parse(args[1:]); err != nil {
		return 2
	}
	if fs.NArg() == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	if r == nil {
		r = net.DefaultResolver
	}
	d := &safedial.Dialer{Resolver: r}
	var err error
	if d.Allow, err = prefixes(*allow); err != nil {
		fmt.Fprintf(stderr, "safedial: -allow: %v\n", err)
		return 2
	}
	switch *nat64 {
	case "off", "":
	case "auto":
		dctx, cancel := context.WithTimeout(ctx, *timeout)
		d.NAT64Prefixes, err = safedial.DiscoverNAT64(dctx, r)
		cancel()
		if err != nil {
			fmt.Fprintf(stderr, "safedial: NAT64 discovery: %v\n", err)
			return 2
		}
	default:
		if d.NAT64Prefixes, err = prefixes(*nat64); err != nil {
			fmt.Fprintf(stderr, "safedial: -nat64: %v\n", err)
			return 2
		}
	}
	code := 0
	var results []Result
	for _, t := range fs.Args() {
		res := check(ctx, d, r, *network, t, *timeout)
		switch {
		case res.Error != "":
			code = 2
		case !res.Allowed && code == 0:
			code = 1
		}
		results = append(results, res)
	}
	if *asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(results)
	} else {
		for _, res := range results {
			printText(stdout, res)
		}
	}
	return code
}

func prefixes(s string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, f := range strings.Split(s, ",") {
		if f = strings.TrimSpace(f); f == "" {
			continue
		}
		p, err := netip.ParsePrefix(f)
		if err != nil {
			return nil, err
		}
		out = append(out, p.Masked())
	}
	return out, nil
}

// hostOf takes the host from a URL, host:port, bracketed IPv6 or bare host.
func hostOf(target string) (string, error) {
	if strings.Contains(target, "://") {
		u, err := url.Parse(target)
		if err != nil {
			return "", err
		}
		if u.Hostname() == "" {
			return "", errors.New("no host in URL")
		}
		return u.Hostname(), nil
	}
	if h, _, err := net.SplitHostPort(target); err == nil {
		return h, nil
	}
	h := strings.TrimSuffix(strings.TrimPrefix(target, "["), "]")
	if h == "" {
		return "", errors.New("empty host")
	}
	return h, nil
}

// check resolves the target's host once, then checks each answer as the Dialer would, own addresses included.
func check(ctx context.Context, d *safedial.Dialer, r safedial.Resolver, network, target string, timeout time.Duration) Result {
	res := Result{Target: target, Answers: []Answer{}}
	host, err := hostOf(target)
	if err != nil {
		res.Error = err.Error()
		return res
	}
	res.Host = host
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var addrs []netip.Addr
	if a, err := netip.ParseAddr(host); err == nil {
		addrs = []netip.Addr{a}
	} else {
		lnet := map[string]string{"tcp4": "ip4", "udp4": "ip4", "tcp6": "ip6", "udp6": "ip6"}[network]
		if lnet == "" {
			lnet = "ip"
		}
		if addrs, err = r.LookupNetIP(ctx, lnet, host); err != nil {
			res.Error = err.Error()
			return res
		}
	}
	res.Allowed = true
	for _, a := range addrs {
		ans := Answer{Addr: a.String(), Allowed: true}
		// an IP literal resolves without a lookup: this is the Dialer's own check of one answer
		if _, err := d.Resolve(ctx, network, a.String()); err != nil {
			var re *safedial.RefusedError
			if !errors.As(err, &re) {
				if errors.Is(err, safedial.ErrNoAddress) {
					continue // another family than -network asks for
				}
				res.Error = err.Error()
				return res
			}
			ans.Allowed, ans.Reason = false, re.Reason.String()
			if re.Inner.IsValid() {
				ans.Inner = re.Inner.String()
			}
			if re.InnerReason != 0 {
				ans.InnerReason = re.InnerReason.String()
			}
			res.Allowed = false
		}
		res.Answers = append(res.Answers, ans)
	}
	if len(res.Answers) == 0 {
		res.Allowed, res.Error = false, "no address of the network's family"
	}
	return res
}

func printText(w io.Writer, res Result) {
	if res.Host != "" && res.Host != res.Target {
		fmt.Fprintf(w, "%s (%s)\n", res.Target, res.Host)
	} else {
		fmt.Fprintln(w, res.Target)
	}
	for _, a := range res.Answers {
		v := "allowed"
		if !a.Allowed {
			v = "refused: " + a.Reason
			if a.Inner != "" {
				v += " of " + a.Inner
				if a.InnerReason != "" {
					v += " (" + a.InnerReason + ")"
				}
			}
		}
		fmt.Fprintf(w, "  %-40s %s\n", a.Addr, v)
	}
	switch {
	case res.Error != "":
		fmt.Fprintf(w, "  error: %s\n", res.Error)
	case res.Allowed:
		fmt.Fprintln(w, "  verdict: allowed")
	default:
		fmt.Fprintln(w, "  verdict: refused")
	}
}

func version() string {
	if bi, ok := debug.ReadBuildInfo(); ok {
		return "safedial " + bi.Main.Version
	}
	return "safedial (unknown version)"
}
