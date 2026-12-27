---
already_satisfied:
    - RUN-096
module: runner
phase: applied
run: 20261227T061416-5f133866f516b28eea1796f5
---

## Motivation

[Issue #44](https://github.com/lurkshark/fireweed/issues/44) requires full
reconstruction inputs after introducing indexed Decisions. RUN-053 and
RUN-054 already keep the complete module spec available without the
implementation.

## Interface

## Added

### RUN-096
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

The RUN-096 eval passed against the existing implementation. It checks the
prompt and filtered workspace before the initial attempt and the own-eval
retry.
## Audit

No findings; checked RUN-096
## Provenance

- evals 2026-12-27T06:27:42.635116698Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=327 failing=0 passing=327
- audit 2026-12-27T06:27:56.267773649Z agent=codex fireweed=0.3.1 playbook=5fb8f9f7ea35163f3d00e4c9bbb023f8590c203523f3202a154d6722a37edd35 tests=0 failing=0 passing=0
- impl 2026-12-27T06:33:59.44338125Z agent=codex fireweed=0.3.1 playbook=5f856d6bcab308b9ff1a8a7c03b9d2547744112aba81dd30dea8f61ec8062b03 tests=846 failing=0 passing=846

