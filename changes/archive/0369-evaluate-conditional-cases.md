---
audit_rounds: 1
module: checks
phase: applied
run: 20261225T234746-be8b90c5ea91d0529deeef39
---

## Motivation

[Issue #41](https://github.com/lurkshark/fireweed/issues/41) shows that
ordinary per-ID coverage can hide a skipped assertion indefinitely. Another
passing case for the same ID cannot establish that this particular behavior
ran.

## Interface

Expose a conditional case check over a Report and project.ConditionalCases
records for that module. Return per-declaration results and an error
carrying C10 for discovery or coverage problems and E01 for a failing due
case. Preserve original JUnit outcomes.

## Added

### CHK-090
The conditional check MUST require one exact classname and name match
referencing the declared ID for each obligation. For missing, renamed,
ambiguous or wrongly mapped cases it MUST report C10 identifying the
original requirement, declaring change, prerequisite and testcase.

### CHK-091
Before activation the conditional check MUST label only a matching skip as
deferred, separating it from executed passes and ordinary skips. It MUST
require another executed referencing case for currently reachable behavior
and preserve ordinary failure and fail-first rules.

### CHK-092
Once due the check MUST require an executed pass for the declared case even
when another referencing case passes. It MUST report a skip with C10 or a
failure with E01, identifying both changes, original ID and testcase.

## Modified

## Removed

## Decisions

## Notes

Use real JUnit through ParseJUnit. Include an always-passing sibling, a
renamed case retaining the ID, a duplicate name with distinct classname, a
false availability guard, an error and a real pass. Prove deferred skips
never supply CHK-002 coverage or CHK-025 evidence.

`fireweed verify evaluate-conditional-cases` passed the evals phase. The new
JUnit-based evals produced fail-first evidence for CHK-090, CHK-091 and
CHK-092. Implementation can replace the stub in
`packages/checks/internal/engine/conditional_cases.go`.

The CHK-091 audit correction covers a pending testcase that passes as the
only executed case for its ID. The fixture satisfies ordinary coverage, and
the focused eval fails against the stub because the conditional check returns
no C10 error or per-declaration result.

## Provenance

- evals 2026-12-25T23:59:59.908199978Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=171 failing=20 passing=151
- audit 2026-12-26T00:00:51.227285743Z agent=manual fireweed=0.3.1 playbook=5fb8f9f7ea35163f3d00e4c9bbb023f8590c203523f3202a154d6722a37edd35 tests=0 failing=0 passing=0
- evals 2026-12-26T00:10:38.929264586Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=172 failing=21 passing=151
- audit 2026-12-26T00:10:53.380881211Z agent=codex fireweed=0.3.1 playbook=5fb8f9f7ea35163f3d00e4c9bbb023f8590c203523f3202a154d6722a37edd35 tests=0 failing=0 passing=0
- impl 2026-12-26T00:43:06.27332025Z agent=codex fireweed=0.3.1 playbook=5f856d6bcab308b9ff1a8a7c03b9d2547744112aba81dd30dea8f61ec8062b03 tests=1319 failing=0 passing=1319

## Audit

No findings; checked CHK-090, CHK-091, CHK-092
