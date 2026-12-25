---
module: app
eval_fix:
    - APP-172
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
