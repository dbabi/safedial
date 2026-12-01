# FAQ

## Why refuse the whole name when only one answer is bad?

A name that answers both a public and an internal address is either hostile or broken.
Falling through to the public answer would still let the attacker probe which internal addresses exist.

## Why not check in `net.Dialer.Control`, like other libraries?

A Control check is rebinding-safe too, because it sees the address the kernel is about to connect to.
But it sees one address at a time, so it can't refuse a name, and it can't hand the checked set to the caller.
safedial decides once and returns exactly what it decided.

## Does it break IPv6-only networks?

safedial allows NAT64 addresses of public IPv4 addresses, such as `64:ff9b::808:808` for `8.8.8.8`, and checks the IPv4 address inside.
A network's own NAT64 prefix works the same way once it is in `Dialer.NAT64Prefixes`.
`DiscoverNAT64` finds it.
It is not yet measured on a real IPv6-only network with DNS64.

## Why is my `/etc/hosts` entry refused?

Go's pure-Go resolver returns `/etc/hosts` IPv4 entries in IPv4-mapped form, and safedial refuses mapped addresses.
An IPv4 prefix in `Dialer.Allow` does not match that form yet, so list both forms, such as `10.0.0.5/32` and `::ffff:10.0.0.5/128`.
No test shows the mapped answer yet.

## Why is my proxy ignored?

`Transport()` sets no proxy, because a proxy resolves the name itself, after the check.
If you set a proxy back, safedial checks the proxy's address, not the target's.

## How do I let one internal service through?

Add its prefix to `Dialer.Allow`, as narrow as you can. `Allow` skips every check.

## Does it check ports or schemes?

No. Wrap the `http.Client` or check the URL before the request.

## What about HTTP/3?

QUIC does not dial through `DialContext`, so `http3` transports are not covered.
