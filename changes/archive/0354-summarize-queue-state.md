---
module: workflow
phase: applied
run: 20261225T055624-09cc32aa412d451380b7f2d7
---

## Motivation

[Issue #40](https://github.com/lurkshark/fireweed/issues/40) reports zero
changes applied with dozens still waiting. CLI consumers need consistent
counts from the same projected blocking and ownership rules as the
controller.

## Interface

Expose QueueSummary(root) and include the same summary in StatusReport.
Return counts of eligible, active, waiting and blocked pending changes plus
the pending total. Keep archive and invocation counts separate.

## Added

### FLOW-157
QueueSummary and Status MUST count each pending change once, as blocked for
a recorded block, otherwise active for a live claim, waiting for a projected
blocking rule, or eligible otherwise. They MUST exclude archives and report
the sum as the pending total.

### FLOW-158
QueueSummary MUST distinguish an empty queue from pending work with no
eligible entries and from a queue with eligible work. Its waiting
classification MUST follow FLOW-102 through FLOW-105 even when earlier
pending graph edits affect dependencies.

## Modified

## Removed

## Decisions

## Notes

Combine an archived change, a blocked head, projected dependent and
interface waits, a linked worktree claim and independent work. Cover a
released committed phase and an empty queue. Eligible here describes queue
order and blockers before approval admission. Preserve held-snapshot
admission when live files are invalid.

The FLOW-157 and FLOW-158 evals fail on the zero counts returned by the
temporary stub. Implement the classification in
`packages/workflow/internal/lifecycle/queue_summary.go` and populate the
same counts in `packages/workflow/internal/lifecycle/status.go`.
## Audit

No findings; checked FLOW-157, FLOW-158
## Provenance

- evals 2026-12-25T06:04:21.829014894Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=277 failing=2 passing=275
- audit 2026-12-25T06:04:43.613759608Z agent=codex fireweed=0.3.1 playbook=5fb8f9f7ea35163f3d00e4c9bbb023f8590c203523f3202a154d6722a37edd35 tests=0 failing=0 passing=0
- impl 2026-12-25T06:43:04.793729241Z agent=codex fireweed=0.3.1 playbook=5f856d6bcab308b9ff1a8a7c03b9d2547744112aba81dd30dea8f61ec8062b03 tests=970 failing=0 passing=970

