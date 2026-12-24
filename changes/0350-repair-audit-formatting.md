---
bases:
    RUN-048: 1777e7f4
module: runner
---

## Motivation

[Issue #36](https://github.com/lurkshark/fireweed/issues/36) reports that
Cue’s auditor twice omitted the explanation after the quoted pronunciation
clause. A retry should repair that omission without losing the finding or
reopening previously passed IDs.

## Interface

Use workflow.AuditScope and the typed formatting cause from
validate-audit-verdicts. Keep the restricted workspace and the existing
attempt and round limits.

## Added

### new:audit-scope-prompt
Next MUST give the auditor the complete required pass list and separately
label IDs open for reconsideration, including on retries and re-audit. It
MUST include the selected playbook unchanged and the previous retained
findings on re-audit.

### new:repair-finding
When a P09 missing-explanation failure leaves an audit attempt, Next MUST
explicitly instruct the auditor to supply missing explanations only, listing
the original finding identities and a valid example in a fresh restricted
workspace. It MUST spend one ordinary retry without incrementing
audit_rounds for formatting.

### new:preserve-finding
On that retry Next MUST reject a substitute pass or any changed ID, quote,
order or untestable flag with P09 before importing the replacement. It MUST
retain the disputed submission and use normal verification exhaustion and
blocking when out of attempts. A matching correction MUST undergo ordinary
Done checks.

## Modified

### RUN-048
Next MUST copy permitted Audit edits back before retrying or returning,
including agent failures and time or usage stops. A formatting retry that
drops or changes a disputed finding MUST leave the prior Audit in place.
Import MUST NOT advance a phase or replace other held change contents.

## Removed

## Decisions

## Notes

With attempts set to two, reproduce the missing explanation twice and
inspect the saved attempt. Separately correct it on attempt two, return to
evals, re-audit just that ID with a complete pass and reach applied. Cover
switching to a pass, changing the quote and retaining an untestable flag.
Exercise a project override and verify no extra invocation, leaked checkout
content or reset round counter.
