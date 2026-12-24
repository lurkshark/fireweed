---
bases:
    FLOW-005: 5241bed9
module: workflow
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

### new:decision-focus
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
