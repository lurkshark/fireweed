---
module: assets
phase: applied
run: 20261224T220811-021dddca79790a7fa237f312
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

### AST-086
The audit playbook MUST show complete Audit examples for a pass, a missing
assertion, multiple findings, an untestable clause and a passing re-audit.
Each example MUST parse through contracts.ParseAudit with the illustrated
outcome.

### AST-087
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

The focused assets evals failed for AST-086 and AST-087 against the current
playbook and P09 explanation. The controller's evals verification passed with
fail-first evidence for both IDs.

The embedded playbook and P09 explanation can be updated in
`packages/assets/internal/content/content.go` or a new file in the same
disposable package. The examples can cite existing clauses from assets or
contracts.
## Provenance

- evals 2026-12-24T22:12:48.742773764Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=180 failing=3 passing=177
- audit 2026-12-24T22:13:02.357096729Z agent=codex fireweed=0.3.1 playbook=af82dfbbb21a41a13c693f48de95ff7540e3b1a20f18c8f6a1a65e0106b7dc96 tests=0 failing=0 passing=0
- impl 2026-12-24T22:36:21.021681563Z agent=codex fireweed=0.3.1 playbook=5f856d6bcab308b9ff1a8a7c03b9d2547744112aba81dd30dea8f61ec8062b03 tests=1578 failing=0 passing=1578

## Audit

No findings; checked AST-086, AST-087
