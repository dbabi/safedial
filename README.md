<p align="center"><img src="mascot/banner.png" alt="safedial banner with Pin, the pixel-art mascot" width="640"></p>

<p align="center">
  <a href="https://github.com/dbabi/safedial/actions/workflows/ci.yml"><img src="https://github.com/dbabi/safedial/actions/workflows/ci.yml/badge.svg?branch=main" alt="CI"></a>
  <a href="https://github.com/dbabi/safedial/actions/workflows/fuzz.yml"><img src="https://github.com/dbabi/safedial/actions/workflows/fuzz.yml/badge.svg" alt="Fuzz"></a>
  <a href="https://github.com/dbabi/safedial/security/code-scanning"><img src="https://github.com/dbabi/safedial/actions/workflows/github-code-scanning/codeql/badge.svg" alt="CodeQL"></a>
  <a href="https://pkg.go.dev/github.com/dbabi/safedial"><img src="https://pkg.go.dev/badge/github.com/dbabi/safedial.svg" alt="Go Reference"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/dbabi/safedial" alt="License: Apache-2.0"></a>
  <a href="go.mod"><img src="https://img.shields.io/github/go-mod/go-version/dbabi/safedial" alt="Go version"></a>
  <a href="docs/wiki/Roadmap.md"><img src="https://img.shields.io/badge/status-v0-orange" alt="Status: v0"></a>
</p>

# safedial

SSRF-safe, rebinding-safe dialing for Go: resolve once, check every answer, dial exactly the checked addresses.

> [!WARNING]
> **v0.** Only its author has reviewed it. It is tested in CI on Linux, macOS and Windows, but nobody runs it in production yet.

[Getting started][gs] · [Checks][checks] · [Threat model][tm] · [Prior art][prior] · [Testing and Gates][tg] · [Roadmap][road] · [Wiki][wiki]

## What is safedial

safedial is a Go package for code that fetches URLs other people give it: webhooks, link previews, importers and AI agents' fetch tools.
It stops those fetches from reaching your internal network, the cloud metadata service or the machine itself.

A `safedial.Dialer` resolves the name once and checks every answer.
If any answer is internal, it refuses the whole name and connects to nothing.
Otherwise it connects to exactly the addresses it checked, so a second DNS answer can't change the target.
TLS, SNI and the `Host` header still use the name from the URL.
Each of these behaviours has a test in the [test log](results/test.txt).

safedial guards only the connections that go through its `Dialer`.
Another HTTP client, a subprocess such as `curl` or `git`, or a headless browser needs a guard of its own.

## Status

Raw logs are in [`results/`](results).
[Testing and Gates][tg] summarizes them and lists the test behind each claim below.

**Works today:**

- A drop-in `http.Transport`, and a `DialContext` with `net.Dialer`'s signature for anything else that dials ([test log](results/test.txt)).
- Refusal of private, loopback, link-local, metadata, CGNAT, reserved, NAT64-wrapped, 6to4-wrapped and IPv4-mapped addresses, and of the machine's own addresses ([test log](results/test.txt)). [Checks][checks] lists every range.
- One typed reason per refusal, matched with `errors.Is` ([test log](results/test.txt)).
- `safedial check <url>`, a command that prints each answer's verdict ([test log](results/test.txt)).
- Linux (amd64, arm64), macOS (arm64) and Windows (amd64), where CI runs the tests ([CI runs](docs/wiki/Testing-and-Gates.md#results)).

**Not yet:**

- Only its author has reviewed it.
- No compatibility promise yet: the API may change before v1.0.0.
- Release tags are not signed yet.
- No scheme, port or host allowlists. Add them around your `http.Client`.
- HTTP/3 is not covered: QUIC does not dial through `DialContext`.

## Why

A filter that checks a URL and then lets the HTTP client resolve the name again has a gap.
The name can answer a public address to the check and `169.254.169.254` to the client.
safedial closes that gap by dialing the IP literal it checked.
The rebinding test in the [test log](results/test.txt) shows a check-then-dial client dialing the second answer.

It also refuses addresses that a fixed list of ranges misses:

- `168.63.129.16`, Azure's WireServer, which sits in public address space ([comparison log](results/compare-ssrf.txt)).
- `64:ff9b::a9fe:a9fe`, the metadata service reached through NAT64. A list that allows NAT64 lets it through. A list that refuses NAT64 also refuses `64:ff9b::808:808`, which is how an IPv6-only network reaches `8.8.8.8` ([comparison log](results/compare-ssrf.txt)).
- The machine's own public address, when one of its interfaces holds it. It reaches services that listen on `0.0.0.0` ([test log](results/test.txt)).
- Neighbours in the machine's own IPv6 /64 ([test log](results/test.txt)).

Other Go libraries, such as `code.dny.dev/ssrf`, check each address just before it connects, so they are rebinding-safe too.
With mixed answers they skip the bad address and connect to the next one; safedial refuses the name.
Both points are read from their source and not yet measured.
Egress proxies check from outside the process.
[Prior art][prior] compares them with safedial.

## Quickstart

You need Go 1.21 or later.
v0.2.1, the latest release, asks for Go 1.26.11.
With the default `GOTOOLCHAIN=auto`, the `go` command downloads it for you, as [Go's toolchain docs](https://go.dev/doc/toolchain) describe.
No test here tries that yet.
If `go env GOTOOLCHAIN` prints `local`, install Go 1.26.11 or later, or put `GOTOOLCHAIN=auto` before each `go` command.
In an existing module, `go get` also raises the module's `go` line to 1.26.11.
From v0.3.0, Go 1.26.0 is enough: that is the `go` line on `main`, which the Go version badge shows.
The goal is a first refusal within 5 minutes on a machine with Go installed. That time is not yet measured.

Make a module and add safedial:

```sh
mkdir try-safedial
cd try-safedial
go mod init example.com/try
go get github.com/dbabi/safedial@latest
```

Save this as `main.go`:

```go
package main

import (
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/dbabi/safedial"
)

func main() {
	d := &safedial.Dialer{}
	client := &http.Client{Transport: d.Transport(), Timeout: 10 * time.Second}

	_, err := client.Get("http://169.254.169.254/latest/meta-data/")
	var refused *safedial.RefusedError
	if errors.As(err, &refused) {
		fmt.Println(refused)
	}
	fmt.Println(errors.Is(err, safedial.Metadata))
}
```

Run it:

```sh
go run .
```

It prints:

```text
safedial: refused 169.254.169.254 is metadata
true
```

`169.254.169.254` is the cloud metadata service, so the request fails with a refusal.

Now try the command. It prints each answer's verdict, and exits with status 1 when any target is refused.
`go install` puts `safedial` in `$(go env GOPATH)/bin`, or in `GOBIN` if you set it.
That directory must be on your `PATH`.
In a POSIX shell, `export PATH="$PATH:$(go env GOPATH)/bin"` adds the default directory.

```sh
go install github.com/dbabi/safedial/cmd/safedial@latest
safedial check http://169.254.169.254/ 64:ff9b::a9fe:a9fe 8.8.8.8
```

```text
http://169.254.169.254/ (169.254.169.254)
  169.254.169.254                          refused: metadata
  verdict: refused
64:ff9b::a9fe:a9fe
  64:ff9b::a9fe:a9fe                       refused: nat64 of 169.254.169.254 (metadata)
  verdict: refused
8.8.8.8
  8.8.8.8                                  allowed
  verdict: allowed
```

`safedial version` prints the version you installed, such as `safedial v0.2.1`.

For anything that takes a dial function, use `d.DialContext`.
To check addresses without dialing, use `d.Resolve` or `safedial.Check`.
[Getting started][gs] covers the options.

## Features

### Built

Each of these has a test in the [test log](results/test.txt), unless it says otherwise.

- **Pinned dialing.** One lookup per dial. The connection goes to the checked IP literal, never to the name.
- **Whole-name refusal.** One bad answer refuses the name, even next to good ones.
- **NAT64 and 6to4 unwrapping.** The IPv4 address inside is checked, and NAT64-wrapped public addresses are allowed. `DiscoverNAT64` finds the network's own NAT64 prefixes (RFC 7050). Neither is measured on a real IPv6-only network yet.
- **Own-address checks.** The machine's interface addresses are refused, and so are the other addresses in their networks. An IPv6 network counts as at least its /64. An address the machine gets through NAT or a load balancer is on no interface, so it is not refused.
- **The Transport.** TLS, SNI and the `Host` header use the URL's name, and every redirect dials through the same checks. It uses no proxy, and it inherits no hooks from `http.DefaultTransport`.
- **One budget.** Resolution and every attempt share one deadline, 10 seconds by default. Each address gets an even share of what is left. The test checks the shares under a short budget. The 10-second default and the share that resolution takes are code; no test checks them.
- **Typed reasons.** `errors.Is(err, safedial.Loopback)` works, and a wrapped address also matches its inner reason.
- **`safedial check`.** It resolves each target once, prints every answer's verdict as text or JSON, and exits 0, 1 or 2. It has no connect step, but no test counts its connections yet.
- **No dependencies.** Standard library only: [`go.mod`](go.mod) has no `require` line.

### Designed, not built

- **`Allow` for `/etc/hosts` answers.** Go's resolver can return an `/etc/hosts` entry in IPv4-mapped form, which safedial refuses. An IPv4 prefix in `Dialer.Allow` will match that form too. Until then, list both forms in `Dialer.Allow`, such as `10.0.0.5/32` and `::ffff:10.0.0.5/128`. No test shows the mapped answer yet.
- **A compatibility promise for v1.** A page that says what v1 freezes and how changes to the address lists ship. It covers the API, every reason, the errors, and the command's flags, exit codes and JSON.
- **Signed releases.** Release tags signed with the maintainer's SSH key, and the steps to verify them.
- **A cached interface list, after v1** ([#35](https://github.com/dbabi/safedial/issues/35)). `Dialer.OwnAddrs` already takes any function, so a cache can come later without breaking callers.
- **A `Deny` list, after v1.** Prefixes to refuse beyond the built-in checks, such as an organization's internal ranges.

## Architecture

```text
your code
  └─ http.Client
       └─ safedial Transport    TLS, SNI and Host use the URL's name; no proxy
            └─ Dialer.DialContext("tcp", "name:443")
                 1. resolve the name once            (net.Resolver, or yours)
                 2. check every answer               ranges, metadata, wrapped IPv4, own addresses
                 3. any answer refused  ──────────►  *RefusedError, no connection
                 4. dial each checked IP literal     in order, within one budget (net.Dialer)
```

The trust boundary is the resolver's answer. Everything after it uses only the addresses that passed.
`Dialer.Resolve` and `safedial check` stop after step 3.
[docs/design/ARCHITECTURE.md](docs/design/ARCHITECTURE.md) describes each component and its interfaces, and the decisions behind them with their evidence.

## Security model

| Threat | Defence |
|---|---|
| A name that resolves to an internal address | Every answer is checked before any connection. |
| DNS rebinding between the check and the connect | One lookup; the connection goes to the checked IP literal. |
| Metadata, internal or own addresses wrapped in NAT64, 6to4 or IPv4-mapped form | The IPv4 address inside is checked; mapped addresses are refused. |
| A redirect to an internal URL | Every hop dials through the same Transport. |
| An environment proxy that resolves the name itself | The Transport uses no proxy. |

Each defence has a test in the [test log](results/test.txt).
The limits above still apply: connections that skip the `Dialer`, URL policy and HTTP/3. Two more things are out of scope.
`Dialer.Allow` entries skip every check.
Addresses under a network's own NAT64 prefix look like public IPv6 addresses.
They pass unless `Dialer.NAT64Prefixes` lists the prefix or `DiscoverNAT64` finds it.
The full table, and what is out of scope, are in [docs/THREAT-MODEL.md](docs/THREAT-MODEL.md).
Report security problems privately, as [SECURITY.md](SECURITY.md) says.

## Roadmap

Milestones in order. Each milestone's gate must pass before the next one starts.

1. **Checks and pinned dialing — done.** Released as v0.1.0.
2. **Command-line tool — done.** Released as v0.2.0.
3. **Repository in the agentbox style — in progress.** The design docs, the docs standard, the wiki and the issue tracking, laid out as in [agentbox](https://github.com/dbabi/agentbox), where safedial's checks come from.
4. **Address lists checked against the registries — next.** Tests check every range against the IANA special-purpose registries, and each range cites its source.
5. **Hardening and evidence on every platform — planned.** An attack list through the Transport, tests with no route off the machine, more platforms, and this Quickstart timed on clean machines.
6. **API frozen for v1 — planned.** The compatibility promise, the error and command contracts, a changelog, and v0.3.0, the v1 candidate.
7. **Independent review and user trial — planned.** Someone other than the author reviews v0.3.0, and Go developers new to safedial try this Quickstart.
8. **Benchmark and first release — planned.** Benchmarks at the release commit, and v1.0.0, signed.

Each gate is in its milestone's description on [GitHub](https://github.com/dbabi/safedial/milestones?state=all).
The plan behind them is in [docs/design/PLAN.md](docs/design/PLAN.md).

## Contributing

Every change starts with an issue and goes through a pull request. The `test` and `lint` checks must pass.
The steps are in [Contributing](docs/wiki/Contributing.md).
Open work is listed by [milestone](https://github.com/dbabi/safedial/milestones), and each issue says when it is done.
New corpus cases are welcome: an address and the verdict you expect, in `testdata/corpus.json` ([Corpus](docs/wiki/Corpus.md) gives the format).
Security problems go to [SECURITY.md](SECURITY.md), not to an issue.

## License

Apache-2.0. See [LICENSE](LICENSE) and [NOTICE](NOTICE).

## Acknowledgements

The checks and the dial loop come from [agentbox](https://github.com/dbabi/agentbox)'s pinned dialing.
The range lists follow the IANA IPv4 and IPv6 special-purpose address registries.
`code.dny.dev/ssrf` and `doyensec/safeurl` showed the problem space.

[gs]: docs/wiki/Getting-Started.md
[checks]: docs/wiki/Checks.md
[tm]: docs/THREAT-MODEL.md
[prior]: docs/wiki/Prior-Art.md
[tg]: docs/wiki/Testing-and-Gates.md
[road]: docs/wiki/Roadmap.md
[wiki]: https://github.com/dbabi/safedial/wiki
