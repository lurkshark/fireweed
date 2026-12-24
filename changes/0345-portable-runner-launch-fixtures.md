---
module: runner
eval_fix: [RUN-081]
---

## Motivation

The [macOS check on PR #46](https://github.com/lurkshark/fireweed/actions/runs/51617654222/job/159613556697)
failed because the RUN-081 fixtures assumed `true` lived at `/bin/true`.
The missing executable also prevented the 2 MiB inline launch from exercising
the OS argument-size limit. SYSTEM.md requires macOS and Linux support.

## Interface

## Added

## Modified

## Removed

## Decisions

## Notes

Resolve `true` through PATH in both fixtures. Keep the deliberately missing
agent case and all assertions on transport, byte count, launch cause, recovery
guidance and prompt redaction.
