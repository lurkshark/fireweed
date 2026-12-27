---
module: runner
phase: applied
run: 20261227T010947-5f403a2c3a2acc20ab6675a9
---

## Motivation

[Issue #42](https://github.com/lurkshark/fireweed/issues/42) reports
multiple gigabytes consumed by per-phase caches when Cue’s sandbox could not
use the ordinary Go cache. Evals and implementation should share one
configured writable location.

## Interface

Use the approved project build policy and gitstore environment removals.
Support a {build_cache} wrapper placeholder for mounting the active
directory when a project requests sandbox access. Keep restricted inputs
isolated.

## Added

### RUN-094
InvokeAgent for ordinary workers MUST apply configured overrides and
removals and supply the managed cache path to the configured variable and
wrapper placeholder for the whole invocation. It MUST release active use on
every return. Next MUST stop before worker launch on cache acquisition
failure with a remedy and held work intact.

### RUN-095
Auditors and independent challenge reviewers MUST receive configured
removals without inherited access through the managed variable, wrapper
expansion or a copied cache. Reconstruction MUST keep the ordinary build
cache out of drill inputs. With no build policy existing environment and
wrapper behavior MUST remain unchanged.

## Modified

## Removed

## Decisions

## Notes

Use a two-phase Go fixture with a read-only default cache, a
project-selected GOCACHE and a local toolchain. Prove reuse across worker
and hook calls, including real build output. Cover a cold cache, unavailable
location, low space, cancellation and recovery. Inspect fake auditor inputs
and avoid adding a host cache mount for restricted roles. Keep Go versions,
CGO_ENABLED and credential names project choices.

The focused runner evals fail first for both IDs. RUN-094 observes workers
without the approved build environment and worker launches when the cache
is unavailable or below the free-space floor. RUN-095 observes the
ordinary cache variable in auditor, reviewer and reconstruction inputs.
The no-policy comparison and the existing independent reviewer eval pass.
Controller verification accepted the fail-first evidence. The only budget
warning was the existing RUN-093 case count.

RUN-094 can be implemented in `packages/runner/internal/invoke/agent.go`
and `packages/runner/internal/next/next.go`. RUN-095 can share the invocation
policy in `agent.go`, with restricted call sites in
`packages/runner/internal/next/audit.go`,
`packages/runner/internal/challenge/review.go` and
`packages/runner/internal/drill/drill.go`. These are disposable files.
## Audit

No findings; checked RUN-094, RUN-095
## Provenance

- evals 2026-12-27T01:27:28.176290408Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=326 failing=12 passing=314
- audit 2026-12-27T01:27:42.384228192Z agent=codex fireweed=0.3.1 playbook=5fb8f9f7ea35163f3d00e4c9bbb023f8590c203523f3202a154d6722a37edd35 tests=0 failing=0 passing=0
- impl 2026-12-27T04:19:18.028509216Z agent=codex fireweed=0.3.1 playbook=5f856d6bcab308b9ff1a8a7c03b9d2547744112aba81dd30dea8f61ec8062b03 tests=829 failing=0 passing=829

