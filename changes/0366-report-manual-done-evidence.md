---
blocked: 'audit verification failed after 2 attempts: audit requires Checked IDs and No findings'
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

