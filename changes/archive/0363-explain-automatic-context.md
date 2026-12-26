---
module: assets
phase: applied
run: 20261225T200845-90e2f6e4abdd344f76f3f4b9
---

## Motivation

[Issue #39](https://github.com/lurkshark/fireweed/issues/39) reports that
workers succeeded after switching to compact prompts. Users need the same
option for unattended work without changing manual context or custom prompt
delivery.

## Interface

## Added

### AST-091
CommandHelp for next and run MUST show how to opt into compact input with
agent.context, return to the full default, and set agent.max_prompt_bytes.
It MUST explain retained worker inputs, on-demand inventories, restricted
auditor access and refusal when required content or feedback exceeds the
budget.

## Modified

## Removed

## Decisions

## Notes

Keep mode selection distinct from alias-level prompt transport. Check full
and compact migration guidance and an example with a byte limit.

`go test ./packages/assets/evals -run '^Test_AST_091_' -count=1` failed
against the existing help. Both `next` and `run` lack the required settings,
context and audit guidance, and prompt budget behavior.

`fireweed verify explain-automatic-context` accepted the AST-091 fail-first
evidence. The report also contained 19 unrelated TypeScript recipe failures
in this environment. Node's `spawnSync` reported `EPERM` even for `/bin/true`.

Implement the help text in `packages/assets/internal/content/command_help.go`.
## Audit

No findings; checked AST-091
## Provenance

- evals 2026-12-25T20:13:51.430887265Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=188 failing=3 passing=185
- audit 2026-12-25T20:14:07.173271147Z agent=codex fireweed=0.3.1 playbook=5fb8f9f7ea35163f3d00e4c9bbb023f8590c203523f3202a154d6722a37edd35 tests=0 failing=0 passing=0
- impl 2026-12-25T20:41:11.801151372Z agent=codex fireweed=0.3.1 playbook=5f856d6bcab308b9ff1a8a7c03b9d2547744112aba81dd30dea8f61ec8062b03 tests=1806 failing=0 passing=1806

