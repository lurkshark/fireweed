---
module: assets
---

## Motivation

[Issue #36](https://github.com/lurkshark/fireweed/issues/36) reports
repeated audit blocks after the embedded instructions showed only a pass.
Auditors need examples they can submit and a clear distinction between the
recheck scope and a complete pass.

## Interface

Use the contracts audit representation and renderer in the embedded audit
playbook. Keep Playbook’s public signature.

## Added

### new:audit-examples
The audit playbook MUST show complete Audit examples for a pass, a missing
assertion, multiple findings, an untestable clause and a passing re-audit.
Each example MUST parse through contracts.ParseAudit with the illustrated
outcome.

### new:audit-instructions
The audit playbook MUST require an ID, exact double-quoted clause, spaced
dash and nonempty explanation per finding. It MUST instruct re-auditors to
reconsider only previously disputed IDs while copying the full required list
on a pass. Explain for P09 MUST show how to repair a missing explanation.

## Modified

## Removed

## Decisions

## Notes

Exercise the examples extracted from Playbook itself. Preserve AST-009,
AST-010, AST-028 and eval_fix guidance. Use real example IDs with matching
clauses for round-trip checks. Leave project overrides alone.
