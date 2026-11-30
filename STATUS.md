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
  and `results/` predates it until #31).
- `go.mod` asks for Go 1.26.0 or later and keeps 1.26.11 as its toolchain. CI runs the unit tests on 1.26.0, 1.26.11
  and the newest stable Go; staticcheck and govulncheck are pinned in `tools/go.mod` (DECISIONS 28; the CI result is in
  Testing and Gates). v0.1.0 to v0.2.1 still ask for 1.26.11; the next release carries the change (#36).
- Fuzz targets: `FuzzCheck`, `FuzzResolve`, `FuzzParseQuery`, 60 s each, clean (`results/fuzz.txt`).
- Benchmarks and examples (`results/bench.txt`, `results/bench-summary.txt`, `example_test.go`).
- README threat table and prior-art comparison, with a measured run against code.dny.dev/ssrf
  (`results/compare-ssrf.txt`).
- gofmt, go vet, shellcheck clean; coverage 98.1%.

Regenerate everything: `hack/results.sh 60s` (about 6 minutes).

## Next

1. Corpus runners for more SSRF libraries (#4).
2. Milestone 6: CI on more platforms, and Linux evidence (#31 to #34, #37).
3. Optional `CachedInterfacePrefixes(ttl)` if a caller needs fewer allocations per dial (#35).
4. An independent review of the address lists (#27).

Every piece of work has an issue on the board, the GitHub project "safedial". Milestones carry the gates.

## Blocked

- The owner: upload the social preview (#5), save the wiki's first page (#6), turn on the board's workflows (#23), publish the advisory (#40).
