---
module: contracts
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

### new:audit-pass
ParseAudit MUST accept No findings and Checked IDs on separate lines in
either order and the archived one-line `No findings; checked …` form. It
MUST retain the ordered ID list, allowing an explicitly empty list for
changes without enforced IDs. It MUST reject invalid ID tokens and
combinations of a pass with findings.

### new:audit-findings
ParseAudit MUST parse one or more findings of the form
`- ID: "exact clause" — explanation`, allowing `[untestable] ` before
the ID and a spaced em dash,
en dash or hyphen as separator. It MUST retain each trimmed original line
and distinguish a missing separator or explanation after a complete nonempty
quoted clause from other malformed input.

### new:audit-render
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
