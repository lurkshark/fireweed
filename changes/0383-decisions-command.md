---
module: app
---

## Motivation

[Issue #44](https://github.com/lurkshark/fireweed/issues/44) reports a need
to trace a timing choice from an ID or originating change. The existing spec
history only selects archives that added or modified items.

## Interface

## Added

### new:decisions-cli
`decisions <module> [--id ID | --origin SLUG]` MUST display
project.Decisions results in plain text or ordered schema-1 array data with
exit 0. It MUST show text, linked IDs, origin, available provenance and
removal attribution, distinguishing active, unscoped and superseded choices.

### new:decisions-errors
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
