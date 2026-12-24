---
module: workflow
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

### new:budget-facts
Verify and Done MUST expose B01 for the evaluated module set, B02 per
measured module and spec and B03 per measured module as structured
observations even below threshold. Observations MUST retain the actual limit
and measurement under FLOW-099, including the line counts for a zero
denominator.

### new:stored-budgets
Costs MUST return saved observations with their corresponding phase snapshot
unaffected by later budgets or file changes. It MUST keep older snapshots
without structured observations readable without inventing thresholds or
resolving missing measurements.

## Modified

## Removed

## Decisions

## Notes

Include CUE-005 with 17 cases against 15 and an eval-heavy stub. Check zero
disposable lines, a changed threshold, an unmeasured dependent, no warning
below limit and an old snapshot. Keep FLOW-097 replacement semantics,
warning severity, success and complete per-phase report content.
