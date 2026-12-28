---
module: assets
---

## Motivation

A coordinator cannot build its first request from the delegate guide. The
guide describes the JSON objects without giving a field name or an accepted
outcome, while the CLI rejects anything except the documented fields.

## Interface

Extend CommandHelp for delegate. Keep the coordinator loop, audit example and
recovery guidance.

## Added

### new:delegate-json-examples
CommandHelp for delegate MUST show complete JSON objects for a request, a
worker completion and a successful audit completion. Together they MUST use
the exact fields fresh_history, cancellation, models, efforts,
workspace_confined, tools_disabled, filesystem_disabled,
stopped_invocation_id, session, role, model, effort, outcome and audit.

### new:delegate-json-rules
The guide MUST state which fields are required and when to send
stopped_invocation_id and audit. It MUST list the accepted roles worker and
audit, and the outcomes success, launch_failure, exit_failure, canceled,
timeout and usage_limit. It MUST say that other fields are rejected.

### new:delegate-limits
The guide MUST tell coordinators to submit a completion before the invocation
deadline and explain that verification can continue after it. It MUST explain
that a failed verification on the last attempt saves the work and blocks the
change, and that the owner uses recover to resume it.

## Modified

## Removed

## Decisions

## Notes

The deadline and last attempt guidance describes verify-admitted-deliveries
and block-final-host-failure.

These objects match the fields read in
`packages/app/internal/entry/delegate.go`. Use them as the basis for the
examples.

    {"fresh_history": true, "cancellation": true, "models": ["example"],
     "efforts": ["high"], "workspace_confined": false,
     "tools_disabled": true, "filesystem_disabled": true,
     "stopped_invocation_id": "<id>"}

    {"session": "session-1", "role": "worker", "model": "example",
     "effort": "high", "outcome": "success"}

    {"session": "session-2", "role": "audit", "model": "example",
     "effort": "high", "outcome": "success",
     "audit": "## Audit\n\nNo findings\nChecked IDs: LED-001, LED-002\n"}

- Every hosted session needs true fresh_history. Workers also need true
  cancellation under RUN-101. The tool-free hosted audit requires true
  tools_disabled and filesystem_disabled. Describe those requirements for
  that delivery policy. Omitted capabilities count as unavailable.
- Send models and efforts when `agent.host` requires a selection.
- Send stopped_invocation_id only after confirming that the old session has
  stopped. Leave it out of a first request.
- A completion always needs session, role, model, effort and outcome. Send
  audit only for a successful hosted audit.
- The host outcome is spelled canceled. The invocation status is spelled
  cancelled.

Parse the examples as JSON in the evals. Before finishing, pass each example
to the built CLI to confirm that it accepts the fields.
