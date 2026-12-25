---
audit_rounds: 1
module: app
phase: audit
run: 20261225T214334-ef103e5ecfb681e927fbadfb
---

## Motivation

[Issue #43](https://github.com/lurkshark/fireweed/issues/43) reports that
Cue ran verification in both the worker and the controller before done
performed it again. The combined command needs to surface the evidence
required to correct a failure on its own.

## Interface

## Added

### APP-183
When done receives failing verification reports it MUST identify each
failing module, testcase, referenced IDs and available failure detail in
plain and schema-1 diagnostics with retained warnings and cause codes. It
MUST keep null failure data and direct the operator to correct the work and
retry done.

### APP-184
After successful manual verification done MUST identify the resulting phase
and summarize executed, failed and skipped case counts by evaluated module
in plain output. It MUST retain full result data in JSON and surface
reported warnings in both modes.

## Modified

## Removed

## Decisions

## Notes

Use a counting hook across a failing call, a correction and a successful
call. Assert one full invocation per call, zero commits on failure, ordinary
provenance and no reuse by a fresh verify or ci. Include multiple failing
modules and missing-report errors. Leave automatic attempt accounting
unchanged.
## Provenance

- evals 2026-12-25T22:00:24.062144012Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=493 failing=4 passing=489
- audit 2026-12-25T22:01:10.382173814Z agent=manual fireweed=0.3.1 playbook=5fb8f9f7ea35163f3d00e4c9bbb023f8590c203523f3202a154d6722a37edd35 tests=0 failing=0 passing=0
- evals 2026-12-25T22:12:18.98005095Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=493 failing=4 passing=489

## Audit

- APP-183: "failing module, testcase, referenced IDs and available failure detail" — Both modes search the combined diagnostics for failure details. The assertions would accept “downstream payload rejected” on ReadBack and “unexpected readback” on RoundTrip.
- APP-184: "It MUST retain full result data in JSON" — The only State.Change field asserted in the success JSON is Path. Omitting the module alpha and the assigned Added item ALP-002 would still pass.
