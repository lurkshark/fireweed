---
module: project
phase: applied
run: 20261227T051156-3f4bed176444d87852d6248a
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

### PRJ-100
Decisions MUST select entries by module and optional spec ID or originating
slug, returning shared choices once with all linked IDs. It MUST include
unscoped legacy entries separately on ID lookup without guessing their scope
and return U02 for unknown selectors.

### PRJ-101
Decisions MUST use current inline entries as retained choices and archived
additions and Removed decisions for history. It MUST link an attributed
choice to its originating change and Provenance and identify superseded
entries and their retiring change separately. It MUST preserve unattributed
legacy text with unknown origin.

### PRJ-102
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

Fireweed verify recorded fail-first cases for PRJ-100, PRJ-101 and PRJ-102.
The existing project evals pass. The retirement fixture records FLOW-045's
attributed quote and the resulting current Decisions and archived sections.
Replace the lookup stub in `packages/project/internal/history/decisions.go`
and integrate marker validation in `packages/project/internal/queue/validate.go`
during implementation.
## Provenance

- evals 2026-12-27T05:17:14.007361242Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=415 failing=19 passing=396
- audit 2026-12-27T05:17:25.423230223Z agent=codex fireweed=0.3.1 playbook=5fb8f9f7ea35163f3d00e4c9bbb023f8590c203523f3202a154d6722a37edd35 tests=0 failing=0 passing=0
- impl 2026-12-27T05:44:06.286511632Z agent=codex fireweed=0.3.1 playbook=5f856d6bcab308b9ff1a8a7c03b9d2547744112aba81dd30dea8f61ec8062b03 tests=1813 failing=0 passing=1813

## Audit

No findings; checked PRJ-100, PRJ-101, PRJ-102
