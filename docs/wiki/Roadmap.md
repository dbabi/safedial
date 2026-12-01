# Roadmap

Milestones in order. Each has a status: done, in progress, next or planned.
Each milestone's gate must pass before the next one starts.

1. **Checks and pinned dialing — done.** `Check`, `Dialer`, `Transport`, `Resolve`, `DiscoverNAT64`, typed reasons, the corpus, the in-process DNS server, fuzz targets and benchmarks. Released as v0.1.0.
2. **Command-line tool — done.** `safedial check <url>` prints every answer's verdict, as text or JSON, and has no connect step. Released as v0.2.0.
3. **Repository in the agentbox style — in progress.** The design docs, the docs standard, the wiki and the issue tracking, laid out as in [agentbox](https://github.com/dbabi/agentbox), where safedial's checks come from ([#56](https://github.com/dbabi/safedial/issues/56)). Every CI run that [Testing and Gates](Testing-and-Gates.md) cites, kept under `results/ci/` (#57).
4. **Address lists checked against the registries — next.** Tests check every range against the IANA special-purpose registries (#58), and each range cites its source (#59).
5. **Hardening and evidence on every platform — planned.** An attack list through the Transport (#60), and `Allow` for `/etc/hosts` answers (#62). Tests with no route off the machine (#63), builds on five more platforms (#65), and the README's Quickstart timed on clean machines (#66).
6. **API frozen for v1 — planned.** The compatibility promise (#68), the error and command contracts (#70; #71), a changelog (#72), and v0.3.0, the signed v1 candidate ([#36](https://github.com/dbabi/safedial/issues/36)).
7. **Independent review and user trial — planned.** Someone other than the author reviews the address lists ([#27](https://github.com/dbabi/safedial/issues/27)) and the dial path (#77) of v0.3.0. Go developers new to safedial try the README's Quickstart (#78).
8. **Benchmark and first release — planned.** Benchmarks at the release commit (#79), and v1.0.0, signed (#81).

Each milestone on [GitHub](https://github.com/dbabi/safedial/milestones?state=all) lists its issues, and its description is its gate.
[PLAN.md](../design/PLAN.md) has the plan behind them and the reasons for this order.
