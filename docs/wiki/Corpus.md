# Corpus

`testdata/corpus.json` lists the addresses a hostile name server might answer, with what safedial does with each.
Other SSRF libraries can run against it.

## Format

```json
{"addr": "64:ff9b::a9fe:a9fe", "reason": "nat64", "inner": "169.254.169.254", "inner_reason": "metadata"}
```

| Key | Meaning |
|---|---|
| `addr` | the address, as `netip.ParseAddr` reads it |
| `reason` | the reason name from [Checks](Checks.md), or `allowed` |
| `inner`, `inner_reason` | the IPv4 address a NAT64, 6to4 or mapped address carries, and its reason |
| `literal_only` | `true` when DNS can't answer it, as with a zone |
| `note` | why the case is there |

For every case whose reason is not `allowed`, a library should refuse the address.
The `allowed` cases check that it does not refuse too much: NAT64 and 6to4 of public addresses, and the edges of each range.

## How safedial runs it

- `TestCheckCorpus` runs every case through `Check`.
- `TestDNSCorpus` serves every case but the zoned literals from the in-process DNS server. It dials each bad answer, alone and next to `8.8.8.8`, and resolves each allowed one without dialing it.
- `TestLiteralCorpus` dials every refused case as an IP literal.
- `FuzzCheck` takes every case's address as a seed, so each `go test` checks its properties on all of them. For an IPv4 case, it also checks the case's NAT64, 6to4 and mapped forms.

## Other libraries

`compare/` is a separate Go module. It runs the corpus through `code.dny.dev/ssrf` and prints the cases where the two disagree:

```sh
cd compare && go run .
```

To add a library, add a column there. Keep it to checks that need no network.

CI runs it on every pull request and every push to `main`. The step fails when the output differs from `results/compare-ssrf.txt` below the file's 3-line header.
So a pull request that adds a case or changes a verdict also rewrites that file. `hack/results.sh` rewrites it, with the rest of `results/`.
