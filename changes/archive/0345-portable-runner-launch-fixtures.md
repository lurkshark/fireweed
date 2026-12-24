---
eval_fix:
    - RUN-081
module: runner
phase: applied
run: 20261224T180212-3a5a55726b7deeeeb872dfdc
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
## Audit

No findings; checked RUN-081
## Provenance

- evals 2026-12-24T18:05:44.278749903Z agent=manual fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=239 failing=0 passing=239
- audit 2026-12-24T18:06:10.613946856Z agent=codex fireweed=0.3.1 playbook=af82dfbbb21a41a13c693f48de95ff7540e3b1a20f18c8f6a1a65e0106b7dc96 tests=0 failing=0 passing=0
- impl 2026-12-24T18:16:10.901949734Z agent=codex fireweed=0.3.1 playbook=5f856d6bcab308b9ff1a8a7c03b9d2547744112aba81dd30dea8f61ec8062b03 tests=666 failing=0 passing=666

