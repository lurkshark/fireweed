---
module: workflow
phase: applied
run: 20261228T225823-ffd3f0669d8eef8a0ace1992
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

### FLOW-185
FinishInvocation MUST apply the invocation deadline when it admits a
submission. After admitting a success it MUST continue verification and the
phase transition past that deadline, passing the reserved timeout to Done.
It MUST NOT record a verification failure because the deadline passed.

## Modified

## Removed

## Decisions

- @spec(FLOW-185) The invocation deadline limits the host session. Verification keeps the hook timeouts that Done already applies, so an admitted result needs no second deadline.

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

The FLOW-185 eval holds the alpha hook open across the submission deadline.
On the baseline it reproduces C11 (`context deadline exceeded`), a recorded
`verification_failed` outcome, and acceptance of a competing reservation.
The reserved hook timeout, caller cancellation, and late-delivery refusal
checks pass on the baseline.
## Audit

No findings; checked FLOW-185
## Provenance

- evals 2026-12-28T23:05:04.144072285Z agent=codex fireweed=0.3.1 playbook=8166530e0229b7590dd653f9fa89410297de4d1dc86a99a4be123a7c6c8208a6 tests=427 failing=1 passing=426
- audit 2026-12-28T23:05:21.000881539Z agent=codex fireweed=0.3.1 playbook=d07165ee60a1dfc33c7fb7539847425d0d782bf03907a858ad0efd72bb5ac5e3 tests=0 failing=0 passing=0
- impl 2026-12-28T23:30:19.635480481Z agent=codex fireweed=0.3.1 playbook=207a5c2f00b27912675d61410b96197c1266336521f13d85cf071b47c901ffad tests=1403 failing=0 passing=1403

