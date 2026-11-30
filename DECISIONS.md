# Decisions

Each entry: what was decided, and why. Newest last.

1. **Standard library only; module `github.com/dbabi/safedial`.** Nothing here needs more. The prior-art comparison
   lives in `compare/`, a separate module, so its dependency on `code.dny.dev/ssrf` never reaches users.

2. **Check the whole answer set before any dial, and refuse the name if any answer fails** (as agentbox's rootd does).
   A Control-hook check (code.dny.dev/ssrf, safeurl) is also rebinding-safe per connection, but it lets the dialer fall
   through to the next answer, and it can't tell the caller which addresses it accepted. A name that answers both a
   public and an internal address is hostile or broken; either way it shouldn't be fetched. Deciding once also gives
   `Resolve`, which returns exactly the accepted set, so a firewall can pin it (agentbox's nft destination sets).

3. **Dial IP literals, never the name.** `DialContext` passes `netip.AddrPort.String()` to the inner `net.Dialer`, so
   the system resolver is never asked again. TLS stays in `http.Transport`, which sets SNI and verifies the certificate
   against the URL's host, not the address, and writes the URL's Host header. Tested with a TLS upstream on
   127.0.0.1 whose certificate names example.com.

4. **One budget per dial, resolution included (default 10 s), each address getting an even share of what is left.**
   From agentbox `internal/dial`. Sequential, in the resolver's order (Go's resolver sorts by RFC 6724), not Happy
   Eyeballs: "dial exactly the checked addresses, in order" is the contract, and a blackholed first address costs at
   most its share. The caller's context still wins.

5. **`Reason` is a small integer type that implements `error`; `*RefusedError` unwraps to its reasons.** That gives
   one typed error per refusal reason (`errors.Is(err, safedial.Loopback)`) without fifteen struct types, and a
   wrapped address (NAT64, 6to4, mapped) matches both its own reason and the inner one. Reason names are stable
   strings, used by the corpus.

6. **Unwrap NAT64 and 6to4 and check the IPv4 inside; don't refuse them wholesale.** Refusing `64:ff9b::/96` breaks
   NAT64-only (IPv6-only + DNS64) networks, which are common on mobile and in some clouds; allowing it wholesale, as
   code.dny.dev/ssrf's documented option does, lets `64:ff9b::a9fe:a9fe` reach the metadata service. Measured in
   `results/compare-ssrf.txt`. `64:ff9b:1::/48` (RFC 8215 local-use) is refused outright: its IPv4 side is whatever a
   local translator decides. Network-specific prefixes are unwrapped when configured (`NAT64Prefixes`) or discovered
   (`DiscoverNAT64`, RFC 7050, from agentbox). Teredo (`2001::/32`) is refused with the rest of `2001::/23`: its IPv4
   endpoint is obfuscated and relay-chosen.

7. **IPv4-mapped answers are refused whatever they map**, including `::ffff:8.8.8.8`. They are the classic filter
   bypass. Go's resolver keeps an A answer as 4 bytes and a mapped AAAA answer as mapped
   (checked in `internal/dnstest`), so DNS answers are told apart correctly. Cost: Go's *pure* resolver returns
   `/etc/hosts` IPv4 entries in mapped form, so those are refused too (a false positive, never a bypass). Unmapping
   instead would be safe on the wire but would stop refusing mapped answers; strict wins, and the README says so.

8. **Cloud metadata is its own reason, checked first, and includes addresses outside link-local**: Azure's WireServer
   `168.63.129.16` sits in public space and Alibaba's `100.100.100.200` in CGNAT. Both prior libraries allow the
   former.

9. **The own-address check reads the interface addresses on every dial.** SLAAC and privacy addresses change, and a
   cache would be a window. It costs 17-27 µs and 230 allocations on this Mac (`results/bench-summary.txt`), small next
   to any network round trip; `Dialer.OwnAddrs` lets a caller supply its own (cached) source. An IPv6 network counts
   as at least its /64 (a DHCPv6 /128 still covers its LAN; SLAAC neighbours share the /64). Own IPv4 networks are
   refused too, as in agentbox; for a private LAN that changes nothing, for a public one it refuses the neighbours.

10. **`Allow` skips every check, own-address included.** It is the one escape hatch (internal services, loopback test
    upstreams) and should be obviously total rather than subtly partial.

11. **`Transport()` sets `Proxy = nil`.** An environment proxy would resolve the name itself, after the check. A
    caller who sets a proxy back gets the proxy's address checked, not the target's; documented, not prevented.

12. **No scheme, port or host allowlists.** safeurl does those; they are URL policy, not dialing, and easy to add
    around an `http.Client`. Keeping safedial to the dial keeps the contract small.

13. **Tests run their own DNS server (`internal/dnstest`, ~150 lines, no dependency)** on 127.0.0.1:18130, plus HTTP
    and TLS upstreams on 18131 and 18132, a fixed range kept clear of other local services. The servers start on first use rather than in
    TestMain, because fuzz workers re-run the test binary and would collide on the fixed ports.

14. **No VM.** Nothing here needs KVM or a sandbox runtime: the checks are pure functions and the dial tests use
    loopback with `Allow`.

15. **Tests never connect off-box.** Incident: an early `TestIPv4Spellings` dialed whatever the system resolver made
    of each spelling, and macOS reads `0177.0.0.1` as decimal `177.0.0.1` (glibc reads octal, 127.0.0.1), so one TCP
    SYN went to 177.0.0.1:18131 and timed out. Fixed the same hour: that test now only resolves, through a dialer
    whose `ControlContext` refuses every connection, and every other test either uses that dialer or dials loopback
    through `Allow`. The macOS reading is itself a finding: a URL validator using inet_aton semantics and a resolver
    using macOS's would disagree. Resolving still sent DNS queries off the machine, so the test's system-resolver half
    is now opt-in (23).

16. **Connection benchmarks are capped and close with RST.** The first uncapped run exhausted the shared Mac's
    ephemeral ports with TIME_WAIT sockets for a few seconds. They now run 2000 iterations and set `SO_LINGER 0`.

17. **The corpus is data (`testdata/corpus.json`)**, with reason names and inner addresses, so other libraries can run
    it; `compare/` already does for code.dny.dev/ssrf (pure function, no network). safeurl's check is unexported and
    only reachable by dialing, so it is compared from its source, not run.

18. **The repository follows agentbox's GitHub layout and docs standard** (#1). The README keeps the standard's order
    and stands alone; the full threat table is in `docs/THREAT-MODEL.md`; range lists, options and comparisons are in
    `docs/wiki/`, mirrored to the GitHub wiki; every number lives in `docs/wiki/Testing-and-Gates.md`, so a rerun
    changes one page. `hack/docs-lint.sh` and `hack/wiki-sync.py` are agentbox's, with safedial's file list and the
    private-path rule widened to `/Volumes/` and `/home/`. Scripts moved from `scripts/` to `hack/` to match.

19. **A mascot drawn by a script** (#2). Pin, a rotary dial with a push-pin, is a cousin of agentbox's Snib and shares
    its palette. `hack/mascot.py` draws every file from small grids with the standard library alone (zlib and struct
    for PNG), so there is no image editor state to lose, and a Go test checks the committed files are what it draws.
    The wordmark has a drop shadow instead of Snib's outline: an outline fills the 1 px gaps of a 5 x 7 font.

20. **`safedial check` resolves once and checks each answer through the public API** (#3). It looks the name up with
    the Dialer's resolver, then passes each answer to `Dialer.Resolve` as an IP literal, which runs the full check
    (own addresses included) with no second lookup. So the command shows every answer's verdict, not only the first
    refusal, and can't drift from what a dial would do. It never connects. Exit status 0/1/2 (allowed, refused,
    error) makes it usable in scripts. NAT64 discovery is off by default because it sends a DNS query of its own.

21. **`Transport()` builds a new `http.Transport` instead of cloning `http.DefaultTransport`** (GHSA-j6p4-cq9p-6rm2).
    `Clone` copies `DialTLSContext`, `DialTLS` and `TLSNextProto`. A program that set any of them on
    `http.DefaultTransport`, for example with `http2.ConfigureTransport`, got HTTPS that connected without the checks,
    and a program that replaced `http.DefaultTransport` with another `RoundTripper` got a panic. A fresh Transport with
    the default settings has none of the hooks. The cost: settings a program changed on `http.DefaultTransport` don't
    carry over either; it sets them on the returned Transport.

22. **Every piece of work is an issue, tracked as agentbox tracks it** (#21). Each issue has one `area/*`, one
    `type/*` and one `priority/*` label and a milestone; milestone descriptions start with `Gate:`, so a milestone is
    done when its gate holds, not when its issues run out. Every issue is on the private board, Project 2, with
    agentbox's five Status columns. Work done before the repository tracked issues has closed retroactive issues (#11 to
    #20, #25) that name the commit or release. A bug found after its milestone closed goes to an open milestone. A
    security fix starts from a draft advisory instead of a public issue (#10, #40). GitHub's default `bug`,
    `documentation` and `enhancement` labels were deleted: the `type/*` labels cover them, and agentbox has none.

23. **`TestIPv4Spellings` asks the system resolver only when `SAFEDIAL_SYSTEM_RESOLVER=1`** (#29). The system
    resolver is the point of the test, but it sends the names it can't parse to the machine's DNS servers: `127.0.0.1.`
    on macOS, `0x7f.1` and `0x7f000001` from Go's own resolver on Linux. In CI they leave the runner, through its stub
    resolver or straight to the cloud's DNS server. So by default the test resolves through the test DNS server alone,
    and no test sends a packet off the machine. One CI step, on Linux amd64, sets the variable and
    `GODEBUG=netdns=cgo`. glibc then reads the spellings, where Go's own resolver read them in CI before, and the step
    fails unless `127.1` is refused as loopback. That step runs the test binary in a network namespace with only
    loopback, so CI sends nothing off the runner either. The check needs no network: glibc reads the numeric spellings
    with inet_aton before any DNS lookup, and the names it can't read fail as DNS errors, which the test accepts. A
    daemon's Unix socket would reach past the namespace, so the step first checks that the hosts modules in
    `/etc/nsswitch.conf` are `files dns` and that nscd isn't running. Only a local run with the variable set may send
    queries, and they carry only the test's spellings. Each lookup has its own 2 s context deadline: `Resolve` never
    reads `Budget`, so the `Budget` the test set limited nothing.

32. **`hack/results.sh` writes to the directory it is given, and a weekly workflow runs it on Linux** (#31). Every
    file in `results/` came from one Mac, and the Linux evidence was a CI log, which GitHub keeps for 90 days at most.
    The script's second argument names the directory, `results/` by default; a relative one is taken from the caller's
    directory. The `results` workflow runs the script on `ubuntu-26.04` and `ubuntu-26.04-arm` every week and when
    started by hand, and each leg uploads its directory. It commits nothing: like every workflow here but `wiki`, it
    can only read the repository. Artifacts expire like logs, so a run worth keeping comes in through a pull request,
    under `results/linux-amd64/` and `results/linux-arm64/`. A Linux run then never overwrites the Mac files, and line
    2 of each file names the machine. It is not a `ci` job: it fuzzes for 3 minutes, and what it makes is files to
    keep, not a check for each pull request. Only a pull request that changes the script, its awk file or the
    workflow runs it, so a change is tried on Linux before it merges. Without that, nothing could start a new
    workflow before it merged: GitHub looks a workflow's file name up on `main`, and a workflow has no ID until it
    has run. The script now writes `bench-summary.txt` too, with `hack/bench-median.awk`: the median of each column
    over each benchmark's runs. awk is on macOS and Ubuntu, and benchstat, which does the same, would be a tool
    fetched at run time. No script wrote the old file: its first line named no command, and its B/op and allocs/op
    columns were each benchmark's first run, not the median. The script's lint step failed only when gofmt or
    docs-lint did. `set -e` ignores a failure before `&&`, so a `go vet` or shellcheck failure let the step pass. Each
    check now returns on its own failure.

33. **A Linux run kept as evidence starts on a branch at the Mac run's commit** (#31). `gh workflow run` takes a branch
    or tag, not a commit, and without `--ref` it runs the head of `main`. The files' headers name the machine but not
    the commit. So the Regenerate steps in Testing and Gates push the Mac run's commit as a branch, start the workflow
    there, and check the run's `headSha` before they download. `--event workflow_dispatch` leaves out a pull
    request's run of the same branch: its `headSha` is the branch head, but it tests the merge with `main`.
    `gh run download` refuses to overwrite a file, so the steps empty both directories first. The rerun itself is #53.

34. **A failed `results` leg uploads every `testdata/fuzz/` directory as its own artifact** (#31). A fuzz crash writes
    its input there, outside the results directory, and the runner's checkout is gone when the job ends. `fuzz.yml`
    fuzzes on amd64 only, so this workflow is the only one that fuzzes on arm64. The step is the one in `fuzz.yml`.
    Its artifact, `crasher-linux-<arch>`, is separate, so `results-linux-<arch>` stays flat for `gh run download -D`.
    It also holds any seeds committed under `testdata/fuzz/`; the crasher is the file that `fuzz.txt` names.
