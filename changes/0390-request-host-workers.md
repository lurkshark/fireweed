---
module: runner
---

## Motivation

[Issue #47](https://github.com/lurkshark/fireweed/issues/47) needs a fresh worker for each attempt with enough context to act
without inheriting a coordinator conversation or invoking a second CLI.

## Interface

Expose RequestHost for a change held by Start, using resolve-host-delegation
and bind-delegated-invocations. Return a coordinator envelope and a
private, local UTF-8 payload reference. Include the invocation ID, run,
change, phase, role, attempt, workspace, alias, required settings, context
mode, prompt bytes, expiry and permitted operations in the envelope.

## Added

### new:host-capabilities
RequestHost MUST require explicit host support for fresh history,
workspace confinement, cancellation and required model and effort before
delivering a worker prompt. It MUST refuse disabled delegation, missing
guarantees or unsupported execution policies with a named remedy and no
dispatch. It MUST distinguish host declarations from checked facts.

### new:host-worker-input
A worker payload MUST contain the approved evals or impl context and
permitted zones for the held checkout, respecting context mode, findings,
retry evidence and prompt budget. RequestHost MUST supply the full payload
without putting it in argv or environment. An over-budget prompt MUST stop
before dispatch without truncation.

### new:host-reconnect
RequestHost MUST recover the same live request and original bytes after
restart without launching a worker. It MUST refuse changed protected
inputs or damaged payloads without refreshing the deadline. It MUST refuse to
redeliver a cancelled or settled payload without disturbing worker edits.

## Modified

## Removed

## Decisions

## Notes

Use a fake host and a 2 MiB multiline prompt including quotes and Unicode.
Read only the role payload into a fresh session. Check that host policy
comes from the approved snapshot and require base approval as in RUN-012.
No host override of an unapproved change is part of this milestone. Keep control IDs and
completion authority with the coordinator. Demonstrate unavailable effort
and a host that offers instructions but cannot enforce confinement.
For this milestone refuse hosted workers requiring agent.wrap or an
explicit build environment or cache the host path cannot enforce. Hooks
and the command auditor still use their approved policy. Exclude drills,
challenge review and pending correction/replay from host dispatch. Stop
at owner review and direct those cases to the existing supported path.
Unselected Next and Run must not invoke a worker over a live handoff.
