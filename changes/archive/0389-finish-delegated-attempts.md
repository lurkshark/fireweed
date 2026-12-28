---
bases:
    FLOW-051: 8af47930
module: workflow
phase: applied
run: 20261227T233519-1501b2470040eecd16d09d4b
---

## Motivation

[Issue #47](https://github.com/lurkshark/fireweed/issues/47) needs a safe completion boundary when delivery is repeated or a
coordinator loses the response after a phase commit.

## Interface

Expose FinishInvocation for the reservation from bind-delegated-invocations
and return the ordinary Result plus disposition and recovery action.
Extend CancelInvocation to resolve an interrupted completion.
Record the verified transition separately from the host's reported session,
model and termination. Allow a restricted Audit submission for an audit ID.

## Added

### FLOW-179
FinishInvocation MUST reject stale, expired, wrong-role or mismatched
submissions before importing anything or running hooks. It MUST recheck
the claim, base and protected inputs while allowing phase-permitted edits.
An outstanding reservation MUST prevent unrelated Done or Block calls
from consuming that attempt.

### FLOW-180
An admitted success MUST follow the same full verification and transition
as Done exactly once, including zone, audit, challenge and concurrent-edit
checks. A verification failure MUST retain evidence and work without
committing an advance. A reported host failure MUST NOT authorize Done.

### FLOW-181
Duplicate or concurrent completion MUST produce at most one transition and
one verification charge. Invocation MUST recover a recorded result after
response loss. An interrupted completion with uncertain effects MUST stop
until CancelInvocation resolves it, with evidence and remaining allowance
intact, without repeating hooks or a commit automatically.

### FLOW-182
For an interrupted completion with no completion still running,
CancelInvocation MUST record the transition as the result when its phase
commit exists. Otherwise it MUST invalidate the ID and retain the claim,
edits and evidence. It MUST charge an attempt only when a verification
outcome was recorded.

## Modified

### FLOW-051
Each successful Done MUST append one provenance line containing phase,
date, manual or configured agent, version, playbook hash and result counts.
For delegated work it MUST identify the configured alias and host delivery
without treating reported session facts as verified. It MUST preserve
existing nonblank provenance lines unchanged and in order, allowing
normalization of blank separators.

## Removed

## Decisions

## Notes

Use a counting hook and a fresh caller after completion. Return an
already recorded outcome on identical redelivery. Reject a different
submission for the same ID with P01 and advise inspecting Invocation.
Reject an expired or cancelled ID with P01 and a recovery action.
Exercise a duplicate after the worker has changed only permitted files. Race two copies,
change a frozen eval, substitute a playbook, change HEAD, and edit allowed
production code during verification. Check the existing P02 ownership,
P03 input and P09 audit diagnostics. Preserve review blocks, Questions,
reports and phase history. Treat an in-flight completion as exclusive
against cancellation. An interrupted completion is one whose process has
ended without a recorded result. Kill the process during a hook and again
after the phase commit, then cancel each and continue with a new request
or the recorded result. Keep the original manual path when no reservation
is outstanding. Reject any second invocation ID for an unsettled result.
Exercise a lost response both before and after the final claim release.

The evals use a counting hook and separate coordinator processes. They check
recovery after termination during verification, at a published evals commit,
and after the implementation claim is released but before the reply is sent.
The completion interface and data types are declared in `api.go` and `model`.
The disposable stub is `packages/workflow/internal/lifecycle/finish_invocation.go`.
Admission, settlement, cancellation and provenance can be implemented under
`packages/workflow/internal/lifecycle/` with the retained interface and evals.

Controller `fireweed verify finish-delegated-attempts` confirmed fail-first
evidence for FLOW-051 and FLOW-179 through FLOW-182.
## Audit

No findings; checked FLOW-051, FLOW-179, FLOW-180, FLOW-181, FLOW-182
## Provenance

- evals 2026-12-27T23:51:42.166517442Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=419 failing=30 passing=389
- audit 2026-12-27T23:52:01.33941934Z agent=codex fireweed=0.3.1 playbook=af82dfbbb21a41a13c693f48de95ff7540e3b1a20f18c8f6a1a65e0106b7dc96 tests=0 failing=0 passing=0
- impl 2026-12-28T00:28:55.227495709Z agent=codex fireweed=0.3.1 playbook=5f856d6bcab308b9ff1a8a7c03b9d2547744112aba81dd30dea8f61ec8062b03 tests=1298 failing=0 passing=1298

