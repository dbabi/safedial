# Threat model

safedial protects a program that connects to hosts named by someone it doesn't trust.
The attacker picks the URL or host name, and may run the authoritative name server for it.
The goal is that the program never connects to an internal address, a cloud metadata service or the machine itself.

## What is trusted

- The Go runtime, the kernel and the machine's own routing.
- The `Resolver` implementation: it returns the answers it got. A hostile name server is in scope; a resolver library that lies about its answers is not.
- The `Dialer` fields the program sets, `Allow` most of all.

## Threats and defences

| Threat | Example | Defence | Test |
|---|---|---|---|
| Internal address by name | `internal.example` answers `10.0.0.5` | every answer is checked before any dial | `TestDNSCorpus` |
| Internal address by literal | `http://[::1]/`, `http://0x7f000001/` | literals are checked without a lookup; other spellings go to the resolver, and its answer is checked | `TestLiteralCorpus`, `TestIPv4Spellings` |
| Cloud metadata | `169.254.169.254`, `fd00:ec2::254`, Azure `168.63.129.16`, Alibaba `100.100.100.200` | a named metadata list is checked first | corpus |
| DNS rebinding | the first answer is public, the second `169.254.169.254` | one lookup per dial; the connection goes to the checked IP literal | `TestRebinding` |
| Mixed answers | `8.8.8.8` and `127.0.0.1` for one name | one bad answer refuses the name | `TestDNSCorpus`, `FuzzResolve` |
| IPv4-mapped IPv6 | `::ffff:127.0.0.1` | always refused | corpus, `FuzzCheck` |
| NAT64 wrapping | `64:ff9b::a9fe:a9fe`, the metadata service through DNS64 | the IPv4 address inside is checked, under configured and discovered prefixes too | corpus, `TestNAT64Prefixes`, `FuzzCheck` |
| 6to4 and Teredo wrapping | `2002:a9fe:a9fe::1`, `2001::/32` | 6to4 is unwrapped and checked; Teredo is refused | corpus, `FuzzCheck` |
| The machine's own addresses | its public address reaches a `0.0.0.0` listener; a SLAAC neighbour shares its /64 | the interface addresses are read at each dial | `TestOwnAddresses`, `TestOwnAddressesPerDial`, `TestRealInterfaces` |
| Redirect to an internal URL | `302 Location: http://169.254.169.254/` | every hop dials through the same Transport | `TestRedirectChecked` |
| Proxy bypass | `HTTPS_PROXY` is set, and the proxy resolves the name itself | the Transport uses no proxy | `TestPlainDial` |
| Inherited TLS hooks | the program set `DialTLSContext` or `TLSNextProto` on `http.DefaultTransport`, so HTTPS would dial around the checks | the Transport is built fresh, not cloned | `TestTransportIgnoresDefaultTransportHooks` |
| SNI and certificate confusion | dialing an IP literal loses the name | the Transport does TLS on the pinned connection with the URL's name | `TestTLSKeepsHostName` |
| Many slow addresses | a name answers many blackholed addresses | one budget; each address gets an even share of what is left | `TestOrderAndBudget` |
| Zone tricks | `[fe80::1%eth0]` | zoned addresses are refused | corpus |

The tests are in the repository root. Their results are in [Testing and Gates](wiki/Testing-and-Gates.md).

## Out of scope

- Scheme, port and host allowlists. Wrap the client for those.
- `Dialer.Allow` entries: they skip every check.
- HTTP/3: QUIC does not dial through `DialContext`.
- Network-specific NAT64 prefixes that nobody configured or discovered. They look like any global address.
- A proxy the program sets back on the Transport. safedial then checks the proxy's address, not the target's.
- What the fetched content does once it arrives.

## Known false positive

Go's pure-Go resolver returns `/etc/hosts` IPv4 entries in IPv4-mapped form, so safedial refuses them.
This never lets an address through; it only refuses one.
An IPv4 prefix in `Dialer.Allow` does not match the mapped form yet, so list both forms, such as `10.0.0.5/32` and `::ffff:10.0.0.5/128`.
No test shows the mapped answer yet.
