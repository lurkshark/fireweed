---
bases:
    FLOW-025: 8dae6e42
module: workflow
phase: applied
run: 20261226T004437-1ec562bd369d41ab5e72a2bb
---

## Motivation

[Issue #41](https://github.com/lurkshark/fireweed/issues/41) reports
deferred tests tracked by hand until Cue’s glossary landed. The
prerequisite’s own implementation verification must activate those tests
even outside the ordinary dependent selection.

## Interface

Include declaration state in StatusReport and per-case results in
verification Result. Use project’s conditional registry bound to the
approved changes and the checks conditional case operation.

## Added

### FLOW-170
Verify and Done MUST classify declared cases for evaluated modules using the
approved projection, retaining the separate deferred results. They MUST
enforce nondeferred coverage and fail-first for reachable behavior, and
reject a deferral that leaves an enforced obligation without executed
coverage.

### FLOW-171
Status MUST list pending deferred and due declarations separately, naming
module, requirement, testcase, declaring change, prerequisite and reason. It
MUST distinguish activation from evidence of execution without assuming a
pass from an archive move.

## Modified

### FLOW-025
Full impl Verify MUST select dependents using verify_dependents, defaulting
to direct. It MUST also evaluate each module with a conditional case due on
the implementing change exactly once regardless of that setting, requiring
the activated assertion to execute and pass before application.

## Removed

## Decisions

## Notes

Drive a glossary prerequisite across modules with verify_dependents set to
none. Cover quick checks followed by full Done, a skip while the command is
still unavailable, a missing or failing case and a passing correction. Check
retained reports and errors identify both changes. Preserve original
fail-first for the reachable scene behavior, no duplicate runs and the
no-commit rule on failure.

Fail-first on the current implementation: FLOW-025 omits activation-only
modules and allows the prerequisite to apply while the declared assertion is
skipped. FLOW-170 leaves conditional case results empty and the uncovered scene
error omits the declaration and prerequisite identities. FLOW-171 omits both
declaration lists, including after an archive move.

Implementation entry points are `packages/workflow/internal/lifecycle/claim.go`,
`verify.go`, `measurements.go` and `status.go`. The evals declare the result and
status fields in the workflow interface. Verification keeps the original JUnit
reports, and Status can associate a retained testcase with its declaration.
## Audit

No findings; checked FLOW-025, FLOW-170, FLOW-171
## Provenance

- evals 2026-12-26T00:55:15.52411153Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=359 failing=17 passing=342
- audit 2026-12-26T00:55:31.090540678Z agent=codex fireweed=0.3.1 playbook=5fb8f9f7ea35163f3d00e4c9bbb023f8590c203523f3202a154d6722a37edd35 tests=0 failing=0 passing=0
- impl 2026-12-26T01:24:09.243312894Z agent=codex fireweed=0.3.1 playbook=5f856d6bcab308b9ff1a8a7c03b9d2547744112aba81dd30dea8f61ec8062b03 tests=1164 failing=0 passing=1164

