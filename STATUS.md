# Status

Updated 2026-11-29.

## v0: done

What works (each backed by a file in `results/`):
- `Dialer` (DialContext, Dial, Resolve, Transport), `Check`, `DiscoverNAT64`, typed `Reason` errors.
- Test DNS server serving the 102-address corpus: all 77 bad DNS answers refused, 0 connection attempts
  (`results/test.txt`). Literal, IPv4-spelling, rebinding, redirect, TLS/SNI, own-address, budget and order tests pass
  under `-race`.
- Fuzz targets: `FuzzCheck`, `FuzzResolve`, `FuzzParseQuery`, 60 s each, clean (`results/fuzz.txt`).
- Benchmarks and examples (`results/bench.txt`, `results/bench-summary.txt`, `example_test.go`).
- README threat table and prior-art comparison, with a measured run against code.dny.dev/ssrf
  (`results/compare-ssrf.txt`).
- gofmt, go vet, shellcheck clean; coverage 98.1%.

Regenerate everything: `scripts/results.sh 60s` (about 6 minutes).

## Next

1. A CLI: `safedial check <url>` printing the resolved answers and each verdict.
2. Package the corpus for other libraries: a JSON schema note and a runner for Python `advocate` or similar.
3. Optional `CachedInterfacePrefixes(ttl)` if a caller needs fewer allocations per dial.
4. Linux run of the test suite (Go's pure resolver, glibc inet_aton spellings), e.g. in a Lima VM.

## Blocked

Nothing.
