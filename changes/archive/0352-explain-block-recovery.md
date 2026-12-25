---
module: assets
phase: applied
run: 20261225T041550-3f647666452ee2bc38649415
---

## Motivation

[Issue #37](https://github.com/lurkshark/fireweed/issues/37) shows why the
start help alone could not guide an operator from a released block to its
saved audit.

## Interface

## Added

### AST-088
Help MUST list recover and CommandHelp for recover MUST document `recover
<change> --attempt N --reason TEXT`, status inspection, preconditions, retry
after interruption and correction through normal verification. Start help
MUST distinguish ordinary --from-attempt from explicit blocked recovery.

## Modified

## Removed

## Decisions

## Notes

Include a runnable example for scene-book and explain why a block without an
attempt needs author attention. Exercise the common command-page
requirements of AST-061.

The focused evals failed against the current assets implementation. The
overview omits `recover`, `CommandHelp("recover")` rejects it, and the `start`
page does not direct operators to recovery for a blocked change. The overview
can be updated in `packages/assets/internal/content/content.go`, and the
command pages in `packages/assets/internal/content/command_help.go`.

`fireweed verify explain-block-recovery` passed the evals phase with both
AST-088 cases failing as expected. The report also contains failures in the
existing TypeScript recipe evals. Node reports `EPERM` when those hooks spawn
child processes in this environment.
## Provenance

- evals 2026-12-25T04:23:19.424734515Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=182 failing=5 passing=177
- audit 2026-12-25T04:23:36.870036564Z agent=codex fireweed=0.3.1 playbook=5fb8f9f7ea35163f3d00e4c9bbb023f8590c203523f3202a154d6722a37edd35 tests=0 failing=0 passing=0
- impl 2026-12-25T05:16:39.02654204Z agent=codex fireweed=0.3.1 playbook=5f856d6bcab308b9ff1a8a7c03b9d2547744112aba81dd30dea8f61ec8062b03 tests=1636 failing=0 passing=1636

## Audit

No findings; checked AST-088
