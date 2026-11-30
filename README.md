<p align="center">
  <a href="https://github.com/dbabi/safedial/actions/workflows/ci.yml"><img src="https://github.com/dbabi/safedial/actions/workflows/ci.yml/badge.svg?branch=main" alt="CI"></a>
  <a href="https://github.com/dbabi/safedial/actions/workflows/fuzz.yml"><img src="https://github.com/dbabi/safedial/actions/workflows/fuzz.yml/badge.svg" alt="Fuzz"></a>
  <a href="https://github.com/dbabi/safedial/security/code-scanning"><img src="https://github.com/dbabi/safedial/actions/workflows/github-code-scanning/codeql/badge.svg" alt="CodeQL"></a>
  <a href="https://pkg.go.dev/github.com/dbabi/safedial"><img src="https://pkg.go.dev/badge/github.com/dbabi/safedial.svg" alt="Go Reference"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/dbabi/safedial" alt="License: Apache-2.0"></a>
  <a href="go.mod"><img src="https://img.shields.io/github/go-mod/go-version/dbabi/safedial" alt="Go version"></a>
  <a href="STATUS.md"><img src="https://img.shields.io/badge/status-v0-orange" alt="Status: v0"></a>
</p>

# safedial

> [!WARNING]
> **v0.** Reviewed only by its author. Tested on macOS arm64 and in CI on Linux; not yet used in production. The address
> lists follow the IANA special-purpose registries as of November 2026.

[Threat table](#threat-table) · [Prior art](#how-it-differs-from-prior-art) · [Results](#results) ·
[Decisions](DECISIONS.md) · [Status](STATUS.md) · [Security](SECURITY.md)

SSRF-safe, rebinding-safe dialing for Go. A `safedial.Dialer` resolves a name once, checks every answer, refuses the
whole name if any answer fails, and then dials exactly the checked addresses, in order, within one time budget. TLS
SNI, the certificate check and the `Host` header keep the original host name.

```go
d := &safedial.Dialer{}
client := &http.Client{Transport: d.Transport()}
_, err := client.Get("http://169.254.169.254/latest/meta-data/")
errors.Is(err, safedial.Metadata) // true
```

- `Dialer.DialContext` / `Dialer.Dial`: net.Dialer's signatures, for anything that takes a dial function.
- `Dialer.Transport()`: a clone of `http.DefaultTransport` with every connection pinned and no proxy.
- `Dialer.Resolve()`: the checked addresses without dialing, for callers that pin them elsewhere (a firewall set).
- `Check(addr)`: the static address check alone.
- `DiscoverNAT64()`: the network's NAT64 prefixes (RFC 7050), for `Dialer.NAT64Prefixes`.

Standard library only. Go 1.26. Apache-2.0.

## What it refuses

Every refusal is a `*RefusedError` whose `Reason` is one of the constants below. A `Reason` is itself an error, so
`errors.Is(err, safedial.Loopback)` works; for a wrapped address it matches the inner reason too
(`64:ff9b::7f00:1` is both `NAT64` and `Loopback`).

| Reason | Ranges |
|---|---|
| `Unspecified` | `0.0.0.0/8`, `::` |
| `Loopback` | `127.0.0.0/8`, `::1` |
| `Private` | RFC 1918, `fc00::/7`, `fec0::/10` |
| `LinkLocal` | `169.254.0.0/16`, `fe80::/10` |
| `Metadata` | `169.254.169.254`, `169.254.170.2`, `169.254.170.23`, `169.254.0.23`, `100.100.100.200`, `168.63.129.16`, `192.0.0.192`, `fd00:ec2::254`, `fd00:ec2::23` |
| `CGNAT` | `100.64.0.0/10` |
| `Multicast` | `224.0.0.0/4`, `ff00::/8` |
| `Reserved` | `240.0.0.0/4` (with `255.255.255.255`); IPv6 outside `2000::/3` not covered above (IPv4-compatible `::/96`, SIIT, ...) |
| `SpecialPurpose` | `192.0.0.0/24`, TEST-NETs, `198.18.0.0/15`, `192.88.99.0/24`, `100::/64`, `2001::/23` (Teredo, benchmarking, ORCHID), `2001:db8::/32`, `3fff::/20`, `5f00::/16` |
| `NAT64` | `64:ff9b:1::/48`; `64:ff9b::/96` and configured NAT64 prefixes when the embedded IPv4 address is refused |
| `SixToFour` | `2002::/16` when the embedded IPv4 address is refused |
| `Mapped` | `::ffff:0:0/96`, whatever it maps |
| `Zoned` | any address with a zone (`fe80::1%eth0`) |
| `OwnAddress` | an address on one of this host's interfaces, or the IPv4 address a NAT64/6to4 answer wraps |
| `OwnPrefix` | inside the network of one of the host's global addresses; an IPv6 network counts as at least its /64, so SLAAC neighbours and a DHCPv6 /128's LAN are covered |

NAT64 of a public IPv4 address (`64:ff9b::808:808`) and 6to4 of one pass, so NAT64-only networks keep working.
`Dialer.Allow` lists prefixes that skip every check (a known internal service, a test upstream).

## Threat table

| Threat | Example | Defence | Test |
|---|---|---|---|
| Internal address by name | `internal.example` → `10.0.0.5` | every answer checked before any dial | `TestDNSCorpus` |
| Internal address by literal | `http://[::1]/`, `http://0x7f000001/` | literals checked without a lookup; odd IPv4 spellings go to the resolver and its answer is checked | `TestLiteralCorpus`, `TestIPv4Spellings` |
| Cloud metadata | `169.254.169.254`, `fd00:ec2::254`, Azure `168.63.129.16` (public space), Alibaba `100.100.100.200` | named metadata list checked first | corpus |
| DNS rebinding (TOCTOU) | first answer public, second `169.254.169.254` | one resolution per dial; the connection goes to the checked IP literal | `TestRebinding` |
| Mixed answers | `8.8.8.8` and `127.0.0.1` for one name | one bad answer refuses the name | `TestDNSCorpus` |
| IPv4-mapped IPv6 | `::ffff:127.0.0.1` | refused always | corpus, `FuzzCheck` |
| NAT64 wrapping | `64:ff9b::a9fe:a9fe` (metadata via DNS64) | embedded IPv4 unwrapped and checked, network-specific prefixes too | corpus, `TestNAT64Prefixes`, `FuzzCheck` |
| 6to4 / Teredo wrapping | `2002:a9fe:a9fe::1`, `2001::/32` | 6to4 unwrapped and checked; Teredo refused | corpus, `FuzzCheck` |
| The host's own addresses | the VM's public IP reaching a `0.0.0.0` listener; a SLAAC neighbour on the same /64 | interface addresses read at each dial | `TestOwnAddresses`, `TestRealInterfaces` |
| Redirect to an internal URL | `302 Location: http://169.254.169.254/` | every hop dials through the same Transport | `TestRedirectChecked` |
| Proxy bypass | `HTTPS_PROXY` set; the proxy resolves the name itself | `Transport.Proxy = nil` | `TestPlainDial` |
| SNI / certificate confusion | dialing an IP literal loses the name | the Transport does TLS on the pinned connection with the URL's host | `TestTLSKeepsHostName` |
| Slow-loris addresses | many blackholed answers | one budget (default 10 s), each address gets an even share of what is left | `TestOrderAndBudget` |
| Zone tricks | `[fe80::1%eth0]` | zoned addresses refused | corpus |

Out of scope: scheme, port and host allowlists (wrap the client for those); a `Resolver` implementation that returns
addresses other than the ones it was answered (a hostile name server is in scope, a buggy resolver library is not);
`Dialer.Allow` entries you add; HTTP/3 (QUIC dials outside `DialContext`); network-specific NAT64 prefixes nobody
configured or discovered (they look like any global address). Known false positive: under Go's pure resolver,
`/etc/hosts` IPv4 entries arrive IPv4-mapped and are refused (see DECISIONS.md).

## How it differs from prior art

| | code.dny.dev/ssrf | doyensec/safeurl | safedial |
|---|---|---|---|
| Where the check runs | `net.Dialer.Control`, per connect | `net.Dialer.Control`, per connect, plus URL checks | before any connect, on the whole answer set |
| Mixed answers | bad address fails, the dialer tries the next | same | the name is refused |
| Checked addresses available to the caller | no | no | `Resolve` returns them, so a firewall can pin the same set |
| NAT64 `64:ff9b::/96` | denied, or allowed wholesale (`WithAllowedV6Prefixes`), embedded IPv4 then unchecked | denied wholesale | unwrapped and checked; network-specific prefixes and RFC 7050 discovery |
| 6to4 `2002::/16` | denied wholesale | denied wholesale | unwrapped and checked |
| Host's own addresses / SLAAC prefix | no | no | yes |
| Metadata in public space (Azure `168.63.129.16`) | allowed | allowed | refused |
| Refusal reasons | one error, text | per-check error types | one `Reason` per refusal class, `errors.Is` |
| Tests | table | needs a local DNS and HTTP server running | in-process DNS server serving the 102-address corpus |
| Scheme/port/host allowlists | ports, networks | schemes, ports, hosts | no (out of scope) |

Both prior libraries check the address the kernel is about to connect to, so they are rebinding-safe per connection;
safedial's difference is that it decides on the whole answer set once and hands back exactly what it decided.
Measured on the corpus (`results/compare-ssrf.txt`, `code.dny.dev/ssrf` v0.3.0): with NAT64 enabled,
`code.dny.dev/ssrf` passes six NAT64-wrapped loopback, private, CGNAT, reserved and metadata addresses, and in both
configurations it passes Azure's WireServer. Other related tools: Stripe's Smokescreen (an egress CONNECT proxy, a
separate process rather than a library), and SSRF filters in other languages (Python `advocate`, Ruby `ssrf_filter`).

## Results

All under `results/`, regenerated by `scripts/results.sh` on an Apple M5 Pro, macOS 26, Go 1.26.11.

- `test.txt`: `go test -race -v ./...`, all pass. The test DNS server serves 77 bad answers (one name each, then again
  next to a good answer); every one is refused, with zero connection attempts. The rebinding test shows a
  check-then-dial-by-name client connecting to `169.254.169.254` after checking `127.0.0.1`, while the pinned dial
  makes one A and one AAAA query and connects to what it checked.
- `coverage.txt`: 98.1% of statements (package), 96.6% (test DNS server).
- `fuzz.txt`: `FuzzCheck` (stdlib predicates as a second opinion; NAT64/6to4 wrapping never launders; mapped always
  refused), `FuzzResolve`, `FuzzParseQuery`: 60 s each, no failures.
- `bench-summary.txt` (medians of 5): `Check` 41-153 ns, 0-1 allocs; reading the interface addresses 17 µs and 230
  allocs, most of the per-dial overhead (TCP dial to loopback: 136 µs plain, 143 µs safedial). Loopback numbers on a
  shared laptop move by tens of percent between runs; an earlier run had 27 µs and 111/180 µs.
- `lint.txt`: gofmt, go vet, shellcheck clean.

## Layout

`check.go` (ranges, `Check`), `own.go` (own addresses), `dial.go` (`Dialer`), `nat64.go` (discovery), `errors.go`,
`internal/dnstest` (the test DNS server), `testdata/corpus.json` (the corpus: address, reason, inner address and
reason, so other libraries can run against it), `compare/` (a separate module running the corpus through
`code.dny.dev/ssrf`).
