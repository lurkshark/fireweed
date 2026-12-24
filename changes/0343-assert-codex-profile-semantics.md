---
module: app
eval_fix: [APP-053, APP-054]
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
