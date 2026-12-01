# Status

Updated 2026-11-30.

## v0: done

What works (each backed by a file in `results/`):
- `Dialer` (DialContext, Dial, Resolve, Transport; v0.2.1 builds the Transport fresh, see DECISIONS 21), `Check`, `DiscoverNAT64`, typed `Reason` errors.
- `safedial check` (cmd/safedial): per-answer verdicts, JSON, exit codes; never connects.
- The repository follows agentbox's GitHub layout and docs standard; Pin, the mascot.
- The GitHub wiki mirrors `docs/wiki/`. `TestWikiSync` runs the conversion on every pull request (DECISIONS 30; the CI
  result is in Testing and Gates, and `results/` predates it until #53).
- Test DNS server serving the 108-address corpus: all 82 bad DNS answers refused, 0 connection attempts
  (`results/test.txt`). Literal, IPv4-spelling, rebinding, redirect, TLS/SNI, own-address, budget and order tests pass
  under `-race`.
- By default no test sends a packet off the machine. One CI step opts in and runs the IPv4-spelling test through
  glibc's resolver, in a network namespace with only loopback (DECISIONS 23; the CI result is in Testing and Gates).
- `go.mod` asks for Go 1.26.0 or later and keeps 1.26.11 as its toolchain. CI runs the unit tests on 1.26.0, 1.26.11
  and the newest stable Go; staticcheck and govulncheck are pinned in `tools/go.mod` (DECISIONS 28; the CI result is in
  Testing and Gates). v0.1.0 to v0.2.1 still ask for 1.26.11; the next release carries the change (#36).
- CI runs `go vet` and `go test -race` on Linux amd64 and arm64, macOS arm64 and Windows amd64. On Linux a dummy
  interface holds a public IPv4 and a global IPv6 address, and `TestRealInterfaces` must refuse both, and a neighbour
  of each (DECISIONS 29; the CI result is in Testing and Gates, and `results/` predates it until #53).
- Fuzz targets: `FuzzCheck`, `FuzzResolve`, `FuzzParseQuery`, 60 s each, clean (`results/fuzz.txt`). Every push runs
  their seeds: each corpus address for `FuzzCheck`, and the nightly corpus, committed in each package's
  `testdata/fuzz/`. `FuzzResolve` requires one bad answer, own addresses included, to refuse the name (DECISIONS 25;
  the CI result is in Testing and Gates, and `results/` predates it until #53).
- Benchmarks and examples (`results/bench.txt`, `results/bench-summary.txt`, `example_test.go`).
  `results/bench-check-ab.txt` measures what #28's longer metadata list costs `Check` (DECISIONS 27).
- README threat table and prior-art comparison, with a measured run against code.dny.dev/ssrf
  (`results/compare-ssrf.txt`). CI fails when the run's output drifts from that file, and runs staticcheck and
  govulncheck on `compare/` too (DECISIONS 31; the CI result is in Testing and Gates).
- gofmt, go vet, shellcheck and docs-lint clean; coverage 97.6%.

Regenerate everything: `hack/results.sh 60s` (about 6 minutes). The `results` workflow runs it on Linux amd64 and
arm64, weekly, by hand and on pull requests that change the script, `hack/bench-median.awk` or the workflow, and
uploads the files (DECISIONS 32). They go under `results/linux-amd64/` and `results/linux-arm64/` when `results/` is
rerun for the release (#53), as Testing and Gates says (DECISIONS 33).

## Next

1. Corpus runners for more SSRF libraries, each `results/` file under the compare step's drift check (#4).
2. Milestone 6: Linux evidence (#34, #53).
3. Optional `CachedInterfacePrefixes(ttl)` if a caller needs fewer allocations per dial (#35).
4. An independent review of the address lists (#27).

Every piece of work has an issue on the board, the GitHub project "safedial". Milestones carry the gates.

## Blocked

- The owner: upload the social preview (#5), turn on the board's workflows (#23), publish the advisory (#40).
