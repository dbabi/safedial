# Roadmap

Milestones in order. Each has a status: done, in progress, next or planned.

1. **Checks and pinned dialing — done.** `Check`, `Dialer`, `Transport`, `Resolve`, `DiscoverNAT64`, typed reasons, the corpus, the in-process DNS server, fuzz targets and benchmarks. Released as v0.1.0.
2. **Repository in the agentbox style — in progress.** The docs standard, the wiki, the mascot, the board and the milestones. The wiki and the social preview wait on the owner ([#5](https://github.com/dbabi/safedial/issues/5), [#6](https://github.com/dbabi/safedial/issues/6)).
3. **Command-line tool — done.** `safedial check <url>` prints each answer and its verdict without connecting. Released as v0.2.0.
4. **Corpus runners — next.** Run the corpus through more SSRF libraries ([#4](https://github.com/dbabi/safedial/issues/4)).
5. **Independent review — in progress.** The metadata list names five more addresses, from GCP, Oracle, Scaleway and OpenStack ([#28](https://github.com/dbabi/safedial/issues/28)). Next, someone other than the author checks the address lists against the IANA registries ([#27](https://github.com/dbabi/safedial/issues/27)).
6. **Hardening and evidence on every platform — in progress.** The `Transport()` fix shipped in v0.2.1. CI tests the oldest Go that `go.mod` allows and the newest stable Go. CI runs the tests on Linux, macOS and Windows. Evidence from Linux comes next.

Each milestone's gate is in its description on [GitHub](https://github.com/dbabi/safedial/milestones?state=all).
