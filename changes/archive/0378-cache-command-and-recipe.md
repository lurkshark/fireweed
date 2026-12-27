---
module: app
phase: applied
run: 20261227T045053-ba3f89cf172888a516b24c53
---

## Motivation

[Issue #42](https://github.com/lurkshark/fireweed/issues/42) reports manual
cache discovery and cleanup after free space fell to 3.3 GiB. Project owners
need a safe preview and explicit cleanup, plus a recipe-level way to opt in.

## Interface

## Added

### APP-187
init with a local recipe MUST copy a valid optional build policy from
recipe.yaml into fireweed.yaml, retaining null removals and explicit string
values. It MUST refuse invalid policies with C01 and exit 2 before creating
files and leave unconfigured projects opted out.

### APP-188
`cache` MUST report project cache usage and `cache clean --dry-run` MUST
present the inactive owned cleanup plan without deletion. Text and schema-1
results MUST identify keys, paths, bytes and activity, including empty or
disabled state without exposing environment values.

### APP-189
Only explicit `cache clean` without --dry-run MUST request removal through
project cleanup, reporting actual removals and preserving active entries. It
MUST return exit 0 on success, 2 for usage or configuration errors and 1 for
cleanup refusal with the underlying cause and null JSON failure data.

## Modified

## Removed

## Decisions

## Notes

Test a local Go recipe, inspect doctor in both modes and exercise usage,
planning, a cache becoming active after planning, cleanup and safe refusal
of an unowned or linked location. Never broaden gc. Keep ordinary setup and
version admission intact.

Fail-first `go test ./packages/app/evals -run 'Test_APP_18[789]_' -count=1`
reproduced all three gaps. Init omitted the build policy and accepted invalid
settings (APP-187). Usage and dry-run returned U01 (APP-188). Explicit cleanup
also returned U01, including when the project API reported an unsafe cache
location with P01 (APP-189).

`fireweed verify cache-command-and-recipe` passed in evals with fail-first
JUnit results for APP-187 through APP-189 and B02/B03 budget warnings.

The implementation can use `packages/app/internal/entry/setup.go` for local
recipe metadata and configuration, `packages/app/internal/entry/entry.go` for
parsing and dispatch, and a disposable cache command file in the same package.
The public project build-policy and cache APIs already exist.
## Provenance

- evals 2026-12-27T05:03:23.250871178Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=519 failing=15 passing=504
- audit 2026-12-27T05:03:42.107879573Z agent=codex fireweed=0.3.1 playbook=5fb8f9f7ea35163f3d00e4c9bbb023f8590c203523f3202a154d6722a37edd35 tests=0 failing=0 passing=0
- impl 2026-12-27T05:11:26.967493958Z agent=codex fireweed=0.3.1 playbook=5f856d6bcab308b9ff1a8a7c03b9d2547744112aba81dd30dea8f61ec8062b03 tests=519 failing=0 passing=519

## Audit

No findings; checked APP-187, APP-188, APP-189
