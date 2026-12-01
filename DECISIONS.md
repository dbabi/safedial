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
   instead would be safe on the wire but would stop refusing mapped answers; strict wins. The FAQ (`docs/wiki/FAQ.md`)
   and the threat model's "Known false positive" (`docs/THREAT-MODEL.md`) state this false positive.

8. **Cloud metadata is its own reason, checked first, and includes addresses outside link-local**: Azure's WireServer
   `168.63.129.16` sits in public space and Alibaba's `100.100.100.200` in CGNAT. Both prior libraries allow the
   former.

9. **The own-address check reads the interface addresses on every dial.** SLAAC and privacy addresses change, and a
   cache would be a window. It costs 25 µs and 230 allocations on this Mac (`results/bench-summary.txt`), and 18 µs on
   linux/amd64 and 11 µs on linux/arm64, each with 49 allocations (CI run 46542884949), small next to any network
   round trip; `Dialer.OwnAddrs` lets a caller supply its own (cached) source. An IPv6 network counts as at least its
   /64 (a DHCPv6 /128 still covers its LAN; SLAAC neighbours share the /64). Own IPv4 networks are refused too, as in
   agentbox; for a private LAN that changes nothing, for a public one it refuses the neighbours.

10. **`Allow` skips every check, own-address included.** It is the one escape hatch (internal services, loopback test
    upstreams) and should be obviously total rather than subtly partial. An `OwnAddrs` error still fails the dial (24).

11. **`Transport()` sets `Proxy = nil`.** An environment proxy would resolve the name itself, after the check. A
    caller who sets a proxy back gets the proxy's address checked, not the target's; documented, not prevented.

12. **No scheme, port or host allowlists.** safeurl does those; they are URL policy, not dialing, and easy to add
    around an `http.Client`. Keeping safedial to the dial keeps the contract small.

13. **Tests run their own DNS server (`internal/dnstest`, ~220 lines, no dependency)**, plus HTTP and TLS upstreams,
    all on 127.0.0.1 in a fixed range, 18130 to 18139, kept clear of other local services. Each server takes the first
    free port in the range (35). The servers start on first use rather than in TestMain, because fuzz workers re-run
    the test binary: with one worker per CPU, they would use up the range.

14. **No VM.** Nothing here needs KVM or a sandbox runtime: the checks are pure functions and the dial tests use
    loopback with `Allow`.

15. **Tests never connect off-box.** Incident: an early `TestIPv4Spellings` dialed whatever the system resolver made
    of each spelling, and macOS reads `0177.0.0.1` as decimal `177.0.0.1` (glibc reads octal, 127.0.0.1), so one TCP
    SYN went to 177.0.0.1:18131 and timed out. Fixed the same hour: that test now only resolves, through a dialer
    whose `ControlContext` refuses every connection, and every other test either uses that dialer or dials loopback
    through `Allow`. The macOS reading is itself a finding: a URL validator using inet_aton semantics and a resolver
    using macOS's would disagree. Resolving still sent DNS queries off the machine, so the test's system-resolver half
    is now opt-in (23).

16. **`hack/results.sh` caps the connection benchmarks, and they close with RST.** The first uncapped run exhausted
    the shared Mac's ephemeral ports with TIME_WAIT sockets for a few seconds. `BenchmarkDial` and `BenchmarkHTTPGet`
    have no cap of their own: they loop with `b.Loop()`. `hack/results.sh` caps them at 2000 iterations, with
    `-benchtime 2000x`. `noTimeWait` sets `SO_LINGER 0` on each connection they open.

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

24. **An `OwnAddrs` error fails the dial, even when `Allow` covers every answer** (#37). `Resolve` calls `OwnAddrs`
    once, before it checks any answer, and a failed call fails it with `safedial: own addresses: <err>`. Calling it
    only for answers outside `Allow` would save the read on allowed dials. But a broken source would then fail only
    some dials, and a program whose tests dial only allowed upstreams would not see it. A test pins the error. Other
    new tests pin three promises that no test checked: `Allow` skips the own-address check (10), each `Resolve` calls
    `OwnAddrs` once (9), and a ULA NAT64 prefix such as `fd00:64::/96` stays refused as `private`, as the
    `Dialer.NAT64Prefixes` doc and the Checks page say.

25. **The fuzz targets check the corpus on every push, and their nightly corpus is committed** (#33). `go test` runs
    each fuzz target on its seeds, so the seeds are what every push checks. `FuzzCheck` takes every corpus address as
    a seed, so its wrapping checks, which `TestCheckCorpus` lacks, cover each IPv4 case. `FuzzResolve` holds
    `Resolve` to its doc comment. An answer that fails `Check`, is an own address, or wraps one through NAT64 or 6to4
    must refuse the name, with a `*RefusedError` for the first such answer. Otherwise `Resolve` returns every answer, in
    order, without duplicates. Before, it checked only what `Resolve` returned, so a `Resolve` that skipped a bad answer
    instead of refusing the name passed, and so did one that skipped the own-address check of a wrapped address. Its
    seeds pair `8.8.8.8` with an address in the own prefix, and with NAT64 and 6to4 of an own address: no input in the
    nightly corpus fails when that inner check is dropped (Testing and Gates). The nightly jobs keep their corpus in
    the Actions cache, which drops an entry unused for 7 days, and GitHub turns a public repository's schedules off
    after 60 days without activity. GitHub's API can't download a cache entry, so each job also uploads its corpus as
    an artifact. The cache's corpus is committed in each package's `testdata/fuzz/<target>/`, where `go test` runs it
    as seeds too. The committed copy is a snapshot; `fuzz.yml` says how to refresh it from a later run.

26. **The metadata list takes addresses from cloud-init as well as from the providers' docs, and zones stay checked
    first** (#28). GCP's `fd20:ce::254` (IPv6-only instances), Oracle's `fd00:c1::a9fe:a9fe`, Scaleway's
    `169.254.42.42` and `fd00:42::42`, and OpenStack's `fe80::a9fe:a9fe` were refused already, as `private` or
    `link-local`, so a program that logs `errors.Is(err, safedial.Metadata)` missed them. Listing them changes only
    the reason: no address passes or fails that did not before. Oracle's docs list only `169.254.169.254`; the Oracle
    IPv6 and Scaleway addresses come from cloud-init's `DataSourceOracle` and `DataSourceScaleway`, which fetch
    metadata on real instances. Nova's docs reach OpenStack's address with a zone, as `[fe80::a9fe:a9fe%25ens2]`.
    `classify` still refuses any zone before it reads the list, since a zoned address is scoped to one link whatever
    it is. So only the zone-less form, the one a DNS answer can carry, is `metadata`, and a corpus case pins the zoned
    form as `zoned`. #27 reviews the whole list against the providers' docs.

27. **The metadata list stays one list, scanned in order for every address** (#28). So each new entry slows `Check`
    for every address that is not on the list, not only for metadata addresses. A NAT64 or 6to4 address pays twice:
    once for itself and once for the IPv4 address inside. Testing and Gates gives the cost of #28's five entries. The
    laptop could not be made idle, so the code before and after #28 took turns on it, and the other jobs slowed both
    alike. The cost is small next to a dial, which also reads the interface addresses and connects. A list per
    address family would shorten each scan; it waits until a caller needs it.

28. **`go.mod` asks for Go 1.26.0, develops on 1.26.11, and CI tests both ends** (#30). Since Go 1.21 the `go` line is
    a minimum: under `GOTOOLCHAIN=local` an older Go refuses the module, and `go get` raises an importer's own `go`
    line to it. So `go 1.26.11` locked out Go 1.26.0 to 1.26.10 and passed a patch-level minimum on to every module
    that imports safedial. The line is now `go 1.26.0`, in `compare/go.mod` too, because every unit leg runs
    `compare/`. 1.26 is the oldest Go release that still gets security fixes. Go 1.24 and 1.25 pass the static checks
    (Testing and Gates), but they get no fixes, and the `go` line also sets the language version and the GODEBUG
    defaults of safedial's own tests and of `safedial check`. Below 1.26, `urlstrictcolons=0` would let the command's
    `url.Parse` read `http://localhost:1:2/` as the host `localhost:1`. `toolchain go1.26.11` keeps the development
    version. Go ignores the line in a module that imports safedial, and setup-go reads it before the `go` line, so
    lint, fuzz and the two existing unit legs still run 1.26.11, and govulncheck checks a patched standard library.
    Two more amd64 legs set `go-version` instead, to `1.26.0` and `stable`. setup-go exports `GOTOOLCHAIN=local`, so
    the floor leg can't switch up to the toolchain line, and a step fails unless that leg runs the `go` line itself.
    An `include` entry that changes no value of the original matrix merges into an existing leg instead of adding
    one, so the matrix gains `go: ['']` and the new legs differ in it. staticcheck and govulncheck moved from
    `go run pkg@version` in `ci.yml` to `tool` lines in `tools/go.mod`, run with `go tool -modfile`, because
    Dependabot updates a go.mod and not a `run:` line. The two tools share one module graph, so staticcheck builds
    against the newer `golang.org/x/tools` that govulncheck needs. A go.mod alone is not enough. `go mod tidy` marks
    a `tool` line's module `// indirect`, and Dependabot's version updates skip an indirect requirement unless an
    `allow` rule sets `dependency-type` to `all` or `indirect`. Support for `tool` lines, dependabot-core issue 12050,
    is still open. So `/tools` has its own `dependabot.yml` entry, whose `allow` rule names only `honnef.co/go/tools`
    and `golang.org/x/vuln`. `golang.org/x/tools` and the rest move only as far as those two need, so a version
    update can't move x/tools alone and break the staticcheck build. The rule also limits Dependabot's security pull
    requests for `/tools` to those two modules. Its alerts still cover the rest, and none of them reaches users:
    `tools/` is its own module, which only the lint job runs.

29. **CI runs the unit tests on macOS and Windows too, and on Linux `TestRealInterfaces` gets global addresses to
    refuse** (#32). The platforms differ where safedial cares: resolvers read IPv4 spellings differently, and interface
    lists differ. The `unit` matrix adds `macos-26` and `windows-2025`, pinned to an OS version like the Ubuntu labels,
    so a new OS version comes in a pull request, not when GitHub moves a `-latest` label. `test` still needs every leg,
    so the ruleset, which requires only `test` and `lint`, needs no change. On Windows, Go's `syscall.ECONNREFUSED` is
    an invented errno that no connect returns, so `TestRefusedPortReportsLastError` matches `WSAECONNREFUSED`, 10061,
    there. The standard library has no name for it, and `golang.org/x/sys` would be safedial's first dependency. Git for
    Windows checks text files out with CRLF line endings by default. dash then reads `set -u` with a carriage return and
    stops with status 2, so both docs-lint tests failed on the first Windows run. `.gitattributes` keeps shell scripts
    at LF on every checkout. The Markdown files stay CRLF there, and `docs-lint.sh` reads them as it reads LF.
    `docs-lint.sh` also prints its findings with `printf '%s'` instead of `echo`: dash's `echo` reads backslash escapes,
    so it turned the `\001` in a Windows temporary path into a control character. No interface address on the four
    runners passes the static checks, so `TestRealInterfaces` would check nothing in CI and still pass, as it did on
    Linux before. Now both Linux legs add a dummy interface with `81.2.69.10/24` and `2a01:4f8:c010:1234::5/64`, the
    networks `TestOwnAddresses` uses, and set `SAFEDIAL_MIN_OWN=2`. The test fails when fewer addresses pass the static
    checks than that. With no minimum and no passing address, it skips and says why. The addresses are public: the
    static checks refuse the documentation ranges before the own-address check ever sees them. For each passing address,
    the test also checks that a neighbour in its network is refused as `own-prefix`, counting an IPv6 network as at
    least its /64, as `ownCheck` does. That half of `ownCheck` had never run on real interface data. The test only
    resolves IP literals, so it connects nowhere, and a dummy interface drops whatever is routed to it.

30. **The wiki conversion runs in `go test`, so every pull request tests it** (#24). No pull request ran
    `hack/wiki-sync.py`: the `wiki` workflow runs it by hand and after a merge that changes the wiki. `docs-lint.sh`
    catches a relative link to a missing file, but it skips fenced code blocks, and the script converts links there too.
    So a link to a missing page in a code block, or a change that broke the script, failed only on the first sync after
    the merge. `TestWikiSync` runs the script into a temporary directory, as `TestMascotReproducible` runs `mascot.py`.
    So the `unit` job's `go test` step runs it with no change to `ci.yml`, and so does a contributor's `go test ./...`.
    Go caches a test result by the files that the test process opens or stats, and only python3 reads the script, so the
    test stats it: a change to the script alone reruns the test. It skips where python3 is missing. The test checks the
    output itself instead of trusting the script's own check: one page per file, `README.md` as `Home.md`, the sidebar
    and the footer, and every inline link a URL, an anchor or a wiki page. It finds a link by the `](` and the target
    alone. The script's pattern needs the whole `[label](target)`, so it leaves a link relative when its label holds
    brackets, a space follows the `(` or a title follows the target. No page has such a link today; the test fails on
    each kind. A link in a code block to a missing file that is not a wiki page still passes: the script turns it into a
    github.com URL, and nothing checks that URL.

31. **CI fails when the comparison drifts from `results/compare-ssrf.txt`, and lints and scans `compare/`** (#26).
    `compare/main.go` exits 0 whatever it prints. So a Dependabot pull request that moved `code.dny.dev/ssrf` to a
    version with other verdicts would pass CI, and the file and the prior-art comparison in Testing and Gates would go
    stale. The compare step now pipes `go run .` into `diff` against the file below its 3 header lines.
    `hack/results.sh` writes those: the command; the date, machine and Go version, which differ on every run; then a
    blank line. The rest is a pure function of the corpus and the two checks, so every unit leg must print the same
    bytes. Git for Windows checks text files out with CRLF line endings, so `.gitattributes` keeps `results/*.txt` at
    LF, as it keeps shell scripts. `shell: bash` runs the step with pipefail, so a `go run` that fails fails the step
    too. A pull request that changes a verdict now rewrites the file, and so does one that adds a corpus case, since
    the summary line counts the cases. `./...` stops at a nested module's `go.mod`, so the lint job's staticcheck and
    govulncheck saw only the root module, which has no dependencies. Two more steps run them with
    `working-directory: compare`, in the one module with a third-party dependency. They build the tools from
    `tools/go.mod`, as the root steps do (DECISIONS 28). `-modfile` applies only to that build: each tool loads
    `compare/`'s packages with `compare/go.mod`. #4's runners add a `diff` line to the step for each `results/` file
    they write.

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

35. **Each test server takes the first free port in 18130-18139 when it starts, and the tests read the port from the
    server** (#34). With one fixed port per server, a second `go test` on the same machine, such as another agent
    testing another branch, failed with `bind: address already in use`. Ports the kernel picks (`127.0.0.1:0`) would
    fix that too, but they could be anywhere; the range stays the rule (13). `internal/dnstest` tries the ports in
    order, for UDP in `Start` and for TCP in `Listen`. The upstreams are `httptest.Server` values on that listener,
    because `httptest.NewUnstartedServer` first listens on a port the kernel picks. A run holds at most three UDP ports
    (a DNS server in each of three packages) and three TCP ports (the two upstreams and a refused-port probe), so three
    runs fit at once. With no port free, the tests fail with an error that names the range.
    `TestRefusedPortReportsLastError` needs a port where nothing listens. It takes one from the top of the range with
    `ListenTop`, closes it and dials it. Servers fill the range from the bottom, so they reach that port only when the
    range is nearly full. Another run's probe could hold it during the dial, but a probe is open for only microseconds.

36. **`docs/design/` holds the design record and the v1 plan, beside DECISIONS.md and STATUS.md** (#56). safedial had
    no design record in agentbox's shape, and its milestones ended before a release other people could install and
    use. `docs/design/ARCHITECTURE.md` gives each subsystem's decisions, evidence and limits, the security model and
    the failure modes. `docs/design/PLAN.md` gives the defaults, the milestones with their gates and effort, what only
    the owner can do and the kill test. DECISIONS.md still says why each built behaviour is the way it is, and
    STATUS.md stays the short current state. docs/STYLE.md keeps work estimates off the reader pages, so they live only
    in `docs/design/`, and `hack/docs-lint.sh` applies only its privacy rules there, as it does to DECISIONS.md and
    STATUS.md. ARCHITECTURE's out-of-scope section lists what v1 leaves out and why. This entry records the items there
    that cite no other decision: HTTP/3 and QUIC, a `Deny` field, `CachedInterfacePrefixes`, prebuilt binaries and the
    release workflow they need, more libraries in `compare/`, measurements that leave the machine, running the tests
    on Android, iOS or the BSDs, a mutation-testing score, checking pooled connections again when interface addresses
    change, and ports to other languages. `CachedInterfacePrefixes` (#35) is out of scope for v1. `Dialer.OwnAddrs`
    already takes a cached source, and adding the helper later is a compatible change. At the median, a new loopback
    connection takes 36 µs longer than with `net.Dialer` on linux/amd64 and 17 µs longer on linux/arm64
    (CI run 46542884949). That is under the 100 µs of the kill test's speed clause, which reopens #35. From v0.3.0 on,
    tags are annotated and signed with the owner's SSH key on the owner's machine, never in CI, so no workflow holds
    the key or pushes a tag. The signature shows who tagged; the Go checksum database still checks what `go get`
    downloads. Each tag is verified against `.github/allowed_signers` and the key on the owner's GitHub account.
    Milestone 6 adds the key to both, and a ruleset that protects `v*` tags. v0.3.0, the v1 candidate, tries the
    signing before v1.0.0, and v0.1.0 to v0.2.1 stay unsigned.
