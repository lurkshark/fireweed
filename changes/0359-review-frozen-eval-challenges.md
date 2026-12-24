---
module: runner
---

## Motivation

[Issue #38](https://github.com/lurkshark/fireweed/issues/38) requires an
independent assessment of a disputed assertion while keeping the normal
auditor isolated. Cue had to orchestrate that distinction manually.

## Interface

Expose ReviewChallenge(ctx, request) taking root, change and Bin, returning
the recorded disposition, resulting state and retained attempt reference.
Use the workflow challenge operations and project alias resolution. Extend
Next to drive approved correction and replay.

## Added

### new:challenge-reviewer
ReviewChallenge MUST select only the approved challenge.reviewer alias from
agent.commands and refuse a missing reviewer or the implementation worker’s
alias or identical command with C01 before launch. It MUST use a fresh
review workspace containing the disputed evidence, change, projected spec
and relevant test, isolated from the held checkout and its Git history.

### new:review-response
ReviewChallenge MUST accept only a successful bounded reviewer response for
the pending attempt and ID with a nonempty rationale and one verdict of
implementation, eval or spec. It MUST submit that decision to workflow
without importing reviewer file edits. A failed, interrupted or invalid
response MUST leave the unresolved block and evidence retryable.

### new:drive-correction
Next MUST tell a correction worker the reviewed scope and rationale and use
an independent restricted audit invocation before requesting replay. It MUST
reject reuse of the implementation worker as correction auditor. It MUST
resume pending replay before invoking implementation and stop on replay
conflicts with the saved ref and recovery action.

## Modified

## Removed

## Decisions

## Notes

Use fake commands, including duplicate aliases and a malformed or stale
reply. Check timeout, wrapper, transport and log handling. Ensure normal
audit inputs contain no implementation attempt, reviewer workspace or
reproduction payload. Exercise a correct implementation that disputes a bad
eval and an incorrect implementation that disputes a good one. Preserve
attempt, usage and audit bounds across the new path.
