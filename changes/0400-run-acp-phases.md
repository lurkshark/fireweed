---
bases:
    RUN-013: 390d893f
module: runner
---

## Motivation

[Issue #48](https://github.com/lurkshark/fireweed/issues/48) needs the same checked workflow when one or both normal roles
use ACP. The adapter can finish a turn without satisfying a phase.

## Interface

Add independent ACPWorker and ACPAudit opt-ins and a progress observer
to NextRequest and RunRequest. Use report-and-stop-acp-turns for selected
roles. Preserve step records, ordered PhaseOutcomes and verification
history, adding safe ACP cause and progress fields only where applicable.

## Added

### new:acp-role
Next and Run MUST resolve selected profiles from approved configuration
before dispatch, preserving the command path for unselected roles. They
MUST use the approved wrapper, binary, timeout and worker build policy
and release worker cache use on every outcome. A missing selection MUST
stop before launching the affected role.

### new:acp-audit
Every ACP audit and re-audit MUST use a fresh restricted workspace with
independent Git history, no ordinary build cache and only the approved
audit inputs. Next MUST enforce the same Audit-only import, failure
retention and cleanup as RUN-045 through RUN-049. An invalid import MUST
leave held files unchanged.

### new:acp-accounting
Next and Run MUST preserve claims, prompt limits, retry allowances,
usage waits, audit convergence and owner stops across ACP attempts.
Each successful turn MUST go through ordinary full verification before
advancement. Failures MUST retain ordered outcomes and verification
budgets with no hidden invocation or duplicate transition.

## Modified

### RUN-013
Next MUST use approved commands unless ACP is explicitly selected per
role, honoring request Bin and Timeout. Evals and impl workers MUST run
in the held checkout with full context unless agent.context is compact.
Auditors MUST receive only restricted workspace inputs, including the
change, projected spec, audit playbook and eval bodies in full mode or
an eval inventory in compact mode, without implementation content.

## Removed

## Decisions

## Notes

Exercise worker-only, auditor-only, both and neither using fake commands
and a scripted peer. Confirm role cwd, environment removals and wrapper
arguments through the public requests. Reject a wrapper exposing held
Git metadata or worker cache to the restricted peer. Inspect inputs and
independent history before audit. Force an illegal extra edit, partial
Audit on disconnect, re-audit, cancellation in Run and usage exhaustion.
Check logs live outside the restricted root and cleanup runs on errors.

Keep approval checks, challenge blocks and replay gates. Record the
configured alias and ACP delivery in provenance. Challenge review,
correction and replay remain command-only. Refuse selected ACP on those
paths before dispatch and explain how to resume under the approved
independent command policy. Never switch silently. Keep old archives and
drills readable. Use the existing outcome and budget interfaces, without
a shared backend rewrite or a dependency on host delegation.
