---
module: workflow
---

## Motivation

[Issue #38](https://github.com/lurkshark/fireweed/issues/38) reports three
incorrect frozen expectations found during implementation. In one, adding
source and reel frame counts across sample rates gave an end frame beyond
EOF. An implementation worker needs to report evidence without changing the
tests.

## Interface

Expose a Challenge record and a read operation for a saved challenge,
including the attempt ref and OID. Accept a structured challenge in impl
Notes and return its pending review identity through Done and Status. Build
on recover-blocked-attempts. Use string fields id, path, assertion,
expected, observed and reproduction. A pending challenge is compatible
only with review, never with ordinary recovery.

## Added

### new:challenge-input
For a held spec or fix implementation with a passed audit, Done MUST
recognize a fenced JSON object labelled fireweed-challenge in Notes naming
an enforced change ID, eval path, assertion, expected and observed values
and reproduction evidence. It MUST reject missing fields, unknown
obligations or paths outside the target eval zone with P01 and retain normal
approval and zone checks.

### new:challenge-save
On a valid challenge Done MUST save the full implementation under FLOW-064,
restore the phase base and release the claim with a P06 review block. It
MUST commit the dispute identity and attempt reference without copying
implementation evidence into ordinary audit inputs. It MUST preserve the
original run, approved obligations, audit and Provenance.

### new:challenge-pending
Status and saved challenge lookup MUST expose the pending review and
identify its saved attempt. Ordinary recovery and phase advancement MUST
refuse to bypass pending review with P06. Lookup MUST distinguish missing or
mismatched evidence with P01.

## Modified

## Removed

## Decisions

## Notes

Use a committed audit and a dirty but permitted implementation, including
new and deleted files. Compare the saved evidence and clean checkout to
their expected contents. Try an edited frozen test as well as an invented
approval in Notes. Preserve ordinary FLOW-137 blocks and the separate
passing eval_fix path. Do not let restored Notes resubmit a resolved
challenge.
