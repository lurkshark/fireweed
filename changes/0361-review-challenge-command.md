---
module: app
---

## Motivation

[Issue #38](https://github.com/lurkshark/fireweed/issues/38) reports that
three disputed assertions on Cue needed manual restoration of implementation
work. Operators need one explicit review entry point with a visible
disposition and recovery path.

## Interface

## Added

### new:challenge-cli
`review-challenge <change>` MUST call runner.ReviewChallenge with the
discovered root and invoking binary, accepting no caller-supplied verdict.
It MUST report change, attempt, disposition, rationale and next action in
plain output or schema-1 data, returning 0 for a resolved review, 1 for a
block or failure and 2 for usage, lookup or configuration errors.

### new:challenge-status
status MUST identify pending challenge reviews and pending replay separately
from ordinary recovery in text and JSON, including the supported next
command. Failed review commands MUST preserve cause codes, saved reference
when available and null JSON data.

### new:challenge-lifecycle
Following an eval verdict, next MUST complete scoped correction, independent
re-audit, replay and ordinary verified application without manual Git edits.
Following an implementation verdict it MUST require correction of the
implementation with frozen tests intact.

## Modified

## Removed

## Decisions

## Notes

Drive the mixed-rate fixture and a false challenge through the public binary
with finite fake agents. Check retained evidence at each stop, an
interrupted reviewer and resumed replay. Assert fresh fail-first against the
original baseline and full verification without exclusions, and run
check-commits across the result. Cover an unresolved spec conflict and
attempted self-approval.
