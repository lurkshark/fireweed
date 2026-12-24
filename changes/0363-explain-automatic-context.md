---
module: assets
---

## Motivation

[Issue #39](https://github.com/lurkshark/fireweed/issues/39) reports that
workers succeeded after switching to compact prompts. Users need the same
option for unattended work without changing manual context or custom prompt
delivery.

## Interface

## Added

### new:context-help
CommandHelp for next and run MUST show how to opt into compact input with
agent.context, return to the full default, and set agent.max_prompt_bytes.
It MUST explain retained worker inputs, on-demand inventories, restricted
auditor access and refusal when required content or feedback exceeds the
budget.

## Modified

## Removed

## Decisions

## Notes

Keep mode selection distinct from alias-level prompt transport. Check full
and compact migration guidance and an example with a byte limit.
