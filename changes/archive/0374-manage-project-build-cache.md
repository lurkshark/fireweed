---
module: project
phase: applied
run: 20261226T031444-f01e580b275411845c13dc81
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

### PRJ-096
ResolveBuildPolicy MUST accept an omitted build section with no overrides or
cache, and otherwise resolve named tools, environment changes and an
optional cache with a single safe key, variable name and nonnegative
free-byte floor. It MUST reject malformed entries, path components, reserved
FIREWEED_BIN or conflicting cache variable assignments with C01 naming the
setting without values.

### PRJ-097
Acquisition MUST create a missing owned cache and return its absolute
directory as the configured variable, reusing the same repository and key
across compatible callers. It MUST isolate different keys and repositories.
It MUST fail with actionable P01 before use when unavailable, not writable
or below the configured free-space floor.

### PRJ-098
Usage and cleanup planning MUST report owned keys, locations, bytes and
active use without mutation. Planning MUST identify only inactive owned
entries as removable. A live acquisition from any linked worktree MUST
protect its entry until released.

### PRJ-099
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

`fireweed verify manage-project-build-cache` recorded fail-first assertions
for PRJ-096 through PRJ-099. The public API delegates to disposable stubs in
`packages/project/internal/buildcache/stub.go` for all four specs.
## Provenance

- evals 2026-12-26T03:22:06.648098777Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=394 failing=17 passing=377
- audit 2026-12-26T03:22:20.6670635Z agent=codex fireweed=0.3.1 playbook=5fb8f9f7ea35163f3d00e4c9bbb023f8590c203523f3202a154d6722a37edd35 tests=0 failing=0 passing=0
- impl 2026-12-26T04:00:27.588906287Z agent=codex fireweed=0.3.1 playbook=5f856d6bcab308b9ff1a8a7c03b9d2547744112aba81dd30dea8f61ec8062b03 tests=1740 failing=0 passing=1740

## Audit

No findings; checked PRJ-096, PRJ-097, PRJ-098, PRJ-099
