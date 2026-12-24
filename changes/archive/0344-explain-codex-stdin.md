---
module: assets
phase: applied
run: 20261224T072956-3aae2ec32ca073694f204cb6
---

## Motivation

[Issue #35](https://github.com/lurkshark/fireweed/issues/35) reports that an
existing inline Codex profile failed when its prompt grew. Users need a
migration that leaves their flags, aliases and other commands intact.

## Interface

## Added

### AST-085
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

The three AST-085 evals fail on the current init help for missing preset,
migration, and agent configuration guidance. `fireweed verify explain-codex-stdin`
passed the evals gate with the repository toolchain. Existing TypeScript recipe
evals also reported Node `spawnSync` failures with `EPERM` in this environment.
The implementation can update the init page in the disposable file
`packages/assets/internal/content/command_help.go`.

All three AST-085 evals and the related command-help evals passed. Both YAML
examples resolved to the intended stdin aliases. The preset example follows
the queued `initialize-codex-stdin` change for `app`.
Full `fireweed verify explain-codex-stdin` reported E01 for AST-053 after
the TypeScript recipe hook failed. A standalone Node `spawnSync` of
`/bin/true` reproduced `EPERM` in this environment.

## Audit

No findings; checked AST-085
## Provenance

- evals 2026-12-24T07:35:49.912549366Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=177 failing=3 passing=174
- audit 2026-12-24T07:36:05.400814416Z agent=codex fireweed=0.3.1 playbook=af82dfbbb21a41a13c693f48de95ff7540e3b1a20f18c8f6a1a65e0106b7dc96 tests=0 failing=0 passing=0
- impl 2026-12-24T07:59:57.791694534Z agent=codex fireweed=0.3.1 playbook=5f856d6bcab308b9ff1a8a7c03b9d2547744112aba81dd30dea8f61ec8062b03 tests=1564 failing=0 passing=1564

