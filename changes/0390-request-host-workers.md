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

### new:host-approval
RequestHost MUST reject a change absent from both the local and shared base
with P01, satisfying IsApprovalRequired, before reserving an invocation or
creating a payload. It MUST likewise refuse challenge review and pending
corrections or replays with P01 naming the supported path.

### new:host-capabilities
RequestHost MUST require explicit host support for fresh history,
cancellation and any required model and effort before delivering a worker
prompt. It MUST refuse disabled delegation, missing required support or
unsupported execution policies with a named remedy and no dispatch. It MUST
report host declarations, including whether workers are confined to the
workspace, separately from checked facts.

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
comes from the approved snapshot. Start only warns about an unapproved
change, so commit one on a feature branch, start it and check that the
request is refused. No host override of an unapproved change is part of this
milestone. Keep control IDs and completion authority with the coordinator.
Demonstrate unavailable effort. Accept a worker host that cannot enforce
confinement and report that. Subagents sharing a cloud container often
cannot, and the design leaves worker sandboxing to the user, with zone checks
as the enforcement. Restricted audit input is a separate, enforced
requirement in delegate-restricted-audits.
For this milestone refuse hosted workers requiring agent.wrap or an
explicit build environment or cache the host path cannot enforce. Hooks
and the command auditor still use their approved policy. Drills have no
host request. Stop at owner review.
Unselected Next and Run must not invoke a worker over a live handoff.
