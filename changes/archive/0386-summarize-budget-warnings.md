---
audit_rounds: 1
module: app
phase: applied
run: 20261227T081742-da20d78d1cbf0b0255296504
---

## Motivation

[Issue #45](https://github.com/lurkshark/fireweed/issues/45) reports that
identical warnings for CUE-005 buried new warnings across unrelated phases.
A short run summary should keep new conditions visible and every measurement
inspectable.

## Interface

## Added

### APP-192
Within one plain run invocation the CLI MUST display each new B01–B03
warning at its first occurrence with code, measured module scope, spec ID
where applicable, value and limit. It MUST surface new or changed values,
thresholds and affected IDs before the next agent invocation or return,
without suppressing errors.

### APP-193
Plain run MUST summarize unchanged repetitions by warning identity with a
repeat count and a path to retained details, including on early exit. It
MUST announce resolution at the next comparable measurement and display
recurrence as new. Unevaluated modules or different B01 module sets MUST NOT
imply resolution.

### APP-194
run --json MUST preserve every ordered verification record and warning from
the runner, including repeats and failed runs, using diagnostics on failure
with null data. Standalone commands MUST show their warnings independently
of earlier invocations. Presentation MUST preserve exit codes and warning
severity.

## Modified

## Removed

## Decisions

## Notes

Use retain-phase-budget-history. Repeat CUE-005 at 17 against 15, add
CUE-013 at 16, vary both limit and value, resolve a B03 after the stub grows
and reintroduce it. Exercise a missing measurement and a final failure.
Compare text counts with JSON and retained phase reports. Keep B04 and
non-budget diagnostics outside deduplication.

Fail-first: the APP-192 eval received no new warnings before the next launch
or return. The APP-193 eval received no resolutions or repeat summaries on
completion, verification failure or a usage stop. The APP-194 JSON eval
received zero of eight runner verification records on both success and
failure. The standalone warning checks passed on the baseline.

The APP-194 audit correction compares JSON X03 diagnostics against the
runner's applied steps on both success and failure. The baseline preserved
the successful run's warnings and omitted all three X03 warnings on failure.

Implementation can use the disposable CLI files
`packages/app/internal/entry/lifecycle.go` for the runner observer,
`packages/app/internal/entry/execution.go` for verification history, and
`packages/app/internal/entry/entry.go` for output delivery. No stub is needed.
## Provenance

- evals 2026-12-27T08:31:03.972512801Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=549 failing=8 passing=541
- audit 2026-12-27T08:32:28.551378735Z agent=manual fireweed=0.3.1 playbook=5fb8f9f7ea35163f3d00e4c9bbb023f8590c203523f3202a154d6722a37edd35 tests=0 failing=0 passing=0
- evals 2026-12-27T08:39:36.877964166Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=549 failing=8 passing=541
- audit 2026-12-27T08:39:52.972041131Z agent=codex fireweed=0.3.1 playbook=5fb8f9f7ea35163f3d00e4c9bbb023f8590c203523f3202a154d6722a37edd35 tests=0 failing=0 passing=0
- impl 2026-12-27T08:47:52.313438774Z agent=codex fireweed=0.3.1 playbook=5f856d6bcab308b9ff1a8a7c03b9d2547744112aba81dd30dea8f61ec8062b03 tests=549 failing=0 passing=549

## Audit

No findings; checked APP-192, APP-193, APP-194
