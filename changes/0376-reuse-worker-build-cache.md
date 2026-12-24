---
module: runner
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

### new:worker-build-env
InvokeAgent for ordinary workers MUST apply configured overrides and
removals and supply the managed cache path to the configured variable and
wrapper placeholder for the whole invocation. It MUST release active use on
every return. Next MUST stop before worker launch on cache acquisition
failure with a remedy and held work intact.

### new:restricted-build-env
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
