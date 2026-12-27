---
bases:
    CHK-065: "470822e9"
module: checks
phase: applied
run: 20261226T040652-d4129ea1f00ce556599bb449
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

### CHK-093
Evaluate, Boundaries and Doctor setup MUST apply the supplied snapshot’s
build policy to hook children, including overrides, removals and the shared
cache variable. Each MUST protect the cache throughout use and release it on
exit, cancellation or launch failure.

### CHK-094
With a managed cache Doctor MUST check configured tools, available space
against the floor and actual controller write access before costly probes.
It MUST report failures with C14 identifying the failed check and remedy
without exposing environment values.

### CHK-095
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

The fake worker recognizes a requested file path under the absolute cache
directory or under `$FIREWEED_TEST_BUILD_CACHE`. It writes the named leaf
through that variable and returns the same fixed reply when the write fails.

The focused evals fail first on missing hook environment and leases (CHK-093),
missing preflight failures (CHK-094), missing sandbox write evidence and audit
isolation (CHK-095), and exposed build values in C15 (CHK-065). The fixtures
use the existing public interfaces. Implementation can use the writable
`packages/checks/internal/engine/hooks.go`, `boundaries.go`, `doctor.go` and
`doctor_transport.go` or add a helper in the same zone.

The pinned controller passed `fireweed verify probe-and-use-build-cache`
for the evals phase.
## Provenance

- evals 2026-12-27T00:36:45.232113288Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=191 failing=16 passing=175
- audit 2026-12-27T00:36:58.448639378Z agent=codex fireweed=0.3.1 playbook=5fb8f9f7ea35163f3d00e4c9bbb023f8590c203523f3202a154d6722a37edd35 tests=0 failing=0 passing=0
- impl 2026-12-27T01:09:27.922221777Z agent=codex fireweed=0.3.1 playbook=5f856d6bcab308b9ff1a8a7c03b9d2547744112aba81dd30dea8f61ec8062b03 tests=1365 failing=0 passing=1365

## Audit

No findings; checked CHK-065, CHK-093, CHK-094, CHK-095
