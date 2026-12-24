---
module: app
---

## Motivation

[Issue #41](https://github.com/lurkshark/fireweed/issues/41) reports that
Cue needed a manual confirmation that all 797 cases ran. Fresh CI should
reconstruct this obligation without a local run directory.

## Interface

## Added

### new:case-reporting
coverage and ci MUST distinguish deferred cases, ordinary skips and executed
passes in plain and schema-1 output, identifying deferred assertions by both
changes, testcase, requirement and reason. status MUST expose the workflow
declaration states separately from executed results.

### new:case-ci
ci MUST reconstruct active obligations from committed change documents
without local attempt refs or reports and require each due case to execute
and pass. It MUST fail on unresolved obligations in a drained queue.
coverage and ci MUST preserve the discovery or failure cause with both
change slugs and requirement ID.

## Modified

## Removed

## Decisions

## Notes

Use declare-conditional-cases, evaluate-conditional-cases and
activate-prerequisite-evals. Test the glossary fixture before activation,
after a broken implementation still skips, and after successful activation
in a fresh local clone. Cover removal, rename and an ordinary skip. Preserve
APP-012 held snapshot selection, APP-036 report data and APP-113
confirmation string by including counts and deferred details in the
confirmation.
