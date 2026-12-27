---
module: workflow
phase: applied
run: 20261227T072703-53795f2cbfb742fd00fb76fa
---

## Motivation

[Issue #45](https://github.com/lurkshark/fireweed/issues/45) reports
repeated B02 warnings and a transient B03 during stub creation. A consumer
cannot reliably tell a resolved warning from an unmeasured module using
warning text alone.

## Interface

Return structured budget observations with Result and CostSnapshot. Include
code, measured scope, optional spec ID, observed value, limit and exceeded
state, alongside the existing ModuleCost and diagnostic data.

## Added

### FLOW-173
Verify and Done MUST expose B01 for the evaluated module set, B02 per
measured module and spec and B03 per measured module as structured
observations even below threshold. Observations MUST retain the actual limit
and measurement under FLOW-099, including the line counts for a zero
denominator.

### FLOW-174
Costs MUST return saved observations with their corresponding phase snapshot
unaffected by later budgets or file changes. It MUST keep older snapshots
without structured observations readable without inventing thresholds or
resolving missing measurements.

## Modified

## Removed

## Decisions

- For B03 with positive eval lines and zero disposable lines, the observed
  value is null, both line counts are recorded, and the budget is exceeded.
  When both line counts are zero, the observed ratio is zero.

## Notes

Include CUE-005 with 17 cases against 15 and an eval-heavy stub. Check zero
disposable lines, a changed threshold, an unmeasured dependent, no warning
below limit and an old snapshot. Keep FLOW-097 replacement semantics,
warning severity, success and complete per-phase report content.

The controller accepted fail-first evidence for FLOW-173 and FLOW-174.
Both evals failed on absent observations, with 369 other cases passing.
The implementation step can populate the comparisons, derive the budget
warnings, and retain the observations in
`packages/workflow/internal/lifecycle/measurements.go` and
`packages/workflow/internal/lifecycle/verify.go`.
## Audit

No findings; checked FLOW-173, FLOW-174
## Provenance

- evals 2026-12-27T07:34:40.799830894Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=371 failing=2 passing=369
- audit 2026-12-27T07:34:56.346999093Z agent=codex fireweed=0.3.1 playbook=5fb8f9f7ea35163f3d00e4c9bbb023f8590c203523f3202a154d6722a37edd35 tests=0 failing=0 passing=0
- impl 2026-12-27T07:51:07.016815036Z agent=codex fireweed=0.3.1 playbook=5f856d6bcab308b9ff1a8a7c03b9d2547744112aba81dd30dea8f61ec8062b03 tests=1238 failing=0 passing=1238

