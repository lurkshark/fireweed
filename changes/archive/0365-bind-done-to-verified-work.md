---
already_satisfied:
    - FLOW-168
module: workflow
phase: applied
run: 20261225T210451-81bb7d7bcda0bb83866c0608
---

## Motivation

[Issue #43](https://github.com/lurkshark/fireweed/issues/43) reports
redundant full checks in the manual flow. Done already verifies before
committing, but a second zone check alone can admit different bytes on a
permitted path. The commit must cover only the work that passed.

## Interface

## Added

### FLOW-168
For unchanged work Done MUST run the complete applicable verification
exactly once per call, including after a prior quick or full Verify. A
failed check MUST leave no phase commit and a corrected submission MUST
receive fresh full verification.

### FLOW-169
If an otherwise allowed input is added, deleted or changed after full
verification starts but before the commit snapshot, Done MUST refuse unverified
work with P03 and identify the changed path. It MUST retain the claim and
edits for correction without advancing the phase. Controller-generated
reports and prescribed transition edits MUST NOT invalidate verification.

## Modified

## Removed

## Decisions

## Notes

Use a counting hook with its counter outside the checkout and synchronized
edits after the hook has read its inputs. Cover permitted eval edits during
evals, modified production files during impl, a new untracked path, a
deletion and a concurrent change. Keep Z01 precedence for forbidden edits
and the claim/base checks. Assert warnings, reports, coverage, attempt
results and Provenance. Use the existing combined operation with no
verification cache.

Fail-first verification covered four edits after the hooks read their inputs.
Done advanced with an edited eval, a modified production file, an untracked
addition and a deletion during boundary checking. Each case expected P03 and
the held phase to remain available for correction. The controller accepted
the fail-first evidence. The counting, zone, claim, base and unchanged-work
cases passed.

The implementation can change `packages/workflow/internal/lifecycle/transition.go`
and `packages/workflow/internal/lifecycle/verify.go` in the impl phase.
## Audit

No findings; checked FLOW-168, FLOW-169
## Provenance

- evals 2026-12-25T21:11:42.293292012Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=342 failing=5 passing=337
- audit 2026-12-25T21:11:56.233976568Z agent=codex fireweed=0.3.1 playbook=5fb8f9f7ea35163f3d00e4c9bbb023f8590c203523f3202a154d6722a37edd35 tests=0 failing=0 passing=0
- impl 2026-12-25T21:43:32.98800872Z agent=codex fireweed=0.3.1 playbook=5f856d6bcab308b9ff1a8a7c03b9d2547744112aba81dd30dea8f61ec8062b03 tests=1143 failing=0 passing=1143

