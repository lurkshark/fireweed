---
module: assets
phase: applied
run: 20261230T075007-f7e99235681976629af0385f
---

## Motivation

I keep my agent CLIs signed in locally and want Codex Cloud to use its
own subagents. A coordinator reading the same checkout in either place
needs to know which workflow to use and whether an audit will still
need a CLI login.

## Interface

Extend Help and CommandHelp. Add a worker-mode page and link it from
next, run and delegate. Keep the full host protocol in delegate help.

## Added

### AST-107
Help MUST list worker-mode as a read command. CommandHelp for worker-mode
MUST show `fireweed worker-mode --json` and explain mode, source and
audit. It MUST show how to leave FIREWEED_WORKER_MODE unset locally for
command workers and set it to delegate in Codex Cloud without editing
the project configuration.

### AST-108
The worker-mode page MUST document the exact values command and delegate,
rejection of empty or unknown values, and the absence of automatic
environment detection. It MUST show a one-invocation command override
and explain that explicit delegate operations remain available in
either mode.

### AST-109
The worker-mode page MUST direct coordinators to check the mode before
claiming work, use next or run in command mode and follow
`fireweed help delegate` in delegate mode. It MUST explain that the host
launches fresh sessions and that an existing delivery requires delegate
status before resuming. It MUST direct coordinators to stop on an
unavailable mode instead of switching automatically.

### AST-110
The worker-mode page MUST explain that delegation requires a hosted worker
mapping and leaves the project's audit policy intact. It MUST distinguish
disabled audit, command audit requiring a usable CLI, strict isolation
and explicitly trusted delivery. It MUST distinguish a configuration
report from a check of host capabilities.

### AST-111
The next and run pages MUST each explain that FIREWEED_WORKER_MODE=delegate
stops command execution and point to fireweed worker-mode and fireweed
help delegate. The delegate page MUST show how to select delegation with
FIREWEED_WORKER_MODE and inspect it with fireweed worker-mode.

## Modified

## Removed

## Decisions

## Notes

Use the agent.host.worker example already shown in delegate help. Explain why
an enabled audit with no agent.host.audit still needs the configured
command auditor. Setting the environment variable never opts a project
into trusted audit. Keep the existing recovery and command-only guidance.

An example coordinator instruction for a project or Cloud environment
could read as follows.

> Before starting approved queue work, run `fireweed worker-mode --json`.
> Stop on an error. For command use `fireweed next` or `fireweed run`.
> For delegate follow `fireweed help delegate`. Start an approved change
> only once and use `fireweed delegate status <change> --json` to resume.

Show `FIREWEED_WORKER_MODE=command fireweed next` for an intentional
one-off command invocation, for example a reviewed correction that
requires next. Keep AGENTS.md generation and doctor checks unchanged.

Exercise the public help strings. Check the argument and example
coverage of the new page under the usual command help conventions.
Use focused assertions for the new requirements so existing help
tests stay green before implementation.

Fireweed verified five failing cases covering AST-107 through AST-111.
The overview lacks the read command, the page is missing, and the three
existing command pages lack mode guidance. The implementations belong
in packages/assets/internal/content/content.go and command_help.go.
## Provenance

- evals 2026-12-30T07:52:46.784877698Z agent=manual fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=221 failing=5 passing=216
- audit 2026-12-30T07:53:44.16570655Z agent=manual fireweed=0.3.1 playbook=af82dfbbb21a41a13c693f48de95ff7540e3b1a20f18c8f6a1a65e0106b7dc96 tests=0 failing=0 passing=0
- impl 2026-12-30T08:17:35.2678481Z agent=manual fireweed=0.3.1 playbook=5f856d6bcab308b9ff1a8a7c03b9d2547744112aba81dd30dea8f61ec8062b03 tests=2314 failing=0 passing=2314

## Audit

No findings; checked AST-107, AST-108, AST-109, AST-110, AST-111
