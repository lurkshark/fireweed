---
eval_fix:
    - APP-053
    - APP-054
module: app
phase: applied
run: 20261224T071600-3d3ea989ee2cc99be3924183
---

## Motivation

[Issue #35](https://github.com/lurkshark/fireweed/issues/35) exposes an
assumption in init_test.go. APP-053 and APP-054 require a selected Codex
argv preset, but the frozen fixtures additionally demand an inline prompt
argument. That rejects a working explicit stdin profile.

## Interface

## Added

## Modified

## Removed

## Decisions

## Notes

Correct the shared Codex preset assertions through public init output.
Resolve the selected alias and check Codex exec argv with a usable prompt
route. Accept the current inline preset or explicit stdin with a final dash,
rejecting missing, conflicting or unrelated commands. Retain exact custom
templates, Claude argv, audit enablement, inheritance, selectors and all
unrelated checks. The existing implementation must pass before the preset
changes.
## Audit

No findings; checked APP-053, APP-054
## Provenance

- evals 2026-12-24T07:22:58.087896893Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=416 failing=0 passing=416
- audit 2026-12-24T07:23:16.47563187Z agent=codex fireweed=0.3.1 playbook=af82dfbbb21a41a13c693f48de95ff7540e3b1a20f18c8f6a1a65e0106b7dc96 tests=0 failing=0 passing=0
- impl 2026-12-24T07:29:55.004104102Z agent=codex fireweed=0.3.1 playbook=5f856d6bcab308b9ff1a8a7c03b9d2547744112aba81dd30dea8f61ec8062b03 tests=416 failing=0 passing=416

