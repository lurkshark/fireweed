---
audit_rounds: 1
bases:
    RUN-013: d3f1d4b1
    RUN-022: 9018a1b8
module: runner
phase: applied
run: 20261225T191950-f5dd81b786b8046f9317d00b
---

## Motivation

[Issue #39](https://github.com/lurkshark/fireweed/issues/39) measured nearly
a megabyte per automatic worker prompt for Cue, while the ordinary path
inventory was much smaller. Operators need to select compact context without
losing retry evidence or weakening audit isolation.

## Interface

Use agent.context (full by default or compact) and optional positive
agent.max_prompt_bytes from the approved config. Extend the safe phase
outcomes from retain-execution-outcomes with selected mode and final byte
count, including pre-launch refusals.

## Added

### RUN-092
Compact audit prompts MUST list permitted eval paths and byte sizes relative
to the restricted workspace without inlining their bodies. Next MUST reject
links that could expose implementation through audit inputs before
invocation in either mode. It MUST preserve RUN-045 through RUN-049
isolation and import rules.

### RUN-093
Next MUST report mode and exact prompt bytes per phase attempt including
retry feedback. Before launching an over-budget prompt it MUST stop with P01
naming phase, measured bytes, agent.max_prompt_bytes limit and a remedy,
retaining held work without truncation. Invalid mode or budget MUST yield
C01 identifying the setting before invocation.

## Modified

### RUN-013
For each phase Next MUST invoke the worker in the held checkout for evals
and impl and the auditor in its restricted input workspace using approved
configuration and request Bin and Timeout. It MUST select full workflow
context by default or compact Context for workers when agent.context is
compact. Audit prompts MUST include change, projected spec and audit
playbook without implementation content, with eval contents in full mode
or an eval inventory in compact mode.

### RUN-022
When phase verification fails with an attempt remaining, Next MUST keep the
work and retry with the latest verification output. Within one Next phase
attempt sequence each worker retry MUST start with that sequence’s original
context in the selected mode, even after files change. Compact retries MUST
preserve prior findings and the applicable failed-case detail.

## Removed

## Decisions

## Notes

Compare a fixed inventory before and after adding 1 MiB to unrelated source
and eval bodies. Verify compact growth is limited to sizes, while full
prompts retain the bytes. Assert change, assigned IDs, projected
obligations, interface, SYSTEM and chosen playbook remain for workers.
Exercise restricted on-demand eval access, an escaping symlink, a changed
file on retry, exact-budget success and mandatory material over budget.

The runner evals capture the exact prompts sent to fixture agents. The
focused run failed on the missing behavior for RUN-013, RUN-022, RUN-092 and
RUN-093. `PhaseOutcome.ContextMode` is declared in the retained interface.
The controller's full evals verification accepted the fail-first evidence
for all four IDs, with 22 expected failures and 290 passing cases.

The implementation-writable files are `packages/runner/internal/next/next.go`
for worker context and retry prompts, `packages/runner/internal/next/audit.go`
for restricted inputs, `packages/runner/internal/next/outcomes.go` for outcome
metadata, and `packages/runner/internal/policy/policy.go` for prompt policy.
## Provenance

- evals 2026-12-25T19:35:06.604617814Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=312 failing=22 passing=290
- audit 2026-12-25T19:36:03.847127901Z agent=manual fireweed=0.3.1 playbook=5fb8f9f7ea35163f3d00e4c9bbb023f8590c203523f3202a154d6722a37edd35 tests=0 failing=0 passing=0
- evals 2026-12-25T19:47:17.13295778Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=312 failing=22 passing=290
- audit 2026-12-25T19:47:32.993433597Z agent=codex fireweed=0.3.1 playbook=5fb8f9f7ea35163f3d00e4c9bbb023f8590c203523f3202a154d6722a37edd35 tests=0 failing=0 passing=0
- impl 2026-12-25T20:08:13.065952685Z agent=codex fireweed=0.3.1 playbook=5f856d6bcab308b9ff1a8a7c03b9d2547744112aba81dd30dea8f61ec8062b03 tests=787 failing=0 passing=787

## Audit

No findings; checked RUN-013, RUN-022, RUN-092, RUN-093
