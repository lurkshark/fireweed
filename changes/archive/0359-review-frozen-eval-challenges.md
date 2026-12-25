---
module: runner
phase: applied
run: 20261225T164027-4f8c9c93a39b1c2c02603434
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

### RUN-089
ReviewChallenge MUST select only the approved challenge.reviewer alias from
agent.commands and refuse a missing reviewer or the implementation worker’s
alias or identical command with C01 before launch. It MUST use a fresh
review workspace containing the disputed evidence, change, projected spec
and relevant test, isolated from the held checkout and its Git history.

### RUN-090
ReviewChallenge MUST accept only a successful bounded reviewer response for
the pending attempt and ID with a nonempty rationale and one verdict of
implementation, eval or spec. It MUST submit that decision to workflow
without importing reviewer file edits. A failed, interrupted or invalid
response MUST leave the unresolved block and evidence retryable.

### RUN-091
Next MUST tell a correction worker the reviewed scope and rationale and use
an independent restricted audit invocation before requesting replay. It MUST
reject reuse of the implementation worker as correction auditor. It MUST
resume pending replay before invoking implementation and stop on replay
conflicts with the saved ref and recovery action.

## Modified

## Removed

## Decisions

[challenge-review-response] The reviewer writes a single JSON object to
stdout with string fields `attempt_oid`, `id`, `disposition` and
`rationale`. Its stderr is available for diagnostics.

## Notes

Use fake commands, including duplicate aliases and a malformed or stale
reply. Check timeout, wrapper, transport and log handling. Ensure normal
audit inputs contain no implementation attempt, reviewer workspace or
reproduction payload. Exercise a correct implementation that disputes a bad
eval and an incorrect implementation that disputes a good one. Preserve
attempt, usage and audit bounds across the new path.

The previous workspace's unpushed evals and saved attempt a6684b1 were
unavailable when this change resumed. Its auditor reported the following
RUN-089 gap against "review workspace containing the disputed evidence, change, projected spec" before any findings round was committed.

The evidence check searches the prompt and workspace files together, so evidence supplied only in the prompt passes. The projected-spec check searches all files together, so the change can supply the ALP-002 heading while SPEC.md still contains only the baseline spec.

Assert the disputed evidence in the review workspace independently of the
prompt. Check the projected item in SPEC.md itself, separately from the
change file.

Implement reviewer selection, workspace setup, and response validation in
`packages/runner/internal/challenge/review.go`, which contains the evals
stub. Extend correction audits and replay in
`packages/runner/internal/next/next.go` and
`packages/runner/internal/next/audit.go`.

Controller verification accepted fail-first evidence for RUN-089, RUN-090,
and RUN-091. The failures cover missing reviewer behavior, correction
self-audit, and pending replay handling.
## Provenance

- evals 2026-12-25T17:40:01.608618144Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=290 failing=23 passing=267
- audit 2026-12-25T17:40:20.684958701Z agent=codex fireweed=0.3.1 playbook=5fb8f9f7ea35163f3d00e4c9bbb023f8590c203523f3202a154d6722a37edd35 tests=0 failing=0 passing=0
- impl 2026-12-25T18:09:06.914820879Z agent=codex fireweed=0.3.1 playbook=5f856d6bcab308b9ff1a8a7c03b9d2547744112aba81dd30dea8f61ec8062b03 tests=758 failing=0 passing=758

## Audit

No findings; checked RUN-089, RUN-090, RUN-091
