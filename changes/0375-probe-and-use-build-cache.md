---
bases:
    CHK-065: "470822e9"
module: checks
---

## Motivation

[Issue #42](https://github.com/lurkshark/fireweed/issues/42) reports that
controller access to a cache did not establish access inside a worker
sandbox. Doctor should identify which access was tested before an expensive
run.

## Interface

Use project build policy and acquisition operations for hooks and doctor.
Return named DoctorCheck entries for tool availability, free bytes,
controller access and worker sandbox access. Apply explicit removals via
gitstore.Request.UnsetEnv.

## Added

### new:hook-build-environment
Evaluate, Boundaries and Doctor setup MUST apply the supplied snapshot’s
build policy to hook children, including overrides, removals and the shared
cache variable. Each MUST protect the cache throughout use and release it on
exit, cancellation or launch failure.

### new:cache-doctor
With a managed cache Doctor MUST check configured tools, available space
against the floor and actual controller write access before costly probes.
It MUST report failures with C14 identifying the failed check and remedy
without exposing environment values.

### new:sandbox-cache-probe
With a managed cache and agent probes enabled Doctor MUST distinguish a worker
write through the configured sandbox from controller access and fail a
denied write with actionable C15. With NoAgent it MUST report sandbox access
as untested without invoking the worker or wrapper. It MUST exclude the
managed cache from the restricted audit probe.

## Modified

### CHK-065
Doctor MUST bound each agent probe by the request Timeout or three minutes
when unset and report C15 failures with the command and final 20 output
lines. It MUST redact nonempty configured build environment values from
those diagnostics without changing the locally retained streams.

## Removed

## Decisions

## Notes

Have a fake worker create a unique requested marker through the configured
cache variable during the existing fixed-reply invocation. A fixed reply
alone cannot prove access. Test a denying wrapper, unavailable tool, low
space, a successful retry and --no-agent. Use only synthetic env values.
Keep the canary checks and invocation counts.
