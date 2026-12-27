---
module: runner
phase: applied
run: 20261227T075112-35c7f9dd9ea22bc1b9bbf78f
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

### RUN-097
Next MUST preserve every completed verification’s budget observations and
diagnostics in invocation order, including retries, returns to evals and the
final failed attempt. It MUST distinguish an unevaluated phase from a
measured phase without warnings.

### RUN-098
Run MUST retain the ordered records from all processed changes including
blocks and early stops, associating each with change, phase and attempt. It
MUST preserve original warning severity and error outcomes.

### RUN-099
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

The controller accepted fail-first evidence for RUN-097 through RUN-099.
The three new evals failed on missing records or observer delivery, and
327 other cases passed.

Capture the workflow budget data and link the retained cost report in
`packages/runner/internal/next/next.go` and `packages/runner/internal/next/outcomes.go`.
Pass the observer through `packages/runner/internal/run/run.go`. The history
uses the existing ordered outcomes.
## Provenance

- evals 2026-12-27T08:02:43.726718264Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=330 failing=3 passing=327
- audit 2026-12-27T08:02:58.667429629Z agent=codex fireweed=0.3.1 playbook=5fb8f9f7ea35163f3d00e4c9bbb023f8590c203523f3202a154d6722a37edd35 tests=0 failing=0 passing=0
- impl 2026-12-27T08:17:37.805188681Z agent=codex fireweed=0.3.1 playbook=5f856d6bcab308b9ff1a8a7c03b9d2547744112aba81dd30dea8f61ec8062b03 tests=870 failing=0 passing=870

## Audit

No findings; checked RUN-097, RUN-098, RUN-099
