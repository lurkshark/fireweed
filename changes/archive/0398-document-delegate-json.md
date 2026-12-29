---
module: assets
phase: applied
run: 20261229T002217-4fc75956f1aa93cb80ee708d
---

## Motivation

A coordinator cannot build its first request from the delegate guide. The
guide describes the JSON objects without giving a field name or an accepted
outcome, while the CLI rejects anything except the documented fields.

## Interface

Extend CommandHelp for delegate. Keep the coordinator loop, audit example and
recovery guidance.

## Added

### AST-103
CommandHelp for delegate MUST show complete JSON objects for a request, a
worker completion and a successful audit completion. Together they MUST use
the exact fields fresh_history, cancellation, models, efforts,
workspace_confined, tools_disabled, filesystem_disabled,
stopped_invocation_id, session, role, model, effort, outcome and audit.

### AST-104
The guide MUST state which fields are required and when to send
stopped_invocation_id and audit. It MUST list the accepted roles worker and
audit, and the outcomes success, launch_failure, exit_failure, canceled,
timeout and usage_limit. It MUST say that other fields are rejected.

### AST-105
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

In the evals phase, the focused delegate test run passed AST-098 through
AST-100 and failed AST-103 through AST-105 against the current help page.
A fresh CLI build accepted the request and both completion objects above at
input validation and reached project discovery in an empty directory. Adding
an unknown field to each object produced U01.

`fireweed verify document-delegate-json` stopped at the existing AST-053
TypeScript recipe baseline failure. A direct run reproduced Node reporting
`EPERM` for `spawnSync` in the fixture.
## Provenance

- evals 2026-12-29T00:26:36.760727265Z agent=codex fireweed=0.3.1 playbook=8166530e0229b7590dd653f9fa89410297de4d1dc86a99a4be123a7c6c8208a6 tests=213 failing=3 passing=210
- audit 2026-12-29T00:26:53.24631628Z agent=codex fireweed=0.3.1 playbook=d07165ee60a1dfc33c7fb7539847425d0d782bf03907a858ad0efd72bb5ac5e3 tests=0 failing=0 passing=0
- impl 2026-12-29T00:57:13.905651718Z agent=codex fireweed=0.3.1 playbook=207a5c2f00b27912675d61410b96197c1266336521f13d85cf071b47c901ffad tests=2258 failing=0 passing=2258

## Audit

No findings; checked AST-103, AST-104, AST-105
