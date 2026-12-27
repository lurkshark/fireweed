---
module: assets
phase: applied
run: 20261227T063434-ab2933193bd373e4350c30cb
---

## Motivation

[Issue #44](https://github.com/lurkshark/fireweed/issues/44) reports that
the volume of Decisions made individual choices hard to locate.
Authors need a concrete distinction between a covered obligation, a linked
choice and a temporary observation.

## Interface

## Added

### AST-096
The author-change playbook MUST show a timing or API example distinguishing
an observable Spec with ID and eval, a durable @spec-linked Decision and a
verification Note. It MUST explain shared links and explicit retirement
through Removed decisions without dropping an obligation or its coverage.

### AST-097
Help MUST list decisions and its command page MUST show module lookup by
spec ID and by origin, describing shared, unscoped and superseded results
and how to inspect full context.

## Modified

## Removed

## Decisions

## Notes

Use a frame rounding example, keeping externally required rounding under a
covered ID. Explain how to reference a change-local Added handle and how
unmarked existing entries remain readable. Retain AST-045 and AST-046
guidance.

`fireweed verify guide-decision-links` passed the evals step. AST-096 failed
because the author-change playbook lacks the frame rounding example and
decision link guidance. AST-097 failed because the help overview and command
pages lack `decisions`. Existing TypeScript recipe evals reported `spawnSync`
permission errors in this environment.

The implementation-writable files are `packages/assets/internal/content/content.go`
for the author-change playbook and help overview, and
`packages/assets/internal/content/command_help.go` for the command page.
## Audit

No findings; checked AST-096, AST-097
## Provenance

- evals 2026-12-27T06:39:22.628154895Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=202 failing=3 passing=199
- audit 2026-12-27T06:39:36.830524596Z agent=codex fireweed=0.3.1 playbook=5fb8f9f7ea35163f3d00e4c9bbb023f8590c203523f3202a154d6722a37edd35 tests=0 failing=0 passing=0
- impl 2026-12-27T07:05:39.779890528Z agent=codex fireweed=0.3.1 playbook=5f856d6bcab308b9ff1a8a7c03b9d2547744112aba81dd30dea8f61ec8062b03 tests=2026 failing=0 passing=2026

