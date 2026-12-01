# Contributing

safedial is v0. New corpus cases are welcome; [Corpus](Corpus.md) gives the format.

## The short version

1. Open an issue before you start. Use a template: Bug or Task. Security problems go to [SECURITY.md](../../SECURITY.md), not to an issue.
2. Keep each change small, with a test that fails without it.
3. Run `go vet ./... && go test -race ./...`.
4. Run `hack/docs-lint.sh` if you changed a doc.

## How we work

1. Find or open the issue.
2. Branch from `main` as `issue-<n>-<slug>`, for example `issue-3-cli`.
3. Open a pull request with `Closes #<n>` in the body. Fill in the template: what changed, the tests you ran, the evidence and the risks.
4. Wait for CI. The `test` and `lint` checks must be green.
5. Squash merge.

Each issue has one `area/*` label, one `type/*` label and one `priority/*` label, and the milestone it belongs to.
`needs-human` means it waits on the owner. `blocked` means it waits on another issue; say which one in a comment.
A bug found after its milestone closed goes to an open milestone.

The board is the GitHub project "safedial" (Project 2 of `dbabi`). It is private until the owner opens it.
Until then, outside contributors find open work on the [milestones page](https://github.com/dbabi/safedial/milestones). Each milestone lists its issues, and each issue says when it is done.
Every issue is on the board.
An item moves Backlog, then Ready, then In progress, then In review, then Done.

- Backlog: planned, not ready to start.
- Ready: can start now. Issues labeled `needs-human` sit here until the owner does them.
- In progress: someone works on it. Move it here when you push the branch.
- In review: the pull request is open.
- Done: the pull request is merged and the issue is closed.

A security fix has no public issue: it starts from a draft advisory, as [SECURITY.md](../../SECURITY.md) says.

A ruleset protects `main`. Every change goes through a pull request, and pull requests merge by squash only.
Force pushes and branch deletion are blocked.

## Changing a check

A change that makes safedial allow an address it refused before needs three things:

- the RFC or IANA registry entry that says the address is globally reachable;
- a corpus case for it, with `"reason": "allowed"`;
- a line under Risks in the pull request.

A change that refuses more needs a corpus case and a test that shows the old code let it through.

A new corpus case changes the output of `compare/` too. CI fails until `results/compare-ssrf.txt` matches it: see [Corpus](Corpus.md#other-libraries).

## Commit messages

The first line is `area: what changed`, in the present tense, with the issue number: `check: refuse the AWS EKS Pod Identity address (#12)`.
The body says why, if the first line doesn't.

## Tests

- Tests listen only on 127.0.0.1, ports 18130 to 18139. They start their servers on first use.
- Each server takes the first free port in that range: `dnstest.Start` for DNS, `dnstest.Listen` for TCP. Read the port from the running server; never hard-code one. Two runs on one machine then take different ports. If all ten ports are busy, the tests fail with an error that names the range.
- Never connect off the machine. Dial loopback through `Dialer.Allow`, or use a `net.Dialer` whose `ControlContext` refuses the connection.
- Look names up through the test DNS server, `internal/dnstest`. Then no test sends a packet off the machine.
- The one exception is a local opt-in. `SAFEDIAL_SYSTEM_RESOLVER=1` makes `TestIPv4Spellings` ask the system resolver too. That resolver may send DNS queries for the test's host spellings to the machine's DNS servers. CI sets it in one Linux step, with `GODEBUG=netdns=cgo`, so that glibc reads the spellings. That step runs in a network namespace with only loopback, so CI sends nothing off the runner.
- Cap anything that opens many connections, and close them with `SetLinger(0)`.

Results go in [Testing and Gates](Testing-and-Gates.md), and the raw logs in `results/`.
