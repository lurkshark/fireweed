---
module: workflow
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

### new:invocation-identity
ReserveInvocation MUST bind a new ID to the owning worktree, exact claim,
run, change, phase, attempt, phase base and approved inputs. Concurrent
reservations MUST yield a single outstanding invocation. Repeating an
identical request MUST recover it without advancing the attempt.

### new:invocation-inspection
Invocation MUST recover the outstanding identity and remaining deadline
after restart without editing files or refs. It MUST distinguish a
pending, cancelled, expired or consumed ID from an unknown one and reject
a foreign worktree with P02 without revealing the payload.

### new:invocation-invalidation
CancelInvocation MUST invalidate only the matching pending request,
preserving the claim, edits and spent allowances. Expiry, release or
abandonment MUST prevent a late completion even after reacquisition.
Reissuing after invalidation MUST use a different ID and retain spent
attempts for the same run.

### new:invocation-allowance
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
