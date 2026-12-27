---
module: runner
---

## Motivation

[Issue #47](https://github.com/lurkshark/fireweed/issues/47) needs a coordinator to resume an interrupted session without
spending verification twice or losing the retry limit across processes.

## Interface

Expose CompleteHost, HostStatus and CancelHost for request-host-workers.
Use finish-delegated-attempts. Accept an ID, terminal outcome, fresh
session identifier and reported settings. Return the safe phase outcome,
verification record when measured, remaining attempts and next action.

## Added

### new:host-settlement
CompleteHost MUST require a fresh reported session matching the reserved
role and required settings. It MUST submit success through FinishInvocation
and report claim state, action, diagnostics and measured budgets.
Host-reported success MUST NOT override a failed check or an owner stop.

### new:host-retry
After failed verification the next worker request MUST have a fresh ID
and the original sequence context plus latest failure detail. Evals MUST
share its allowance across audit returns and restarts. Exhaustion MUST save
and block through workflow with the retained attempt reference before
further dispatch.

### new:host-isolation
A live host handoff MUST prevent Next and Run from launching another
agent on that claim. After timeout or cancellation RequestHost MUST
require a host report that the old session has stopped before replacing
it. A settled or invalidated request MUST cease exposing the prompt.

### new:host-stops
Failure, cancellation, timeout and usage stop MUST remain distinguishable
with the claim and edits recoverable and no implicit relaunch. HostStatus
MUST distinguish waiting for a host from an interrupted settlement.
CancelHost MUST invalidate outstanding delivery without clearing spent
attempts or reporting remote process termination as verified.

## Modified

## Removed

## Decisions

## Notes

Model the host with deterministic calls in separate processes. Reject reuse
of a session on another attempt, an unknown ID, wrong worktree, stale HEAD
and changed settings. Exercise failure then correction, cancellation then
late success, two completions and a lost reply. Keep invocation failures
separate from failed verifications. A usage stop yields control without a
verification charge. Require host acknowledgement that old work stopped
before replacing a cancelled or timed-out worker. Reuse RUN-043/044
failure detail, RUN-070 exhaustion and RUN-097 verification records.
Block on an implementation challenge and preserve its worker alias.
