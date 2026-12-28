---
module: runner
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

### new:block-final-failure
When a verification failure leaves the phase with no attempts, CompleteHost
and RunCommandAudit MUST save and block the change through workflow before
returning. The result MUST report the blocked action, the retained attempt
reference and the original failure. If the block was interrupted, the next
RequestHost or RunCommandAudit MUST finish it without dispatching.

### new:report-final-block
After that block, HostStatus and exact redelivery to CompleteHost MUST report
the blocked action, the same attempt reference and the original failure. They
MUST NOT save another attempt, block again or repeat verification.

## Modified

## Removed

## Decisions

- @spec(new:block-final-failure) Only a failed verification blocks at settlement. After a host failure or cancellation the old session might still be running, so blocking waits for the next request and any stop report it requires.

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

`Test_RUN_105_HostFinalVerificationFailureSavesTheAttempt` already accepts
either result for a final failure. RUN-105 still covers an evals allowance
spent before an audit return, where the next request saves and blocks.

`blockHostExhaustion` in `internal/next/host_settlement.go` already saves,
blocks and carries the earlier failure. `reserveHostInvocation` in
`internal/next/host.go` is its only caller.

The runner evals took 540 seconds on Ubuntu CI against the 600 second test
limit. Prefer extending existing fixtures to adding slow cases.
