---
module: app
phase: applied
run: 20261229T005725-dd0f34b93607dc071eadae9e
---

## Motivation

When a delegated step stops, the coordinator cannot tell what to fix. The
runner returns a specific cause and remedy, but the CLI replaces them with
"Could not settle the delivery" or "Check the held phase, approved inputs and
host capabilities". With no attempts left, delegate status names itself as
the next command.

## Interface

Keep the delegate arguments, schema-1 envelope and exit codes. Add the cause
to failure diagnostics and to delegate status data and plain output.

## Added

### APP-198
When a delegate operation fails, its diagnostic MUST give the reported cause
and identify the affected path, spec ID or setting when there is one. It MUST
include any remedy the operation supplies. It MUST exclude prompt content,
verdict text, and captured agent or hook output.

### APP-199
When the latest settled attempt failed verification, delegate status MUST
report its cause in the data and plain output until another invocation is
reserved. The content limits for delegate failure diagnostics MUST apply.

### APP-200
When a held phase has no attempts left and no unsettled invocation, delegate
status and cancel MUST name the delegate request or audit command that saves
and blocks the change. They MUST say that it starts no work and keep any
required stop report.

## Modified

## Removed

## Decisions

## Notes

Implement this after block-final-host-failure, which blocks on a final failed
verification. The spent allowance case then covers a last attempt lost to a
host failure or cancellation, and an audit return with no evals attempts left.

Causes the CLI hid when run against the merged feature.

- A worker edited a disposable file during evals. The cause was
  `evals phase cannot edit packages/alpha/internal/value (disposable)`. The
  CLI gave Z01 and "Could not settle the delivery", while status kept
  naming the same completion.
- `agent.wrap` or `build.env` was configured. The cause named the setting and
  said to use Next.
- A cancelled worker had committed. The cause was that HEAD had changed and
  the held base needed to be restored.
- An impl check failed. The cause named the failing case and its spec ID.

`delegateOperationFailure` and `delegateOutcomeMessage` in
`internal/entry/delegate.go` choose the generic text. `delegateWarnings` drops
the failure that CompleteHost and HostStatus already include in Diagnostics.
`setNextCommand` picks status when no attempts remain.

Printing the whole error is unsafe. A boundary hook error includes captured
stderr, and a malformed audit error quotes a line of the verdict. Give the
code and explain the kind of problem in those cases. The existing delegate
fixture already plants private prompt, verdict and hook output markers.

Failed operations keep null JSON data and point to delegate status under
APP-197. Cover JSON and plain output for a zone refusal, an unsupported
setting, a failed check and a malformed verdict. For a spent allowance, run
the named command and confirm that it blocks without dispatching.
## Provenance

- evals 2026-12-29T01:09:46.653050629Z agent=codex fireweed=0.3.1 playbook=8166530e0229b7590dd653f9fa89410297de4d1dc86a99a4be123a7c6c8208a6 tests=570 failing=14 passing=556
- audit 2026-12-29T01:10:05.243967309Z agent=codex fireweed=0.3.1 playbook=d07165ee60a1dfc33c7fb7539847425d0d782bf03907a858ad0efd72bb5ac5e3 tests=0 failing=0 passing=0
- impl 2026-12-29T01:23:38.533572936Z agent=codex fireweed=0.3.1 playbook=207a5c2f00b27912675d61410b96197c1266336521f13d85cf071b47c901ffad tests=570 failing=0 passing=570

## Audit

No findings; checked APP-198, APP-199, APP-200
