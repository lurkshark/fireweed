---
module: runner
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

### new:phase-outcome
Next MUST distinguish launch failure, nonzero exit, timeout, usage limit,
verification failure, accepted audit findings and success in invocation
order, including retries. Each outcome MUST identify change, run, phase,
selected alias, attempt, resulting claim state and next action.

### new:safe-outcome
An outcome MUST include transport, prompt bytes, available exit status,
repository-relative log when created and saved ref when present. It MUST
exclude prompt contents, environment values, raw streams and expanded
commands even when launch or log creation fails.

### new:run-outcomes
Run MUST retain each Next outcome in order including blocked and interrupted
work alongside the applied results. Next and Run MUST report the final
pending partition when available and count only changes applied by this
invocation, excluding preexisting archives.

### new:run-stop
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
