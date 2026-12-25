---
eval_fix:
    - FLOW-034
    - FLOW-036
    - FLOW-041
    - FLOW-046
module: workflow
phase: applied
run: 20261224T223622-8df6c1fa222ac2075505f61d
---

## Motivation

[Issue #36](https://github.com/lurkshark/fireweed/issues/36) exposes a
fixture that assumes a mixed verdict is a pass. FLOW-034 requires discarding
findings with invalid references. It does not require honoring a
simultaneous pass in the same submission.

## Interface

## Added

## Modified

## Removed

## Decisions

## Notes

In the shared FLOW-034/036/041/046 lifecycle fixture, combine the invalid ID
and invalid quotation with a valid testable finding. Prove only the valid
line survives and commits a return to evals. Use a separate complete pass to
prove advancement and phase-base movement. Retain incomplete pass rejection
and inspect the committed Audit in each successful case. Keep the current
implementation green.
## Audit

No findings; checked FLOW-034, FLOW-036, FLOW-041, FLOW-046
## Provenance

- evals 2026-12-24T22:39:12.405542544Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=231 failing=0 passing=231
- audit 2026-12-24T22:39:30.56753421Z agent=codex fireweed=0.3.1 playbook=af82dfbbb21a41a13c693f48de95ff7540e3b1a20f18c8f6a1a65e0106b7dc96 tests=0 failing=0 passing=0
- impl 2026-12-24T22:49:41.520105767Z agent=codex fireweed=0.3.1 playbook=5f856d6bcab308b9ff1a8a7c03b9d2547744112aba81dd30dea8f61ec8062b03 tests=897 failing=0 passing=897

