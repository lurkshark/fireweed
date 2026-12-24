---
module: runner
already_satisfied: ["new:reconstruction-choices"]
---

## Motivation

[Issue #44](https://github.com/lurkshark/fireweed/issues/44) requires full
reconstruction inputs after introducing indexed Decisions. RUN-053 and
RUN-054 already keep the complete module spec available without the
implementation.

## Interface

## Added

### new:reconstruction-choices
Drill MUST supply all retained inline Decisions, including shared @spec
entries and unscoped legacy choices, in the reconstruction prompt and target
SPEC.md even when automatic context is compact. It MUST keep retired
entries, changes and discarded target implementation out of those
reconstruction inputs.

## Modified

## Removed

## Decisions

## Notes

Use a public Drill fixture and a bounded local fake reconstruction agent.
Place distinctive markers in retained shared, unrelated and legacy choices
and in removed history and disposable source. Check prompt and filtered
workspace, including retry, without performing a real project drill.
Existing full input behavior should pass before implementation.
