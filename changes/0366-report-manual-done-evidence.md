---
module: app
---

## Motivation

[Issue #43](https://github.com/lurkshark/fireweed/issues/43) reports that
Cue ran verification in both the worker and the controller before done
performed it again. The combined command needs to surface the evidence
required to correct a failure on its own.

## Interface

## Added

### new:done-evidence
When done receives failing verification reports it MUST identify each
failing module, testcase, referenced IDs and available failure detail in
plain and schema-1 diagnostics with retained warnings and cause codes. It
MUST keep null failure data and direct the operator to correct the work and
retry done.

### new:done-summary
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
