---
audit_rounds: 1
module: runner
phase: applied
run: 20261228T002905-c98b71d7784a8d510dbf03e4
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

### RUN-100
RequestHost MUST reject a change absent from both the local and shared base
with P01, satisfying IsApprovalRequired, before reserving an invocation or
creating a payload. It MUST likewise refuse challenge review and pending
corrections or replays with P01 naming the supported path.

### RUN-101
RequestHost MUST require explicit host support for fresh history,
cancellation and any required model and effort before delivering a worker
prompt. It MUST refuse disabled delegation, missing required support or
unsupported execution policies with a named remedy and no dispatch. It MUST
report host declarations, including whether workers are confined to the
workspace, separately from checked facts.

### RUN-102
A worker payload MUST contain the approved evals or impl context and
permitted zones for the held checkout, respecting context mode, findings,
retry evidence and prompt budget. RequestHost MUST supply the full payload
without putting it in argv or environment. An over-budget prompt MUST stop
before dispatch without truncation.

### RUN-103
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

The eval interface accepts an exact invocation ID for reconnect and a
preceding settled invocation ID for retry evidence. The latter lets the
coordinator refer to recorded verification output without supplying prompt text.
The replaceable RequestHost stub is in `packages/runner/internal/next/host.go`.
The unselected execution check belongs in the existing Next path used by Run.

Controller Verify passed the evals step with 330 passing cases and 17
expected fail-first cases covering RUN-100 through RUN-103. It reported
the existing B02 warning for RUN-093, which has 17 cases against a limit of 15.
## Audit

No findings; checked RUN-100, RUN-101, RUN-102, RUN-103
## Provenance

- evals 2026-12-28T00:53:05.926709564Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=347 failing=17 passing=330
- audit 2026-12-28T00:53:39.419699312Z agent=codex fireweed=0.3.1 playbook=af82dfbbb21a41a13c693f48de95ff7540e3b1a20f18c8f6a1a65e0106b7dc96 tests=0 failing=0 passing=0
- evals 2026-12-28T01:11:24.484392689Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=347 failing=17 passing=330
- audit 2026-12-28T01:11:45.299907446Z agent=codex fireweed=0.3.1 playbook=af82dfbbb21a41a13c693f48de95ff7540e3b1a20f18c8f6a1a65e0106b7dc96 tests=0 failing=0 passing=0
- impl 2026-12-28T02:11:27.350476718Z agent=codex fireweed=0.3.1 playbook=5f856d6bcab308b9ff1a8a7c03b9d2547744112aba81dd30dea8f61ec8062b03 tests=898 failing=0 passing=898

