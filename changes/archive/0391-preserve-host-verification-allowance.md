---
module: workflow
phase: applied
run: 20261228T081733-a1b372fc57c4b2fe6bd62d32
---

## Motivation

The host settlement work exposed two ways a coordinator can lose a retry.
A failing baseline can incorrectly advance evals to audit when a new case
also fails. A usage stop can exhaust the last reservation before the
worker gets to verification. The owner requires baseline failures to stop
advancement and the design's usage limit rule to apply to delegated work.

## Interface

Use the existing Verify and FinishInvocation interfaces. A host reports
a usage stop with Succeeded false and Termination set to "usage_limit".

## Added

### FLOW-183
During evals for spec and fix changes, Verify MUST reject with E01 a failed
case referencing an unchanged enforced spec even when all required
fail-first evidence is present. Unchanged excludes Added, Modified and
fixes IDs. Review and quarantine tags are exempt from this check.

### FLOW-184
When FinishInvocation accepts a host usage stop before verification it
MUST settle the ID as a host failure and restore that reservation's
allowance exactly once. Invocation and the next reservation MUST reflect
the restored allowance across restart without restoring previously spent
attempts. A retry MUST use a fresh ID.

## Modified

## Removed

## Decisions

## Notes

Exercise a failing baseline alongside a valid fail-first case and correct
only the baseline before retrying. Check a usage stop on the last attempt,
duplicate submission and subsequent reservation. Keep ordinary failures
and verification failures charged. The runner will map its usage outcome
to the Termination value above in settle-host-worker-results.

- FLOW-183 fails first for both spec and fix changes. Verify returns no
  error with a failing unchanged enforced case alongside valid fail-first
  evidence. Correcting only the baseline lets Done advance to audit with
  the change cases and the review and quarantine cases still failing.
- FLOW-184 fails first after an ordinary host failure and a verification
  failure spend two attempts. The last reservation settles the usage stop
  as a host failure without running hooks, but a fresh process reports zero
  attempts remaining after duplicate delivery and refuses the retry.
- The implementation can be updated in the disposable workflow files
  `internal/lifecycle/verify.go` and `internal/lifecycle/finish_invocation.go`.
## Audit

No findings; checked FLOW-183, FLOW-184
## Provenance

- evals 2026-12-28T08:28:31.318342265Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=423 failing=4 passing=419
- audit 2026-12-28T08:28:52.756334918Z agent=codex fireweed=0.3.1 playbook=af82dfbbb21a41a13c693f48de95ff7540e3b1a20f18c8f6a1a65e0106b7dc96 tests=0 failing=0 passing=0
- impl 2026-12-28T09:38:32.995102851Z agent=codex fireweed=0.3.1 playbook=5f856d6bcab308b9ff1a8a7c03b9d2547744112aba81dd30dea8f61ec8062b03 tests=1321 failing=0 passing=1321

