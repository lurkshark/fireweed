---
module: app
phase: applied
run: 20261226T020518-5e5f5323befbc30294382889
---

## Motivation

[Issue #41](https://github.com/lurkshark/fireweed/issues/41) reports that
Cue needed a manual confirmation that all 797 cases ran. Fresh CI should
reconstruct this obligation without a local run directory.

## Interface

## Added

### APP-185
coverage and ci MUST distinguish deferred cases, ordinary skips and executed
passes in plain and schema-1 output, identifying deferred assertions by both
changes, testcase, requirement and reason. status MUST expose the workflow
declaration states separately from executed results.

### APP-186
ci MUST reconstruct active obligations from committed change documents
without local attempt refs or reports and require each due case to execute
and pass. It MUST fail on unresolved obligations in a drained queue.
coverage and ci MUST preserve the discovery or failure cause with both
change slugs and requirement ID.

## Modified

## Removed

## Decisions

## Notes

Use declare-conditional-cases, evaluate-conditional-cases and
activate-prerequisite-evals. Test the glossary fixture before activation,
after a broken implementation still skips, and after successful activation
in a fresh local clone. Cover removal, rename and an ordinary skip. Preserve
APP-012 held snapshot selection, APP-036 report data and APP-113
confirmation string by including counts and deferred details in the
confirmation.

Controller verification passed in the evals phase with 494 passing cases
and nine expected failures across APP-185 and APP-186. The existing held
coverage evals passed in a focused run.

Coverage, CI and status omit conditional results or declaration states.
Fresh CI accepts skipped, missing and renamed due cases, and its failure
diagnostics lose the conditional change identities. The implementation entry
points are `packages/app/internal/entry/checks.go` and
`packages/app/internal/entry/status.go`.
## Provenance

- evals 2026-12-26T02:18:17.373353863Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=503 failing=9 passing=494
- audit 2026-12-26T02:18:31.192189098Z agent=codex fireweed=0.3.1 playbook=5fb8f9f7ea35163f3d00e4c9bbb023f8590c203523f3202a154d6722a37edd35 tests=0 failing=0 passing=0
- impl 2026-12-26T02:37:36.816844356Z agent=codex fireweed=0.3.1 playbook=5f856d6bcab308b9ff1a8a7c03b9d2547744112aba81dd30dea8f61ec8062b03 tests=503 failing=0 passing=503

## Audit

No findings; checked APP-185, APP-186
