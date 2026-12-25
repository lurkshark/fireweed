---
module: app
phase: applied
run: 20261225T051642-9269556746b21cd0a17ff9e3
---

## Motivation

[Issue #37](https://github.com/lurkshark/fireweed/issues/37) reports that
Cue needed a manual revert to resume scene-book. Users need a discoverable
command that restores work while leaving the original phase open for
verification.

## Interface

## Added

### APP-173
For each blocked change, status MUST include the saved attempt numbers,
compatibility and reasons from workflow.Status in text and schema-1 queue
rows. It MUST show a usable recover command for a compatible attempt, or
explain why none is available.

### APP-174
`recover <change> --attempt N --reason TEXT` MUST invoke workflow.Recover
from the discovered project root. On success it MUST return exit 0 with
change, run, held phase, attempt and next verification action in plain
output or schema-1 object data.

### APP-175
recover MUST reject a missing, repeated or invalid option, nonpositive
attempt or blank reason with corrective U01 and exit 2 before mutation. It
MUST return exit 2 for lookup or configuration errors and 1 for lifecycle
refusal, preserving cause codes and null JSON failure data.

## Modified

## Removed

## Decisions

Blocked status JSON rows use `saved_attempts` with `number`, `compatible`
and `reason` per attempt, and provide `recover_command` or `recovery_reason`.
Recover success JSON uses `change`, `run`, `phase`, `attempt` and `next_action`.

## Notes

Build on recover-blocked-attempts and explain-block-recovery. Have a fake
auditor exhaust both attempts, inspect status in both formats, then recover,
correct the finding, complete the ordinary phases and run check-commits.
Assert neither ordinary start nor unattended run bypasses the block. Cover a
missing ref, dirty checkout and foreign claim.

The focused evals failed for APP-173 through APP-175. Status omitted
attempt details and recovery guidance, and the CLI treated valid recovery
requests and coded refusals as an unknown command. Driving the fixture
through the public workflow recovery API confirmed that the restored audit
can complete the normal phases and pass check-commits.

`fireweed verify recover-command` passed the evals phase with 427 passing
cases and 17 expected failures. All failures map to the three assigned IDs.

The implementation can extend `packages/app/internal/entry/status.go`
for the queue rows and `packages/app/internal/entry/entry.go` and
`packages/app/internal/entry/lifecycle.go` for recovery dispatch and output.
## Provenance

- evals 2026-12-25T05:35:54.071188709Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=444 failing=17 passing=427
- audit 2026-12-25T05:36:08.23726096Z agent=codex fireweed=0.3.1 playbook=5fb8f9f7ea35163f3d00e4c9bbb023f8590c203523f3202a154d6722a37edd35 tests=0 failing=0 passing=0
- impl 2026-12-25T05:54:14.599079534Z agent=codex fireweed=0.3.1 playbook=5f856d6bcab308b9ff1a8a7c03b9d2547744112aba81dd30dea8f61ec8062b03 tests=444 failing=0 passing=444

## Audit

No findings; checked APP-173, APP-174, APP-175
