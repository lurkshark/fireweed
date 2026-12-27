---
bases:
    FLOW-005: 5241bed9
module: workflow
phase: audit
run: 20261227T054410-093f32adc467b43a59d777fa
---

## Motivation

[Issue #44](https://github.com/lurkshark/fireweed/issues/44) reports that
accumulated choices obscured the obligations needed by a worker. Compact
context can focus on the current IDs while keeping every decision available
to a reader or reconstruction.

## Interface

Use the inline @spec links defined by index-inline-decisions when composing
Context. Preserve the current public Context signature and manual full mode.

## Added

### FLOW-172
For compact Context the affected set MUST include Added, Modified, Removed,
fixes and eval_fix IDs of the held change. If the set is empty or the change
regenerates the module, Context MUST include all retained choices. It MUST
include a shared match only once and keep superseded history out of the
active list.

## Modified

### FLOW-005
Context MUST include the change, all projected Specs, interface contents,
SYSTEM and matching playbook. Compact context MUST include active Decisions
linked to affected IDs, shared matches and all unscoped entries, with a path
to the complete retained record, plus paths and sizes for other relevant
files. Full context MUST include all retained Decisions and the contents of
the other relevant regular files.

## Removed

## Decisions

## Notes

Exercise a long module with legacy and linked entries after two changes and
a removal. Compare compact and full content, including a regeneration and
the complete module SPEC.md path. Do not filter or rewrite normative items
or their tags. Automatic workers use select-automatic-context. Restricted
auditors keep their projected spec.

The Context evals apply two fixture changes through the public lifecycle and
retire a previously linked choice. Focused tests failed first for FLOW-005
and FLOW-172 because compact Context still includes unrelated Decisions and
omits the complete module SPEC.md path.

The implementation-writable file is
`packages/workflow/internal/lifecycle/context.go`.
## Provenance

- evals 2026-12-27T05:51:02.93836802Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=368 failing=6 passing=362

