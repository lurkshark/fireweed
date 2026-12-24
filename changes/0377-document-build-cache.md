---
module: assets
---

## Motivation

[Issue #42](https://github.com/lurkshark/fireweed/issues/42) reports a
successful workaround using shared GOCACHE and project-specific environment
changes. Operators need opt-in setup and a way to see what cleanup would
affect.

## Interface

## Added

### new:cache-help
Help MUST list cache and CommandHelp for cache MUST document usage, dry-run
planning, explicit cleanup, ownership and active-use protection. Doctor help
MUST distinguish controller access, sandbox access and skipped checks.

### new:go-cache-example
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
