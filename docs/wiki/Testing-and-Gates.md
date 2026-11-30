# Testing and Gates

This page is the one place for test results. The raw logs are in [`results/`](../../results).
`hack/results.sh` regenerates them, each with the command and the machine at the top.

## Where it runs

| Where | What |
|---|---|
| CI, every push and pull request | `go vet` and `go test -race` on Linux amd64 and arm64; gofmt, staticcheck, shellcheck, govulncheck and `hack/docs-lint.sh`; the comparison run |
| CI, the same runs, Linux amd64 only | `TestIPv4Spellings` again, through glibc's resolver, in a network namespace with only loopback: `SAFEDIAL_SYSTEM_RESOLVER=1` and `GODEBUG=netdns=cgo` |
| CI, nightly | each fuzz target for 1 hour, with its corpus kept between nights |
| Apple M5 Pro, macOS 26, Go 1.26.11 | `hack/results.sh`, which wrote everything below |

All tests listen only on 127.0.0.1, ports 18130 to 18139, and never connect off the machine.
Each test server takes the first free port in that range.
Two runs at once on one machine then take different ports.
By default the tests send nothing off the machine: every DNS query goes to the test DNS server.
With `SAFEDIAL_SYSTEM_RESOLVER=1`, `TestIPv4Spellings` also asks the system resolver.
That resolver may send DNS queries for the test's host spellings to the machine's DNS servers.
In CI, only the step `system resolver (glibc)` sets it, on Linux amd64.
That step runs in a network namespace with only loopback, so CI sends nothing off the runner.
Only a local run with the variable set may send DNS queries off the machine.

## Results

From the run in `results/` (macOS arm64, Go 1.26.11):

- **DNS corpus:** the test DNS server served 77 bad answers, each alone and next to a good answer. Every one was refused, with zero connection attempts (`TestDNSCorpus`).
- **Rebinding:** a client that checks a name and then dials it by name connected to `169.254.169.254:18131` after checking `127.0.0.1`. The pinned dial made one A and one AAAA query and connected to what it checked (`TestRebinding`).
- **Own addresses:** of 16 interface prefixes on the test Mac, 3 pass the static checks; all 3 were refused as own addresses (`TestRealInterfaces`).
- **Coverage:** 98.1% of statements in the package, 96.6% in the test DNS server.
- **Fuzzing:** `FuzzCheck`, `FuzzResolve` and `FuzzParseQuery`, 60 seconds each, found nothing.
- **Lint:** gofmt, go vet and shellcheck are clean.

On Linux in CI, the same 77 answers were refused.
In the `system resolver (glibc)` step, glibc read `127.1`, `0x7f.1`, `0x7f000001`, `2130706433`, `017700000001` and `0177.0.0.1` as `127.0.0.1`.
safedial refused each one as loopback.
The step ran in a network namespace with only loopback, and `/etc/nsswitch.conf` listed only `files dns` for hosts.
No DNS server was in reach: `127.0.0.1.` and `localhost.` failed with `Temporary failure in name resolution` (run 46380339450, Linux amd64, Go 1.26.11).
The macOS run in `results/` predates the opt-in: its system resolver read `0177.0.0.1` as `177.0.0.1`.

On the test Mac, at `ee4c1e4`, by hand, two `go test -count=1 ./...` runs started together, and both passed (Go 1.26.11).
While both ran, one run's root package held UDP 18130 and TCP 18130 and 18131.
The other's held UDP 18131 and TCP 18132 and 18133.
Three runs started together passed too.
With another process holding UDP and TCP on all ten ports, the three packages that start servers failed.
Each said `dnstest: no free udp port in the test range, 127.0.0.1:18130-18139`.

## Benchmarks

Medians of 5 runs on a shared laptop. Loopback numbers move by tens of percent between runs.

| Benchmark | Time | Allocations |
|---|---|---|
| `Check`, one address | 41 to 153 ns | 0 or 1 |
| `InterfacePrefixes` | 17 µs | 230 |
| TCP dial to loopback, `net.Dialer` | 136 µs | 35 |
| TCP dial to loopback, safedial | 143 µs | 285 |

Most of safedial's per-dial cost is reading the interface addresses. `Dialer.OwnAddrs` can supply a cached list.
The full table is in `results/bench-summary.txt`.

## Prior-art comparison

`compare/` ran the 102-case corpus through `code.dny.dev/ssrf` v0.3.0:

- With its NAT64 option on, it allows 6 NAT64-wrapped addresses that safedial refuses: loopback, private, CGNAT, reserved and two metadata addresses.
- In both of its settings, it allows Azure's WireServer, `168.63.129.16`.
- It refuses a few addresses that safedial allows: AS112 `192.31.196.1`, and 6to4 or NAT64 of public addresses.

The log is `results/compare-ssrf.txt`.

## Regenerate

You need Go 1.26 and shellcheck.

```sh
hack/results.sh 60s
```

It takes about 6 minutes. The connection benchmarks are capped at 2000 iterations and close with a reset, so they leave no TIME_WAIT sockets.
