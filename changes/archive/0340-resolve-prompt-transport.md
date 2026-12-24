---
module: project
phase: applied
run: 20261224T021258-5bfbeb2d322f150e7fd7a6fc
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

### PRJ-091
ResolveAgentProfile MUST follow ResolveAgentCommand selection and error
rules, selecting stdin exactly for aliases listed in agent.stdin. Otherwise
it MUST classify command and wrapper placeholders together as inline
({prompt}), file ({prompt_file}), both, or none, without inferring intent
from command names or trailing dashes.

### PRJ-092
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

`fireweed verify resolve-prompt-transport` passed in the evals phase. The
PRJ-091 evals received an empty alias and transport from the stub. The
PRJ-092 evals received success for invalid `agent.stdin` lists and placeholder
conflicts where they expected C01. The earlier project evals passed separately.

Both specs can be implemented in the disposable stub at
`packages/project/internal/fixture/agent_profile.go`. The existing selection
rules are in `packages/project/internal/fixture/agent_command.go`, which is
also implementation-writable.
## Audit

No findings; checked PRJ-091, PRJ-092
## Provenance

- evals 2026-12-24T05:34:08.084568716Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=352 failing=19 passing=333
- audit 2026-12-24T05:34:28.174392865Z agent=codex fireweed=0.3.1 playbook=af82dfbbb21a41a13c693f48de95ff7540e3b1a20f18c8f6a1a65e0106b7dc96 tests=0 failing=0 passing=0
- impl 2026-12-24T05:54:06.639535613Z agent=codex fireweed=0.3.1 playbook=5f856d6bcab308b9ff1a8a7c03b9d2547744112aba81dd30dea8f61ec8062b03 tests=1361 failing=0 passing=1361

