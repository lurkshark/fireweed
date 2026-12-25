---
audit_rounds: 1
bases:
    FLOW-035: a66dc313
module: workflow
phase: audit
run: 20261225T103347-6bc448c9cb1b95ff24f0e4d0
---

## Motivation

[Issue #38](https://github.com/lurkshark/fireweed/issues/38) requires
preserving real fail-first evidence when an independent reviewer agrees that
an audited test is wrong. A passing eval_fix on the unfinished
implementation would lose that evidence.

## Interface

Expose a review transition for a saved challenge with reviewer identity,
attempt OID, disposition and nonblank rationale. Expose pending replay and
resume operations. Use the existing evals, audit and impl phases, with
controller-owned correction scope and review history retained on the change.

## Added

### FLOW-162
Review MUST require a clean unclaimed eligible recovery base, matching
pending challenge and saved OID, a rationale and the configured
challenge.reviewer distinct from the implementation worker. It MUST reject a
stale, duplicate or self-issued decision without mutation. A valid decision
MUST record reviewer, disposition, attempt and rationale.

### FLOW-163
For an implementation defect Review MUST restore the original attempt to
held impl for correction without changing evals. For a spec conflict it MUST
retain a P06 block and record the question. For an eval defect it MUST hold
evals on the pre-implementation baseline with the saved implementation
absent.

### FLOW-164
Review MUST refuse an eval correction without enabled independent audit
or when no audit return allowance remains. Opening a correction MUST
consume one return from the existing audit_rounds bound. The original
audit, fail-first evidence and saved attempt MUST remain available
alongside the correction results after restart.

### FLOW-165
During correction Verify and Done MUST permit only the reviewed eval file
and ordinary editable change sections, rejecting other paths with Z01. They
MUST preserve the original obligations, implementation baseline and
previously passing coverage outside the dispute. They MUST require ordinary
fail-first evidence for all originally required IDs before returning to
audit.

### FLOW-166
After correction AuditScope MUST reopen the disputed ID while retaining
prior passes on other IDs. Done MUST require a fresh independent audit pass
with the complete checked list before replay, preserving round counts and
blocking rules. A prior pass, disabled audit or implementation worker
submission MUST NOT authorize replay.

### FLOW-167
After a passing correction audit, replay MUST restore only compatible saved
implementation work to held impl without overwriting corrected evals or
controller records. Conflicts or interruptions MUST retain the saved attempt
and identify a retryable state without a partial application commit. Done
MUST require fresh full verification of the combined tree before
application.

## Modified

### FLOW-035
On re-audit after findings, Done MUST discard findings for IDs without
retained findings in the preceding round. For the first audit after an
independently authorized eval correction it MUST accept findings only
for the reviewed ID, keeping every other previously passed ID closed.

## Removed

## Decisions

## Notes

Exercise the three verdicts against save-eval-challenges. Bind the reviewer
to the approved command and the re-audit to a separate auditor invocation,
excluding ordinary manual approval for this exceptional path. Keep the
original audit and correction evidence across restart. Check altered scope,
lost coverage, missing fail-first, a replay conflict, and History including
H02. Guard against editing challenge state in the working tree. No overlays
or verification exemptions.

The workflow interface uses `Review`, `PendingReplay`, and `ResumeReplay`.
`ReviewRequest.Reviewer` carries the configured reviewer alias and
`Request.AgentAlias` identifies the configured agent invoked by the caller.
The existing `Agent` field supplies the provenance label. Status exposes a
pending replay's saved attempt for retry.

Controller Verify accepted fail-first evidence for FLOW-035 and FLOW-162
through FLOW-167, with 304 passing cases and 13 expected failures. The new
tests reach review through a real saved challenge with two required failing
IDs and a separate passing case.

The disposable entry points are in `internal/lifecycle/challenge_review.go`.
The existing challenge, claim, recovery and status files in that directory
can support review and replay admission. The correction can use `verify.go`,
`audit.go`, `audit_scope.go`, `measurements.go`, and `transition.go` for scope,
evidence, and phase transitions.
## Audit

- FLOW-166: "disabled audit" — The disabled-audit case stops at Review. No assertion checks that disabling audit after correction opens prevents Done from authorizing replay.
- FLOW-167: "controller records." — No assertion compares the fresh correction-audit provenance with the provenance in the working change after ResumeReplay restores the implementation.
- FLOW-167: "Conflicts or interruptions MUST retain the saved attempt" — The cancellation case cancels before ResumeReplay starts. No assertion checks that an interruption during replay leaves the original attempt identifiable and retryable without a partial application commit.
## Provenance

- evals 2026-12-25T10:51:02.095624755Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=317 failing=13 passing=304
- audit 2026-12-25T10:51:55.612522278Z agent=codex fireweed=0.3.1 playbook=5fb8f9f7ea35163f3d00e4c9bbb023f8590c203523f3202a154d6722a37edd35 tests=0 failing=0 passing=0
- evals 2026-12-25T10:58:54.592025121Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=318 failing=14 passing=304

