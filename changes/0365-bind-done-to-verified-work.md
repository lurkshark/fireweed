---
module: workflow
already_satisfied: ["new:one-done-pass"]
---

## Motivation

[Issue #43](https://github.com/lurkshark/fireweed/issues/43) reports
redundant full checks in the manual flow. Done already verifies before
committing, but a second zone check alone can admit different bytes on a
permitted path. The commit must cover only the work that passed.

## Interface

## Added

### new:one-done-pass
For unchanged work Done MUST run the complete applicable verification
exactly once per call, including after a prior quick or full Verify. A
failed check MUST leave no phase commit and a corrected submission MUST
receive fresh full verification.

### new:verified-inputs
If an otherwise allowed input is added, deleted or changed after full
verification starts but before the commit snapshot, Done MUST refuse unverified
work with P03 and identify the changed path. It MUST retain the claim and
edits for correction without advancing the phase. Controller-generated
reports and prescribed transition edits MUST NOT invalidate verification.

## Modified

## Removed

## Decisions

## Notes

Use a counting hook with its counter outside the checkout and synchronized
edits after the hook has read its inputs. Cover permitted eval edits during
evals, modified production files during impl, a new untracked path, a
deletion and a concurrent change. Keep Z01 precedence for forbidden edits
and the claim/base checks. Assert warnings, reports, coverage, attempt
results and Provenance. Use the existing combined operation with no
verification cache.
