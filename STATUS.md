# Status

Updated 2026-11-30.

## v0: done

What works (each backed by a file in `results/`):
- `Dialer` (DialContext, Dial, Resolve, Transport), `Check`, `DiscoverNAT64`, typed `Reason` errors.
- `safedial check` (cmd/safedial): per-answer verdicts, JSON, exit codes; never connects.
- The repository follows agentbox's GitHub layout and docs standard; Pin, the mascot.
- Test DNS server serving the 102-address corpus: all 77 bad DNS answers refused, 0 connection attempts
  (`results/test.txt`). Literal, IPv4-spelling, rebinding, redirect, TLS/SNI, own-address, budget and order tests pass
  under `-race`.
- Fuzz targets: `FuzzCheck`, `FuzzResolve`, `FuzzParseQuery`, 60 s each, clean (`results/fuzz.txt`).
- Benchmarks and examples (`results/bench.txt`, `results/bench-summary.txt`, `example_test.go`).
- README threat table and prior-art comparison, with a measured run against code.dny.dev/ssrf
  (`results/compare-ssrf.txt`).
- gofmt, go vet, shellcheck clean; coverage 98.1%.

Regenerate everything: `hack/results.sh 60s` (about 6 minutes).

## Next

1. Corpus runners for more SSRF libraries (#4).
2. Optional `CachedInterfacePrefixes(ttl)` if a caller needs fewer allocations per dial.
3. An independent review of the address lists.

## Blocked

- #5 and #6 need the owner: upload the social preview, and save the wiki's first page.
