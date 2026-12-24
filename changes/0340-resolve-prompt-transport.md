---
module: project
---

## Motivation

[Issue #35](https://github.com/lurkshark/fireweed/issues/35) reports that
Cue’s inline Codex commands overflowed the launcher and then exceeded the OS
argument limit. Doctor and the runner need the same explicit choice of
transport, even when several aliases use the same executable.

## Interface

Expose ResolveAgentProfile(config, role, alias) returning the selected
alias, command, audit inheritance flag and transport. Retain
ResolveAgentCommand for existing callers.

## Added

### new:stdin-aliases
ResolveAgentProfile MUST follow ResolveAgentCommand selection and error
rules, selecting stdin exactly for aliases listed in agent.stdin. Otherwise
it MUST classify command and wrapper placeholders together as inline
({prompt}), file ({prompt_file}), both, or none, without inferring intent
from command names or trailing dashes.

### new:transport-conflict
ResolveAgentProfile MUST reject a present agent.stdin other than a list of
registered alias strings with C01 naming the setting. For a selected stdin
alias it MUST reject either prompt placeholder in the command or agent.wrap
before launch, identifying the conflict with C01.

## Modified

## Removed

## Decisions

## Notes

For the owner running this queue with the 0.3.1 controller, the project
module alone exceeds the Linux single-argument limit on a 4 KiB page
host. The current controller already supports the following shell templates
under `agent.commands`. They keep the configured worker and separate
auditor and redirect a temporary prompt file to stdin. Any such setup
change belongs in a separate owner commit before starting a run.

```yaml
codex-gpt-6-2-sol-high: >-
  codex exec --ephemeral --ignore-user-config -m gpt-6.2-sol
  -c 'model_reasoning_effort="high"' -s workspace-write - < {prompt_file}
codex-gpt-6-2-astra-medium: >-
  codex exec --ephemeral --ignore-user-config -m gpt-6.2-astra
  -c 'model_reasoning_effort="medium"' -s workspace-write - < {prompt_file}
```

Keep those aliases out of `agent.stdin` while using file redirection.
The new setting only takes effect in a controller built with the runner
change. Workers leave protected setup untouched.

Use identical commands behind distinct aliases, explicit drill selection,
inherited and explicit auditors and an omitted list. Check shell and argv
forms, wrapper-only placeholders, unknown aliases and an unrelated invalid
worker default with a valid explicit auditor.
