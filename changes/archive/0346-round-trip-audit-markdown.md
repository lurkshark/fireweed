---
module: contracts
phase: applied
run: 20261224T214016-57005179c34fa44015f3a8de
---

## Motivation

[Issue #36](https://github.com/lurkshark/fireweed/issues/36) reports
repeated P09 failures because a plausible finding lacked an explanation.
Playbooks and lifecycle checks need one Markdown grammar that distinguishes
a formatting omission from a pass.

## Interface

Expose ParseAudit and RenderAudit for an Audit section body. Represent
either a pass with checked IDs or ordered findings with ID, quote,
explanation, untestable flag and original line. Expose a typed
missing-explanation error carrying the complete ordered finding identities,
including flags and quotes.

## Added

### CON-020
ParseAudit MUST accept No findings and Checked IDs on separate lines in
either order and the archived one-line `No findings; checked …` form. It
MUST retain the ordered ID list, allowing an explicitly empty list for
changes without enforced IDs. It MUST reject invalid ID tokens and
combinations of a pass with findings.

### CON-021
ParseAudit MUST parse one or more findings of the form
`- ID: "exact clause" — explanation`, allowing `[untestable] ` before
the ID and a spaced em dash,
en dash or hyphen as separator. It MUST retain each trimmed original line
and distinguish a missing separator or explanation after a complete nonempty
quoted clause from other malformed input.

### CON-022
RenderAudit MUST emit a two-line pass or one line per finding with an em
dash using the parsed fields. Parsing rendered text MUST recover the same
IDs, quotes, flags and explanations in order. Rendering MUST reject
incomplete findings.

## Modified

## Removed

## Decisions

## Notes

Round-trip an ordinary pass, re-audit list, single and multiple findings,
and an untestable line. Include a quoted clause with embedded quotes, the
incomplete line `- CUE-014: "pronunciation entries when present"`,
blank explanations, unrelated malformed text
and a partial multi-finding submission. Keep semantic validation against the
projected spec in workflow.

`fireweed verify round-trip-audit-markdown` passed in the evals phase.
The module tests produced fail-first assertions for CON-020 on a two-line pass,
CON-021 on a complete finding and the typed missing-explanation error, and
CON-022 on rendering a pass and findings. The disposable
`packages/contracts/internal/primitives/audit.go` contains both stubs for
implementation to replace through the retained public facade.
## Audit

No findings; checked CON-020, CON-021, CON-022
## Provenance

- evals 2026-12-24T21:43:50.17229701Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=109 failing=19 passing=90
- audit 2026-12-24T21:44:06.713133857Z agent=codex fireweed=0.3.1 playbook=af82dfbbb21a41a13c693f48de95ff7540e3b1a20f18c8f6a1a65e0106b7dc96 tests=0 failing=0 passing=0
- impl 2026-12-24T22:08:00.127210598Z agent=codex fireweed=0.3.1 playbook=5f856d6bcab308b9ff1a8a7c03b9d2547744112aba81dd30dea8f61ec8062b03 tests=1703 failing=0 passing=1703

