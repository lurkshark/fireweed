---
bases:
    FLOW-035: a66dc313
module: workflow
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

### new:review-admission
Review MUST require a clean unclaimed eligible recovery base, matching
pending challenge and saved OID, a rationale and the configured
challenge.reviewer distinct from the implementation worker. It MUST reject a
stale, duplicate or self-issued decision without mutation. A valid decision
MUST record reviewer, disposition, attempt and rationale.

### new:review-disposition
For an implementation defect Review MUST restore the original attempt to
held impl for correction without changing evals. For a spec conflict it MUST
retain a P06 block and record the question. For an eval defect it MUST hold
evals on the pre-implementation baseline with the saved implementation
absent.

### new:correction-evidence
Review MUST refuse an eval correction without enabled independent audit
or when no audit return allowance remains. Opening a correction MUST
consume one return from the existing audit_rounds bound. The original
audit, fail-first evidence and saved attempt MUST remain available
alongside the correction results after restart.

### new:correction-scope
During correction Verify and Done MUST permit only the reviewed eval file
and ordinary editable change sections, rejecting other paths with Z01. They
MUST preserve the original obligations, implementation baseline and
previously passing coverage outside the dispute. They MUST require ordinary
fail-first evidence for all originally required IDs before returning to
audit.

### new:correction-audit
After correction AuditScope MUST reopen the disputed ID while retaining
prior passes on other IDs. Done MUST require a fresh independent audit pass
with the complete checked list before replay, preserving round counts and
blocking rules. A prior pass, disabled audit or implementation worker
submission MUST NOT authorize replay.

### new:implementation-replay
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
