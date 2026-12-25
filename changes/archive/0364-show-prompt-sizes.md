---
module: app
phase: applied
run: 20261225T204115-12665d3ea2680825144cc405
---

## Motivation

[Issue #39](https://github.com/lurkshark/fireweed/issues/39) reports large
differences between interactive and automatic inputs. Operators need the
mode and measured size to decide whether to change the input budget.

## Interface

## Added

### APP-182
next and run MUST display the selected mode and measured prompt bytes for
each phase attempt in plain output and schema-1 outcomes. On a budget
refusal they MUST report the phase, actual and configured sizes and
corrective setting in diagnostics, leaving the claim available for
resumption.

## Modified

## Removed

## Decisions

## Notes

Use select-automatic-context. Check default and compact retries, a
pre-launch refusal and a clean usage stop. Confirm no raw prompt or
environment leaks and no change to the existing failure envelope.

The focused APP-182 evals reached the expected application, budget refusal,
and usage stop. All 12 fixture cases failed because the CLI omitted the
selected mode. The measured byte counts matched the captured prompts in JSON,
and the refusal diagnostics and held claim assertions passed.

The implementation-writable file for plain and schema-1 outcome reporting is
`packages/app/internal/entry/execution.go`.
## Audit

No findings; checked APP-182
## Provenance

- evals 2026-12-25T20:52:56.723395891Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=489 failing=14 passing=475
- audit 2026-12-25T20:53:11.633885578Z agent=codex fireweed=0.3.1 playbook=5fb8f9f7ea35163f3d00e4c9bbb023f8590c203523f3202a154d6722a37edd35 tests=0 failing=0 passing=0
- impl 2026-12-25T21:03:08.538614003Z agent=codex fireweed=0.3.1 playbook=5f856d6bcab308b9ff1a8a7c03b9d2547744112aba81dd30dea8f61ec8062b03 tests=489 failing=0 passing=489

