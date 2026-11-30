# Agent instructions

These rules apply to Codex, Claude and every other agent working in this repository.

## Docs

- Every change to `README.md`, `SECURITY.md`, `docs/THREAT-MODEL.md`, `docs/wiki/*.md` or `mascot/README.md` follows [docs/STYLE.md](docs/STYLE.md).
- Run `hack/docs-lint.sh` before you push a docs change. It must pass. CI runs it in the `lint` job.

## Changes

The full flow is in [docs/wiki/Contributing.md](docs/wiki/Contributing.md). In short:

1. Every change starts with a GitHub issue.
2. Branch from `main` as `issue-<n>-<slug>`. Never push to `main`.
3. Run `go vet ./... && go test -race ./...`.
4. Open a pull request with `Closes #<n>` in the body.
5. Merge only when the `test` and `lint` jobs are green. Squash merge.

## Safety

- Tests touch only this machine. Listeners bind 127.0.0.1, ports 18130 to 18139. Each test server takes the first free port in that range, so tests read the port from the server and never hard-code one.
- The one exception is a local opt-in. `SAFEDIAL_SYSTEM_RESOLVER=1` makes `TestIPv4Spellings` ask the system resolver too. That resolver may send DNS queries for the test's host spellings to the machine's DNS servers. Leave it unset. CI sets it in one Linux step, in a network namespace with only loopback, so CI sends nothing off the runner.
- No real credentials anywhere.
- A change that makes a check allow more needs a corpus case and the registry entry that justifies it.
- Record each design decision and why in [DECISIONS.md](DECISIONS.md). Keep [STATUS.md](STATUS.md) current.
