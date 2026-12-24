---
module: workflow
---

## Motivation

[Issue #37](https://github.com/lurkshark/fireweed/issues/37) documents a
blocked audit with a saved attempt and no claim. Eligibility excluded the
very change StartFromAttempt needed to select. Operators need an explicit,
recorded recovery without reverting the block.

## Interface

Add Recover(ctx, RecoverRequest) returning State. Supply Root, Change,
Attempt and Reason. Extend StatusEntry with ordered saved attempt numbers,
compatibility and refusal reasons. Reuse saved patch and approved-section
restoration semantics. Leave Eligible, Start and StartFromAttempt unchanged.

## Added

### new:inspect-attempts
For blocked changes Status MUST list saved attempt numbers in ascending
order and distinguish compatible attempts from missing or incompatible
evidence using the current run, phase and base. It MUST distinguish a block
without a saved attempt from one with recoverable work.

### new:recover-admission
Recover MUST require a blocked pending change, positive saved attempt,
nonblank reason and clean unclaimed checkout. It MUST enforce Start’s
ownership, P07 and queue rules as if only that change’s blocked flag were
absent. It MUST reject claim conflicts with P02 and other invalid recovery
inputs with P01 before mutation, preserving specific approval and stale-base
errors.

### new:recover-baseline
Recover MUST reject missing attempts, different runs or phases, changed
approved obligations, incompatible phase inputs and conflicting saved edits
before changing files, index, HEAD or claims. It MUST allow later
independent commits with a compatible base.

### new:recover-state
Recover MUST commit only removal of the block and a recovery record naming
the original reason, selected attempt number and OID, phase and supplied
rationale. It MUST hold that same phase at the resulting commit with
unchanged run, IDs, author fields, rounds, committed Questions and Provenance.
Recovery MUST NOT count as a pass.

### new:recover-edits
Recover MUST restore the selected attempt’s edits, additions and deletions
and only the phase-editable change sections under FLOW-075. It MUST preserve
later independent work, current approved state, recovery history and all
saved refs.

### new:recover-interruption
On interruption Recover MUST retain the attempt and leave either the
original blocked state or a resumable recovery identified by Status.
Repeating the same request MUST finish an interrupted recovery without
duplicate records or overwriting intervening edits.

## Modified

## Removed

## Decisions

## Notes

Use temporary repositories with multiple saved attempts, an independent
commit and a linked worktree. Cover preflight failures, staged and untracked
edits, a conflicting patch and cancelled recovery. Preserve committed
Questions in the record when restoring editable Questions. Exercise Current,
Context, Verify, Done and History after a recovered audit. Keep the
state-only recovery commit out of phase counts.
