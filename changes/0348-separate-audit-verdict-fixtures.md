---
module: workflow
eval_fix: [FLOW-034, FLOW-036, FLOW-041, FLOW-046]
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
