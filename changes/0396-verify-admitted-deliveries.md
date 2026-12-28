---
module: workflow
---

## Motivation

A delegated worker that finishes within its deadline can still lose its work.
FinishInvocation runs verification under the time left on the invocation, so
a slow check is cut off, reported as a verification failure and charged. The
design gives each attempt a timeout, and Next checks finished work outside it.

## Interface

Use the existing FinishInvocation and Invocation interfaces. Deadline on the
invocation record is the last time to submit a result.

## Added

### new:admitted-verification
FinishInvocation MUST apply the invocation deadline when it admits a
submission. After admitting a success it MUST continue verification and the
phase transition past that deadline, passing the reserved timeout to Done.
It MUST NOT record a verification failure because the deadline passed.

## Modified

## Removed

## Decisions

- @spec(new:admitted-verification) The invocation deadline limits the host session. Verification keeps the hook timeouts that Done already applies, so an admitted result needs no second deadline.

## Notes

Reproduced with the CLI using `timeout: 6s` and an eval hook that takes four
seconds. A completion submitted after three seconds stopped with C11 and
spent an attempt. `fireweed verify` passed on the same checkout.

Submit before a short deadline with a hook that finishes after it. Expect a
single advance, and an exact redelivery that returns the recorded result.
While the hook runs past the deadline, Invocation should report completing
and refuse a second reservation. A hook that exceeds the reserved timeout
still fails verification. Cancelling the caller's context still stops it.

FLOW-177 and FLOW-179 stay as they are. A result submitted after the deadline
is refused before any hook runs. Release, abandonment and changed inputs
still prevent publication.

The deadline is applied in `finishInvocation` in
`internal/lifecycle/finish_invocation.go` and again in `checkPublication` in
`internal/lifecycle/invocation_completion.go`. Keep the approved playbook
check in `checkPublication`.
