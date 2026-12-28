---
audit_rounds: 1
module: app
phase: applied
run: 20261228T124900-2e908391e722cc713e95c52e
---

## Motivation

[Issue #47](https://github.com/lurkshark/fireweed/issues/47) needs a scriptable handoff loop across short-lived CLI processes,
including a safe way to recover the result of a lost reply.

## Interface

Add delegate request <change>, status <change>, complete <id>, cancel <id>
and audit <change>, each under delegate with optional --json. Consume one
JSON object from stdin for request and complete. Use the public runner
operations from delegate-restricted-audits and the existing schema-1 envelope.

## Added

### APP-195
delegate request MUST accept host capabilities for a held change and
return the envelope and local payload path without printing prompt bytes
as content. delegate status MUST recover the current ID, phase, remaining
allowance and next action without dispatch or mutation, including after
a lost final response.

### APP-196
delegate complete MUST correlate the reported session and outcome with
the supplied ID, accepting verdict text only for host audit. delegate
audit MUST run one command audit only when selected. delegate cancel
MUST invalidate the named delivery, or resolve its interrupted completion,
and explain what work remains.

### APP-197
Success and clean stops MUST return schema-1 object data, and matching plain
output, distinguishing reported session facts from verified outcomes and
including claim, attempts, warnings and next action. Failures MUST have null
JSON data and safe diagnostics directing the caller to delegate status. Exit
codes MUST be 0 for success, 1 for failed checks or dispatch, 2 for invalid
input or configuration and 3 for a clean time or usage stop.

## Modified

## Removed

## Decisions

The stdin objects use flat snake-case fields. Request uses
`fresh_history`, `cancellation`, `models`, `efforts`, `workspace_confined`,
`tools_disabled`, `filesystem_disabled` and optional `stopped_invocation_id`.
Complete uses `session`, `role`, `model`, `effort`, `outcome` and optional `audit`
for Audit Markdown.

## Notes

Use the guide-host-coordinators example and a fake host. Capabilities
include fresh history, tool denial, cancellation, available models and
efforts, reported checkout confinement, plus confirmation of prior
termination when replacing a stopped session. Completion carries session, model,
effort, outcome and optional Audit. Never read prompt or verdict from
argv. Reject extra fields, conflicting repeated submissions and raw
provider output. Return the saved result on exact redelivery.

Drive evals, findings, correction, re-audit and impl through separate CLI
calls. Cover the command-audit variant, then a late verdict from another
worktree, a failed hook, usage stop, interrupted completion and a missing
capability. Inspect committed history and old archive readability. Confirm
that delegate status after a failed complete gives the remaining attempts and
next action. Confirm no duplicate verification and no implicit next, drill, doctor, release,
push or claim acquisition. Keep recovery for terminal status available by
slug from the original worktree.

The CLI evals use separate executable invocations and a fixture host with a
role payload over 2 MiB, counted hooks and a local Git remote. CLI dispatch,
input validation and rendering can be implemented in
`packages/app/internal/entry/entry.go` and a new file in that directory.
Both are in the implementation zone. The public app interface already
provides the executable entry point.

Fail-first `go test ./packages/app/evals -run 'Test_APP_(195|196|197)' -count=1`
builds and launches the product, then fails for all three IDs because the CLI
returns U01 for the unrecognized delegate command. The fixture's hosted and
command audit paths, interrupted index settlement, and stop and retry
sequence were also exercised directly through the existing public runner API.
Controller verification accepted all six fail-first cases for APP-195 through
APP-197. The other 549 app cases passed. B02 and B03 remained warnings.
## Provenance

- evals 2026-12-28T13:09:47.716810188Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=555 failing=6 passing=549
- audit 2026-12-28T13:10:28.559560676Z agent=codex fireweed=0.3.1 playbook=af82dfbbb21a41a13c693f48de95ff7540e3b1a20f18c8f6a1a65e0106b7dc96 tests=0 failing=0 passing=0
- evals 2026-12-28T13:40:49.790796106Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=556 failing=7 passing=549
- audit 2026-12-28T13:41:20.038741127Z agent=codex fireweed=0.3.1 playbook=af82dfbbb21a41a13c693f48de95ff7540e3b1a20f18c8f6a1a65e0106b7dc96 tests=0 failing=0 passing=0
- impl 2026-12-28T14:03:20.366431924Z agent=codex fireweed=0.3.1 playbook=5f856d6bcab308b9ff1a8a7c03b9d2547744112aba81dd30dea8f61ec8062b03 tests=556 failing=0 passing=556

## Audit

No findings; checked APP-195, APP-196, APP-197
