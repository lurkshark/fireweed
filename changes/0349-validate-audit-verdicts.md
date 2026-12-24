---
module: workflow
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

### new:audit-scope
AuditScope MUST derive the complete pass list from the approved change and
projected specs following FLOW-036. It MUST return the full list for initial
review and only IDs with retained findings for a re-audit following an
audit return to evals.

### new:audit-explanation
For a finding missing its explanation, Verify and Done MUST return P09
preserving the typed missing-explanation cause and identifying the ID,
missing explanation and a valid example with the original quote. They MUST
leave the claim, HEAD, phase and audit_rounds unchanged.

### new:audit-verdict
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
