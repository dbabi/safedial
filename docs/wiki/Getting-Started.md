# Getting started

You need Go 1.21 or later.
v0.2.1, the latest release, asks for Go 1.26.11.
With the default `GOTOOLCHAIN=auto`, the `go` command downloads it for you, as [Go's toolchain docs](https://go.dev/doc/toolchain) describe.
No test here tries that yet.
If `go env GOTOOLCHAIN` prints `local`, install Go 1.26.11 or later, or put `GOTOOLCHAIN=auto` before each `go` command.
In an existing module, `go get` also raises the module's `go` line to 1.26.11.
From v0.3.0, Go 1.26.0 is enough.

```sh
go get github.com/dbabi/safedial@latest
```

## The command

`safedial check` resolves each target once and prints every answer's verdict.
It has no connect step. No test counts its connections yet.

```sh
go install github.com/dbabi/safedial/cmd/safedial@latest
safedial check '[::ffff:10.0.0.1]:80' 64:ff9b::a9fe:a9fe
```

```text
[::ffff:10.0.0.1]:80 (::ffff:10.0.0.1)
  ::ffff:10.0.0.1                          refused: ipv4-mapped of 10.0.0.1 (private)
  verdict: refused
64:ff9b::a9fe:a9fe
  64:ff9b::a9fe:a9fe                       refused: nat64 of 169.254.169.254 (metadata)
  verdict: refused
```

| Flag | Default | What it does |
|---|---|---|
| `-json` | off | Print JSON: each target with its answers, reasons and verdict. |
| `-network` | `tcp` | The address family to check: `tcp4` or `tcp6` checks only one. |
| `-nat64` | `off` | `auto` discovers the network's NAT64 prefixes; a comma-separated list sets them. |
| `-allow` | none | Comma-separated prefixes that skip every check, as `Dialer.Allow`. |
| `-timeout` | `10s` | Time for each lookup. |

The exit status is 0 when every target is allowed, 1 when any is refused, and 2 on a usage or lookup error.
A target is a URL, `host:port`, `[ipv6]:port` or an IP address.

## An HTTP client

```go
d := &safedial.Dialer{}
client := &http.Client{Transport: d.Transport()}
```

`Transport()` returns a new `http.Transport` with `http.DefaultTransport`'s default settings.
Every connection dials through `d.DialContext`, and it uses no proxy.
It is built fresh, so hooks a program set on `http.DefaultTransport` don't carry over.
Don't set `DialTLSContext`, `DialTLS`, `TLSNextProto` or `Proxy` on it: HTTPS would then connect without the checks.
Redirects dial through the same Transport, so each hop is checked.
Set timeouts, TLS settings and redirect rules on the Transport and the client as usual.

## A dial function

`d.DialContext` and `d.Dial` have `net.Dialer`'s signatures.
Use them for database drivers, gRPC, SMTP or anything else that takes a dial function.
The networks are `tcp`, `tcp4`, `tcp6`, `udp`, `udp4` and `udp6`.

## Checks without a connection

- `safedial.Check(addr)` runs the static checks on one address. It does not know the machine's own addresses.
- `d.Resolve(ctx, "tcp", host)` resolves and checks a name, and returns the addresses a dial would use. A firewall can pin the same set.

## Options

All fields are optional. The zero `Dialer` is ready to use.

| Field | Default | What it does |
|---|---|---|
| `Resolver` | `net.DefaultResolver` | Looks names up. Any type with `LookupNetIP` works. |
| `Dialer` | a zero `net.Dialer` | Makes each connection, always to an IP literal. Its `KeepAlive`, `LocalAddr` and `Control` apply. |
| `Budget` | 10 s | Time for one dial, lookup included. Each address gets an even share of what is left. |
| `Allow` | none | Prefixes that skip every check, such as a known internal service. Keep it narrow. |
| `NAT64Prefixes` | none | The network's own NAT64 prefixes. `64:ff9b::/96` is always unwrapped. |
| `OwnAddrs` | `InterfacePrefixes` | Lists the machine's addresses. It is called at each dial. |

On an IPv6-only network with DNS64, find the network's prefixes once at start:

```go
prefixes, err := safedial.DiscoverNAT64(ctx, nil)
if err != nil {
	return err
}
d := &safedial.Dialer{NAT64Prefixes: prefixes}
```

## Errors

| Error | When |
|---|---|
| `*safedial.RefusedError` | An answer failed a check. `Reason` says why; `Inner` and `InnerReason` describe a wrapped IPv4 address. |
| `*safedial.DialError` | Every checked address failed to connect. `Err` is the last failure. |
| `safedial.ErrNoAddress` | The name has no address of the network's family. |
| `safedial.ErrNetwork` | The network is not one of the six above. |

Each `Reason` is an error, so `errors.Is` matches it:

```go
if errors.Is(err, safedial.Metadata) {
	log.Printf("blocked a metadata fetch: %v", err)
}
```

For `64:ff9b::7f00:1`, both `errors.Is(err, safedial.NAT64)` and `errors.Is(err, safedial.Loopback)` are true.
The reasons are listed in [Checks](Checks.md).
