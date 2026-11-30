# Status

Updated 2026-11-30.

## v0: done

What works (each backed by a file in `results/`):
- `Dialer` (DialContext, Dial, Resolve, Transport; v0.2.1 builds the Transport fresh, see DECISIONS 21), `Check`, `DiscoverNAT64`, typed `Reason` errors.
- `safedial check` (cmd/safedial): per-answer verdicts, JSON, exit codes; never connects.
- The repository follows agentbox's GitHub layout and docs standard; Pin, the mascot.
- Test DNS server serving the 102-address corpus: all 77 bad DNS answers refused, 0 connection attempts
  (`results/test.txt`). Literal, IPv4-spelling, rebinding, redirect, TLS/SNI, own-address, budget and order tests pass
  under `-race`.
- By default no test sends a packet off the machine. One CI step opts in and runs the IPv4-spelling test through
  glibc's resolver, in a network namespace with only loopback (DECISIONS 23; the CI result is in Testing and Gates,
  and `results/` predates it until #53).
- Fuzz targets: `FuzzCheck`, `FuzzResolve`, `FuzzParseQuery`, 60 s each, clean (`results/fuzz.txt`).
- Benchmarks and examples (`results/bench.txt`, `results/bench-summary.txt`, `example_test.go`).
- README threat table and prior-art comparison, with a measured run against code.dny.dev/ssrf
  (`results/compare-ssrf.txt`).
- gofmt, go vet, shellcheck clean; coverage 98.1%.

Regenerate everything: `hack/results.sh 60s` (about 6 minutes). The `results` workflow runs it on Linux amd64 and
arm64, weekly, by hand and on pull requests that change the script, `hack/bench-median.awk` or the workflow, and
uploads the files (DECISIONS 32). They go under `results/linux-amd64/` and `results/linux-arm64/` when `results/` is
rerun for the release (#53), as Testing and Gates says (DECISIONS 33).

## Next

1. Corpus runners for more SSRF libraries (#4).
2. Milestone 6: CI on more platforms and Go versions, and Linux evidence (#30 to #34, #37, #53).
3. Optional `CachedInterfacePrefixes(ttl)` if a caller needs fewer allocations per dial (#35).
4. An independent review of the address lists (#27).

Every piece of work has an issue on the board, the GitHub project "safedial". Milestones carry the gates.

## Blocked

- The owner: upload the social preview (#5), save the wiki's first page (#6), turn on the board's workflows (#23), publish the advisory (#40).
