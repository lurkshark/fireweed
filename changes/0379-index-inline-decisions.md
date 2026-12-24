---
module: project
---

## Motivation

[Issue #44](https://github.com/lurkshark/fireweed/issues/44) reports more
than 8,000 words of Decisions in one module. Authors need to find the
choices relevant to a requirement and see when a later change retired them
without editing the archive.

## Interface

Expose Decisions(root, module, id, origin) returning entries with text, IDs,
scope, origin, archive path, Provenance and removal attribution when
available. Use an optional leading @spec(ID,ID) marker in each inline
Decision, after any existing attribution. Keep SpecHistory and document
storage compatible.

## Added

### new:decision-lookup
Decisions MUST select entries by module and optional spec ID or originating
slug, returning shared choices once with all linked IDs. It MUST include
unscoped legacy entries separately on ID lookup without guessing their scope
and return U02 for unknown selectors.

### new:decision-origin
Decisions MUST use current inline entries as retained choices and archived
additions and Removed decisions for history. It MUST link an attributed
choice to its originating change and Provenance and identify superseded
entries and their retiring change separately. It MUST preserve unattributed
legacy text with unknown origin.

### new:decision-links
Check MUST reject malformed @spec markers and missing or foreign requirement
references in current Decisions or proposed additions with C07 naming the
document and reference. It MUST resolve proposed links against the change
projection, including local Added handles. It MUST allow historical
references to subsequently removed IDs in archived entries.

## Modified

## Removed

## Decisions

## Notes

Use a long fixture with shared choices, two identical texts from distinct
origins, an unattributed paragraph, bracketed legacy attribution and
slug-prefixed entries. Exercise quoting a single attributable entry for
removal under FLOW-045. Include a change with Decisions but no spec edits.
Preserve existing C19 thresholds and immutable archive bytes.
