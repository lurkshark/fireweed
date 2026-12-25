---
audit_rounds: 2
module: app
phase: applied
run: 20261225T074843-f84fe87447f2cbcd514a4e34
---

## Motivation

[Issue #40](https://github.com/lurkshark/fireweed/issues/40) reports an
unhelpful exit status and an apparently finished batch with blocked
successors. Operators need diagnostics and counts in both output formats
without printing sensitive worker output.

## Interface

## Added

### APP-176
next and run MUST expose the safe ordered runner outcomes in text and
schema-1 JSON, including alias, attempt, cause, claim, remedy and available
log or attempt reference. Failures MUST retain null data and place the extra
facts in diagnostics without changing existing cause codes, exit
classifications or clean-stop fields.

### APP-177
For an oversized legacy launch next and run MUST name the selected alias,
phase, transport, prompt bytes and a concrete edit to that alias for stdin
or prompt_file delivery. They MUST omit raw stderr, environment values,
expanded commands and prompt contents
from default agent failure output.

### APP-178
next, run and status MUST show the pending partition and distinguish blocked
or waiting work from an empty queue in text and JSON. next and run MUST
identify invocation-only applied counts and distinguish a batch limit from
completion, preserving existing schema-1 fields and reporting unavailable
counts explicitly.

## Modified

## Removed

## Decisions

For next and run, schema 1 puts `outcomes`, `queue_summary` and the run `stop`
in result data or, on execution failure, on the primary diagnostic. Outcomes
use snake-case runner fields and values, with the runner action in `action`.

`queue_summary` has a `state` of `empty`, `eligible`, `no_eligible` or
`unavailable`, plus `pending` counts (null when unavailable) and, for next/run,
an invocation-only `applied_count`.

## Notes

Use retain-execution-outcomes and summarize-queue-state. Verify a blocked
head with waiting successors, an already archived change, an independent
change and a Max stop. Reproduce Cue’s fake launcher failure and an actual
OS argument limit, assert one call or no launch respectively and preserve
the held work. Check both streams and JSON failure diagnostics for sentinel
leaks. Keep legacy Empty fields and label the new queue state explicitly.

The new app evals compiled and failed on the current CLI's missing ordered
outcomes (APP-176), the missing alias and alias-specific delivery edit on
the OS argument-size error (APP-177), and the missing queue state, counts
and stop classification (APP-178). The fixtures confirmed the launcher call
counts, held claims and staged work, and the independent archive.

The controller's evals verification passed with 444 passing cases and 24
expected failures mapped only to APP-176 through APP-178. The report warns
that APP-176 has 21 cases and that app exceeds the eval-to-disposable ratio.

Implementation can use `packages/app/internal/entry/lifecycle.go` for runner
results, `entry.go` in the same directory for structured diagnostics, and
`status.go` for the queue summary from workflow.Status.
## Provenance

- evals 2026-12-25T08:09:57.91783767Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=468 failing=24 passing=444
- audit 2026-12-25T08:29:20.052494533Z agent=manual fireweed=0.3.1 playbook=5fb8f9f7ea35163f3d00e4c9bbb023f8590c203523f3202a154d6722a37edd35 tests=0 failing=0 passing=0
- evals 2026-12-25T08:48:35.822297715Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=468 failing=24 passing=444
- audit 2026-12-25T08:48:55.649225273Z agent=codex fireweed=0.3.1 playbook=5fb8f9f7ea35163f3d00e4c9bbb023f8590c203523f3202a154d6722a37edd35 tests=0 failing=0 passing=0
- evals 2026-12-25T09:07:19.998183239Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=468 failing=24 passing=444
- audit 2026-12-25T09:07:38.143803679Z agent=codex fireweed=0.3.1 playbook=5fb8f9f7ea35163f3d00e4c9bbb023f8590c203523f3202a154d6722a37edd35 tests=0 failing=0 passing=0
- impl 2026-12-25T09:27:01.424648132Z agent=codex fireweed=0.3.1 playbook=5f856d6bcab308b9ff1a8a7c03b9d2547744112aba81dd30dea8f61ec8062b03 tests=468 failing=0 passing=468

## Audit

No findings; checked APP-176, APP-177, APP-178
