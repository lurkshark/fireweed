---
module: runner
---

## Motivation

[Issue #45](https://github.com/lurkshark/fireweed/issues/45) reports the
same warning recurring across a long run. A final applied state alone loses
earlier measurements and cannot support an accurate per-invocation summary.

## Interface

Attach ordered verification records to the outcomes from
retain-execution-outcomes. Include run, change, phase, attempt, workflow
budget observations and unabridged budget diagnostics. Link to the local
phase report when retained. Add an optional verification observer to
RunRequest for plain CLI progress during execution.

## Added

### new:budget-sequence
Next MUST preserve every completed verification’s budget observations and
diagnostics in invocation order, including retries, returns to evals and the
final failed attempt. It MUST distinguish an unevaluated phase from a
measured phase without warnings.

### new:run-budgets
Run MUST retain the ordered records from all processed changes including
blocks and early stops, associating each with change, phase and attempt. It
MUST preserve original warning severity and error outcomes.

### new:budget-progress
When an observer is supplied, Run MUST deliver each verification record
once before the next agent invocation or return. The ordered records MUST
match the returned history, including when the run stops early.

## Modified

## Removed

## Decisions

## Notes

Use expose-budget-observations with bounded fake agents. Include two
identical B02 measurements separated by an audit, a changed value,
resolution, a blocked independent change and an early stop. Compare
diagnostics with the corresponding workflow data before any human
presentation filtering.
