---
module: app
---

## Motivation

[Issue #40](https://github.com/lurkshark/fireweed/issues/40) reports an
unhelpful exit status and an apparently finished batch with blocked
successors. Operators need diagnostics and counts in both output formats
without printing sensitive worker output.

## Interface

## Added

### new:phase-diagnostics
next and run MUST expose the safe ordered runner outcomes in text and
schema-1 JSON, including alias, attempt, cause, claim, remedy and available
log or attempt reference. Failures MUST retain null data and place the extra
facts in diagnostics without changing existing cause codes, exit
classifications or clean-stop fields.

### new:launch-remedy
For an oversized legacy launch next and run MUST name the selected alias,
phase, transport, prompt bytes and a concrete edit to that alias for stdin
or prompt_file delivery. They MUST omit raw stderr, environment values,
expanded commands and prompt contents
from default agent failure output.

### new:queue-progress
next, run and status MUST show the pending partition and distinguish blocked
or waiting work from an empty queue in text and JSON. next and run MUST
identify invocation-only applied counts and distinguish a batch limit from
completion, preserving existing schema-1 fields and reporting unavailable
counts explicitly.

## Modified

## Removed

## Decisions

## Notes

Use retain-execution-outcomes and summarize-queue-state. Verify a blocked
head with waiting successors, an already archived change, an independent
change and a Max stop. Reproduce Cue’s fake launcher failure and an actual
OS argument limit, assert one call or no launch respectively and preserve
the held work. Check both streams and JSON failure diagnostics for sentinel
leaks. Keep legacy Empty fields and label the new queue state explicitly.
