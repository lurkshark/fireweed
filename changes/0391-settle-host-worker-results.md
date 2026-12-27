---
bases:
    RUN-033: "44790561"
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

### new:host-commits
When a submission matching a pending evals or impl invocation finds worker
commits on top of its phase base, CompleteHost MUST soft-reset to that base
before verification or return, retaining working-tree and index work, and
return the RUN-028 P05 warning. It MUST reject a HEAD that does not descend
from the phase base without moving it.

### new:host-isolation
While a host invocation is pending or its completion was interrupted, Next
and Run MUST refuse that claim with P01 identifying the invocation, without
launching an agent. After a delivered request ends unsettled, including by
timeout, cancellation, release or abandonment, RequestHost MUST require a
host report that the old session has stopped before another dispatch to that
checkout. A settled or invalidated request MUST cease exposing the prompt.

### new:host-stops
Failure, cancellation, timeout and usage stop MUST remain distinguishable
with the claim and edits recoverable and no implicit relaunch. HostStatus
MUST distinguish waiting for a host from an interrupted settlement.
CancelHost MUST invalidate outstanding delivery without clearing spent
attempts or reporting remote process termination as verified.

## Modified

### RUN-033
When the calling worktree already holds a queued step without a pending or
interrupted host invocation, Next MUST resume that owned State using its
approved snapshot without a fresh Start, retaining its run, phase, assigned
IDs and work. Existing approval and unapproved-work bounds MUST remain
enforced for starting another change.

## Removed

## Decisions

## Notes

Model the host with deterministic calls in separate processes. Reject reuse
of a session on another attempt, an unknown ID, wrong worktree, unrelated
HEAD and changed settings. Have a worker commit its edits, then complete
successfully and with a failure. A late, mismatched or redelivered
submission must not move HEAD, including after an interrupted completion
that already made its phase commit. CancelHost passes an interrupted
completion to CancelInvocation. Exercise failure then correction, cancellation then
late success, two completions and a lost reply. Keep invocation failures
separate from failed verifications. A usage stop yields control without a
verification charge. Require host acknowledgement that old work stopped
before replacing any unsettled worker. Release and start the same clean
checkout, then request without that report. Exhaust attempts, Recover and
confirm that the next request can dispatch. Reuse RUN-043/044
failure detail, RUN-070 exhaustion and RUN-097 verification records.
Block on an implementation challenge and preserve its worker alias.
