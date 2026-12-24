---
bases:
    RUN-013: d3f1d4b1
    RUN-022: 9018a1b8
module: runner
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

### new:restricted-inventory
Compact audit prompts MUST list permitted eval paths and byte sizes relative
to the restricted workspace without inlining their bodies. Next MUST reject
links that could expose implementation through audit inputs before
invocation in either mode. It MUST preserve RUN-045 through RUN-049
isolation and import rules.

### new:prompt-sizing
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
