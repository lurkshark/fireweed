---
module: project
---

## Motivation

[Issue #42](https://github.com/lurkshark/fireweed/issues/42) reports lost
disk space from disposable Go caches. Projects need an opt-in cache whose
lifetime spans phases and whose ownership is unambiguous across linked
worktrees.

## Interface

Expose build policy resolution, acquire/release for a managed cache, and
usage, cleanup planning and explicit cleanup operations. Define build.cache
as a mapping of key, variable and optional min_free_bytes, build.tools as
executable names and build.env as string overrides or null removals. Scope
keys to the repository’s common Git directory under fireweed/cache, outside
source and scratch inputs.

## Added

### new:build-settings
ResolveBuildPolicy MUST accept an omitted build section with no overrides or
cache, and otherwise resolve named tools, environment changes and an
optional cache with a single safe key, variable name and nonnegative
free-byte floor. It MUST reject malformed entries, path components, reserved
FIREWEED_BIN or conflicting cache variable assignments with C01 naming the
setting without values.

### new:cache-access
Acquisition MUST create a missing owned cache and return its absolute
directory as the configured variable, reusing the same repository and key
across compatible callers. It MUST isolate different keys and repositories.
It MUST fail with actionable P01 before use when unavailable, not writable
or below the configured free-space floor.

### new:cache-inventory
Usage and cleanup planning MUST report owned keys, locations, bytes and
active use without mutation. Planning MUST identify only inactive owned
entries as removable. A live acquisition from any linked worktree MUST
protect its entry until released.

### new:cache-cleanup
Explicit cleanup MUST recheck ownership and active use at removal and return
only removed entries. It MUST refuse symlink escapes and unowned locations
with P01 without deleting their contents. It MUST preserve source, logs,
attempt refs and unrelated or active entries.

## Modified

## Removed

## Decisions

## Notes

Use private temporary Git repositories, two worktrees, simultaneous
acquisitions and a stale dry-run plan followed by acquisition. Check
missing, empty and unwritable locations, an impossible free-byte threshold,
symlink substitution and foreign directories. Never use the developer’s real
caches. A bare directory name alone is not ownership proof.
