# Testing and Gates

This page is the one place for test results. The raw logs are in [`results/`](../../results).
`hack/results.sh` regenerates the files directly in `results/`, each headed by its command and the machine.
`bench-check-ab.txt` compares two commits and starts with its own script.
`bench-summary.txt` holds the medians of `bench.txt`, computed by hand in #45.
`hack/results.sh` writes that file only since #52.
GitHub deletes CI logs after 90 days at most, so `results/ci/<run-id>.txt` keeps the lines this page cites from each CI run.
Each of those files starts with the `gh` commands that fetch its lines, and each run ID below links to its file.
`TestCIRunExcerpts` in `hack/` fails when a Markdown page of the repository cites a run that has no such file.
By hand on the test Mac, with Go 1.26.11, a throwaway citation of a run with no file made `go test -count=1 ./hack` fail.
It ran in a copy of the tree, once in this page and once in `DECISIONS.md`.
Each time, `TestCIRunExcerpts` printed `<page> cites CI run <id>, but results/ci/<id>.txt is missing`, and no other test failed.

## Claims

The [README](../../README.md) and [`STATUS.md`](../../STATUS.md) make the claims below. Each row names the test behind the claim and the file in `results/` that shows it.
"Not yet measured" says that no file shows it yet, and names the milestone that will measure it, where one does.
"By code" marks a claim that holds by how the code is written, with no test. It counts as not yet measured.
"By hand" marks a run on the test Mac that left no file in `results/`.

### Safety

| Claim | Said in | Evidence |
|---|---|---|
| Every answer is checked before any connection. One bad answer refuses the whole name, with 0 connection attempts. | README: What is safedial, Features, Architecture, Security model; STATUS | `TestDNSCorpus` in [`results/test.txt`](../../results/test.txt); on Linux, macOS and Windows in [`results/ci/46531555145.txt`](../../results/ci/46531555145.txt) |
| One lookup per dial, and the connection goes to the checked IP literal, so a second DNS answer can't change the target | README: What is safedial, Why, Features, Architecture, Security model; STATUS | `TestRebinding` in [`results/test.txt`](../../results/test.txt) |
| Private, loopback, link-local, metadata, CGNAT and reserved addresses are refused, as DNS answers and as literals | README: Status, Security model; STATUS | `TestCheckCorpus`, `TestDNSCorpus` and `TestLiteralCorpus` in [`results/test.txt`](../../results/test.txt) |
| NAT64 and 6to4 addresses are unwrapped, and the IPv4 address inside is checked. NAT64-wrapped public addresses, such as `64:ff9b::808:808`, are allowed. IPv4-mapped addresses are refused. | README: Status, Features, Security model | `TestCheckCorpus` and `TestNAT64Prefixes` in [`results/test.txt`](../../results/test.txt); `FuzzCheck` in [`results/fuzz.txt`](../../results/fuzz.txt) and [`results/ci/46527551991.txt`](../../results/ci/46527551991.txt) |
| `DiscoverNAT64` finds the network's own NAT64 prefixes | README: Features, Security model; STATUS | `TestDiscoverNAT64`, against the test DNS server, in [`results/test.txt`](../../results/test.txt); on a real IPv6-only network: not yet measured, and no milestone gates it |
| `168.63.129.16` and `64:ff9b::a9fe:a9fe` are refused. A list that allows NAT64 lets `64:ff9b::a9fe:a9fe` through, and a list that refuses NAT64 also refuses `64:ff9b::808:808`. | README: Why | [`results/compare-ssrf.txt`](../../results/compare-ssrf.txt) |
| The machine's own addresses are refused, and so are the other addresses in their networks. An IPv6 network counts as at least its /64. | README: Status, Why, Features; STATUS | `TestOwnAddresses` and `TestRealInterfaces` in [`results/test.txt`](../../results/test.txt); on Linux CI with a dummy interface in [`results/ci/46531555145.txt`](../../results/ci/46531555145.txt); neighbours on the test Mac: by hand ([#47](https://github.com/dbabi/safedial/pull/47)); on macOS and Windows CI: not yet measured, because the test skips there (milestone 5) |
| The Transport: TLS, SNI and the `Host` header use the URL's name, every redirect dials through the same checks, and it uses no proxy and no hooks from `http.DefaultTransport` | README: What is safedial, Features, Architecture, Security model; STATUS | `TestTLSKeepsHostName`, `TestDialPinsCheckedAddress`, `TestRedirectChecked`, `TestPlainDial`, `TestTransportIgnoresDefaultTransportHooks` and `TestTransportWithReplacedDefaultTransport` in [`results/test.txt`](../../results/test.txt) |
| Resolution and every attempt share one deadline, and each address gets an even share of what is left | README: Features, Architecture; STATUS | `TestOrderAndBudget` in [`results/test.txt`](../../results/test.txt); the 10-second default and the share that resolution takes: not yet measured (by code) |
| One typed reason per refusal, matched with `errors.Is`. A wrapped address also matches its inner reason. | README: Status, Features; STATUS | `TestErrors` in [`results/test.txt`](../../results/test.txt) |
| `safedial check` prints each answer's verdict, as text or JSON, and exits 0, 1 or 2 | README: Status, Quickstart, Features, Architecture; STATUS | `TestCheckText`, `TestCheckJSON` and `TestUsage` in [`results/test.txt`](../../results/test.txt); that it never connects: not yet measured (by code), because no test counts its connections |
| An odd IPv4 spelling, such as `127.1`, goes to the resolver, and its answer is checked. Through glibc, each one is read as `127.0.0.1` and refused. | STATUS | `TestIPv4Spellings` in [`results/test.txt`](../../results/test.txt): through the test DNS server, no spelling passes as a loopback address; through glibc in [`results/ci/46380339450.txt`](../../results/ci/46380339450.txt). That nothing connects: not yet measured (by code), because the test calls only `Resolve`, and `DialContext` dials only what `Resolve` returns |
| By default no test sends a packet off the machine | STATUS | not yet measured (by code); the whole suite in a loopback-only network namespace is milestone 5. The one step that opts in runs in such a namespace: [`results/ci/46380339450.txt`](../../results/ci/46380339450.txt). |
| Fuzzing found nothing | STATUS | 60 seconds per target in [`results/fuzz.txt`](../../results/fuzz.txt); 1 hour per target, on the code before #44 and #28, in [`results/ci/46417638474.txt`](../../results/ci/46417638474.txt); every seed and committed input passes in [`results/ci/46527551991.txt`](../../results/ci/46527551991.txt) |
| CI fails when the comparison's output drifts from `results/compare-ssrf.txt` | STATUS | no drift on any unit leg in [`results/ci/46537284539.txt`](../../results/ci/46537284539.txt); a changed verdict fails in [`results/ci/46453774738.txt`](../../results/ci/46453774738.txt) |
| Tested in CI on Linux (amd64, arm64), macOS (arm64) and Windows (amd64) | README: the v0 warning, Status; STATUS | [`results/ci/46531555145.txt`](../../results/ci/46531555145.txt) |
| gofmt, go vet, shellcheck and docs-lint are clean, and the package has 97.6% coverage | STATUS | [`results/lint.txt`](../../results/lint.txt) and [`results/coverage.txt`](../../results/coverage.txt) |
| No dependencies: standard library only | README: Features | not yet measured (by code): [`go.mod`](../../go.mod) has no `require` line |
| `code.dny.dev/ssrf` checks each address just before it connects, and with mixed answers connects to the next address | README: Why | not yet measured: read from its source |

### Speed

| Claim | Said in | Evidence |
|---|---|---|
| The benchmarks, and what #28's longer metadata list costs `Check` | STATUS | the test Mac in [`results/bench.txt`](../../results/bench.txt), [`results/bench-summary.txt`](../../results/bench-summary.txt) and [`results/bench-check-ab.txt`](../../results/bench-check-ab.txt); Linux in [`results/ci/46542884949.txt`](../../results/ci/46542884949.txt) |

### Ease

| Claim | Said in | Evidence |
|---|---|---|
| A drop-in `http.Transport`, and a `DialContext` with `net.Dialer`'s signature | README: Status | `ExampleDialer_Transport` and `ExampleDialer_DialContext` in [`results/test.txt`](../../results/test.txt) |
| The Quickstart program prints the refusal, then `true` | README: Quickstart | `ExampleDialer_Transport` makes the same request and prints `true`, in [`results/test.txt`](../../results/test.txt); the README's own program and commands: not yet measured (milestone 5) |
| A first refusal within 5 minutes on a machine with Go installed | README: Quickstart | not yet measured (milestone 5 times the Quickstart on clean machines; milestone 7 times people) |
| With the default `GOTOOLCHAIN=auto`, Go 1.21 or later downloads the Go that v0.2.1 asks for | README: Quickstart | not yet measured: no test tries it |
| CI's unit tests pass on Go 1.26.0, 1.26.11 and the newest stable Go | README: Quickstart; STATUS | #30's pull request passed `go vet`, `go test -race`, the `system resolver (glibc)` step and the comparison run on Go 1.26.0 and 1.27.4, the newest stable Go, in [`results/ci/46417817303.txt`](../../results/ci/46417817303.txt); Go 1.26.11 on all four platforms in [`results/ci/46531555145.txt`](../../results/ci/46531555145.txt) |
| In an existing module, `go get` also raises the module's `go` line to 1.26.11 | README: Quickstart | not yet measured: no test tries it |
| `safedial version` prints the version you installed | README: Quickstart | `TestUsage` checks only that the output starts with `safedial `, in [`results/test.txt`](../../results/test.txt); the full form: not yet measured (milestone 6) |
| How long `hack/results.sh 60s` takes | STATUS | about 5 minutes: the headers of [`results/lint.txt`](../../results/lint.txt), at 10:51:26Z, and [`results/compare-ssrf.txt`](../../results/compare-ssrf.txt), at 10:56:39Z; the comparison takes seconds |

## Where it runs

| Where | What |
|---|---|
| CI, on pushes to `main`, every pull request, weekly and by hand | With Go 1.26.11, the `toolchain` line in `go.mod`: `go vet` and `go test -race` on Linux amd64 and arm64, macOS arm64 and Windows amd64; gofmt, staticcheck, shellcheck, govulncheck and `hack/docs-lint.sh`, with staticcheck and govulncheck on `compare/` too; the comparison run, which fails when its output differs from `results/compare-ssrf.txt` |
| CI, the same runs, Linux amd64 only | `go vet`, `go test -race` and the comparison run again, with Go 1.26.0, the oldest Go that `go.mod` allows, and with the newest stable Go |
| CI, the same runs, Linux only | `TestRealInterfaces` with a dummy interface that holds `81.2.69.10/24` and `2a01:4f8:c010:1234::5/64`, and `SAFEDIAL_MIN_OWN=2`, so the test fails unless it finds 2 addresses that pass the static checks |
| CI, the same runs, Linux amd64 only | `TestIPv4Spellings` again, through glibc's resolver, in a network namespace with only loopback: `SAFEDIAL_SYSTEM_RESOLVER=1` and `GODEBUG=netdns=cgo` |
| CI, nightly | each fuzz target for 1 hour, with its corpus kept between nights in the Actions cache, and a copy committed in the package's `testdata/fuzz/<target>/` |
| CI, weekly, by hand, and on pull requests that change the script, `hack/bench-median.awk` or the workflow | `hack/results.sh` on Linux amd64 and arm64; each leg uploads its logs |
| Apple M5 Pro, macOS 26, Go 1.26.11 | `hack/results.sh`, which wrote the files directly in `results/`, except `bench-summary.txt` and `bench-check-ab.txt` |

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

- **DNS corpus:** the test DNS server served 82 bad answers, each alone and next to a good answer. Every one was refused, with zero connection attempts (`TestDNSCorpus`).
- **Rebinding:** a client that checks a name and then dials it by name checked `127.0.0.1`, then dialed `169.254.169.254:18131`. The test stopped that dial before it connected. The pinned dial made one A and one AAAA query and connected to what it checked (`TestRebinding`). The log line in `results/test.txt` comes from an older version of the test and still says "connected to".
- **Own addresses:** of 16 interface prefixes on the test Mac, 3 pass the static checks; all 3 were refused as own addresses (`TestRealInterfaces`).
- **Coverage:** 97.6% of statements in the package, 94.7% in `cmd/safedial` and 96.6% in the test DNS server.
- **Fuzzing:** `FuzzCheck`, `FuzzResolve` and `FuzzParseQuery`, 60 seconds each, found nothing.
- **Lint:** gofmt, go vet, shellcheck and `hack/docs-lint.sh` are clean.

In CI, the same 82 answers were refused on Linux, macOS and Windows (run [46531555145](../../results/ci/46531555145.txt), Go 1.26.11).
On each of them, a dial to a closed loopback port failed as refused: `WSAECONNREFUSED` on Windows, `ECONNREFUSED` elsewhere.
In the `system resolver (glibc)` step, glibc read `127.1`, `0x7f.1`, `0x7f000001`, `2130706433`, `017700000001` and `0177.0.0.1` as `127.0.0.1`.
safedial refused each one as loopback.
The step ran in a network namespace with only loopback, and `/etc/nsswitch.conf` listed only `files dns` for hosts.
No DNS server was in reach: `127.0.0.1.` and `localhost.` failed with `Temporary failure in name resolution` (run [46380339450](../../results/ci/46380339450.txt), Linux amd64, Go 1.26.11).
The macOS run in `results/` leaves `SAFEDIAL_SYSTEM_RESOLVER` unset, so `TestIPv4Spellings` asked only the test DNS server.
The run in [v0.2.1's `results/`](https://github.com/dbabi/safedial/blob/v0.2.1/results/test.txt) predates the opt-in: macOS's system resolver read `0177.0.0.1` as `177.0.0.1`.

The committed fuzz corpus is the Actions cache's after fuzz runs [46337788607](../../results/ci/46337788607.txt) and [46362906721](../../results/ci/46362906721.txt), started by hand at 5 and 10 minutes per target.
Run [46392646866](../../results/ci/46392646866.txt) exported it: 18 inputs for `FuzzCheck`, 129 for `FuzzResolve` and 110 for `FuzzParseQuery`.
From that cache, the nightly fuzz job ran each target for 1 hour and found nothing (run [46417638474](../../results/ci/46417638474.txt), Linux amd64, Go 1.26.11).
That run tested `e469354`, the code before #44 and #28.
Every `go test` runs the committed inputs as seeds, with the 108 corpus addresses for `FuzzCheck` and 6 seeds for `FuzzResolve`.
On Linux in CI, every seed and committed input passed (run [46527551991](../../results/ci/46527551991.txt), amd64 and arm64, Go 1.26.11).

By hand on the test Mac, with Go 1.26.11, two throwaway edits to `dial.go` each made `FuzzResolve` fail (output in [#44](https://github.com/dbabi/safedial/pull/44)).
Skipping a bad answer instead of refusing the name fails 5 of its 6 seeds and 34 of the 129 committed inputs.
Dropping the own-address check of a wrapped IPv4 address fails only the NAT64 and 6to4 seeds.
The `FuzzResolve` of v0.2.1, with 3 seeds and no committed inputs, passes with either edit.

In CI, Go 1.26.0 and Go 1.27.4, the newest stable Go, ran on Linux amd64 (run [46417817303](../../results/ci/46417817303.txt)).
Both passed `go vet`, `go test -race`, the `system resolver (glibc)` step and the comparison run.
The lint job in that run took staticcheck and govulncheck from `tools/go.mod`, and both were clean.

By hand on the test Mac, not by `hack/results.sh`:

- Go 1.26.0 and Go 1.27.4 pass `go vet`, `go test -race` and the comparison run.
- With the `go` line set to 1.24.0, `go vet`'s stdversion check and the compiler still pass.
- At 1.23, `go vet` fails only on the seven `testing.Loop` calls in `bench_test.go`, which need Go 1.24.

`TestRealInterfaces` refuses each interface address that passes the static checks as an own address, and a neighbour of each as `own-prefix`:

| Where | Interface prefixes | Pass the static checks, refused as own | Neighbours refused as `own-prefix` |
|---|---|---|---|
| Test Mac, the run in `results/` | 16 | 3 | not checked then |
| Test Mac, by hand, Go 1.26.11, output in [#47](https://github.com/dbabi/safedial/pull/47) | 16 | 3 | 3 |
| CI, Linux amd64 and arm64, with the dummy interface | 8 | 2 | 2 |
| CI, macOS arm64 | 9 | none, so the test skips | none |
| CI, Windows amd64 | 4 | none, so the test skips | none |

The CI rows are from run [46531555145](../../results/ci/46531555145.txt).
On the test Mac, by hand, `SAFEDIAL_MIN_OWN=99` makes the test fail, and `SAFEDIAL_MIN_OWN=3` lets it pass (output in [#47](https://github.com/dbabi/safedial/pull/47)).

On the test Mac, at `ee4c1e4`, by hand, two `go test -count=1 ./...` runs started together, and both passed (Go 1.26.11).
While both ran, one run's root package held UDP 18130 and TCP 18130 and 18131.
The other's held UDP 18131 and TCP 18132 and 18133.
Three runs started together passed too.
With another process holding UDP and TCP on all ten ports, the three packages that start servers failed.
Each said `dnstest: no free udp port in the test range, 127.0.0.1:18130-18139`.

## Benchmarks

Medians of 5 runs on a shared laptop. Loopback numbers move by tens of percent between runs.
This run shared the laptop with other jobs.

| Benchmark | Time | Allocations |
|---|---|---|
| `Check`, one address | 58 to 211 ns | 0 or 1 |
| `InterfacePrefixes` | 25 µs | 230 |
| TCP dial to loopback, `net.Dialer` | 182 µs | 35 |
| TCP dial to loopback, safedial | 231 µs | 285 |

Most of safedial's per-dial cost is reading the interface addresses. `Dialer.OwnAddrs` can supply a cached list.
The full table is in `results/bench-summary.txt`.

Every benchmark is slower than in [v0.2.1's run](https://github.com/dbabi/safedial/blob/v0.2.1/results/bench-summary.txt).
One reason is the other jobs on the laptop: even `net.Dialer`, which runs no safedial code, went from 136 to 182 µs.
`Check` has a second reason: since #28, it compares each address with 14 metadata entries, not 9.
A NAT64 or 6to4 address goes through the list twice, once more for the IPv4 address inside.
`Check` before #28 (`e469354`) and with it (`99eda25`) took turns on the laptop, 20 runs each on one core.
For the four addresses not on the list, the median rose by 17 to 53 ns, or 15% to 27%.
The NAT64 address rose the most.
`fd00:ec2::254` rose by 4 ns: it is on the list, one entry further down than before.
The log, headed by the script that wrote it, is `results/bench-check-ab.txt`.

On Linux, the `results` workflow ran `hack/results.sh` on `main` at `2c6c593`, after #52 (run [46542884949](../../results/ci/46542884949.txt), Go 1.26.11).
These are the medians of its 5 runs on each leg:

| Benchmark | linux/amd64 | linux/arm64 |
|---|---|---|
| `InterfacePrefixes` | 18 µs | 11 µs |
| `Resolve`, without the own-address check, then with it | 127 µs, 160 µs | 171 µs, 212 µs |
| TCP dial to loopback, `net.Dialer`, then safedial | 75.1 µs, 110.8 µs | 92.8 µs, 109.5 µs |
| HTTP GET on a new connection, `net/http`, then safedial | 276 µs, 317 µs | 473 µs, 534 µs |

So safedial adds about 36 µs to a new loopback connection on amd64, and 17 µs on arm64.
This run is at a later commit than the run in `results/`, and no `results/linux-*/` directory holds its files yet (#53).
Its artifacts expire on 2027-03-01. `results/ci/46542884949.txt` keeps both legs' `bench-summary.txt`.

## Prior-art comparison

`compare/` ran 106 corpus cases through `code.dny.dev/ssrf` v0.3.0: all but the 2 zoned ones, which ssrf's check does not take.
The log's last line counts all 108 cases. Where ssrf disagrees with safedial:

- With its NAT64 option on, it allows 6 NAT64-wrapped addresses that safedial refuses: loopback, private, CGNAT, reserved and two metadata addresses.
- In both of its settings, it allows Azure's WireServer, `168.63.129.16`.
- It refuses a few addresses that safedial allows: AS112 `192.31.196.1`, and 6to4 or NAT64 of public addresses.

The log is `results/compare-ssrf.txt`.

In CI, the comparison run printed that log below its 3-line header with no difference (run [46537284539](../../results/ci/46537284539.txt)).
It did so on every unit leg: Go 1.26.11 on all four platforms, and Go 1.26.0 and 1.27.4 on Linux amd64.
In the same run, staticcheck and govulncheck from `tools/go.mod` were clean on `compare/`.
On a throwaway branch, one changed verdict in the log made the step fail on Linux amd64 and arm64 (run [46453774738](../../results/ci/46453774738.txt)).
`diff` printed that row.
By hand on the test Mac, an edit to the header alone left the step passing.
An unused function in `compare/main.go` failed staticcheck in `compare/`, and staticcheck from the root passed it.

## Wiki conversion

`TestWikiSync` runs `hack/wiki-sync.py` on `docs/wiki/` whenever `go test` finds python3.
The script turned the 9 pages into 9 wiki pages, a sidebar and a footer. Each inline link was a URL, an anchor or a wiki page.
In CI, `TestWikiSync` passed on Linux amd64 and arm64, macOS arm64 and Windows amd64 (run [46534261922](../../results/ci/46534261922.txt), Go 1.26.11).

Throwaway edits, by hand on the test Mac, with Go 1.26.11 and Python 3.14.7 (output in [#48](https://github.com/dbabi/safedial/pull/48)):

- A link to a missing page, `missing.md`, in a fenced code block of `Corpus.md` made the test fail. `hack/docs-lint.sh` passed on the same edit.
- With the script's own check removed, the test still failed on that link.
- The script leaves a link unconverted, and exits 0, when its label holds brackets, a space follows the `(` or a title follows the target. The test fails on each.
- A change that broke `hack/wiki-sync.py`, and nothing else, made `go test -race ./hack` fail without `-count=1`. Without the test's `os.Stat` of the script, the same command printed `(cached)` and passed.

## Regenerate

You need Go 1.26.0 or later, and shellcheck.

```sh
hack/results.sh 60s
```

It takes about 5 minutes. The connection benchmarks are capped at 2000 iterations and close with a reset, so they leave no TIME_WAIT sockets.

A second argument names another directory, such as `hack/results.sh 60s results/linux-amd64`.
The `results` workflow runs the script on Linux amd64 and arm64.
It runs every week, when started by hand, and on pull requests that change the script, `hack/bench-median.awk` or the workflow.
Each leg uploads its files as an artifact, `results-linux-amd64` or `results-linux-arm64`.
A leg that fails also uploads every `testdata/fuzz/` directory, as `crasher-linux-amd64` or `crasher-linux-arm64`.
A fuzz target writes an input that crashes it there.

To keep a Linux run, run the workflow at the commit of the Mac run, and commit each leg's files under `results/linux-amd64/` or `results/linux-arm64/`.
The workflow runs at the head of a branch or tag, not at a commit, so first push the Mac run's commit as a branch.
Then, with the GitHub CLI and write access to the repository, from the repository root:

```sh
gh workflow run results.yml --ref <branch>
gh run list --workflow results.yml --event workflow_dispatch --branch <branch> --limit 1 --json databaseId,headSha
gh run watch <run-id> --exit-status
rm -rf results/linux-amd64 results/linux-arm64
gh run download <run-id> -n results-linux-amd64 -D results/linux-amd64
gh run download <run-id> -n results-linux-arm64 -D results/linux-arm64
```

The run ID is the `databaseId` that `gh run list` prints. Check that its `headSha` is the Mac run's commit.
`gh workflow run` returns at once, and `gh run watch` waits for the run to end.
`gh run download` does not overwrite files, so the `rm -rf` line removes the old ones first.
