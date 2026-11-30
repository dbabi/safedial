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

[Getting started][gs] · [Checks][checks] · [Threat model][tm] · [Prior art][prior] · [Roadmap][road] · [Wiki][wiki]

## What is safedial

safedial is a Go package for code that fetches URLs other people give it: webhooks, link previews, importers, agents that browse.
It stops those fetches from reaching your internal network, the cloud metadata service or the machine itself.

A `safedial.Dialer` resolves the name once and checks every answer.
If any answer is internal, it refuses the whole name and connects to nothing.
Otherwise it connects to exactly the addresses it checked, so a second DNS answer can't change the target.
TLS, SNI and the `Host` header still use the name from the URL.

## Status

**Works today:**

- A drop-in `http.Transport` and a `DialContext` with `net.Dialer`'s signature.
- Refusal of private, loopback, link-local, metadata, CGNAT, reserved, NAT64-wrapped, 6to4-wrapped and IPv4-mapped addresses, and of the host's own addresses.
- One typed reason per refusal, matched with `errors.Is`.
- Tests against an in-process DNS server that serves a 108-address corpus, plus fuzz targets and benchmarks.
- `safedial check <url>`, a command that prints each answer's verdict without connecting.

**Not yet:**

- Only its author has reviewed it.
- No scheme, port or host allowlists. Add them around your `http.Client`.
- HTTP/3 is not covered: QUIC does not dial through `DialContext`.

## Why

A filter that checks a URL and then lets the HTTP client resolve the name again has a gap.
The name can answer a public address to the check and `169.254.169.254` to the client.
safedial closes that gap by dialing the IP literal it checked.

It also refuses what simple range lists let through:

- `64:ff9b::a9fe:a9fe`, the metadata service reached through NAT64.
- `168.63.129.16`, Azure's WireServer, which sits in public address space.
- The machine's own public address, which reaches services that listen on `0.0.0.0`.
- Neighbours in the machine's own IPv6 /64.

[Prior art][prior] compares safedial with `code.dny.dev/ssrf` and `doyensec/safeurl`.

## Quickstart

You need Go 1.26.0 or later.

```sh
go get github.com/dbabi/safedial@latest
```

```go
d := &safedial.Dialer{}
client := &http.Client{Transport: d.Transport()}

_, err := client.Get("http://169.254.169.254/latest/meta-data/")
var refused *safedial.RefusedError
if errors.As(err, &refused) {
	fmt.Println(refused) // safedial: refused 169.254.169.254 is metadata
}
fmt.Println(errors.Is(err, safedial.Metadata)) // true
```

To try the checks without writing Go, install the command. It resolves each name once and never connects:

```sh
go install github.com/dbabi/safedial/cmd/safedial@latest
safedial check http://169.254.169.254/ 64:ff9b::a9fe:a9fe localhost
```

For anything that takes a dial function, use `d.DialContext`.
To check addresses without dialing, use `d.Resolve` or `safedial.Check`.
[Getting started][gs] covers the options.

## Features

- **Pinned dialing.** One lookup per dial. The connection goes to the checked IP literal, never to the name.
- **Whole-name refusal.** One bad answer refuses the name, even next to good ones.
- **NAT64 and 6to4 unwrapping.** The IPv4 address inside is checked. NAT64-only networks keep working. `DiscoverNAT64` finds the network's own prefixes (RFC 7050).
- **Own-address checks.** The interface addresses are read at each dial, and an IPv6 network counts as at least its /64.
- **One budget.** Resolution and every attempt share one deadline, 10 seconds by default. Each address gets an even share of what is left.
- **Typed reasons.** `errors.Is(err, safedial.Loopback)` works, and a wrapped address also matches its inner reason.
- **No dependencies.** Standard library only.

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

## Security model

| Threat | Defence |
|---|---|
| A name that resolves to an internal address | Every answer is checked before any connection. |
| DNS rebinding between the check and the connect | One lookup; the connection goes to the checked IP literal. |
| Metadata, internal or own addresses wrapped in NAT64, 6to4 or IPv4-mapped form | The IPv4 address inside is checked; mapped addresses are refused. |
| A redirect to an internal URL | Every hop dials through the same Transport. |
| An environment proxy that resolves the name itself | The Transport uses no proxy. |

The full table, and what is out of scope, is in [docs/THREAT-MODEL.md](docs/THREAT-MODEL.md).
Report security problems as [SECURITY.md](SECURITY.md) says.

## Roadmap

1. **Checks and pinned dialing — done.** Released as v0.1.0.
2. **Repository in the agentbox style — in progress.** The social preview waits on the owner.
3. **Command-line tool — done.** Released as v0.2.0.
4. **Corpus runners — in progress.** CI checks the comparison against `results/`.
5. **Independent review — in progress.** The metadata list names five more addresses, from GCP, Oracle, Scaleway and OpenStack.
6. **Hardening and evidence on every platform — in progress.** The `Transport()` fix shipped in v0.2.1.

Details are in the [Roadmap][road].

## Contributing

Every change starts with an issue and goes through a pull request. The `test` and `lint` checks must pass.
The steps are in [Contributing](docs/wiki/Contributing.md).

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
[road]: docs/wiki/Roadmap.md
[wiki]: https://github.com/dbabi/safedial/wiki
