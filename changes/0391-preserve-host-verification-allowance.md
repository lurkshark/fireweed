---
module: workflow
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

### new:unchanged-evals
During evals for spec and fix changes, Verify MUST reject with E01 a failed
case referencing an unchanged enforced spec even when all required
fail-first evidence is present. Unchanged excludes Added, Modified and
fixes IDs. Review and quarantine tags are exempt from this check.

### new:host-usage-allowance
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
