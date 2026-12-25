---
module: runner
phase: applied
run: 20261225T064307-795954ebb901bf83c7cc0901
---

## Motivation

[Issue #40](https://github.com/lurkshark/fireweed/issues/40) reports
indistinguishable launcher and process failures. Run loses the failing Next
result, and a queue with no eligible work looks drained. Callers need safe
facts even when no log was written.

## Interface

Extend NextResult and RunResult with ordered phase outcomes and a queue
summary. Include the stopped step alongside earlier successes, without
adding failures to Applied. Use the project profile, AgentResult and
workflow.QueueSummary. Keep raw captured streams separate.

## Added

### RUN-085
Next MUST distinguish launch failure, nonzero exit, timeout, usage limit,
verification failure, accepted audit findings and success in invocation
order, including retries. Each outcome MUST identify change, run, phase,
selected alias, attempt, resulting claim state and next action.

### RUN-086
An outcome MUST include transport, prompt bytes, available exit status,
repository-relative log when created and saved ref when present. It MUST
exclude prompt contents, environment values, raw streams and expanded
commands even when launch or log creation fails.

### RUN-087
Run MUST retain each Next outcome in order including blocked and interrupted
work alongside the applied results. Next and Run MUST report the final
pending partition when available and count only changes applied by this
invocation, excluding preexisting archives.

### RUN-088
Run MUST distinguish completion, a Max stop with work left, exhaustion with
blockers, held failure and time or usage stops. Reporting MUST preserve the
original cause, claim and applied results when queue inspection fails,
marking counts unavailable.

## Modified

## Removed

## Decisions

## Notes

Exercise pre-log failure, oversized inline launch, a fake Node-style nonzero
exit with sensitive stderr, usage wait and timeout, verification exhaustion
followed by independent progress and accepted findings returning to evals.
Check Next.Empty’s existing no-eligible semantics separately from the
partition. Retain RUN-014 through RUN-026 and combined failure precedence.

The targeted evals compiled and failed on the missing outcomes, stop
classifications and queue summaries. The controller's full evals verification
passed with fail-first evidence for RUN-085 through RUN-088. All 249 other
reported cases passed.

The implementation-writable paths are `packages/runner/internal/invoke/agent.go`
for invocation status and log availability, `packages/runner/internal/next/`
for phase outcomes and the Next queue summary, and
`packages/runner/internal/run/run.go` for Run aggregation and stop reporting.
## Audit

No findings; checked RUN-085, RUN-086, RUN-087, RUN-088
## Provenance

- evals 2026-12-25T07:01:49.497693305Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=263 failing=14 passing=249
- audit 2026-12-25T07:02:10.347263106Z agent=codex fireweed=0.3.1 playbook=5fb8f9f7ea35163f3d00e4c9bbb023f8590c203523f3202a154d6722a37edd35 tests=0 failing=0 passing=0
- impl 2026-12-25T07:48:41.100817654Z agent=codex fireweed=0.3.1 playbook=5f856d6bcab308b9ff1a8a7c03b9d2547744112aba81dd30dea8f61ec8062b03 tests=707 failing=0 passing=707

