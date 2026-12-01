# Prior art

Two Go libraries cover the same ground. Both are good, and both check addresses in `net.Dialer.Control`, just before each connect.
That makes them rebinding-safe per connection too.
safedial differs in where it decides, and in what it refuses.

| | code.dny.dev/ssrf | doyensec/safeurl | safedial |
|---|---|---|---|
| Where the check runs | `net.Dialer.Control`, per connect | `net.Dialer.Control`, per connect, plus URL checks | before any connect, on the whole answer set |
| Mixed answers | the bad address fails, and the dialer tries the next | the same | the name is refused |
| Checked addresses for the caller | no | no | `Resolve` returns them, so a firewall can pin the same set |
| NAT64 `64:ff9b::/96` | denied, or allowed wholesale, and then the IPv4 address inside is not checked | denied wholesale | unwrapped and checked; network-specific prefixes and RFC 7050 discovery |
| 6to4 `2002::/16` | denied wholesale | denied wholesale | unwrapped and checked |
| The machine's own addresses and /64 | no | no | yes |
| Metadata in public space (Azure `168.63.129.16`) | allowed | allowed | refused |
| Refusal reasons | one error, with text | one error type per check | one `Reason` per refusal class, with `errors.Is` |
| Tests | tables | need a local DNS and HTTP server running | an in-process DNS server serving the corpus |
| Scheme, port and host allowlists | ports and networks | schemes, ports and hosts | none |

`compare/` runs the [corpus](Corpus.md) through `code.dny.dev/ssrf`'s check, which needs no network.
The result is in [Testing and Gates](Testing-and-Gates.md#prior-art-comparison).
It measures only the NAT64, 6to4 and metadata rows for `code.dny.dev/ssrf`.
The other rows, and the opening paragraph, are read from each library's source and not yet measured.
safeurl's check is unexported and runs only while dialing, so its whole column is read from its source.

## Other tools

- Stripe's Smokescreen is an egress HTTP CONNECT proxy. It runs as a separate process, not a library.
- Other languages have SSRF filters, such as Python's `advocate` and Ruby's `ssrf_filter`.
