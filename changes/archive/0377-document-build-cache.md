---
module: assets
phase: applied
run: 20261227T041949-ca9d6fafd1e8dd0951bf9993
---

## Motivation

[Issue #42](https://github.com/lurkshark/fireweed/issues/42) reports a
successful workaround using shared GOCACHE and project-specific environment
changes. Operators need opt-in setup and a way to see what cleanup would
affect.

## Interface

## Added

### AST-094
Help MUST list cache and CommandHelp for cache MUST document usage, dry-run
planning, explicit cleanup, ownership and active-use protection. Doctor help
MUST distinguish controller access, sandbox access and skipped checks.

### AST-095
Go recipe instructions MUST show opt-in build.cache, tools and environment
overrides and removals without enabling them by default.

## Modified

## Removed

## Decisions

## Notes

Use the build policy from manage-project-build-cache. Explain compatibility
keys, free-space threshold, a sandbox mount and the exclusion of restricted
inputs. Check a parsable example with a synthetic variable and no real
credentials.

The focused evals fail on the missing cache command help and Doctor cache
access guidance for AST-094, and the missing opt-in Go build policy example
for AST-095. The Go eval parses the published YAML example and checks that
it distinguishes a string override from a null removal.

The pinned controller accepted fail-first evidence for both IDs with
`fireweed verify document-build-cache`. Its report also showed unrelated
TypeScript recipe failures. A direct probe reproduced Node's `spawnSync`
returning EPERM for `/bin/true` in this environment.

The implementation-writable files for AST-094 are
`packages/assets/internal/content/content.go` and
`packages/assets/internal/content/command_help.go`. AST-095 can be implemented
in `packages/assets/internal/recipe/files/go.md`, the source for the printed
instructions and the bundled guide.
## Audit

No findings; checked AST-094, AST-095
## Provenance

- evals 2026-12-27T04:25:58.768634852Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=199 failing=5 passing=194
- audit 2026-12-27T04:26:13.495304935Z agent=codex fireweed=0.3.1 playbook=5fb8f9f7ea35163f3d00e4c9bbb023f8590c203523f3202a154d6722a37edd35 tests=0 failing=0 passing=0
- impl 2026-12-27T04:50:49.929015509Z agent=codex fireweed=0.3.1 playbook=5f856d6bcab308b9ff1a8a7c03b9d2547744112aba81dd30dea8f61ec8062b03 tests=1972 failing=0 passing=1972

