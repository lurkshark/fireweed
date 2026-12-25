---
eval_fix:
    - APP-172
module: app
phase: applied
run: 20261225T022553-ba27ccbcf974e3e2556530af
---

## Motivation

In 0350, both APP-172 auditor configurations rejected an intact 2 MiB
prompt because the expected bytes omitted the new RUN-082 scope. Keep the
exact stdin check usable across the runner transition so verification can
resume without weakening the transport guarantee.

## Interface

## Added

## Modified

## Removed

## Decisions

## Notes

Before the runner change lands, compare audit stdin byte for byte against
either of two independently constructed complete prompts. The scoped form
inserts this exact section between the playbook and the Evals heading, with
one blank line separating sections.

    # Audit scope
    Required pass IDs: APP-001
    IDs open for reconsideration: APP-001
    For a pass, list every required pass ID in Checked IDs. Limit findings to the IDs open for reconsideration.

Keep the current unscoped expectation only through implementation of
repair-audit-formatting. A follow-up audited app correction will remove it.
Never normalize the received bytes or use them to construct expectations.
Retain the exact worker comparisons, size, isolation, argument, environment,
padding, completion and archive assertions for both Codex configurations.
## Provenance

- evals 2026-12-25T02:32:14.17209416Z agent=manual fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=427 failing=0 passing=427
- audit 2026-12-25T02:32:35.987883725Z agent=codex fireweed=0.3.1 playbook=5fb8f9f7ea35163f3d00e4c9bbb023f8590c203523f3202a154d6722a37edd35 tests=0 failing=0 passing=0
- impl 2026-12-25T02:46:22.225613417Z agent=codex fireweed=0.3.1 playbook=5f856d6bcab308b9ff1a8a7c03b9d2547744112aba81dd30dea8f61ec8062b03 tests=427 failing=0 passing=427

## Audit

No findings; checked APP-172
