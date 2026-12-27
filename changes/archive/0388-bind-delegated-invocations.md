---
module: workflow
phase: applied
run: 20261227T225452-93f991c78f0714a7540cfb15
---

## Motivation

[Issue #47](https://github.com/lurkshark/fireweed/issues/47) requires an interrupted coordinator to find the exact outstanding
attempt, even after restarting in a repository with linked worktrees.

## Interface

Expose ReserveInvocation, Invocation and CancelInvocation for an already
held change. Return an opaque invocation ID distinct from the claim, run
and attempt. Carry the phase input identity, selected role and alias,
deadline, prompt identity and retry state. Keep this local to the run.
The controller supplies the approved phase allowance and timeout. The
host cannot choose an attempt number, change a deadline or reset a count.

## Added

### FLOW-175
ReserveInvocation MUST bind a new ID to the owning worktree, exact claim,
run, change, phase, attempt, phase base and approved inputs. Concurrent
reservations MUST yield a single outstanding invocation. Repeating an
identical request MUST recover it without advancing the attempt.

### FLOW-176
Invocation MUST recover the outstanding identity and remaining deadline
after restart without editing files or refs. It MUST distinguish a
pending, cancelled, expired or consumed ID from an unknown one and reject
a foreign worktree with P02 without revealing the payload.

### FLOW-177
CancelInvocation MUST invalidate only the matching pending request,
preserving the claim, edits and spent allowances. Expiry, release or
abandonment MUST prevent a late completion even after reacquisition.
Reissuing after invalidation MUST use a different ID and retain spent
attempts for the same run.

### FLOW-178
Spent attempts MUST persist across restart, release and reacquisition of
the same run. When the owner clears a recorded block through Recover, a
reviewed challenge or removal of its blocked reason, the held phase MUST
open a new attempt allowance. Clearing a block MUST NOT change audit_rounds
or reuse an earlier invocation ID.

## Modified

## Removed

## Decisions

## Notes

Use temporary linked worktrees and public lifecycle calls. Race two
coordinators, reopen from a new process, cancel, exercise an already
expired deadline and release then reclaim the same base. Respect FLOW-084
and FLOW-091. Never infer a new attempt budget from a missing prompt or
a new worktree. Exhaust an allowance, Block, Recover and reserve again under
the same run ID. Then release and start without a block and confirm that the
spent count remains. Changes to allowed worker outputs are expected. Protect
the approved config, playbook, assigned obligations and frozen inputs.
Keep invocation state out of tracked content and audit inputs.

The evals use an empty ID to look up the outstanding invocation and
`Request.InvocationID` to bind Done to a specific reservation. Controller
Verify passed evals with 371 passing cases and 14 expected failures covering
FLOW-175 through FLOW-178.
## Audit

No findings; checked FLOW-175, FLOW-176, FLOW-177, FLOW-178
## Provenance

- evals 2026-12-27T23:05:37.201602189Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=385 failing=14 passing=371
- audit 2026-12-27T23:05:59.016359888Z agent=codex fireweed=0.3.1 playbook=af82dfbbb21a41a13c693f48de95ff7540e3b1a20f18c8f6a1a65e0106b7dc96 tests=0 failing=0 passing=0
- impl 2026-12-27T23:35:11.208867865Z agent=codex fireweed=0.3.1 playbook=5f856d6bcab308b9ff1a8a7c03b9d2547744112aba81dd30dea8f61ec8062b03 tests=1268 failing=0 passing=1268

