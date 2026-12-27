---
module: project
---

## Motivation

[Issue #48](https://github.com/lurkshark/fireweed/issues/48) needs an explicit adapter and required session settings for
native execution. Shell commands cannot express negotiated capabilities
or distinguish protocol options from provider arguments.

## Interface

Expose ResolveACPProfile(config, role) for an explicitly selected role.
Use agent.acp keyed by the existing role alias. Each value supplies argv,
optional model and effort strings and optional codex_ephemeral boolean.
Keep ResolveAgentCommand and ResolveAgentProfile unchanged.

## Added

### new:acp-selection
ResolveACPProfile MUST select the approved worker or auditor alias using
the existing role rules and return only its ACP settings. A missing
selected profile MUST return C01 naming the alias without command
fallback. Unselected command execution MUST retain existing resolution.

### new:acp-validation
An ACP profile MUST require nonempty literal executable argv and reject
shell strings, prompt placeholders in argv or wrapper, invalid options
and unknown fields with C01 naming the setting without values. Whether
or not the alias uses stdin in command mode, the profile MUST preserve
the approved wrapper, timeout and role identity.

## Modified

## Removed

## Decisions

## Notes

Scope native selection to next and run with explicit role switches.
Profile argv supplies a local adapter, never a command parsed from a
worker response. Use a config map with two registered aliases, an
inherited audit default, stdin and file transports for the old commands,
and a live config different from the approved one. Check malformed model,
effort and ephemeral fields and empty executable. Retain existing build
policy precedence. Wrapper placeholders for Git and allowed worker cache
access keep their usual meaning. Additional adapter flags belong in argv,
never inline secrets. No implicit provider login or discovery.
