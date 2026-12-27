---
module: app
phase: applied
run: 20261227T070543-837a45899dbb528d3eab783d
---

## Motivation

[Issue #44](https://github.com/lurkshark/fireweed/issues/44) reports a need
to trace a timing choice from an ID or originating change. The existing spec
history only selects archives that added or modified items.

## Interface

## Added

### APP-190
`decisions <module> [--id ID | --origin SLUG]` MUST display
project.Decisions results in plain text or ordered schema-1 array data with
exit 0. It MUST show text, linked IDs, origin, available provenance and
removal attribution, distinguishing active, unscoped and superseded choices.

### APP-191
decisions MUST reject combined, missing-value or repeated filters with U01
and unknown selectors with U02, returning exit 2 with corrective guidance.
It MUST retain null data on JSON failures and distinguish a valid empty
selection from a lookup error.

## Modified

## Removed

## Decisions

## Notes

Query by both ends of a shared link and by a maintenance change slug, then
retire one attributed choice and inspect both history and active results.
Check old inline documents and unknown origins. Leave show --history and
coverage unchanged.

Fail-first evidence from `go test ./packages/app/evals -run '^Test_APP_19[01]_Decisions' -count=1`.
APP-190 queries return U01 for an unknown command after the fixture successfully
loads the choices and records the retirement. APP-191 gets that same U01 for
unknown selectors that require U02 and for a valid empty selection. Invalid
filter diagnostics omit the rejected options.

`fireweed verify decisions-command --json` passed in evals. The report showed
9 failing cases for APP-190 and 12 for APP-191, with no other eval failures.
It reported B02 case-count and B03 eval-to-implementation line-ratio warnings.

CLI registration and filter validation can be implemented in
`packages/app/internal/entry/entry.go`. The query handler and rendering can live
in `packages/app/internal/entry/decisions.go`. The existing public `app.Run`
interface needs no stub.
## Provenance

- evals 2026-12-27T07:14:54.623570911Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=540 failing=21 passing=519
- audit 2026-12-27T07:15:08.618799968Z agent=codex fireweed=0.3.1 playbook=5fb8f9f7ea35163f3d00e4c9bbb023f8590c203523f3202a154d6722a37edd35 tests=0 failing=0 passing=0
- impl 2026-12-27T07:22:08.042491403Z agent=codex fireweed=0.3.1 playbook=5f856d6bcab308b9ff1a8a7c03b9d2547744112aba81dd30dea8f61ec8062b03 tests=540 failing=0 passing=540

## Audit

No findings; checked APP-190, APP-191
