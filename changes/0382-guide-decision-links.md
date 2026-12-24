---
module: assets
---

## Motivation

[Issue #44](https://github.com/lurkshark/fireweed/issues/44) reports that
the volume of Decisions made individual choices hard to locate.
Authors need a concrete distinction between a covered obligation, a linked
choice and a temporary observation.

## Interface

## Added

### new:decision-guidance
The author-change playbook MUST show a timing or API example distinguishing
an observable Spec with ID and eval, a durable @spec-linked Decision and a
verification Note. It MUST explain shared links and explicit retirement
through Removed decisions without dropping an obligation or its coverage.

### new:decisions-help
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
