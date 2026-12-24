---
module: assets
---

## Motivation

[Issue #35](https://github.com/lurkshark/fireweed/issues/35) reports that an
existing inline Codex profile failed when its prompt grew. Users need a
migration that leaves their flags, aliases and other commands intact.

## Interface

## Added

### new:codex-migration
CommandHelp for init MUST show the generated Codex stdin preset and a
migration replacing the inline prompt argument with a final dash and listing
its alias under agent.stdin. It MUST explain worker and auditor selection,
wrapper stdin forwarding, and continued support for existing custom shell,
argv and prompt_file templates.

## Modified

## Removed

## Decisions

## Notes

Check the example against the alias mapping and include the agent-enabled
doctor check. Explain that migration is explicit and that stdin aliases
cannot use prompt placeholders in the wrapper.
