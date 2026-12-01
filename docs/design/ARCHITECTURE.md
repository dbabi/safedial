# safedial: Architecture

**Status:** v0.2.1 is the latest release. Milestones 1 and 2 are done; milestones 3 to 8 lead to v1.0.0, the first release for other people (§17). Each section says what is built and what is designed, not built. A design counts as done only when its milestone's gate passes.
**Date:** 2026-12-01.
**Changelog:** 2026-12-01: first version (#56).
**Base:** Go 1.26.0 or later on `main` (`go 1.26.0`, `toolchain go1.26.11`); the released tags v0.1.0 to v0.2.1 still ask for go 1.26.11, and v0.3.0 carries the change (D28, #36). Standard library only. Tier 1, tested in CI: linux/amd64, linux/arm64, darwin/arm64 and windows/amd64, on GitHub-hosted `ubuntu-26.04`, `ubuntu-26.04-arm`, `macos-26` and `windows-2025` runners with Go 1.26.11, plus Go 1.26.0 and the newest stable Go on linux/amd64. Tier 2, built and vetted in CI from milestone 5: darwin/amd64, windows/arm64, linux/386, freebsd/amd64 and android/arm64.

**Reviews.** So far only its author has reviewed the code and this document. Milestone 7 is the outside review (§17.7); its grep for that phrase makes this line change when the review is done.

**Where the details live.** Decisions and why: [DECISIONS.md](../../DECISIONS.md), cited here as D1 to D36. Threats and limits: [docs/THREAT-MODEL.md](../THREAT-MODEL.md). Ranges, options and comparisons: [Checks](../wiki/Checks.md), [Getting-Started](../wiki/Getting-Started.md), [Corpus](../wiki/Corpus.md) and [Prior-Art](../wiki/Prior-Art.md). Numbers: on the reader pages, only [Testing-and-Gates](../wiki/Testing-and-Gates.md); this document quotes them with the file or CI run each comes from, and the raw logs are in [`results/`](../../results). Order of work, defaults, what only the owner can do and the kill test: [PLAN.md](PLAN.md). The GitHub milestones carry the gates in §17.

**Evidence key.** Every claim of speed, safety or ease below names its evidence in one of these forms:
- `results/<file>`: a raw log in this repository, headed by its command and machine.
- CI run `<id>`: a GitHub Actions run that Testing-and-Gates records, at `https://github.com/dbabi/safedial/actions/runs/<id>` while GitHub keeps it. From #56's pull request on, `results/ci/<id>.txt` keeps the lines that this document and Testing-and-Gates quote from it, because GitHub deletes logs after 90 days at most (D32).
- by hand: a run on the test Mac that Testing-and-Gates records without a log.
- code: true by the construction of the code; no test checks it.
- not yet measured: no evidence yet. The milestone that measures it is named.

The top of `results/` is one Mac run from 2026-11-30, older than `main`, and `results/ci/` holds the CI excerpts. `results/test.txt` holds 36 of today's 44 top-level tests (§12). A test that is not in it is marked "in the tree, not yet in `results/`".

## 0. Principles

1. **Decide once, on the whole answer set.** A Dialer resolves a name once and checks every answer. One bad answer refuses the name, even next to good ones. `Resolve` returns exactly the accepted set, so a firewall can pin the same addresses (D2; evidence in §6).
2. **Dial what was checked.** Connections go to the checked IP literals, never to the name, so a second DNS answer can't change the target. TLS, SNI and the Host header keep the URL's name (D3; §6, §7).
3. **Fail closed. A false positive beats a bypass.** Mapped addresses are refused whatever they map (D7). Zoned and invalid addresses are refused. A failing own-address source fails the dial, even under `Allow` (D24).
4. **Keep the contract to the dial.** No scheme, port or host policy (D12). One escape hatch, `Allow`, and it is total, not partial (D10). One time budget per dial (D4).
5. **Standard library only.** Users get no dependency. The comparison and the lint tools live in modules of their own (D1, D28).
6. **Tests touch only this machine.** Listeners bind 127.0.0.1, ports 18130 to 18139. DNS comes from an in-process server. The system resolver is opt-in (D13, D15, D23, D35; [AGENTS.md](../../AGENTS.md)).
7. **Every claim has evidence, or says it has none.** Raw logs live in `results/`, numbers in Testing-and-Gates (D18). A claim with no file says "not yet measured".
8. **State each limit once, with its workaround where one exists** (§15, docs/THREAT-MODEL.md).
9. **Publish data others can run.** The corpus is JSON with stable reason names, so other libraries can be measured against it (D5, D17).

## 1. System context

safedial is an in-process Go library: the dial step under a program's `http.Client`, or under anything that takes a dial function. It is not a proxy, a URL validator or a firewall. The trust boundary is the resolver's answer: everything after it uses only the addresses that passed (docs/THREAT-MODEL.md).

```text
 untrusted input                 the Go program                                  the network
 webhook or import URL ─┐  ┌ http.Client{Transport: d.Transport()}  ┐
 pasted link, tool call ├─►├ gRPC, SMTP, DB driver: d.DialContext    ├─► safedial.Dialer
 tenant host:port       │  ├ reverse proxy upstream: d.DialContext   │     1 resolve once (Resolver)
 (the attacker may run  │  ├ firewall pinning: d.Resolve             │     2 check every answer, own addresses at each dial
  the name's DNS)      ─┘  └ triage: safedial check (never connects) ┘     3 any answer refused: *RefusedError, no connection
                                                                           4 dial the checked IP literals ──► public hosts
 check data: IANA special-purpose registries, the providers' metadata docs, cloud-init (check.go)
 not covered: other clients, subprocesses (git, curl, browsers), cgo network libraries, QUIC (HTTP/3)
```

### 1.1 Who uses it, and for what

Nobody is known to run it in production yet (the README's v0 warning). Outside use six weeks after v0.3.0 is one clause of PLAN.md's kill test. It is built for these users:

| User | Untrusted input | safedial surface | Left to the caller |
|---|---|---|---|
| Webhook senders | a tenant's URL, its DNS and its redirects | `Transport()`, `Budget`, typed reasons for delivery logs | port and scheme policy, client timeouts, body limits |
| Link previews, unfurlers, favicon and OpenGraph fetchers | any posted link | `Transport()` | what the fetched content does |
| Importers and metadata fetchers: avatars, feeds, OIDC discovery and JWKS, SAML metadata | a user's or tenant's URL | `Transport()` | the same |
| AI agent tool runtimes, MCP servers, crawlers | anything the model reads | `Transport()`, `DialContext` | fetches by a headless browser or a subprocess, which don't use the Dialer |
| Proxies and gateways: CONNECT egress, image proxies, reverse proxies to tenant backends | the client names the target | `DialContext` as the upstream dial; `Resolve` to log or pin | identity and per-client policy |
| Non-HTTP dialers: SMTP to tenant hosts, database connectors, gRPC to tenant endpoints | a tenant's host and port | `DialContext` and `Dial`, TCP and UDP | port policy |
| Security triage and CI scripts | a reported URL or name | `safedial check`, its exit status and `-json` | the fetch: `check` never connects, so a later fetch by name resolves again |

Also: network teams that pin `Resolve`'s accepted set in a firewall (D2); IPv6-only operators with DNS64, through NAT64 unwrapping and `DiscoverNAT64` (D6); and maintainers of other SSRF libraries, through `testdata/corpus.json` (D17).

### 1.2 What they use today instead

| Today | Where it decides | What safedial changes | Evidence |
|---|---|---|---|
| `code.dny.dev/ssrf` v0.3.0 | `net.Dialer.Control`, before each connect; only ports 80 and 443 by default (its source) | refuses `168.63.129.16`, which ssrf allows in both its settings; refuses 6 NAT64-wrapped internal addresses that ssrf's NAT64 option allows; allows `64:ff9b::808:808`, the NAT64 form of a public address, which ssrf's default refuses | `results/compare-ssrf.txt` |
| the same, for mixed answers and own addresses | one address at a time: a refused answer lets the dialer try the next; no own-address check | the name is refused; own addresses and their networks are refused | Prior-Art, read from its source: not yet measured |
| `doyensec/safeurl` | `net.Dialer.Control`, plus URL checks | the whole answer set, NAT64 and 6to4 unwrapping, own addresses | compared from its source only (D17): not yet measured |
| Stripe's Smokescreen | a separate HTTP CONNECT proxy process | works in-process; a Go proxy can use `DialContext` as its upstream dial | not measured |
| check the URL, then fetch by name | a check, then a second lookup by the HTTP client | one lookup, and the dial goes to the checked literal | `TestRebinding`: a check-then-dial-by-name client dialed `169.254.169.254` after checking `127.0.0.1` (`results/test.txt`) |
| a `Control` hook with the standard library's `netip` predicates | before each connect | CGNAT and `240.0.0.0/4`, metadata in public space, NAT64 and 6to4, own addresses | not yet measured; milestone 4 writes `results/compare-stdlib.txt` (#4) |
| egress proxies and firewalls | the network, for any language | refusal inside the program, with a typed reason; a firewall can pin `Resolve`'s set | not measured |
| cloud-side metadata hardening: a session token or a required request header | the metadata service only | also covers internal services and the machine itself; both are worth having | not measured |

## 2. Components and interfaces

### 2.1 Layout

| Part | Where | Interface |
|---|---|---|
| Library, package `safedial` | `check.go`, `dial.go`, `errors.go`, `nat64.go`, `own.go`: about 620 lines | the Go API (§2.2) |
| Command | `cmd/safedial` | flags, exit status, text and JSON (§2.3) |
| Test DNS server | `internal/dnstest` | a Go API for tests; UDP DNS on 127.0.0.1 (§2.5, §10) |
| Corpus and fuzz inputs | `testdata/corpus.json`, `testdata/fuzz/`, `internal/dnstest/testdata/fuzz/` | JSON; `go test fuzz v1` files (§2.4) |
| Comparison | `compare/`, a module of its own | `cd compare && go run .` prints a text table (§11) |
| Lint tools | `tools/`, a module of its own | `go tool -modfile=tools/go.mod staticcheck` and `govulncheck` |
| Scripts | `hack/`, Go package `hack` with its own tests | `results.sh`, `bench-median.awk`, `docs-lint.sh`, `wiki-sync.py`, `mascot.py` |
| Evidence | `results/` | text logs with a 3-line header; the `results/ci/` excerpts start with the `gh` commands that fetched them (§2.4, §12) |
| Docs | `README.md`, `SECURITY.md`, `docs/`, `DECISIONS.md`, `STATUS.md`, `docs/design/` | Markdown; `docs/wiki/` is mirrored to the GitHub wiki (§14) |
| CI | `.github/workflows/`: `ci.yml`, `fuzz.yml`, `results.yml`, `wiki.yml`; `.github/dependabot.yml`; CodeQL as GitHub's default setup | §2.6 |

Modules:
- `github.com/dbabi/safedial` has no `require` lines.
- `compare/` has `replace github.com/dbabi/safedial => ../` and requires `code.dny.dev/ssrf` v0.3.0. That dependency never reaches users (D1).
- `tools/` has `tool` lines for staticcheck (`honnef.co/go/tools` v0.8.2) and govulncheck (`golang.org/x/vuln` v1.10.0), so Dependabot can update them (D28).

### 2.2 Library API

```go
const DefaultBudget = 10 * time.Second

type Resolver interface { // *net.Resolver satisfies it
	LookupNetIP(ctx context.Context, network, host string) ([]netip.Addr, error)
}

type Dialer struct { // the zero value is ready to use
	Resolver      Resolver                       // nil: net.DefaultResolver
	Dialer        *net.Dialer                    // nil: a zero net.Dialer; it is only ever given IP literals
	Budget        time.Duration                  // zero or less: DefaultBudget, for resolution and every attempt
	Allow         []netip.Prefix                 // skips every check, the own-address check included
	NAT64Prefixes []netip.Prefix                 // the network's own NAT64 prefixes (RFC 6052 lengths)
	OwnAddrs      func() ([]netip.Prefix, error) // nil: InterfacePrefixes; called once per Resolve
}

func (d *Dialer) Resolve(ctx context.Context, network, host string) ([]netip.Addr, error)
func (d *Dialer) DialContext(ctx context.Context, network, address string) (net.Conn, error)
func (d *Dialer) Dial(network, address string) (net.Conn, error)
func (d *Dialer) Transport() *http.Transport

func Check(a netip.Addr) error // the static checks; no own-address check
func DiscoverNAT64(ctx context.Context, r Resolver) ([]netip.Prefix, error)
func InterfacePrefixes() ([]netip.Prefix, error)

type Reason uint8 // an error; String is its stable name
func ParseReason(s string) (Reason, bool)

type RefusedError struct {
	Host        string     // the name as dialed; empty for Check and IP literals
	Addr        netip.Addr // the first refused answer
	Reason      Reason
	Inner       netip.Addr // the IPv4 address a NAT64, 6to4 or mapped address carries
	InnerReason Reason
}

type DialError struct {
	Host  string
	Addrs []netip.Addr // every checked address, in dial order (§8)
	Err   error        // the last attempt's error
}

var ErrNoAddress = errors.New("safedial: no address")
var ErrNetwork = errors.New("safedial: unsupported network")
```

- **Networks.** `tcp` and `udp` look up and keep both families. `tcp4` and `udp4` look up and keep IPv4; `tcp6` and `udp6`, IPv6. Any other network fails with `ErrNetwork`.
- **Resolve.** An IP literal is checked without a lookup. A name gets one `LookupNetIP` call. `OwnAddrs` runs once, before any answer is checked. Answers are checked in the resolver's order, and the first failure refuses the name with a `*RefusedError`. Then the answers of the network's family are kept, duplicates dropped; none left fails with `ErrNoAddress`. `Resolve` reads no `Budget`: the caller's context is its only deadline (D23).
- **DialContext.** It splits host and port; the port must be a decimal that fits 16 bits. One context with `Budget` covers `Resolve` and every attempt. Each checked address is dialed as an IP literal through the inner `net.Dialer`, in order, and each attempt gets an even share of the time left. When every attempt fails, it returns a `*DialError`. The caller's context still wins.
- **Transport.** A new `http.Transport` with `http.DefaultTransport`'s default settings (`ForceAttemptHTTP2`, `MaxIdleConns` 100, `IdleConnTimeout` 90 s, `TLSHandshakeTimeout` 10 s, `ExpectContinueTimeout` 1 s), the Dialer's `DialContext` and no proxy (§7).
- **Reasons.** Numbers come from `iota`, so they stay stable only while new reasons are appended. The names are the stable form (D5). `String` of an unknown value gives `reason(N)`, `Error` gives `safedial: <name> address`, and `ParseReason("allowed")` gives 0.

| # | Constant | Name | # | Constant | Name |
|---|---|---|---|---|---|
| 1 | `Unspecified` | `unspecified` | 9 | `SpecialPurpose` | `special-purpose` |
| 2 | `Loopback` | `loopback` | 10 | `NAT64` | `nat64` |
| 3 | `Private` | `private` | 11 | `SixToFour` | `6to4` |
| 4 | `LinkLocal` | `link-local` | 12 | `Mapped` | `ipv4-mapped` |
| 5 | `Metadata` | `metadata` | 13 | `Zoned` | `zoned` |
| 6 | `CGNAT` | `cgnat` | 14 | `OwnAddress` | `own-address` |
| 7 | `Multicast` | `multicast` | 15 | `OwnPrefix` | `own-prefix` |
| 8 | `Reserved` | `reserved` | 0 | none | `allowed` |

Error text. `TestErrors` pins two `*RefusedError` texts, for a NAT64 and a mapped address (`results/test.txt`). The other forms are code; `TestAllowOverOwnAddresses` checks the own-address form exactly, and that test is in the tree, not yet in `results/`.
- `*RefusedError`: `safedial: refused [<host>: ]<addr> is <reason>[ of <inner>[ (<inner reason>)]]`. `Unwrap` returns the reason and, when it is set, the inner reason, so `errors.Is` matches either.
- `*DialError`: `safedial: dial <host>: <err>`. `Unwrap` returns `Err`. Its `Error` panics when `Err` is nil; from milestone 6 it returns text.
- `ErrNoAddress` comes wrapped as `safedial: no address for <host>`, and `ErrNetwork` as `safedial: unsupported network "<network>"`.
- Untyped today: `safedial: dial <address>: bad port`; `net.SplitHostPort`'s `*net.AddrError` for a missing port; `safedial: own addresses: <err>`, which wraps the source's error with `%w`; and the resolver's errors, returned as they come. Milestone 6 settles these (§8, §16.1).

**Frozen at v1 (milestone 6):** everything in this section, the zero Dialer's defaults included. `TestAPI` compares the exported declarations and every Reason's number and name with `testdata/api.txt` (§8).

### 2.3 Command: `cmd/safedial`

```text
safedial check [-json] [-network tcp] [-nat64 off|auto|<prefix>,...] [-allow <prefix>,...] [-timeout 10s] <target>...
safedial version
```

| Flag | Default | Meaning |
|---|---|---|
| `-json` | off | JSON instead of text |
| `-network` | `tcp` | `tcp`, `tcp4`, `tcp6`, `udp`, `udp4` or `udp6`: the address family to check |
| `-nat64` | `off` | `auto` runs `DiscoverNAT64`; a comma-separated list sets `NAT64Prefixes` |
| `-allow` | none | comma-separated prefixes for `Dialer.Allow` |
| `-timeout` | `10s` | time for each lookup, and for `-nat64 auto`'s discovery |

- **Targets.** A URL (its host is used), `host:port`, `[ipv6]:port`, `[ipv6]` or a bare host or address. A URL with no host, and an empty host, are errors.
- **Lookup.** One `LookupNetIP` per target through the resolver. Then `Dialer.Resolve` runs on each answer as an IP literal: the full check, own addresses included, with no second lookup (D20). Answers of another family are skipped; none left is an error.
- **Text.** The target, with its host when they differ; one line per answer, the address padded to 40 columns and then `allowed` or `refused: <reason>[ of <inner>[ (<inner reason>)]]`; then `verdict: allowed`, `verdict: refused` or `error: <message>`.
- **JSON.** An array, indented by 2 spaces, of `{target, host, answers: [{addr, allowed, reason?, inner?, inner_reason?}], allowed, error?}`. `answers` is always an array.
- **Exit status.** 0 when every target is allowed, 1 when any is refused, 2 on a usage or lookup error; 2 wins over 1. Usage errors go to stderr.
- **`version`** prints `safedial <module version>` from the build info, `(devel)` in a local build.
- **It never connects** (code: it calls only `LookupNetIP` and `Dialer.Resolve`).
- **Today** an invalid `-network` fails only after the lookup, and an answer the resolver repeats is printed once per copy. Milestone 6 fixes both and freezes the flags, exit codes, JSON fields and the form of `version` (§9).

### 2.4 Files and formats

Built:
- **`testdata/corpus.json`**: `{"comment": ..., "cases": [{addr, reason, inner?, inner_reason?, literal_only?, note?}]}`. `addr` is read by `netip.ParseAddr`, `reason` is a reason name or `allowed`, and `literal_only` marks a case DNS can't answer, such as a zone. The loader needs at least 50 cases. Today it holds 108: 84 refused (82 that DNS can serve, plus 2 zoned literals) and 24 allowed; 53 IPv4 and 55 IPv6. It has no own-address case, since those depend on the host. Corpus.md documents the format. Its keys are frozen at v1.
- **Fuzz inputs**, in the `go test fuzz v1` format: `testdata/fuzz/FuzzCheck/` (18 inputs, `[]byte`), `testdata/fuzz/FuzzResolve/` (129, `string, []byte, []byte`) and `internal/dnstest/testdata/fuzz/FuzzParseQuery/` (110, `[]byte`). They are the fuzz job's cached corpus after CI runs 46337788607 and 46362906721, started by hand at 5 and 10 minutes per target, and CI run 46392646866 exported them.
- **`results/<file>.txt`**: line 1 is `$ <command>`, line 2 is `# <UTC time>, <uname -sm>, <go version>`, line 3 is blank (`hack/results.sh`). The files are `lint.txt`, `test.txt`, `coverage.txt`, `fuzz.txt`, `bench.txt`, `bench-summary.txt` and `compare-ssrf.txt`. `bench-check-ab.txt` starts with its own script instead. Today's `bench-summary.txt` holds the medians of `bench.txt`, computed by hand in #45; `hack/results.sh` writes it only since #52. `.gitattributes` keeps `results/*.txt` at LF, so CI's diff of `compare-ssrf.txt` reads the same bytes on Windows (D31).
- **`results/ci/<run-id>.txt`**: one file per CI run the docs cite (12 today), with the log or artifact lines that Testing-and-Gates and docs/design quote from that run. Each is headed by the `gh` commands that fetched those lines and the run's workflow, branch, commit, times, conclusion and runners, with no local paths (#57). `TestCIRunExcerpts` fails on a citation with no file (§12).

Designed, not built:
- **`results/linux-amd64/`** and **`results/linux-arm64/`** (#53, milestone 6): one `results` workflow run, with the same files and header.
- **`results/compare-stdlib.txt`** (#4, milestone 4): where safedial and the standard library's `netip` predicates disagree, with the 3-line header.
- **`results/quickstart/`** (#53, milestone 6; milestone 5's workflow uploads the timings only as artifacts): each quickstart leg's seconds per step, with the 3-line header.
- **`results/quickstart-trial.txt`** (milestone 7): for each trial user, with no names, the date, version, OS, Go version, minutes to the first refusal, and whether they would use it instead of their current check.
- **`results/dns64.txt`** (optional): the owner's by-hand run on an IPv6-only network.
- **`testdata/iana/`** (milestone 4): the IANA IPv4 and IPv6 special-purpose registry CSVs, with their source URL and download date.
- **`testdata/api.txt`** (milestone 6): the exported declarations and every Reason's number and name, for `TestAPI`.
- A golden file for `safedial check -json` (milestone 6).
- **`CHANGELOG.md`** (milestone 6): an entry per tag, and an Unreleased entry.
- **`.github/allowed_signers`** (milestone 6): the owner's SSH signing key, under the principal `dbabi`, with no email.
- **`docs/wiki/Compatibility.md`** (milestone 6): the v1 promise (§8).

### 2.5 Sockets and network use

- **The library listens on nothing.** It sends DNS queries only through the `Resolver`; by default `net.DefaultResolver` asks the machine's DNS servers. That is one lookup per `Resolve` or dial of a name, plus one AAAA query for `ipv4only.arpa` per `DiscoverNAT64` call. It connects only where the caller dials, and only to checked IP literals (code; §6). `InterfacePrefixes` reads the interface list and sends nothing.
- **TLS and HTTP** connections belong to `net/http`. safedial supplies the TCP connection under them.
- **The command** sends only lookups: one per target, plus one for `-nat64 auto` (code).
- **Tests** listen on 127.0.0.1 only, each server on the first free port from 18130 to 18139: UDP for the DNS server (`dnstest.Start`), TCP for the HTTP and HTTPS upstreams (`dnstest.Listen`), and a closed port taken from the top of the range for the refused-port test (`dnstest.ListenTop`). A run holds at most 3 UDP and 3 TCP ports, so three runs fit at once (D35; three runs at once passed, by hand). With all ten ports busy, the tests fail with an error that names the range.
- **The system resolver** is asked only when `SAFEDIAL_SYSTEM_RESOLVER=1`. CI sets it in one Linux step, inside a network namespace with only loopback (D23).

### 2.6 CI and what gates a merge

Built:
- **`ci.yml`**, on pushes to `main`, every pull request, by hand and weekly:
  - `unit` runs `go vet` and `go test -race -count=1 -v ./...` on `ubuntu-26.04`, `ubuntu-26.04-arm`, `macos-26` and `windows-2025` with go.mod's toolchain line, and on `ubuntu-26.04` with Go 1.26.0 (checked to be go.mod's `go` line) and with Go `stable`.
  - On the Linux legs, a dummy interface holds `81.2.69.10/24` and `2a01:4f8:c010:1234::5/64`, and `SAFEDIAL_MIN_OWN=2` makes `TestRealInterfaces` find both (D29).
  - On the three `ubuntu-26.04` legs, the `system resolver (glibc)` step runs `TestIPv4Spellings` with `GODEBUG=netdns=cgo` under `unshare --net` (D23).
  - On every leg, the compare step diffs `go run .` against `results/compare-ssrf.txt` below its header (D31).
  - `test` passes only when every `unit` leg passed. `lint` runs gofmt, `go vet`, staticcheck (root and `compare/`), shellcheck, `hack/docs-lint.sh` and govulncheck (root and `compare/`).
- **The `main` ruleset** requires the `test` and `lint` checks and a pull request, merges by squash only, and blocks force pushes and deletion (Contributing; D29).
- **`fuzz.yml`**, nightly: each target fuzzes for 1 hour on linux/amd64, with its corpus kept in the Actions cache and uploaded as `corpus-<target>`. A crash uploads `crasher-<target>` (D25).
- **`results.yml`**: `hack/results.sh 60s` on linux/amd64 and linux/arm64, weekly, by hand, and on pull requests that change the script, `hack/bench-median.awk` or the workflow. It uploads `results-linux-<arch>`, plus `crasher-linux-<arch>` on failure, and commits nothing (D32, D34).
- **`wiki.yml`**: after a merge that changes `docs/wiki/`, it mirrors the pages to the GitHub wiki. It is the one workflow with `contents: write`.
- Every workflow pins its actions by SHA, and each checkout of this repository sets `persist-credentials: false`. Every workflow but `wiki.yml` has `contents: read`.
- **Dependabot** updates GitHub Actions, the Go modules in `/` and `/compare`, and the two tools in `/tools` through `allow` rules (D28). **CodeQL** runs as GitHub's default setup for actions, Go and Python; nothing in the repository configures it.

Designed, not built:
- Milestone 4: a weekly job that compares the live IANA registries with `testdata/iana/`; a compare step that diffs every `results/compare-*.txt` (#55).
- Milestone 5: every package's tests in a loopback-only namespace on both Linux legs; global addresses for `TestRealInterfaces` on macOS and Windows; `/etc/hosts` entries for `TestHostsFile` on Linux; `go vet` and `go build` with `CGO_ENABLED=0` for the five tier 2 targets; a `quickstart` workflow (§12); one summary line per fuzz job.
- Milestone 6: `hack/release-check.sh` (§13).

## 3. Address checks (`check.go`)

**Built.**
- `Check(a)` runs `classify(a, nil)`. A Dialer runs `Allow` first, then `classify(a, d.NAT64Prefixes)`, then the own-address check (§4).
- `classify` stops at the first match, so the first match names the reason:
  1. an invalid address is `unspecified`, and an address with a zone is `zoned`;
  2. for IPv4: the metadata list, then `table4`;
  3. IPv4-mapped IPv6 is `ipv4-mapped` whatever it maps, with the inner address and its own reason;
  4. for IPv6: the metadata list, then `table6`, then NAT64 unwrapping (`64:ff9b::/96`, then `NAT64Prefixes`), then `reserved` for anything outside `2000::/3`, then 6to4 unwrapping (`2002::/16`, bits 16 to 47).
- A wrapped address whose IPv4 address is refused is refused as `nat64` or `6to4`, with that IPv4 address and its reason as `Inner` and `InnerReason`.
- The lists: `metadata` has 14 addresses (8 IPv4, 6 IPv6), `table4` 15 ranges and `table6` 12 ranges. Checks.md lists each entry and its reason. Each list is scanned in order (D27).
- `192.0.0.0/24` is refused whole, with its two globally reachable anycast /32s for PCP and TURN (the comment in `check.go`).
- Teredo (`2001::/32`) is refused with the rest of `2001::/23` (D6).

**Decisions.**
- D5: a Reason is a small integer that is also an error, and a wrapped address matches both its own reason and the inner one.
- D6: NAT64 and 6to4 are unwrapped and the IPv4 address inside is checked; they are not refused wholesale. `64:ff9b:1::/48` (RFC 8215 local use) and Teredo are refused.
- D7: IPv4-mapped answers are refused whatever they map. The cost is a false positive for some `/etc/hosts` entries (§15).
- D8: cloud metadata is its own reason, checked first, and includes addresses outside link-local: `168.63.129.16` in public space and `100.100.100.200` in CGNAT space.
- D12: no URL policy here.
- D26: metadata addresses come from the providers' docs and from cloud-init; zones are checked before the list.
- D27: one metadata list, scanned for every address.
- AGENTS.md and Contributing ("Changing a check"): a change that allows more needs the registry entry and an `allowed` corpus case; a change that refuses more needs a corpus case and a test that the old code let it through.

**Evidence.**
- `TestCheckCorpus`: all 108 corpus cases get their reason (`results/test.txt`).
- `FuzzCheck` holds these properties. Whatever passes is global unicast by the standard library's predicates, not private, loopback, multicast, link-local or unspecified, and lies in `2000::/3` or `64:ff9b::/96`. NAT64 and 6to4 forms of an IPv4 address pass exactly when it does. A mapped address is always refused. It ran 60 s, 5,730,500 executions, with no failure (`results/fuzz.txt`; that run had the 11 seeds the target had then). Today's seeds, the 108 corpus addresses and 18 committed inputs, passed on linux/amd64 and linux/arm64 (CI run 46527551991).
- `ExampleCheck` (`results/test.txt`).
- Cost on the shared Mac: 58 to 211 ns per address, with 0 or 1 allocation (`results/bench-summary.txt`). #28's five more metadata entries added 17 to 53 ns, 15% to 27%, for the four benchmark addresses not on the list, in 20 alternating rounds per commit (`results/bench-check-ab.txt`).
- The comparison with `code.dny.dev/ssrf` is in §11 (`results/compare-ssrf.txt`).

**Limits.**
- `2001::/23` also refuses globally reachable entries, such as AMT (`2001:3::/32`) and AS112-v6 (`2001:4:112::/48`), whose IPv4 counterparts pass (#39).
- No test compares the tables with the IANA registries, and no page names a source for every entry. So far only its author has reviewed the lists (#27).

**Designed, not built.**
- Milestone 4: `TestRegistries` checks the pinned copies in `testdata/iana/`. Every block that is not globally reachable is refused at its first and last address, and at its second where it has one. Every globally reachable block is allowed or is a named exception whose reason is in `check.go` and Checks.md: `64:ff9b::/96` and `2002::/16`, checked through their inner address; the anycast entries inside `192.0.0.0/24`; and the #39 entries. Each row whose Globally Reachable value is blank or N/A, such as `192.88.99.0/24` and Teredo, is refused or is a named exception. Deleting `198.18.0.0/15` from `table4` or `3fff::/20` from `table6` must make it fail. A weekly job fails when the live registries differ from the pinned copies.
- Milestone 4: Checks.md gets a sources table, one row per `table4`, `table6` and metadata entry, citing its IANA registry entry, RFC or provider document (cloud-init's data source where a provider documents none). `TestChecksSources` fails when an entry has no row.
- Milestone 4: a DECISIONS entry keeps or narrows the `2001::/23` refusal, entry by entry (#39), and `safedial check 2001:3::1 2001:4:112::1 192.31.196.1 192.52.193.1` prints that decision.
- Milestone 7: an outside review of the three lists against the registries and the providers' docs (#27).

## 4. Own addresses (`own.go`, and `Dialer.check` in `dial.go`)

**Built.**
- `InterfacePrefixes` reads `net.InterfaceAddrs` and turns each `*net.IPNet` into a prefix. IPv4 in Go's 16-byte form is unmapped, and a mask that is no prefix becomes the address alone.
- A Dialer calls `OwnAddrs` (by default `InterfacePrefixes`) once per `Resolve`, before it checks any answer, even when `Allow` covers every answer (D24). Through `Transport()` that is once per new connection; a reused connection reads nothing.
- `ownCheck` refuses an address that is on an interface as `own-address`, with zones dropped. It refuses an address inside the network of an own global-unicast address of the same family as `own-prefix`, and an IPv6 network counts as at least its /64. Networks of loopback and link-local addresses are skipped: their ranges are refused already.
- An allowed NAT64 or 6to4 address is own-checked twice: itself, and the IPv4 address inside.
- `Check` has no own-address check.

**Decisions.**
- D9: read the interfaces at every dial, because SLAAC and privacy addresses change and a cache would be a window. An IPv6 network counts as at least its /64. Own IPv4 networks are refused too. `OwnAddrs` lets a caller supply a cached source.
- D10: `Allow` skips the own-address check too.
- D24: an `OwnAddrs` error fails the dial, even under `Allow`, so a broken source can't fail only some dials.
- D29: CI gives the Linux legs global addresses to refuse.

**Evidence.**
- `TestOwnAddresses`: a synthetic IPv4 /24, a SLAAC /64, a DHCPv6 /128, and NAT64 and 6to4 forms of an own address (`results/test.txt`).
- `TestRealInterfaces` on the test Mac: of 16 interface prefixes, 3 pass the static checks, and all 3 were refused as own (`results/test.txt`). That run checked no neighbours; a run by hand refused all 3 neighbours as `own-prefix` (by hand, output in #47).
- In CI, on Linux amd64 and arm64 with the dummy interface: 8 prefixes, 2 refused as own and 2 neighbours as `own-prefix`. On macOS (9 prefixes) and Windows (4) no address passes the static checks, so the test skipped (CI run 46531555145).
- `TestOwnAddressesPerDial` (one call per `Resolve`) and `TestAllowOverOwnAddresses` (`Allow` skips the check, and an `OwnAddrs` error still fails): in the tree, not yet in `results/`.
- `FuzzResolve`'s seeds pair `8.8.8.8` with an address in the own prefix, and with NAT64 and 6to4 forms of an own address. They pass on Linux (CI run 46527551991).
- Cost: `InterfacePrefixes` takes 25 µs and 230 allocations on the shared Mac (`results/bench-summary.txt`), 18 µs on linux/amd64 and 11 µs on linux/arm64 (CI run 46542884949). A `Resolve` against the test DNS server makes 358 allocations with the read and 128 without (`results/bench-summary.txt`).

**Limits.**
- A public address the host has only through NAT or a load balancer is on no interface, so it is not refused. Workaround: an `OwnAddrs` that adds it.
- Internal networks numbered from public IPv4 or global IPv6 space, beyond the host's own networks, are not refused. Workaround: an `OwnAddrs` that adds the organization's prefixes (a milestone 6 recipe).
- The interfaces can change between the read and the connect, and a pooled connection is not checked again after a change (§15).
- The interface source is untested on tier 2 platforms. Where `net.InterfaceAddrs` fails, every dial fails (D24).

**Designed, not built.**
- Milestone 5: the `macos-26` and `windows-2025` unit legs add a public IPv4 and a global IPv6 address to an interface (`lo0` aliases on macOS; `New-NetIPAddress` with `SkipAsSource` on Windows) and set `SAFEDIAL_MIN_OWN=2`. `TestRealInterfaces` must refuse both, and a neighbour of each, there.
- Milestone 6: an `OwnAddrs` example that adds an organization's internal prefixes, and THREAT-MODEL.md states the limits above.
- `CachedInterfacePrefixes` (#35) is out of scope for v1 (§18).

## 5. NAT64 and 6to4 (`nat64.go`, and `classify`)

**Built.**
- `64:ff9b::/96` is always unwrapped. `NAT64Prefixes` are unwrapped the same way, with the IPv4 address at the RFC 6052 position for the prefix length (bits 64 to 71 skipped).
- `64:ff9b:1::/48` is refused as `nat64`. A configured prefix inside a refused range stays refused under that range's reason: under `fd00:64::/96`, addresses are `private` (D24; the `Dialer.NAT64Prefixes` doc comment).
- 6to4 carries its IPv4 address in bits 16 to 47.
- `DiscoverNAT64(ctx, r)` asks `r` (nil is `net.DefaultResolver`) for the AAAA records of `ipv4only.arpa` (RFC 7050). For each answer it tries /96, /64, /56, /48, /40 and /32, and keeps the first prefix that wraps `192.0.0.170` or `192.0.0.171`; duplicates are dropped. A not-found answer gives no prefixes and no error; other errors are returned.
- `safedial check -nat64` is `off` by default, because discovery sends a DNS query of its own (D20).

**Decisions.** D6: unwrap and check, don't refuse wholesale; refuse `64:ff9b:1::/48` and Teredo. D20: discovery off in the command. D24: a ULA NAT64 prefix stays refused, pinned by a test.

**Evidence.**
- The corpus has 8 `nat64` and 5 `6to4` cases, plus allowed NAT64 and 6to4 forms of public addresses (`TestCheckCorpus`, `TestDNSCorpus`; `results/test.txt`).
- `TestNAT64Prefixes`: addresses under a /96 and a /64 network-specific prefix are unwrapped and checked, and without the prefixes they pass as global addresses (`results/test.txt`). Its case that a ULA prefix stays `private`: in the tree, not yet in `results/`.
- `TestDiscoverNAT64`, against the test DNS server (`results/test.txt`). `TestCheckText` runs `-nat64 auto` (`results/test.txt`).
- `FuzzCheck`: NAT64 and 6to4 never launder an address (§3).
- `results/compare-ssrf.txt`: with ssrf's NAT64 option, 6 wrapped internal addresses pass ssrf and are refused by safedial; ssrf's default refuses `64:ff9b::808:808`, which safedial allows.

**Limits.**
- A network-specific prefix that nobody configured or discovered looks like any global address (docs/THREAT-MODEL.md).
- Not yet measured on a real IPv6-only network with DNS64. With the owner's yes, a by-hand run writes `results/dns64.txt`. Until then the docs say that NAT64-wrapped public addresses are allowed, not that NAT64-only networks keep working.

## 6. Pinned dialing and the budget (`dial.go`)

**Built.**
- `Resolve` and `DialContext` as §2.2 describes.
- An attempt's deadline is the time left divided by the number of addresses left, so a blackholed first address costs at most its share. After a failed attempt, the loop stops if the dial's context has ended.
- The inner `net.Dialer` gets only IP literals (`netip.AddrPort.String()`), so its `Resolver` is never used. Its `KeepAlive`, `LocalAddr` and `Control` apply, and its `Timeout` and `Deadline`, if set, limit each attempt on top of `Budget` (the doc comment; no test checks them yet, and milestone 5 tests `Control` and `Timeout`).
- UDP takes the same path. A UDP connect fails only when there is no route, so a UDP dial takes the first routable checked address and never learns whether anything listens.
- The doc comment says a Dialer is safe for concurrent use while its fields don't change (untested until milestone 5).

**Decisions.**
- D2: check the whole set, and refuse the name.
- D3: dial IP literals; TLS stays in `http.Transport`.
- D4: one budget, resolution included, 10 s by default, with an even share for each address. Addresses are tried one at a time in the resolver's order (Go's resolver sorts by RFC 6724), not with Happy Eyeballs.
- D15: no test connects off the machine.
- D16: `hack/results.sh` caps the connection benchmarks at 2000 iterations, and they close with a reset.
- D23: `Resolve` reads no `Budget`.
- D24: an `OwnAddrs` error fails the dial.

**Evidence.**
- `TestDNSCorpus`: the test DNS server served 82 bad answers, each alone and next to `8.8.8.8`. Every one was refused, with 0 connection attempts counted by the inner dialer's `ControlContext` (`results/test.txt`; on Linux, macOS and Windows in CI run 46531555145).
- `TestLiteralCorpus`: every refused case dialed as a literal, with 0 attempts (`results/test.txt`).
- `TestIPv4Spellings`: spellings that Go's parser refuses, such as `127.1` and `0x7f000001`, go to the resolver. Against the test DNS server, none passes as a loopback address (`results/test.txt`). The test calls only `Resolve`, so that nothing connects is code: `DialContext` dials only what `Resolve` returns. Through glibc, in a namespace with only loopback, six spellings were read as `127.0.0.1`, and each answer was checked and refused as loopback (CI run 46380339450).
- `TestDialPinsCheckedAddress`: the connection goes to the checked address, and the Host header keeps the name (`results/test.txt`).
- `TestRebinding`: the pinned dial made one A and one AAAA query, and the next connection's rebound answer was refused as metadata. A check-then-dial-by-name client dialed `169.254.169.254` after checking `127.0.0.1` (`results/test.txt`, whose log line predates the test's current wording).
- `TestOrderAndBudget`: the addresses were tried in order; a 600 ms budget over 3 addresses gave each about 200 ms; with all of them blackholed, the dial ended near 600 ms with a `*DialError` that wraps `context.DeadlineExceeded`; and the caller's deadline ended the dial too (`results/test.txt`).
- `TestRefusedPortReportsLastError`: `Err` is the last attempt's error, `ECONNREFUSED`, or `WSAECONNREFUSED` (10061) on Windows (`results/test.txt`; CI run 46531555145).
- `TestFamilies`: each network keeps its family, bad networks fail with `ErrNetwork`, and bad ports fail (`results/test.txt`).
- `FuzzResolve`: one answer that fails `Check`, is an own address or wraps one refuses the name, with a `*RefusedError` for that answer; otherwise every answer comes back in order, without duplicates. `results/fuzz.txt` has 60 s of the older target. Today's 6 seeds and 129 committed inputs passed on Linux (CI run 46527551991).
- Cost of a new loopback connection, `net.Dialer` and then safedial: 182 and 231 µs, with 35 and 285 allocations, on the shared Mac (`results/bench-summary.txt`); 75.1 and 110.8 µs on linux/amd64 and 92.8 and 109.5 µs on linux/arm64 (CI run 46542884949). The interface read alone is in §4. A real network round trip is not measured.

**Limits.**
- `tcp4` and `tcp6` look up only their own family, so whole-name refusal covers only that family's answers. The other family's answers are never dialed either.
- A blackholed address costs its whole share. The latency cost against Happy Eyeballs on hosts with broken IPv6 is not measured (§18).
- `BenchmarkDial` and `BenchmarkHTTPGet` have no cap of their own (#51).

**Designed, not built.**
- Milestone 5: `TestAttacks` sends 100 or more cases through `Transport()` against the test DNS server and loopback upstreams in the test range: URL host spellings; userinfo and port tricks; redirect chains (301, 302, 307, 308) to internal names and literals; CNAME chains to internal names, for which `internal/dnstest` learns CNAME; a name whose 50 answers include one bad one; rebinding per request; HTTP/2 over the pinned TLS connection; and `HTTP_PROXY` and `HTTPS_PROXY` set to a loopback proxy. Every case ends with 0 connection attempts to a refused address, and the test logs its case count. Testing-and-Gates records the count from CI, and #53's run in milestone 6 adds it to `results/test.txt`. A throwaway edit that dials the first good answer without the whole-name check must fail it.
- Milestone 5: `TestUDPDial`; 64 goroutines sharing one Dialer and one Transport for 100 operations each under `-race`, with 0 races and 0 wrong verdicts; and a test that the inner Dialer's `Control` runs once per attempt with the checked literal, and its `Timeout` caps an attempt.
- Milestone 5: an IPv4 prefix in `Allow` also matches the IPv4-mapped form of its addresses, with a DECISIONS entry. `TestHostsFile`, on Linux under `GODEBUG=netdns=go` and `netdns=cgo`, logs each resolver's answer form for `/etc/hosts` entries.
- Milestone 5 (#51): the connection benchmarks cap themselves, so a plain `go test -bench` run stays under the cap.

## 7. HTTP Transport (`Dialer.Transport`)

**Built.**
- Each call returns a new `http.Transport` with `http.DefaultTransport`'s default settings, the Dialer's `DialContext`, and `Proxy` nil.
- TLS runs in the Transport over the pinned TCP connection, so SNI, the certificate check and the Host header use the URL's name. `ForceAttemptHTTP2` lets it negotiate HTTP/2 over that connection.
- Redirects are dialed through the same Transport, so every hop is checked.
- A program may change its settings. Setting `DialTLSContext`, `DialTLS`, `TLSNextProto` or `Proxy` on it would let connections around the checks; the doc comment and Getting-Started say so, and nothing prevents it.

**Decisions.**
- D3: TLS stays in the Transport, over the pinned connection.
- D11: `Proxy` is nil, because an environment proxy would resolve the name after the check. A proxy set back gets its own address checked, not the target's: documented, not prevented.
- D21: built fresh, not cloned. `Clone` copied `DialTLSContext`, `DialTLS` and `TLSNextProto` from `http.DefaultTransport`, so a program that had set them got HTTPS without the checks (GHSA-j6p4-cq9p-6rm2, fixed in v0.2.1).

**Evidence.**
- `TestTLSKeepsHostName`: SNI and Host keep `example.com` on a pinned connection to `127.0.0.1`, and a name the certificate doesn't cover fails verification (`results/test.txt`).
- `TestRedirectChecked`: redirects to a metadata address, to a name that answers a private address and to a mapped literal are refused (`results/test.txt`).
- `TestTransportIgnoresDefaultTransportHooks`: hooks set on `http.DefaultTransport` are not carried over, and HTTPS to a metadata answer is refused. `TestTransportWithReplacedDefaultTransport`: a replaced `http.DefaultTransport` causes no panic (`results/test.txt`).
- `TestPlainDial`: `Proxy` is nil (`results/test.txt`).
- `ExampleDialer_Transport` prints `true` for `errors.Is(err, safedial.Metadata)` (`results/test.txt`).
- Cost of one GET on a new connection with keep-alives off, `net/http` and then safedial: 817 and 913 µs on the shared Mac (`results/bench-summary.txt`); 276 and 317 µs on linux/amd64 and 473 and 534 µs on linux/arm64 (CI run 46542884949). A request on a reused connection and a new HTTPS connection are not yet measured (milestone 8).

**Limits.**
- HTTP/3 is not covered: QUIC does not dial through `DialContext`.
- Settings a program changed on `http.DefaultTransport` are not inherited (D21).
- HTTP/2 over the pinned TLS connection has no test of its own until `TestAttacks` (milestone 5).
- GHSA-j6p4-cq9p-6rm2 is not published yet (#40, the owner), so no advisory database warns users of 0.2.0 and earlier.

## 8. Errors and the v1 contract (`errors.go`)

**Built.** The types and messages in §2.2. `RefusedError.Unwrap` returns `[]error`, so `errors.Is` matches the reason or the inner reason. `DialError.Unwrap` returns the last attempt's error.

**Decisions.** D5: the Reason type and `*RefusedError`. D22: a security fix starts from a draft advisory.

**Evidence.** `TestErrors`: every reason round-trips through `ParseReason`; the `RefusedError` text of a NAT64 and of a mapped address; and `errors.Is` matches both reasons of a wrapped address and no third (`results/test.txt`). `ExampleDialer_DialContext` (`results/test.txt`).

**Limits today.**
- A bad port and an own-address read failure have no exported sentinel, and the resolver's errors come back as they are.
- `(&safedial.DialError{}).Error()` panics, because `Err` is nil.
- `DialError.Addrs` holds every checked address, in dial order, even when the dial stops early, but the comment in `errors.go` says every address tried. Milestone 6 fixes the comment.
- No written promise covers the API, the reasons, the command or the corpus keys, and no test pins them.

**Designed, not built (milestone 6).**
- **`docs/wiki/Compatibility.md`.** v1 freezes the exported API; every Reason's number and name, with new reasons only appended; the error sentinels and types; the zero Dialer's defaults; the command's flags, exit codes and JSON fields; and `corpus.json`'s keys. List changes ship like this: refusing more, or moving an address to another reason, in a minor release with a CHANGELOG line; allowing more, in a minor release with its registry entry and corpus case. The `go` line is the oldest Go release that still gets security fixes, and it moves only in a minor release. The page lists tier 1 and tier 2 as in the header and says the own-address source is untested on tier 2. A `Deprecated` name stays until v2. README, SECURITY.md and Getting-Started link the page, and `hack/wiki-sync.py` lists it.
- **`TestAPI`.** It walks package `safedial`'s exported declarations with the standard library's `go/parser` or `go/types` and compares them, and every Reason's number and name, with `testdata/api.txt`. An addition updates the file in the same pull request. Any other change needs a DECISIONS entry, and after v1.0.0 a v2. Removing `Dialer.Budget`, changing `Check`'s signature or swapping two Reasons must each fail it. It adds no dependency.
- **`TestErrorContract`.** Each row of §16.1 returns an error that `errors.Is` or `errors.As` matches. A bad port and an own-address read failure each get an exported sentinel, and `(&safedial.DialError{}).Error()` returns text. The package doc, Getting-Started's errors section and a DECISIONS entry state the contract.
- **Recipes.** Five or more `Example` functions with `// Output:` lines, passing in `go test` with no packet off the machine: moving from `code.dny.dev/ssrf` with its port 80 and 443 allowlist; a scheme, port and host policy around `http.Client`; a client timeout with a response body limit; `httputil.ReverseProxy` or another user of a dial function; and an `OwnAddrs` that adds an organization's internal prefixes.
- **SECURITY.md** gets a supported-versions table and the response target the owner picks. **CHANGELOG.md** is in §13.

## 9. The command (`cmd/safedial`)

**Built.** As §2.3 describes.

**Decisions.** D20: resolve once, check each answer through the public API, never connect, exit 0, 1 or 2, and keep NAT64 discovery off by default. D28: the `go` line sets the GODEBUG defaults, `urlstrictcolons` among them, which decides how `url.Parse` reads `http://localhost:1:2/`.

**Evidence.**
- `TestCheckText`: an allowed name, mixed answers, a NAT64 answer, a mapped literal, several targets, `-network tcp4` and `tcp6`, a missing name, `-allow`, `-nat64` with a list and with `auto`, and a URL with no host, each with its exit status (`results/test.txt`).
- `TestCheckJSON`, `TestUsage` (usage errors exit 2, and `version` starts with `safedial `) and `TestHostOf` (`results/test.txt`).
- Coverage of `cmd/safedial`: 94.7% (`results/coverage.txt`).
- It never connects: code (§2.3).

**Limits.** An invalid `-network` is reported only after a lookup. A repeated answer is printed once per copy. Only the prefix of `version`'s output is tested. No test runs the command against the system resolver.

**Designed, not built (milestone 6).** `safedial check -network bogus example.com` exits 2 with 0 queries to the test DNS server. A golden file pins the `-json` output for a fixed set of targets. A repeated answer prints once. A test pins the form of `safedial version`'s output. Getting-Started lists every flag, exit code and JSON field, and the version command, as the v1 contract.

## 10. Test DNS server, corpus and fuzzing (`internal/dnstest`, `testdata/`)

**Built.**
- **`internal/dnstest`** is an authoritative DNS server for tests, UDP only, on 127.0.0.1 in the test range. It answers a query's first question: A and AAAA records of class IN, from a table the test fills (`Set`) or from a function of the query number (`Handle`, for rebinding). Other types get no answers, unknown names get NXDOMAIN, and every TTL is 0. It never sets the truncation bit, and it speaks no TCP and no EDNS.
- `Queries` counts A and AAAA queries since the last `Set` or `Handle`. `Resolver()` is a pure-Go `*net.Resolver` that asks only this server. `ParseQuery` rejects short messages, messages with no question, responses, labels over 63 bytes, compression pointers and reads past the end.
- Servers start on first use, not in `TestMain`, because fuzz workers run the test binary again (D13).
- **The corpus** (§2.4) runs through `TestCheckCorpus`, `TestDNSCorpus`, `TestLiteralCorpus` and `FuzzCheck`'s seeds (Corpus.md).
- **Fuzz targets** `FuzzCheck`, `FuzzResolve` and `FuzzParseQuery`: `go test` runs their seeds and committed inputs on every push, and each fuzzes for 1 hour every night (D25).

**Decisions.** D7: Go keeps an A answer as 4 bytes and a mapped AAAA answer as mapped, which `TestServer` checks. D13, D15, D17, D23, D25 and D35.

**Evidence.**
- `TestServer` and `TestParseQuery` (`results/test.txt`). `TestFirst`, which checks the first free port from either end of the range and the error when all are busy: in the tree, not yet in `results/`.
- `FuzzParseQuery`: 60 s, 10,085,063 executions, no failure (`results/fuzz.txt`).
- Coverage of `internal/dnstest`: 96.6% (`results/coverage.txt`).
- Two runs at once on one machine took different ports and passed, and so did three. With all ten ports held, the three packages that start servers failed with an error that names the range (by hand).
- A nightly run fuzzed each target for 1 hour with no failure, on `main` before #44 and #28 (CI run 46417638474).

**Limits.**
- No check enforces that nothing leaves the machine. The suite relies on its test code (code), and only the glibc step runs in a namespace with only loopback (CI run 46380339450).
- The server answers over UDP only, one question at a time, which bounds what the tests show about Go's resolver (§15.3).
- Nightly fuzzing runs on linux/amd64 only. linux/arm64 fuzzes for 60 s per target in the `results` workflow (D34).

**Designed, not built.**
- Milestone 4: `compare/` also checks every case with the standard library's `netip` predicates (#4, §11).
- Milestone 5: both Linux unit legs build each package's test binary, then run them all with `-race` under `unshare --net`, with only `lo` up and the dummy interface made inside the namespace. A throwaway test that looks up a public name through the system resolver must fail there.
- Milestone 5: `internal/dnstest` answers CNAME queries, for `TestAttacks`.
- Milestone 5: each fuzz job ends with one summary line (commit, fuzztime, workers, executions, new inputs, crashers). The committed inputs are refreshed from the nightly corpus, D25 says when, and the last nightly run on milestone 5's final code commit has 0 crashers.

## 11. Comparison with other checks (`compare/`)

**Built.** `compare/main.go` reads `../testdata/corpus.json`, skips the 2 zoned cases, which ssrf's check doesn't take, and runs the rest through `safedial.Check`, `ssrf.New()` and `ssrf.New(ssrf.WithAllowedV6Prefixes(ssrf.IPv6NAT64Prefix))`. It prints the rows where they disagree, then a summary. It needs no network and always exits 0; CI's diff enforces the result (D31). Its summary counts 108 addresses, although it compares 106; milestone 4 fixes the count.

**Decisions.** D1: a module of its own. D6: the NAT64 measurement. D17: safeurl is compared from its source, not run. D31: CI fails on drift, and lints and scans `compare/`.

**Evidence.**
- `results/compare-ssrf.txt`: 4 disagreements with ssrf's defaults and 9 with its NAT64 option. ssrf allows `168.63.129.16` in both settings, and its NAT64 option allows 6 NAT64-wrapped internal addresses. safedial allows AS112's `192.31.196.1` and the 6to4 and NAT64 forms of public addresses, which ssrf refuses in at least one setting.
- The output matched the file on every unit leg (CI run 46537284539), and on a throwaway branch a changed verdict failed the step (CI run 46453774738).

**Limits.** No `results/` file backs any safeurl cell in Prior-Art: not yet measured. Prior-Art's rows on ssrf's mixed answers and own addresses come from its source.

**Designed, not built (milestone 4).** `results/compare-stdlib.txt` (#4), with each summary counting the 106 cases it compares; the README's "fixed list of ranges" line, and Prior-Art, cite it. The compare step diffs every `results/compare-*.txt` below its header on every unit leg, macOS and Windows included, and changing one verdict row must fail it (#55).

## 12. Evidence: `results/`, CI and benchmarks

**Built.**
- `hack/results.sh [fuzztime [dir]]` writes `lint.txt`, `test.txt`, `coverage.txt`, `fuzz.txt` (the 3 targets for the given time), `bench.txt` (5 runs, the connection benchmarks at `-benchtime 2000x`), `bench-summary.txt` (the median of each column, by `hack/bench-median.awk`) and `compare-ssrf.txt`, each with the 3-line header. Each lint check returns on its own failure (D32). A run takes about 5 minutes on the Mac: the `results/` headers run from 10:51:26Z to 10:56:39Z, and the comparison that starts last takes seconds.
- The `results` workflow runs it on linux/amd64 and linux/arm64 and uploads the files. A run worth keeping comes in through a pull request, under `results/linux-<arch>/`, started on a branch at the Mac run's commit (D32, D33).
- Testing-and-Gates is the one page for numbers; other reader pages link there (D18, docs/STYLE.md rule 4).
- `TestBenchMedian` and `TestResultsLintStops` test the awk file and the lint step: in the tree, not yet in `results/`.
- Every CI run that a Markdown page of the repository cites has `results/ci/<run-id>.txt` (§2.4), and `TestCIRunExcerpts` fails on a citation with no file: in the tree, not yet in `results/` (#57).
- Testing-and-Gates' claims table maps each claim of speed, safety or ease in README.md and STATUS.md to a `results/` file or to "not yet measured", and docs/design/ cites the same way inline (#56).
- The README's Quickstart is one complete program (package, imports, `main`, and an `http.Client` with a `Timeout`) plus its `go mod init`, `go get`, `go run`, `go install` and `safedial check` commands (#56). No job runs it yet; milestone 5's does.

**State on 2026-12-01.**
- The top of `results/` is one `hack/results.sh` run on a shared Apple M5 Pro laptop (Darwin arm64, Go 1.26.11, 2026-11-30 from 10:51 to 10:56Z), with two exceptions: `bench-check-ab.txt` compares two commits, and `bench-summary.txt` holds the medians of `bench.txt`, computed by hand in #45 (`hack/results.sh` writes it only since #52). `results/ci/` holds the CI excerpts (§2.4). The top is older than `main`: `test.txt` has 36 of today's 44 top-level tests, and `FuzzCheck` ran with 11 seeds.
- No `results/linux-*` directory exists. The only Linux benchmark numbers come from CI run 46542884949's artifacts, which expire on 2027-03-01; `results/ci/46542884949.txt` keeps both legs' `bench-summary.txt`.
- Several results rest on CI logs, the runs named in this document. GitHub keeps each for 90 days at most, so the oldest go from about 2027-02-28. `results/ci/` keeps the lines quoted from each (§2.4, #57).
- The Mac benchmarks are medians of 5 runs in a fixed order on a shared laptop. Loopback numbers move by tens of percent between runs (Testing-and-Gates).

**Not yet measured.** The Quickstart's time on a clean machine; a request on a reused keep-alive connection; a new HTTPS connection; parallel dials; any real network round trip; a real IPv6-only network with DNS64; real-world false-positive rates (out of scope, §18).

**Designed, not built.**
- Milestone 5: a `quickstart` workflow, with `contents: read`, runs weekly, by hand with a ref, and on pull requests that touch README.md or the workflow. It copies the README's Quickstart blocks verbatim and runs them with empty module and build caches and the default `GOPROXY` and `GOSUMDB`, on four legs: a `golang:1.26.0` container with `GOTOOLCHAIN=local`, Go stable on `ubuntu-26.04`, and Go 1.26.0 with `GOTOOLCHAIN=local` on fresh `macos-26` and `windows-2025` runners. The ref under test replaces `@latest` until a tag carries it. On Linux, the program and `safedial check` run with no network after the download step. A leg passes when the program prints `safedial: refused 169.254.169.254 is metadata` and `true`, `safedial check` exits 1, and `safedial version` prints the version under test; each leg uploads its seconds per step. A run against v0.2.1 must fail its Go 1.26.0 legs, and a throwaway README edit that breaks the program must fail the job. The 120 s limit in milestone 8's gate was set before any measurement; this job measures it first.
- Milestone 6 (#53): at the v0.3.0 commit, after the last change to Go code or go.mod, `hack/results.sh 60s` on the Mac, one `results` workflow run committed under `results/linux-amd64/` and `results/linux-arm64/`, and the quickstart run's timings under `results/quickstart/`.
- Milestone 8: the v1 benchmark set adds a request on a reused keep-alive connection, a new HTTPS connection and parallel dials, each beside `net/http` or `net.Dialer`, on 127.0.0.1 in the test range and capped like the others. `hack/results.sh` builds the test binary once and alternates each baseline with its safedial case for 10 or more rounds, and `bench-summary.txt` gives each line's median and min-max. The limits, on linux/amd64 and linux/arm64: a new loopback connection adds at most 100 µs at the median over `net.Dialer`, and a reused keep-alive request's median lies within `net/http`'s min-max. The same 100 µs limit is the speed clause of PLAN.md's kill test, checked at every results run from v0.3.0 on. CI run 46542884949 shows +36 µs on amd64 and +17 µs on arm64 today.
- Milestone 8: at the release commit, `results/`, `results/linux-amd64/` and `results/linux-arm64/` are written again, and `results/ci/` holds that commit's `ci` unit legs on all four platforms and its fuzz run.

## 13. Releases and supply chain

**Built.**
- Tags v0.1.0, v0.2.0 and v0.2.1 are annotated and unsigned. Their GitHub releases have no assets. v0.2.1 is `@latest`.
- The library ships through `go get` and the command through `go install`, by way of the Go module proxy. `go get`'s integrity rests on the Go checksum database.
- Every tag's go.mod says `go 1.26.11`. So `@latest` needs Go 1.26.11, or a Go that may switch toolchains, until v0.3.0 carries the `go 1.26.0` line (D28).
- CI's supply-chain settings are in §2.6. The root module has no dependency.
- Security reports go through GitHub private vulnerability reporting ([SECURITY.md](../../SECURITY.md)), and a fix starts from a draft advisory (D22). GHSA-j6p4-cq9p-6rm2 (D21) is fixed in v0.2.1 and not yet published (#40).

**Decisions.** D1, D21, D22 and D28.

**Designed, not built.**
- Milestone 6, the owner's part: a dedicated SSH signing key, registered on GitHub as a signing key, with its public half in `.github/allowed_signers` under the principal `dbabi` and no email. A ruleset on `refs/tags/v*` blocks updates and deletion. Tags are signed on the owner's machine, never in CI, and pushed by name.
- Milestone 6: Contributing's release steps give the sign and verify commands, the check against the key on the owner's GitHub account, and the rotation rule: the old line gets `valid-before`, and SECURITY.md and the release notes announce the change. They also say that `go get`'s integrity rests on the Go checksum database, while the tag signature shows who tagged.
- Milestone 6: `hack/release-check.sh vX.Y.Z` prints PASS or FAIL per line. shellcheck passes on it, and run on v0.2.1 it fails the signature lines. Its lines:
  - the tag is annotated, and `git -c gpg.ssh.allowedSignersFile=.github/allowed_signers tag -v` verifies it;
  - the signing key is also on the owner's GitHub account (`users/dbabi/ssh_signing_keys`), and GitHub's API shows the tag verified;
  - `ci`, CodeQL and fuzz runs succeeded on the tagged commit before the release's `publishedAt`;
  - every header of a file that `hack/results.sh` writes (`lint.txt`, `test.txt`, `coverage.txt`, `fuzz.txt`, `bench.txt`, `bench-summary.txt` and `compare-*.txt`), in `results/`, `results/linux-amd64/` and `results/linux-arm64/`, is dated after the last commit that changed Go code or go.mod. `results/ci/`, `results/quickstart/`, `bench-check-ab.txt`, `quickstart-trial.txt` and `dns64.txt` record runs of their own, so this line skips them;
  - CHANGELOG.md has the version's entry;
  - the `ci`, `fuzz` and `results` workflows are active, since GitHub turns schedules off after 60 days without activity;
  - `go list -m github.com/dbabi/safedial@vX.Y.Z` resolves.
- Milestone 6: CHANGELOG.md has entries for v0.1.0, v0.2.0 and v0.2.1, and an Unreleased entry with every user-visible change since: the Go 1.26.0 floor, the five addresses #28 moved to `metadata` (refused before as `private` or `link-local`, D26), and each change from milestones 4 to 6. A tag needs an entry.
- Milestone 6, if the owner agrees: go.mod retracts v0.1.0 and v0.2.0 with the advisory ID, landing before #53's run.
- v0.3.0 (milestone 6, #36): with the owner's yes, a signed annotated tag with the message `safedial 0.3.0`. Its release notes are its CHANGELOG entry and say only the author has reviewed the code so far.
- v1.0.0 (milestone 8): the same, with the message `safedial 1.0.0`, after milestone 7 closes. Its notes name the reviewers, with their consent, and the benchmark files.

## 14. Docs and tracking

**Built.**
- `docs/STYLE.md` covers every reader page. It names DECISIONS.md, STATUS.md and `docs/design/*.md` as the design record, under its privacy rule, and requires the README's Features to have a Built part and a Designed, not built part (#56).
- `hack/docs-lint.sh` checks the reader pages for planning jargon, evidence outside Testing-and-Gates, private paths and keys, and relative links that don't resolve. DECISIONS.md, STATUS.md and `docs/design/*.md` get its privacy rules only (#56). `TestDocsLintRules` and `TestDocsLintRepo` test it. `TestDocsLintDesign` checks that `docs/design/*.md` gets the privacy rules: in the tree, not yet in `results/`.
- The README's sections come in this order: What is safedial, Status, Why, Quickstart, Features, Architecture, Security model, Roadmap, Contributing, License, Acknowledgements. Features has a Built part and a Designed, not built part (#56).
- `hack/wiki-sync.py` turns `docs/wiki/` into the GitHub wiki, with README.md as Home. `TestWikiSync` runs it on every `go test` (D30), and the `wiki` workflow pushes the result after a merge.
- `hack/mascot.py` draws Pin from small grids with the standard library, and `TestMascotReproducible` checks the committed images (D19).
- Every piece of work is an issue with one `area/*`, one `type/*` and one `priority/*` label, and a milestone whose description starts with `Gate:`. A milestone is done when its gate holds, not when its issues run out. Every issue is on the private board, project 2 (D22).
- Effort estimates live only in docs/design; the README and the wiki's Roadmap carry titles and statuses (#56).
- `hack/wiki-sync.py`'s page order has no Architecture page, since none exists (#56).
- While project 2 is private, Contributing sends outside contributors to the milestones (#56).

**Evidence.** docs-lint was clean at the `results/` run, before `docs/design/` was in its scope (`results/lint.txt`). `TestDocsLintRepo` runs it in every `go test` that finds dash. `TestWikiSync` passed on all four platforms (CI run 46534261922).

**Designed, not built.**
- Milestone 8: the social preview (#5) and the board's auto-add, item-closed and PR-merged workflows (#23), both the owner's.

## 15. Security model

docs/THREAT-MODEL.md is the reader's version. This section is the design view, with the evidence.

**Attacker.** Picks the URL, host name or `host:port` the program dials. May run the name's authoritative DNS server, so answers can change per query, mix families and mix public with internal addresses. May answer HTTP with redirects. The goal: the program never connects to an internal address, a cloud metadata service or the machine itself.

**Trusted.** The Go runtime, the kernel and the machine's routing. The `Resolver`, to return the answers it got: a hostile name server is in scope, a resolver library that lies is not. The Dialer fields the program sets, `Allow` most of all.

### 15.1 What holds

| Threat | Control | Evidence |
|---|---|---|
| A name that answers an internal address | every answer is checked before any dial (§3, §6) | `TestDNSCorpus`: 82 bad answers, 0 connection attempts (`results/test.txt`; CI run 46531555145 on four platforms) |
| An internal literal, or an odd IPv4 spelling | literals are checked without a lookup; other spellings go to the resolver, and its answer is checked | `TestLiteralCorpus`, and `TestIPv4Spellings` against the test DNS server, where no spelling passes as loopback (`results/test.txt`; it calls only `Resolve`, so that nothing connects is code); glibc's answers, checked and refused (CI run 46380339450) |
| Cloud metadata, inside or outside link-local | the metadata list, checked first | the 14 metadata cases of the corpus (`results/test.txt`); `168.63.129.16` (`results/compare-ssrf.txt`) |
| DNS rebinding between the check and the connect | one lookup, and the connection goes to the checked literal | `TestRebinding` (`results/test.txt`) |
| Mixed answers | one bad answer refuses the name | `TestDNSCorpus`, each bad answer next to `8.8.8.8` (`results/test.txt`); `FuzzResolve` (CI run 46527551991) |
| IPv4-mapped, NAT64, 6to4 and Teredo wrapping | mapped refused; NAT64 and 6to4 unwrapped and the IPv4 address checked; Teredo refused | the corpus and `TestNAT64Prefixes` (`results/test.txt`); `FuzzCheck` (`results/fuzz.txt`; CI run 46527551991) |
| The machine's own addresses and their networks | read at each dial; an IPv6 network counts as at least its /64 | `TestOwnAddresses`, `TestRealInterfaces` (`results/test.txt`); CI run 46531555145, Linux only; `TestOwnAddressesPerDial`, one read per `Resolve`: in the tree, not yet in `results/` |
| A redirect to an internal URL | every hop dials through the same Transport | `TestRedirectChecked` (`results/test.txt`) |
| An environment proxy that resolves the name itself | the Transport has no proxy | `TestPlainDial` (`results/test.txt`) |
| TLS hooks inherited from `http.DefaultTransport` | the Transport is built fresh | `TestTransportIgnoresDefaultTransportHooks` (`results/test.txt`) |
| SNI and certificate confusion on a pinned literal | TLS runs on the pinned connection with the URL's name | `TestTLSKeepsHostName` (`results/test.txt`) |
| Many slow or blackholed addresses | one budget, with an even share for each | `TestOrderAndBudget` (`results/test.txt`) |
| Zoned addresses | refused | the 2 zoned corpus cases, `TestLiteralCorpus` (`results/test.txt`) |

### 15.2 What does not hold

Each limit has its workaround where one exists. From milestone 6, THREAT-MODEL.md lists the same limits.
1. **Connections made outside the Dialer:** other clients and Transports, subprocesses such as git, curl and browsers, and cgo network libraries. Route them through the Dialer, or put them behind an egress proxy or a firewall.
2. **`safedial check` run before another fetcher.** The fetcher resolves the name again, which reopens the rebinding gap. Use the library in the fetcher; `check` is for triage.
3. **The host's public address behind NAT or a load balancer,** which no interface holds. Add it with `OwnAddrs`.
4. **Internal networks numbered from public IPv4 or global IPv6 space,** beyond the host's own networks. Add them with `OwnAddrs` (a milestone 6 recipe).
5. **`tcp4` and `tcp6` check only their own family's answers.** Dial `tcp` where a bad answer of either family should refuse the name.
6. **Pooled connections after an interface change** are not checked again. Close idle connections after a change, or turn keep-alives off.
7. **Transport settings that are documented, not prevented:** a `Proxy`, `DialTLS`, `DialTLSContext` or `TLSNextProto` set back on the returned Transport.
8. **HTTP/3:** QUIC does not dial through `DialContext`. Use HTTP/1.1 or HTTP/2 through `Transport()`.
9. **Network-specific NAT64 prefixes that nobody configured or discovered** look like global addresses. Use `DiscoverNAT64` or `NAT64Prefixes`.
10. **`Allow` entries** skip every check. Keep them narrow.
11. **No scheme, port or host allowlists** (D12). Wrap the client.
12. **What the fetched content does** once it arrives.
13. **Review.** So far only its author has reviewed the code and the address lists (milestone 7).

**Known false positives.** Neither lets an address through.
- Go's pure-Go resolver returns `/etc/hosts` IPv4 entries in IPv4-mapped form, so safedial refuses them (D7, read from the Go source; no test pins it until `TestHostsFile` in milestone 5). Until milestone 5 an IPv4 prefix in `Allow` does not match the mapped form, so the workaround is to list both forms in `Allow`, such as `10.0.0.5/32` and `::ffff:10.0.0.5/128` (code; no test until `TestHostsFile` in milestone 5).
- A split-horizon name that answers both internal and public addresses is refused whole.

**Past advisories.** GHSA-j6p4-cq9p-6rm2: `Transport()` cloned `http.DefaultTransport`, so hooks a program had set there let HTTPS connect without the checks. It affects 0.2.0 and earlier and is fixed in 0.2.1 (D21). It is not yet published (#40).

**Reporting.** GitHub private vulnerability reporting (SECURITY.md); a fix starts from a draft advisory (D22). A supported-versions table and a response target come in milestone 6.

### 15.3 Test-model limits

These are limits of what the tests can show, not of the product.
- Every test runs on loopback against the in-process DNS server. Real networks, real cloud metadata services and a real DNS64 network are not measured (§18; the one exception is the owner's optional DNS64 run).
- The test DNS server answers over UDP only, one question at a time, and never truncates, with no TCP and no EDNS. The tests show the resolver's behaviour only for answers that fit that path.
- Until milestone 5, the own-address check sees real global addresses only on Linux in CI, through a dummy interface, and on the test Mac.
- The system resolver runs only in the glibc step on linux/amd64. macOS's reading of IPv4 spellings was seen in v0.2.1's `results/`.
- The benchmarks run on loopback, so they show safedial's own cost, not the cost of a fetch.

## 16. Failure modes

### 16.1 Errors a dial returns

This is the failure-mode table that milestone 6's `TestErrorContract` matches, row by row, with `errors.Is` or `errors.As`.

| Failure | What users see | Recovery |
|---|---|---|
| An answer fails a check, alone or next to good ones | a `*RefusedError` for the first failing answer, with `Host`, `Addr`, `Reason`, and `Inner` and `InnerReason` for a wrapped address; `errors.Is(err, safedial.<Reason>)` matches either reason; no connection attempt | none for a hostile name; for an intended internal service, its narrowest prefix in `Allow` |
| The lookup fails or times out, also when the budget ends during it | the resolver's own error, as it comes (`*net.DNSError` from `net.Resolver`) | retry, or fix DNS |
| No address of the network's family | an error that wraps `ErrNoAddress`: `safedial: no address for <host>` | dial `tcp`, or the other family |
| A network other than the six | an error that wraps `ErrNetwork` | `tcp`, `tcp4`, `tcp6`, `udp`, `udp4` or `udp6` |
| A missing or bad port | a missing port: `net.SplitHostPort`'s `*net.AddrError`; a bad one: today `safedial: dial <address>: bad port`, from milestone 6 an exported sentinel | fix the address |
| The own-address source fails | every dial fails with `safedial: own addresses: <err>`, which wraps the source's error, with or without `Allow` (D24); from milestone 6 also an exported sentinel | fix or replace `OwnAddrs` |
| Every checked address fails to connect | a `*DialError` with `Host`, every checked address in `Addrs`, in dial order, and `Err`, the last attempt's error (`ECONNREFUSED`; on Windows `WSAECONNREFUSED`, 10061) | check the upstream |
| The budget runs out during the attempts | a `*DialError` that wraps `context.DeadlineExceeded`, at about `Budget` (10 s by default); a caller's earlier deadline ends it the same way | raise `Budget`; a blackholed address costs only its share |

### 16.2 Behaviour that looks like a failure

| Situation | What users see | What to do |
|---|---|---|
| An `/etc/hosts` IPv4 entry, with Go's pure-Go resolver | a `*RefusedError`, `ipv4-mapped` | put its `::ffff:a.b.c.d/128` form in `Allow`, beside the IPv4 prefix; from milestone 5 the IPv4 prefix alone works |
| A split-horizon name | the whole name refused | put the internal prefix in `Allow`, if that service is intended |
| A network that needs an HTTP proxy | `Transport()` ignores `HTTP_PROXY` and `HTTPS_PROXY` and connects directly | an egress proxy that checks targets itself; a `Proxy` set back gets only the proxy's address checked (D11) |
| Settings a program set on `http.DefaultTransport` | not carried over (D21) | set them on the returned Transport, but never `DialTLS`, `DialTLSContext`, `TLSNextProto` or `Proxy` |
| An IPv6-only network whose own NAT64 prefix nobody configured | its wrapped addresses pass as global addresses | `DiscoverNAT64` at start, or `NAT64Prefixes` |
| `DiscoverNAT64` on a network with no DNS64 | no prefixes, no error | nothing |
| An HTTP/3 client | not covered | HTTP/1.1 or HTTP/2 through `Transport()` |
| Go 1.26.0 with `GOTOOLCHAIN=local` and `@latest` | go refuses the module: v0.2.1 asks for go 1.26.11 | Go 1.26.11 or later, or the default `GOTOOLCHAIN`, until v0.3.0 (D28) |

### 16.3 Command, tests and CI

| Failure | What users see | Recovery |
|---|---|---|
| `safedial check`: a target is refused | exit 1 and `verdict: refused` | none: that is the answer |
| `safedial check`: a usage or lookup error | exit 2, which wins over 1; usage on stderr, `error:` under the target | fix the arguments, or DNS |
| `safedial check -network` with a bad value | exit 2, today after the lookup, from milestone 6 before it | one of the six networks |
| All ten test ports busy | `dnstest: no free udp port in the test range, 127.0.0.1:18130-18139` | free a port; three runs fit at once (D35; by hand) |
| The nightly fuzz finds a crash | the job fails and uploads `crasher-<target>` | commit the input to the package's `testdata/fuzz/<target>/` with the fix |
| A `results` leg fails | it uploads `crasher-linux-<arch>`, with every `testdata/fuzz/` directory | the same (D34) |
| The comparison drifts | the compare step fails, and `diff` prints the row | rewrite `results/compare-ssrf.txt` in the same pull request, with the reason |
| A cited CI log expires | the citation has nothing behind it | from #56's pull request on, `results/ci/<run-id>.txt` keeps the lines, and a `hack/` test fails on a citation with no file |
| GitHub turns schedules off after 60 days without activity (D25) | the nightly fuzz and the weekly runs stop, with no failure | `hack/release-check.sh` checks that the workflows are active (milestone 6) |
| No wiki repository yet | the `wiki` workflow prints a notice and skips | save a first page in the web UI |
| A live IANA registry differs from `testdata/iana/` (milestone 4) | the weekly job fails | update the copy, the tables, Checks.md's sources and a corpus case, with a DECISIONS entry |

## 17. Build order and gates

Each milestone's gate must pass before the next milestone starts. Tests and runs check each gate. Each run and throwaway edit a gate names is recorded in Testing-and-Gates, with its log under `results/`. The GitHub milestones carry the same gates; each description starts with `Gate:`. Each milestone below lists its open issues; "(owner)" marks one that only the owner can do. PLAN.md has the Needs you items and the kill test.

| Milestone | State | Release | Effort |
|---|---|---|---|
| 1. Checks and pinned dialing | done | v0.1.0, 2026-11-30 | done |
| 2. Command-line tool | done | v0.2.0, 2026-11-30 | done |
| 3. Repository in the agentbox style | open | none | about 1.5 engineer-days, plus about 30 minutes of the owner's review |
| 4. Address lists checked against the registries | open | none | about 3 engineer-days |
| 5. Hardening and evidence on every platform | open | none | about 5 engineer-days, plus about 10 minutes of the owner's time (#40) |
| 6. API frozen for v1 | open | v0.3.0, the v1 candidate | about 5 engineer-days, plus about 1 hour of the owner's time |
| 7. Independent review and user trial | open | none | about 2 engineer-days, plus 1 to 2 days of an outside reviewer and about 1 hour of the owner's time |
| 8. Benchmark and first release | open | v1.0.0 | about 2 engineer-days, plus about 30 minutes of the owner's time |

From milestone 3 to v1.0.0: about 18.5 engineer-days, about 3 hours of the owner's time, and 1 to 2 days of an outside reviewer. The reviewer, not the build, sets the calendar, so there are no dates.

In the gates below, "ARCHITECTURE's failure-mode table" is §16.1, and "ARCHITECTURE's security section" is §15.2 with its known false positives.

### 17.1 Checks and pinned dialing (done)

**Gate:** TestCheckCorpus matches every case in testdata/corpus.json; TestDNSCorpus refuses all 77 bad DNS answers, alone and next to a good answer, with 0 connection attempts; the rebinding, redirect, TLS/SNI, own-address, budget and order tests pass under -race on Linux amd64 and arm64; FuzzCheck, FuzzResolve and FuzzParseQuery find nothing; hack/results.sh writes results/; released as v0.1.0. (77 was the count at v0.1.0; the corpus has 82 bad answers today.) **Passed.**

**Effort:** done: released as v0.1.0 on 2026-11-30.

### 17.2 Command-line tool (done)

**Gate:** go test ./cmd/safedial passes against the in-process DNS server; safedial check prints each answer and its verdict and never connects; it exits 0 when every target is allowed, 1 when any is refused and 2 on a usage or lookup error; released as v0.2.0. **Passed,** with "never connects" by code: no test counts the command's connections.

**Effort:** done: released as v0.2.0 on 2026-11-30.

### 17.3 Repository in the agentbox style

**Gate:** hack/docs-lint.sh passes in the lint job and applies its privacy rules to `docs/design/*.md`; docs/design/ARCHITECTURE.md has numbered sections from 0. Principles to Out of scope for v1, and docs/design/PLAN.md has What we're building, Defaults, Where we are, Milestones, Needs you and Kill test; Testing-and-Gates has a claims table that maps each claim of speed, safety or ease in README.md and STATUS.md to a results/ file or to 'not yet measured', and docs/design/ cites the same way inline; every CI run Testing-and-Gates cites has `results/ci/<run-id>.txt`, and a hack test fails when one is missing; `grep '^## ' README.md` prints What is safedial, Status, Why, Quickstart, Features, Architecture, Security model, Roadmap, Contributing, License and Acknowledgements in that order, Features has a Built part and a Designed, not built part, and docs/STYLE.md requires that shape; the main ruleset requires test, lint and squash merge; the wiki mirrors docs/wiki/ and TestWikiSync runs on every pull request; Dependabot alerts are on and CodeQL covers actions, go and python; every open issue has one `area/*`, one `type/*` and one `priority/*` label, a milestone and a Status on project 2, and every milestone description starts with 'Gate:'. The social preview (#5) and the board's auto-add (#23) moved to milestone 8. **In progress:** #56's pull request.

**Effort:** about 1.5 engineer-days (#56's pull request and the `results/ci/` excerpts), plus about 30 minutes of the owner's review.

**Issues:**
- #56 docs: design docs and milestones to v1, the agentbox way.
- #57 ci: keep every CI run that Testing-and-Gates cites under results/ci/. It lands in #56's pull request, before 2027-02-28, when GitHub starts deleting the oldest cited logs.

### 17.4 Address lists checked against the registries

**Gate:** TestRegistries checks pinned copies of the IANA IPv4 and IPv6 special-purpose registries: every block that is not globally reachable is refused at its first and last address, and every globally reachable block is allowed or is a named exception whose reason is in check.go and Checks.md; deleting 198.18.0.0/15 from table4 or 3fff::/20 from table6 makes it fail; a weekly CI job fails when the live registries differ from the pinned copies, shown by a run against an edited copy. TestChecksSources fails unless Checks.md cites a source for every table4, table6 and metadata entry. #39 is decided in DECISIONS, and `safedial check 2001:3::1 2001:4:112::1 192.31.196.1 192.52.193.1` prints that decision. compare/ runs every corpus case through code.dny.dev/ssrf and the standard library's netip predicates, each summary counts the 106 cases it compares, and on every unit leg CI fails when one verdict in any `results/compare-*.txt` changes. TestCheckCorpus and TestDNSCorpus pass: every bad DNS answer refused, 0 connection attempts. Each run and throwaway edit is in Testing-and-Gates. **Open.**

**Effort:** about 3 engineer-days.

**Issues:**
- #58 check: test every IANA special-purpose registry entry against Check.
- #59 check: cite a source for every range and metadata address.
- #39 check: 2001::/23 refuses AS112-v6 and AMT, whose IPv4 counterparts pass.
- #4 corpus: run the corpus through the standard library's address predicates.
- #55 ci: diff each results/ file that #4's corpus runners write.

### 17.5 Hardening and evidence on every platform

**Gate:** TestAttacks sends 100 or more attack cases through Transport() with 0 connection attempts to a refused address and logs its count, and a throwaway edit that drops whole-name refusal fails it; a UDP dial of a name with one bad answer is refused before any socket opens; 64 goroutines sharing one Dialer and one Transport show 0 races and 0 wrong verdicts under -race; the inner net.Dialer's Control and Timeout apply to each attempt; an IPv4 Allow prefix matches its IPv4-mapped form, and on Linux TestHostsFile allows a public /etc/hosts entry under Go's and glibc's resolvers once Allow lists it and refuses a 127.0.0.1 entry under both; on both Linux legs every package's tests pass in a network namespace with only loopback, where a throwaway public-name lookup fails; TestRealInterfaces refuses a global IPv4 and IPv6 address and a neighbour of each on Linux, macOS and Windows; go vet and go build pass for darwin/amd64, windows/arm64, linux/386, freebsd/amd64 and android/arm64; the quickstart workflow passes on main on all four legs, fails against v0.2.1 on its Go 1.26.0 legs and fails on a throwaway README edit; the connection benchmarks stay under their cap in a plain go test -bench run (#51); each fuzz job prints its summary line, and the last nightly run on this milestone's final code commit has 0 crashers; GHSA-j6p4-cq9p-6rm2 is published. Each run and throwaway edit is in Testing-and-Gates. **Open.**

**Effort:** about 5 engineer-days, plus about 10 minutes of the owner's time (#40).

**Issues:**
- #60 dial: an attack list through Transport().
- #61 dial: test UDP dials, concurrent use and the inner Dialer's settings.
- #62 dial: let Allow match /etc/hosts answers, and pin the mapped false positive.
- #63 ci: run every package's tests in a loopback-only network namespace.
- #64 ci: TestRealInterfaces gets global addresses on macOS and Windows.
- #65 ci: build and vet on five more platforms.
- #66 ci: run the README Quickstart on clean machines and time it.
- #67 ci: a fuzz summary per target, and a fresh committed corpus.
- #51 dial: BenchmarkDial and BenchmarkHTTPGet open connections with no cap of their own.
- #40 Publish the security advisory GHSA-j6p4-cq9p-6rm2 (owner).

### 17.6 API frozen for v1

**Gate:** docs/wiki/Compatibility.md states what v1 freezes (the exported API, Reason numbers and names, error sentinels and types, the CLI's flags, exit codes and JSON fields, corpus keys), how list changes ship, the Go rule, the platform tiers and the deprecation rule, and SECURITY.md has a supported-versions table and a response target; TestAPI compares the exported API and every Reason with testdata/api.txt, and throwaway branches that remove Dialer.Budget, change Check's signature or swap two Reasons each fail go test; TestErrorContract matches every row of ARCHITECTURE's failure-mode table with errors.Is or errors.As, and (&safedial.DialError{}).Error() does not panic; `safedial check -network bogus example.com` exits 2 with 0 queries to the test DNS server, a golden file pins the -json output, and a repeated answer prints once; CHANGELOG.md has an entry for every tag; THREAT-MODEL.md states every limit in ARCHITECTURE's security section; 5 or more recipe Example functions pass in go test; hack/release-check.sh fails v0.2.1 on its signature lines; the files hack/results.sh writes in results/, results/linux-amd64/ and results/linux-arm64/ come from one commit after the last change to Go code or go.mod (#53); with the owner's yes, v0.3.0 is a signed annotated tag and hack/release-check.sh v0.3.0 prints PASS on every line; the quickstart workflow passes against @latest = v0.3.0 on all four legs. Each run and throwaway edit is in Testing-and-Gates. **Open.**

**Effort:** about 5 engineer-days, plus about 1 hour of the owner's time (the support promise, the signing key, the tag ruleset and the v0.3.0 tag).

**Issues:**
- #68 docs: v1 compatibility, support and deprecation policy.
- #69 api: pin the exported API and every Reason with a standard-library test.
- #70 dial: settle the v1 error contract.
- #71 cli: freeze the command's flags, exit codes and JSON.
- #72 docs: CHANGELOG.md for every release.
- #73 docs: the threat model states every known limit.
- #74 docs: recipes for common uses, as Example tests.
- #75 release: hack/release-check.sh checks a tag before and after release.
- #76 release: sign tags with the owner's SSH key, and protect v* tags (owner).
- #53 ci: rerun results/ on macOS and Linux for v0.3.0.
- #36 release: v0.3.0, the v1 candidate (owner).

### 17.7 Independent review and user trial

**Gate:** Someone other than the author reviews v0.3.0 or later and records, in #27 and the dial-path review issue, the commit, what was checked and each finding: the address lists against the IANA registries and the providers' docs, using Checks.md's sources table; dial.go, own.go, nat64.go, errors.go, Transport(), the CLI's resolve path and docs/THREAT-MODEL.md against the attack list; each finding has its own issue, or a private advisory first if it lets an address through, and is fixed with a test or corpus case that fails on the old code, or answered in DECISIONS; `grep -rniE -e 'only its autho[r]' -e 'autho[r] is the only' README.md SECURITY.md docs/` prints nothing, and README and SECURITY.md say who reviewed which version, naming reviewers only with consent; TestCheckCorpus, TestDNSCorpus, TestRegistries, TestAttacks and TestAPI pass after the fixes; results/quickstart-trial.txt shows 3 Go developers new to safedial following the README against v0.3.0 or later on their own machines, at least 2 reaching the first refusal within 5 minutes, with no names recorded; PLAN.md's Kill test records the first outside signal and the trial and review outcomes, each with its date, and the owner's decision to continue; Testing-and-Gates links the review records. **Open.**

The bracket in each grep pattern keeps the pattern from matching the line that quotes it, here and in PLAN.md.

**Effort:** about 2 engineer-days for the review packet and the fixes, plus 1 to 2 days of an outside reviewer and about 1 hour of the owner's time. The reviewer sets the elapsed time.

**Issues:**
- #27 check: independent review of the address lists (owner).
- #77 review: outside review of the dial path, Transport() and the threat model (owner).
- #78 plan: user trial of the Quickstart, and the kill-test call (owner).

### 17.8 Benchmark and first release

**Gate:** The quickstart workflow passes against @latest = v1.0.0 on all four legs, and each leg reaches the refusal line within 120 s from empty caches (results/quickstart/). The benchmarks are measured at the release commit on Linux amd64 and arm64: at least 10 interleaved rounds of each benchmark beside its baseline, with median and min-max, in `results/linux-*/bench-summary.txt`; a new loopback connection adds at most 100 µs at the median over net.Dialer, and a reused keep-alive request's median lies within net/http's min-max. The files hack/results.sh writes in results/, results/linux-amd64/ and results/linux-arm64/ come from the release commit, and results/ci/ holds that commit's ci unit legs on all four platforms and its fuzz run, so no claim rests on a CI run ID alone. The outside review is done: milestone 7 is closed, and `git diff <reviewed commit> v1.0.0 -- '*.go' ':!*_test.go'` is empty or its reviewer reviewed that diff too. The release is signed: v1.0.0 is an annotated tag that `git -c gpg.ssh.allowedSignersFile=.github/allowed_signers tag -v v1.0.0` verifies and GitHub shows as verified, hack/release-check.sh v1.0.0 prints PASS on every line (among them: ci, CodeQL and fuzz passed on the commit before the release was published), and `go list -m github.com/dbabi/safedial@latest` prints v1.0.0. The social preview is set (usesCustomOpenGraphImage is true), and the next new issue reaches project 2 on its own. **Open.**

**Effort:** about 2 engineer-days, plus about 30 minutes of the owner's time (#5, #23 and the v1.0.0 tag).

**Issues:**
- #79 bench: the v1 benchmark set, interleaved, with spread.
- #80 results: v1.0.0 evidence on macOS and Linux, with the CI and fuzz logs kept.
- #81 release: v1.0.0 (owner).
- #5 Upload the social preview image (owner).
- #23 board: turn on project 2's auto-add, item-closed and PR-merged workflows (owner).

### 17.9 Why this order

The work is ordered by how much rework a bad answer would cause.
- Milestones 1 and 2 are closed. The command is milestone 2 because it shipped while the repository milestone was still open.
- Milestone 3 closes with #56's pull request. The `results/ci/` excerpts land in it, so every claim points under `results/` before the cited CI logs start to expire, from about 2027-02-28.
- Milestone 4: the address lists are the core safety property and depend on nothing else. Machine checks against the pinned registries, and a sources table, make the outside review cheaper.
- Milestone 5 comes before the freeze, because what it finds can still change the API: `Allow` and `/etc/hosts` answers, UDP, the attack list, and real interface data on macOS and Windows. It also builds the quickstart job that v0.3.0's gate runs.
- Milestone 6 freezes the API, the error and command contracts and the compatibility promise. It ends with v0.3.0, the signed v1 candidate, so signing is tried on a v0 tag first, and Go 1.26.0 can install `@latest` from then on.
- Milestone 7 reviews and user-tests that candidate; the trial needs v0.3.0, the first tag that installs on Go 1.26.0. Until v1.0.0, a finding may still change the API: `testdata/api.txt` changes with it, and a DECISIONS entry says why. Reviewers are asked now, so the wait overlaps milestones 4 to 6.
- Milestone 8 only measures, signs and ships. The benchmark set sits here because CI run 46542884949 already shows +36 µs per new connection on amd64 and +17 µs on arm64, so speed need not gate the freeze. The kill test's speed clause still checks #53's v0.3.0 run.
- The owner-only clicks (#5, #23) sit in milestone 8, so no engineering milestone waits on the web UI.

PLAN.md's kill test can stop or redirect the work at milestone 7 (ease and safety), at any results run from v0.3.0 on (speed), and six weeks after v0.3.0 (adoption).

## 18. Out of scope for v1 (decided)

D36 records the items below that cite no other decision, and this document's place as the design record (#56).

- **Scheme, port and host allowlists** (D12). URL policy stays with the caller; a milestone 6 recipe shows how to add it around the client.
- **HTTP/3 and QUIC:** they do not dial through `DialContext`.
- **Happy Eyeballs or parallel dialing.** Addresses are tried in the resolver's order within one budget (D4).
- **A `Deny` field and a `denied` reason.** An `OwnAddrs` recipe (milestone 6) refuses an organization's internal prefixes today, and adding `Deny` later is a compatible minor release. The README lists it under Designed, not built.
- **`CachedInterfacePrefixes` (#35).** `Dialer.OwnAddrs` already takes a cached source, and the helper is additive. #35 is closed as not planned for v1, and the README lists it under Designed, not built; the kill test's speed clause reopens it.
- **A metadata list per address family** (D27): it only saves time, and it waits for a caller.
- **Prebuilt binaries of the command, checksums, SBOMs and provenance attestations,** and the write-capable release workflow they need. v1 ships through `go get`, `go install` and the Go checksum database.
- **More libraries in `compare/`** than `code.dny.dev/ssrf` and the standard library's predicates. safeurl stays compared from its source (D17).
- **Measurements that leave the machine:** real-world false-positive rates, and metadata refusal on real cloud instances. The one exception is the by-hand DNS64 run, if the owner approves it.
- **Running the tests on Android, iOS or the BSDs** (tier 2 is build and vet only), and a mutation-testing score.
- **Preventing a proxy, TLS hooks or `TLSNextProto`** that a program sets back on the returned Transport: documented, not prevented (D11, D21).
- **Checking pooled connections again when interface addresses change:** stated as a limit (§15.2).
- **A VM or sandbox for the tests** (D14), and ports to other languages.
