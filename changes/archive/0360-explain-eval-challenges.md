---
module: assets
phase: applied
run: 20261225T180918-32464772dc5314d2333ca9c0
---

## Motivation

[Issue #38](https://github.com/lurkshark/fireweed/issues/38) reports that
Cue reopened passed audits by hand. Workers and controllers need a way to
report and resolve a disputed frozen assertion.

## Interface

## Added

### AST-089
The impl playbook MUST show a fireweed-challenge JSON fence in Notes with
ID, eval path, assertion, expected, observed and reproduction fields and
forbid editing frozen tests or issuing a verdict. Evals and audit playbooks
MUST explain scoped correction, original fail-first and independent
re-audit.

### AST-090
Help MUST list review-challenge and its command page MUST describe reviewer
and independent auditor configuration, review outcomes, interruption
recovery and the difference from a passing eval_fix.

## Modified

## Removed

## Decisions

## Notes

Match the exact JSON keys accepted by save-eval-challenges. Demonstrate a
source frame interval of [304,416) for 19–26 ms at 16 kHz. Document keeping
the 336 frames at 48 kHz in a separate timebase. Keep the ordinary audit
limited to missing assertions.

Fail-first evidence: `Test_AST_089_ImplChallengeExample` and
`Test_AST_089_ChallengePlaybookRoles` fail on the missing challenge fence and
guidance. `Test_AST_090_ReviewChallengeHelp` fails because the overview omits
`review-challenge` and the command has no help page. `fireweed verify
explain-eval-challenges` passed in evals.

The implementation-writable files are `packages/assets/internal/content/content.go`
for the impl and evals playbooks and help overview, `packages/assets/internal/content/audit.go`
for the audit playbook, and `packages/assets/internal/content/command_help.go`
for the command page. The existing public entry points already expose those assets.
## Audit

No findings; checked AST-089, AST-090
## Provenance

- evals 2026-12-25T18:14:55.665584741Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=185 failing=3 passing=182
- audit 2026-12-25T18:15:09.759546921Z agent=codex fireweed=0.3.1 playbook=5fb8f9f7ea35163f3d00e4c9bbb023f8590c203523f3202a154d6722a37edd35 tests=0 failing=0 passing=0
- impl 2026-12-25T18:53:15.524558893Z agent=codex fireweed=0.3.1 playbook=5f856d6bcab308b9ff1a8a7c03b9d2547744112aba81dd30dea8f61ec8062b03 tests=1774 failing=0 passing=1774

