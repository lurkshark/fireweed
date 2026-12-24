---
module: app
---

## Motivation

[Issue #45](https://github.com/lurkshark/fireweed/issues/45) reports that
identical warnings for CUE-005 buried new warnings across unrelated phases.
A short run summary should keep new conditions visible and every measurement
inspectable.

## Interface

## Added

### new:budget-first
Within one plain run invocation the CLI MUST display each new B01–B03
warning at its first occurrence with code, measured module scope, spec ID
where applicable, value and limit. It MUST surface new or changed values,
thresholds and affected IDs before the next agent invocation or return,
without suppressing errors.

### new:budget-repeats
Plain run MUST summarize unchanged repetitions by warning identity with a
repeat count and a path to retained details, including on early exit. It
MUST announce resolution at the next comparable measurement and display
recurrence as new. Unevaluated modules or different B01 module sets MUST NOT
imply resolution.

### new:budget-details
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
