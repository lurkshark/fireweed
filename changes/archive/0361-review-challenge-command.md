---
module: app
phase: applied
run: 20261225T185317-f022da3e6c60a83afc5d682c
---

## Motivation

[Issue #38](https://github.com/lurkshark/fireweed/issues/38) reports that
three disputed assertions on Cue needed manual restoration of implementation
work. Operators need one explicit review entry point with a visible
disposition and recovery path.

## Interface

## Added

### APP-179
`review-challenge <change>` MUST call runner.ReviewChallenge with the
discovered root and invoking binary, accepting no caller-supplied verdict.
It MUST report change, attempt, disposition, rationale and next action in
plain output or schema-1 data, returning 0 for a resolved review, 1 for a
block or failure and 2 for usage, lookup or configuration errors.

### APP-180
status MUST identify pending challenge reviews and pending replay separately
from ordinary recovery in text and JSON, including the supported next
command. Failed review commands MUST preserve cause codes, saved reference
when available and null JSON data.

### APP-181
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

Fail-first: the app evals for APP-179 through APP-181 reach a real saved
challenge, but the current binary rejects `review-challenge` as unknown and
`status` omits the pending review and replay commands. The independent
pending-replay fixture reaches verified application and passes
`check-commits`. To check the downstream scenarios independently of CLI
dispatch, a temporary test run supplied the reviewer through the existing
public runner API. The mixed-rate and false-challenge paths then passed
through final verification and history checks.
The controller's `fireweed verify review-challenge-command` accepted fail-first
evidence with B02 and B03 budget warnings.

The command registration and dispatch are implementation-writable in
`packages/app/internal/entry/entry.go` and `lifecycle.go`. Pending status
formatting belongs in `packages/app/internal/entry/status.go`. The runner
already implements correction and replay behind `next`.
## Provenance

- evals 2026-12-25T19:07:56.973326963Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=475 failing=7 passing=468
- audit 2026-12-25T19:08:17.084713301Z agent=codex fireweed=0.3.1 playbook=5fb8f9f7ea35163f3d00e4c9bbb023f8590c203523f3202a154d6722a37edd35 tests=0 failing=0 passing=0
- impl 2026-12-25T19:18:52.410856445Z agent=codex fireweed=0.3.1 playbook=5f856d6bcab308b9ff1a8a7c03b9d2547744112aba81dd30dea8f61ec8062b03 tests=475 failing=0 passing=475

## Audit

No findings; checked APP-179, APP-180, APP-181
