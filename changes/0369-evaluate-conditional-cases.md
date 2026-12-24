---
module: checks
---

## Motivation

[Issue #41](https://github.com/lurkshark/fireweed/issues/41) shows that
ordinary per-ID coverage can hide a skipped assertion indefinitely. Another
passing case for the same ID cannot establish that this particular behavior
ran.

## Interface

Expose a conditional case check over a Report and project.ConditionalCases
records for that module. Return per-declaration results and an error
carrying C10 for discovery or coverage problems and E01 for a failing due
case. Preserve original JUnit outcomes.

## Added

### new:case-identity
The conditional check MUST require one exact classname and name match
referencing the declared ID for each obligation. For missing, renamed,
ambiguous or wrongly mapped cases it MUST report C10 identifying the
original requirement, declaring change, prerequisite and testcase.

### new:deferred-result
Before activation the conditional check MUST label only a matching skip as
deferred, separating it from executed passes and ordinary skips. It MUST
require another executed referencing case for currently reachable behavior
and preserve ordinary failure and fail-first rules.

### new:due-result
Once due the check MUST require an executed pass for the declared case even
when another referencing case passes. It MUST report a skip with C10 or a
failure with E01, identifying both changes, original ID and testcase.

## Modified

## Removed

## Decisions

## Notes

Use real JUnit through ParseJUnit. Include an always-passing sibling, a
renamed case retaining the ID, a duplicate name with distinct classname, a
false availability guard, an error and a real pass. Prove deferred skips
never supply CHK-002 coverage or CHK-025 evidence.
