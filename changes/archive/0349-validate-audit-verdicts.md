---
module: workflow
phase: applied
run: 20261224T224942-1a41db77281df92e8e8b0924
---

## Motivation

[Issue #36](https://github.com/lurkshark/fireweed/issues/36) reports that a
finding without an explanation exhausted verification and a re-auditor
omitted earlier passes. The runner needs actionable diagnostics and the
exact required IDs without guessing from an error string.

## Interface

Expose AuditScope for a held audit, returning the complete enforced ID list
and the subset open for findings. Preserve typed contracts.ParseAudit
failures through Verify and Done for use by the runner.

## Added

### FLOW-148
AuditScope MUST derive the complete pass list from the approved change and
projected specs following FLOW-036. It MUST return the full list for initial
review and only IDs with retained findings for a re-audit following an
audit return to evals.

### FLOW-149
For a finding missing its explanation, Verify and Done MUST return P09
preserving the typed missing-explanation cause and identifying the ID,
missing explanation and a valid example with the original quote. They MUST
leave the claim, HEAD, phase and audit_rounds unchanged.

### FLOW-150
Verify and Done MUST reject mixed pass and finding submissions, malformed
checked IDs and passes naming unknown IDs with P09. Discarded findings alone
MUST NOT authorize implementation. With a complete valid pass, Done MUST
preserve the normalized one-line archived form.

## Modified

## Removed

## Decisions

## Notes

Use the shared grammar from round-trip-audit-markdown after
separate-audit-verdict-fixtures. Run the embedded examples against matching
public lifecycle fixtures, including the two-ID re-audit. Preserve FLOW-034
through FLOW-043, FLOW-059 and FLOW-146, including filtering invalid
findings alongside a valid finding, unchanged failure prefixes and blocking
for untestable clauses.

Fail-first: the AuditScope stub fails the initial scope and two-ID re-audit
checks (FLOW-148). Verify and Done return P09 without the typed cause or
repair example for a missing explanation (FLOW-149). They accept mixed
verdicts, malformed checked IDs and unknown checked IDs (FLOW-150).

The AuditScope stub is in `packages/workflow/internal/lifecycle/audit_scope.go`.
Audit submission validation and normalization are in
`packages/workflow/internal/lifecycle/audit.go`.
## Audit

No findings; checked FLOW-148, FLOW-149, FLOW-150
## Provenance

- evals 2026-12-24T22:56:29.066596291Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=249 failing=12 passing=237
- audit 2026-12-24T22:56:43.793306406Z agent=codex fireweed=0.3.1 playbook=af82dfbbb21a41a13c693f48de95ff7540e3b1a20f18c8f6a1a65e0106b7dc96 tests=0 failing=0 passing=0
- impl 2026-12-24T23:12:24.936428952Z agent=codex fireweed=0.3.1 playbook=5f856d6bcab308b9ff1a8a7c03b9d2547744112aba81dd30dea8f61ec8062b03 tests=915 failing=0 passing=915

