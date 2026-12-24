---
module: app
---

## Motivation

[Issue #37](https://github.com/lurkshark/fireweed/issues/37) reports that
Cue needed a manual revert to resume scene-book. Users need a discoverable
command that restores work while leaving the original phase open for
verification.

## Interface

## Added

### new:status-recovery
For each blocked change, status MUST include the saved attempt numbers,
compatibility and reasons from workflow.Status in text and schema-1 queue
rows. It MUST show a usable recover command for a compatible attempt, or
explain why none is available.

### new:recover-cli
`recover <change> --attempt N --reason TEXT` MUST invoke workflow.Recover
from the discovered project root. On success it MUST return exit 0 with
change, run, held phase, attempt and next verification action in plain
output or schema-1 object data.

### new:recover-errors
recover MUST reject a missing, repeated or invalid option, nonpositive
attempt or blank reason with corrective U01 and exit 2 before mutation. It
MUST return exit 2 for lookup or configuration errors and 1 for lifecycle
refusal, preserving cause codes and null JSON failure data.

## Modified

## Removed

## Decisions

## Notes

Build on recover-blocked-attempts and explain-block-recovery. Have a fake
auditor exhaust both attempts, inspect status in both formats, then recover,
correct the finding, complete the ordinary phases and run check-commits.
Assert neither ordinary start nor unattended run bypasses the block. Cover a
missing ref, dirty checkout and foreign claim.
