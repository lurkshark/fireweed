---
module: workflow
phase: applied
run: 20261225T032112-e75c4f9f0bdddb03e35fa1c8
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

### FLOW-151
For blocked changes Status MUST list saved attempt numbers in ascending
order and distinguish compatible attempts from missing or incompatible
evidence using the current run, phase and base. It MUST distinguish a block
without a saved attempt from one with recoverable work.

### FLOW-152
Recover MUST require a blocked pending change, positive saved attempt,
nonblank reason and clean unclaimed checkout. It MUST enforce Start’s
ownership, P07 and queue rules as if only that change’s blocked flag were
absent. It MUST reject claim conflicts with P02 and other invalid recovery
inputs with P01 before mutation, preserving specific approval and stale-base
errors.

### FLOW-153
Recover MUST reject missing attempts, different runs or phases, changed
approved obligations, incompatible phase inputs and conflicting saved edits
before changing files, index, HEAD or claims. It MUST allow later
independent commits with a compatible base.

### FLOW-154
Recover MUST commit only removal of the block and a recovery record naming
the original reason, selected attempt number and OID, phase and supplied
rationale. It MUST hold that same phase at the resulting commit with
unchanged run, IDs, author fields, rounds, committed Questions and Provenance.
Recovery MUST NOT count as a pass.

### FLOW-155
Recover MUST restore the selected attempt’s edits, additions and deletions
and only the phase-editable change sections under FLOW-075. It MUST preserve
later independent work, current approved state, recovery history and all
saved refs.

### FLOW-156
On interruption Recover MUST retain the attempt and leave either the
original blocked state or a resumable recovery identified by Status.
Repeating the same request MUST finish an interrupted recovery without
duplicate records or overwriting intervening edits.

## Modified

## Removed

## Decisions

Append recovery records to the controller-owned `## Recovery` section.

## Notes

Use temporary repositories with multiple saved attempts, an independent
commit and a linked worktree. Cover preflight failures, staged and untracked
edits, a conflicting patch and cancelled recovery. Preserve committed
Questions in the record when restoring editable Questions. Exercise Current,
Context, Verify, Done and History after a recovered audit. Keep the
state-only recovery commit out of phase counts.

Replace the disposable stub in `packages/workflow/internal/lifecycle/recover.go`
and extend the implementation of Status in `packages/workflow/internal/lifecycle/status.go`.
Controller verification recorded failing cases for FLOW-151 through FLOW-156
against the recovery stub and the existing Status implementation.
## Provenance

- evals 2026-12-25T03:33:07.053004786Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=275 failing=17 passing=258
- audit 2026-12-25T03:33:24.08733075Z agent=codex fireweed=0.3.1 playbook=5fb8f9f7ea35163f3d00e4c9bbb023f8590c203523f3202a154d6722a37edd35 tests=0 failing=0 passing=0
- impl 2026-12-25T04:15:46.271781433Z agent=codex fireweed=0.3.1 playbook=5f856d6bcab308b9ff1a8a7c03b9d2547744112aba81dd30dea8f61ec8062b03 tests=951 failing=0 passing=951

## Audit

No findings; checked FLOW-151, FLOW-152, FLOW-153, FLOW-154, FLOW-155, FLOW-156
