---
module: app
---

## Motivation

[Issue #42](https://github.com/lurkshark/fireweed/issues/42) reports manual
cache discovery and cleanup after free space fell to 3.3 GiB. Project owners
need a safe preview and explicit cleanup, plus a recipe-level way to opt in.

## Interface

## Added

### new:recipe-build-policy
init with a local recipe MUST copy a valid optional build policy from
recipe.yaml into fireweed.yaml, retaining null removals and explicit string
values. It MUST refuse invalid policies with C01 and exit 2 before creating
files and leave unconfigured projects opted out.

### new:cache-report
`cache` MUST report project cache usage and `cache clean --dry-run` MUST
present the inactive owned cleanup plan without deletion. Text and schema-1
results MUST identify keys, paths, bytes and activity, including empty or
disabled state without exposing environment values.

### new:cache-clean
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
