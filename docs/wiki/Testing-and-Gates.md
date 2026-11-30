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
By default they send nothing off it: every DNS query goes to the test DNS server.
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

## Wiki conversion

`TestWikiSync` runs `hack/wiki-sync.py` on `docs/wiki/` whenever `go test` finds python3.
The script turned the 9 pages into 9 wiki pages, a sidebar and a footer. Each inline link was a URL, an anchor or a wiki page.
In CI, both Linux legs logged `--- PASS: TestWikiSync` (run 46441898940, Go 1.26.11).

Throwaway edits, by hand on the test Mac, with Go 1.26.11 and Python 3.14.7 (output in [#48](https://github.com/dbabi/safedial/pull/48)):

- A link to a missing page, `missing.md`, in a fenced code block of `Corpus.md` made the test fail. `hack/docs-lint.sh` passed on the same edit.
- With the script's own check removed, the test still failed on that link.
- The script leaves a link unconverted, and exits 0, when its label holds brackets, a space follows the `(` or a title follows the target. The test fails on each.
- A change that broke `hack/wiki-sync.py`, and nothing else, made `go test -race ./hack` fail without `-count=1`. Without the test's `os.Stat` of the script, the same command printed `(cached)` and passed.

## Regenerate

You need Go 1.26 and shellcheck.

```sh
hack/results.sh 60s
```

It takes about 6 minutes. The connection benchmarks are capped at 2000 iterations and close with a reset, so they leave no TIME_WAIT sockets.
