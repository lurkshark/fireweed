---
module: workflow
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

### new:queue-partition
QueueSummary and Status MUST count each pending change once, as blocked for
a recorded block, otherwise active for a live claim, waiting for a projected
blocking rule, or eligible otherwise. They MUST exclude archives and report
the sum as the pending total.

### new:queue-availability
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
