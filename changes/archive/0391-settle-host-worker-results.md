---
bases:
    RUN-033: "44790561"
module: runner
phase: applied
run: 20261228T093905-45ea6253d2467db0b3cf86c4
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

### RUN-104
CompleteHost MUST require a fresh reported session matching the reserved
role and required settings. It MUST submit success through FinishInvocation
and report claim state, action, diagnostics and measured budgets.
Host-reported success MUST NOT override a failed check or an owner stop.

### RUN-105
After failed verification the next worker request MUST have a fresh ID
and the original sequence context plus latest failure detail. Evals MUST
share its allowance across audit returns and restarts. Exhaustion MUST save
and block through workflow with the retained attempt reference before
further dispatch.

### RUN-106
When a submission matching a pending evals or impl invocation finds worker
commits on top of its phase base, CompleteHost MUST soft-reset to that base
before verification or return, retaining working-tree and index work, and
return the RUN-028 P05 warning. It MUST reject a HEAD that does not descend
from the phase base without moving it.

### RUN-107
While a host invocation is pending or its completion was interrupted, Next
and Run MUST refuse that claim with P01 identifying the invocation, without
launching an agent. After a delivered request ends unsettled, including by
timeout, cancellation, release or abandonment, RequestHost MUST require a
host report that the old session has stopped before another dispatch to that
checkout. A settled or invalidated request MUST cease exposing the prompt.

### RUN-108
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

- The runner evals use fresh coordinator processes with an ordinary fixture
  hook. For the interruption after publication, a Git index lock prevents
  index synchronization while leaving the verified phase commit in place.
- RUN-033 and RUN-107 fail first when Next and Run return an empty queue
  after that published implementation, despite the interrupted invocation.
  Separate release, abandonment, and deadline cases expose the old payload
  path and dispatch a replacement without a stop report.
- RUN-104, RUN-106, and RUN-108 fail first at the new API stubs. A valid
  completion does not reach verification, committed worker edits have no
  P05 recovery warning, and status and cancellation return no settlement.
- RUN-105 also fails first through the existing delivery API. After a
  one-attempt evals allowance is spent and audit returns to evals, RequestHost
  refuses another reservation without saving or blocking the attempt.
- The implementation can replace the stubs in
  `packages/runner/internal/next/host_settlement.go`. Dispatch, payload
  handling, and queue acquisition are writable in `host.go`, `host_payload.go`,
  and `next.go` in the same directory.
- Controller `fireweed verify settle-host-worker-results` passed the evals
  gate with 356 passing cases and 25 expected failures covering all six
  assigned IDs. The boundary hook passed. Verification warned that the
  unchanged RUN-093 has 17 cases against a limit of 15.
## Provenance

- evals 2026-12-28T10:06:38.508485578Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=381 failing=25 passing=356
- audit 2026-12-28T10:06:59.270778632Z agent=codex fireweed=0.3.1 playbook=af82dfbbb21a41a13c693f48de95ff7540e3b1a20f18c8f6a1a65e0106b7dc96 tests=0 failing=0 passing=0
- impl 2026-12-28T10:41:19.385352769Z agent=codex fireweed=0.3.1 playbook=5f856d6bcab308b9ff1a8a7c03b9d2547744112aba81dd30dea8f61ec8062b03 tests=930 failing=0 passing=930

## Audit

No findings; checked RUN-033, RUN-104, RUN-105, RUN-106, RUN-107, RUN-108
