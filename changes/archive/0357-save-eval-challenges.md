---
audit_rounds: 1
module: workflow
phase: applied
run: 20261225T092948-cca28616675644a2b7767f42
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

### FLOW-159
For a held spec or fix implementation with a passed audit, Done MUST
recognize a fenced JSON object labelled fireweed-challenge in Notes naming
an enforced change ID, eval path, assertion, expected and observed values
and reproduction evidence. It MUST reject missing fields, unknown
obligations or paths outside the target eval zone with P01 and retain normal
approval and zone checks.

### FLOW-160
On a valid challenge Done MUST save the full implementation under FLOW-064,
restore the phase base and release the claim with a P06 review block. It
MUST commit the dispute identity and attempt reference without copying
implementation evidence into ordinary audit inputs. It MUST preserve the
original run, approved obligations, audit and Provenance.

### FLOW-161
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

The evals use `SavedChallenge(root, change)` and `PendingChallenge` on
`Result` and `StatusEntry`. The fixture submits a repository-relative eval
path. The replay fixture clears the pending state in a fixture commit to
exercise restoration before the review transition exists.

Focused fail-first checks found that Done advances past malformed challenges
and returns E01 without a saved review for a valid challenge. The lookup
stub does not yet return P01 for an ordinary blocked attempt. The existing
worker-block, saved-attempt and eval_fix checks passed. Controller Verify
accepted fail-first evidence for all three IDs with 281 passing cases and
17 expected failures.

Implement submission validation and saving in the writable lifecycle files
`challenge.go`, `transition.go` and `attempt.go`. The lookup stub is in
`challenge.go`. Pending-review reporting, admission and Notes restoration
can use `status.go`, `claim.go`, `recover.go` and `attempt.go` in the same
directory.
## Audit

No findings; checked FLOW-159, FLOW-160, FLOW-161
## Provenance

- evals 2026-12-25T09:42:36.495450365Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=298 failing=17 passing=281
- audit 2026-12-25T09:42:55.016086754Z agent=codex fireweed=0.3.1 playbook=5fb8f9f7ea35163f3d00e4c9bbb023f8590c203523f3202a154d6722a37edd35 tests=0 failing=0 passing=0
- evals 2026-12-25T09:49:00.439976031Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=298 failing=17 passing=281
- audit 2026-12-25T09:49:17.242466297Z agent=codex fireweed=0.3.1 playbook=5fb8f9f7ea35163f3d00e4c9bbb023f8590c203523f3202a154d6722a37edd35 tests=0 failing=0 passing=0
- impl 2026-12-25T10:33:44.363593054Z agent=codex fireweed=0.3.1 playbook=5f856d6bcab308b9ff1a8a7c03b9d2547744112aba81dd30dea8f61ec8062b03 tests=1029 failing=0 passing=1029

