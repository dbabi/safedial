# Checks

Every refused address gets one `Reason`. The checks run in this order, so the first match names the reason.

1. Addresses with a zone, then IPv4-mapped addresses.
2. The cloud metadata list.
3. The IPv4 or IPv6 range table.
4. NAT64 unwrapping, then the `2000::/3` test for IPv6, then 6to4 unwrapping.
5. In a `Dialer`, the machine's own addresses, for the address and for any IPv4 address it wraps.

`Dialer.Allow` runs before all of them and skips them all.

## Reasons

| Reason | Name in errors | Ranges |
|---|---|---|
| `Unspecified` | `unspecified` | `0.0.0.0/8`, `::` |
| `Loopback` | `loopback` | `127.0.0.0/8`, `::1` |
| `Private` | `private` | `10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16`, `fc00::/7`, `fec0::/10` |
| `LinkLocal` | `link-local` | `169.254.0.0/16`, `fe80::/10` |
| `Metadata` | `metadata` | see below |
| `CGNAT` | `cgnat` | `100.64.0.0/10` |
| `Multicast` | `multicast` | `224.0.0.0/4`, `ff00::/8` |
| `Reserved` | `reserved` | `240.0.0.0/4`, with `255.255.255.255`; IPv6 outside `2000::/3` that nothing above covers |
| `SpecialPurpose` | `special-purpose` | `192.0.0.0/24`, `192.0.2.0/24`, `192.88.99.0/24`, `198.18.0.0/15`, `198.51.100.0/24`, `203.0.113.0/24`, `100::/64`, `2001::/23`, `2001:db8::/32`, `3fff::/20`, `5f00::/16` |
| `NAT64` | `nat64` | `64:ff9b:1::/48`; `64:ff9b::/96` and configured prefixes when the IPv4 address inside is refused |
| `SixToFour` | `6to4` | `2002::/16` when the IPv4 address inside is refused |
| `Mapped` | `ipv4-mapped` | `::ffff:0:0/96`, whatever it maps |
| `Zoned` | `zoned` | any address with a zone, such as `fe80::1%eth0` |
| `OwnAddress` | `own-address` | an address on one of the machine's interfaces |
| `OwnPrefix` | `own-prefix` | inside the network of one of the machine's global addresses |

## Cloud metadata

| Address | Service |
|---|---|
| `169.254.169.254` | AWS, GCP, Azure, OpenStack, DigitalOcean, Oracle, Hetzner and others |
| `169.254.170.2` | AWS ECS task metadata and credentials |
| `169.254.170.23`, `fd00:ec2::23` | AWS EKS Pod Identity |
| `fd00:ec2::254` | AWS instance metadata over IPv6 |
| `fd20:ce::254` | GCP metadata over IPv6, for IPv6-only instances |
| `169.254.0.23` | Tencent Cloud |
| `100.100.100.200` | Alibaba Cloud, inside CGNAT space |
| `168.63.129.16` | Azure WireServer, in public address space |
| `192.0.0.192` | Oracle Cloud, legacy |
| `fd00:c1::a9fe:a9fe` | Oracle Cloud over IPv6, as cloud-init reaches it. Oracle's docs list only `169.254.169.254` |
| `169.254.42.42` | Scaleway |
| `fd00:42::42` | Scaleway over IPv6 |
| `fe80::a9fe:a9fe` | OpenStack over IPv6. Nova's docs add a zone, as in `fe80::a9fe:a9fe%ens2`, and the zoned form is refused as `zoned` |

## NAT64 and 6to4

On an IPv6-only network, DNS64 answers IPv4-only names with addresses under a NAT64 prefix, and a translator carries them to the IPv4 address inside.
So safedial checks the IPv4 address inside: `64:ff9b::808:808` passes, and `64:ff9b::a9fe:a9fe` is refused as `nat64` of a `metadata` address.
Network-specific prefixes work the same once they are in `NAT64Prefixes`. RFC 6052 lengths are /32, /40, /48, /56, /64 and /96.
A prefix inside a refused range, such as a ULA NAT64 prefix, stays refused under that range.
`64:ff9b:1::/48` is for local translators (RFC 8215), so it is always refused.

6to4 (`2002::/16`) carries an IPv4 address in bits 16 to 47, and safedial checks it the same way.
Teredo (`2001::/32`) is refused with the rest of `2001::/23`: its IPv4 end is obscured and chosen by a relay.

## IPv4-mapped addresses

`::ffff:a.b.c.d` is refused whatever it maps, `::ffff:8.8.8.8` included.
Mapped forms are a common way past filters that compare only IPv4 ranges.

## The machine's own addresses

A `Dialer` reads the interface addresses at each dial.
It refuses each of them, so the machine's public address can't reach services that listen on `0.0.0.0`.
It also refuses addresses inside the network of each global address.
An IPv6 network counts as at least its /64, which covers SLAAC neighbours and the LAN of a DHCPv6 /128.

## Odd IPv4 spellings

Go's address parser refuses `127.1`, `0x7f000001` and `2130706433`, so these go to the resolver.
The resolver's answer is checked like any other.
Resolvers disagree about them. macOS's resolver reads `0177.0.0.1` as `177.0.0.1`, inet_aton reads it as octal `127.0.0.1`, and Go's own resolver finds no such host.
safedial checks what the resolver returned, so the disagreement does not matter.
