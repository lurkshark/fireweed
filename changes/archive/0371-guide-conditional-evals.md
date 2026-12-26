---
module: assets
phase: applied
run: 20261226T012411-5c50ab2a34be5ac9c18cac80
---

## Motivation

[Issue #41](https://github.com/lurkshark/fireweed/issues/41) reports that
Cue had to maintain a list of temporarily unreachable cases manually.
Authors need a declaration example that keeps ordinary coverage enforced.

## Interface

## Added

### AST-093
The author-change and evals playbooks MUST show a conditional_cases
declaration identifying a single JUnit case, ID, prerequisite slug and
reason. They MUST explain separate coverage and fail-first for reachable
behavior and mandatory execution when the prerequisite lands.

## Modified

## Removed

## Decisions

## Notes

Use the scene-book and reading-glossary example. Show the exact id,
classname, name, requires and reason keys accepted by
declare-conditional-cases. Explain that a command availability guard cannot
keep skipping after activation.

`fireweed verify guide-conditional-evals` passed the evals phase with genuine
fail-first results for both AST-093 playbook cases. The report also contains
unrelated TypeScript recipe failures. The local Node runtime returned `EPERM`
for `spawnSync` even when asked to run `/usr/bin/true`.

The implementation step can update both playbooks in
`packages/assets/internal/content/content.go`.
## Audit

No findings; checked AST-093
## Provenance

- evals 2026-12-26T01:28:41.220528667Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=194 failing=3 passing=191
- audit 2026-12-26T01:28:55.856264709Z agent=codex fireweed=0.3.1 playbook=5fb8f9f7ea35163f3d00e4c9bbb023f8590c203523f3202a154d6722a37edd35 tests=0 failing=0 passing=0
- impl 2026-12-26T02:05:16.496267082Z agent=codex fireweed=0.3.1 playbook=5f856d6bcab308b9ff1a8a7c03b9d2547744112aba81dd30dea8f61ec8062b03 tests=1907 failing=0 passing=1907

