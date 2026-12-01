# Docs standard

This standard covers every page a reader sees: `README.md`, `SECURITY.md`, `AGENTS.md`, `docs/THREAT-MODEL.md`, `docs/wiki/*.md` and `mascot/README.md`.
`DECISIONS.md`, `STATUS.md` and `docs/design/*.md` are the design record. They may hold internal detail, but the privacy rule (rule 6) applies there too.
It is adapted from agentbox's docs standard.

## Who the reader is

A Go developer who has never heard of safedial and has to fetch URLs that users supply.
They want to know, in this order: what it is, whether it works yet, why they would want it, and how to try it.
They do not know our decisions, our test names or our history, and they should not need to.

## Rules

1. **Describe what it does, not how we plan it.**
   Leave out planning logs, work estimates and review round IDs.
   Versions, public issue numbers and run times are fine.
2. **Status is a promise.**
   "Works today" says what a reader can do now. "Not yet" says what is missing.
   At most five bullets in each. Longer lists go in Features or the wiki.
3. **Keep what the reader needs, move the rest.**
   The README keeps what is needed to use it and to judge its security.
   Range lists, option details and comparisons go to the wiki.
4. **Evidence lives in one place.**
   Test results, benchmark numbers, fuzz counts, pass counts and commit hashes go in `docs/wiki/Testing-and-Gates.md`.
   Other pages repeat none of them. They link there, or to the raw log in `results/` that backs a claim.
5. **Plain words.**
   One idea per sentence, active voice, about 20 words or fewer. No hype, superlatives or emoji.
   State each limit once, plainly. Do not hedge every line.
6. **Nothing private.**
   No secrets, private personal data, employer names or URLs, internal hostnames, or author-specific local paths, in any page or commit.
   Public project handles, the security contact and attribution are fine.
7. **Commands and links work.**
   State the prerequisites before a command.
   Every relative link and image points to a file that exists.

## README shape

Keep this order: banner and badges, a one-line pitch, the v0 warning, What is safedial, Status (Works today, Not yet), Why, Quickstart, Features (Built, then Designed, not built), Architecture (one small diagram), Security model (short table and a link), Roadmap, Contributing, License, Acknowledgements.

The README must stand alone. The wiki is optional reading, not a prerequisite.

The roadmap is an ordered list of milestones. Each one has a status: done, in progress, next or planned.
No dates.

## Wiki pages

Wiki pages may go deeper: every range, every option, every limit.
Evidence stays in `Testing-and-Gates.md` (rule 4).
Wiki pages link to each other by file name, such as `Roadmap.md`.
`docs/wiki/` is the source; the `wiki` workflow mirrors it to the GitHub wiki.

## How it is checked

`hack/docs-lint.sh` runs in CI. It fails on known planning jargon, evidence outside `Testing-and-Gates.md`, private paths and keys, and relative links that do not resolve.
It is a regression guard, not a judge of prose.

## Review checklist

- [ ] `hack/docs-lint.sh` passes.
- [ ] A newcomer can read the README top to bottom without knowing our history.
- [ ] Every "works today" claim matches the code or `Testing-and-Gates.md`.
- [ ] Works today and Not yet have five bullets or fewer.
