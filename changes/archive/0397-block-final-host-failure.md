---
module: runner
phase: applied
run: 20261228T233035-d1b1fbb70adc5cb840afac7c
---

## Motivation

The design saves the work and blocks the change when attempts run out. Next
does this as soon as the last verification fails. CompleteHost leaves the
change held with no saved attempt until someone sends another request, so a
coordinator that obeys the returned stop leaves nothing for Recover to use.

## Interface

Use the existing CompleteHost, RunCommandAudit and HostStatus results. The
blocked outcome uses ActionBlocked, SavedRef and an empty ClaimOID.

## Added

### RUN-114
When a verification failure leaves the phase with no attempts, CompleteHost
and RunCommandAudit MUST save and block the change through workflow before
returning. The result MUST report the blocked action, the retained attempt
reference and the original failure. If the block was interrupted, the next
RequestHost or RunCommandAudit MUST finish it without dispatching.

### RUN-115
After that block, HostStatus and exact redelivery to CompleteHost MUST report
the blocked action, the same attempt reference and the original failure. They
MUST NOT save another attempt, block again or repeat verification.

## Modified

## Removed

## Decisions

- @spec(RUN-114) Only a failed verification blocks at settlement. After a host failure or cancellation the old session might still be running, so blocking waits for the next request and any stop report it requires.

## Notes

Reproduced with the CLI and the default two attempts. After the second failed
completion, `recover --attempt 1` was refused because the worktree still held
the change. Another request saved the attempt and blocked the change, and
the same recover command then worked.

Cover a worker's final failure and a final malformed verdict in both audit
modes. Recover the saved attempt and confirm that the next request can
dispatch. Stop the process between settlement and the block, then check that
one request finishes the block. Keep a failure with attempts remaining at
retry with the claim held.

The final worker failure fixture previously accepted either result. It now
requires the block at completion and maps to RUN-114 and RUN-115. RUN-105
still covers an evals allowance spent before an audit return, where the next
request saves and blocks.

`blockHostExhaustion` in `internal/next/host_settlement.go` already saves,
blocks and carries the earlier failure. `reserveHostInvocation` in
`internal/next/host.go` is its only caller.

The fail-first evals reproduced `stop`, an empty `SavedRef` and a held claim
for the worker and both audit modes. After a separate request blocked the
worker, status and exact redelivery still reported `stop`. The interruption
fixtures use a Git ref lock to hold back block publication and kill the
coordinator before its reply. A restarted command audit saved the attempt
and returned the original failure with an empty settlement. The separate
RUN-105 audit-return eval and the nonfinal verification retry eval passed.
`fireweed verify block-final-host-failure` accepted the fail-first evidence
for both IDs. The runner hook completed in 322 seconds and reported the
existing RUN-093 case-count warning.

The settlement, status, and restart paths are writable under
`packages/runner/internal/next/` in `host_settlement.go`, `host.go` and
`command_audit.go`.

The runner evals took 540 seconds on Ubuntu CI against the 600 second test
limit. Prefer extending existing fixtures to adding slow cases.
## Audit

No findings; checked RUN-114, RUN-115
## Provenance

- evals 2026-12-28T23:51:49.505672152Z agent=codex fireweed=0.3.1 playbook=8166530e0229b7590dd653f9fa89410297de4d1dc86a99a4be123a7c6c8208a6 tests=425 failing=5 passing=420
- audit 2026-12-28T23:52:14.290434569Z agent=codex fireweed=0.3.1 playbook=d07165ee60a1dfc33c7fb7539847425d0d782bf03907a858ad0efd72bb5ac5e3 tests=0 failing=0 passing=0
- impl 2026-12-29T00:22:05.241468769Z agent=codex fireweed=0.3.1 playbook=207a5c2f00b27912675d61410b96197c1266336521f13d85cf071b47c901ffad tests=981 failing=0 passing=981

