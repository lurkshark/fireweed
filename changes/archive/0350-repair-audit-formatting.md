---
bases:
    RUN-048: 1777e7f4
module: runner
phase: applied
run: 20261225T014741-4f9efc6d736f8a36f18828dd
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

### RUN-082
Next MUST give the auditor the complete required pass list and separately
label IDs open for reconsideration, including on retries and re-audit. It
MUST include the selected playbook unchanged and the previous retained
findings on re-audit.

### RUN-083
When a P09 missing-explanation failure leaves an audit attempt, Next MUST
explicitly instruct the auditor to supply missing explanations only, listing
the original finding identities and a valid example in a fresh restricted
workspace. It MUST spend one ordinary retry without incrementing
audit_rounds for formatting.

### RUN-084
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

Fail-first: the current runner omits the labeled pass and reconsideration
lists, loses the retained finding on a re-audit verification retry, and gives
no explanation-only repair instruction. It accepts a substitute pass and
changed finding identities, so those cases fail to save the disputed Audit.
`fireweed verify repair-audit-formatting` passed the evals gate with 240
passing cases and nine fail-first cases covering all four assigned IDs.

The implementation can change the audit prompt and import in
`packages/runner/internal/next/audit.go` and the bounded verification retry
in `packages/runner/internal/next/next.go`.

Implementation verification passed all 249 runner cases. The dependent app
gate failed APP-172 in both inherited and explicit Codex audit configurations.
The fixture compares the received audit prompt byte for byte with a prompt
that predates the required pass and reconsideration lists.

## Provenance

- evals 2026-12-25T02:06:43.267688939Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=249 failing=9 passing=240
- audit 2026-12-25T02:07:02.814144929Z agent=codex fireweed=0.3.1 playbook=5fb8f9f7ea35163f3d00e4c9bbb023f8590c203523f3202a154d6722a37edd35 tests=0 failing=0 passing=0
- impl 2026-12-25T02:59:00.152966259Z agent=manual fireweed=0.3.1 playbook=5f856d6bcab308b9ff1a8a7c03b9d2547744112aba81dd30dea8f61ec8062b03 tests=676 failing=0 passing=676

## Audit

No findings; checked RUN-048, RUN-082, RUN-083, RUN-084
## Questions

Can an audited app eval_fix update APP-172's expected audit prompt to include
the RUN-082 scope while preserving the exact stdin comparison?

Yes. The owner approved the correction. The audited app-audit-scope-stdin
change applied before resuming implementation from saved attempt 1.

