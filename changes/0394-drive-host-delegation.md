---
module: app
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

### new:delegate-request
delegate request MUST accept host capabilities for a held change and
return the envelope and local payload path without printing prompt bytes
as content. delegate status MUST recover the current ID, phase, remaining
allowance and next action without dispatch or mutation, including after
a lost final response.

### new:delegate-delivery
delegate complete MUST correlate the reported session and outcome with
the supplied ID, accepting verdict text only for host audit. delegate
audit MUST run one command audit only when selected. delegate cancel
MUST invalidate the named delivery, or resolve its interrupted completion,
and explain what work remains.

### new:delegate-output
Success and clean stops MUST return schema-1 object data, and matching plain
output, distinguishing reported session facts from verified outcomes and
including claim, attempts, warnings and next action. Failures MUST have null
JSON data and safe diagnostics directing the caller to delegate status. Exit
codes MUST be 0 for success, 1 for failed checks or dispatch, 2 for invalid
input or configuration and 3 for a clean time or usage stop.

## Modified

## Removed

## Decisions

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
