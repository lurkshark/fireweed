---
bases:
    GIT-012: 68ec35c3
module: gitstore
phase: applied
run: 20261226T023913-a5e77a4376751d9e149dcc02
---

## Motivation

[Issue #42](https://github.com/lurkshark/fireweed/issues/42) reports that
Cue had to unset provider credentials for sandboxed workers. An inherited
variable set to an empty string can still be detected as present.

## Interface

Add UnsetEnv []string to Request. An explicitly removed name wins over a
supplied value. Existing callers omitting the field keep their current
semantics.

## Added

## Modified

### GIT-012
Run MUST inherit the caller’s environment and apply Request.Env as
per-variable overrides for the child. It MUST omit every key named in
Request.UnsetEnv even if also supplied in Env. Other inherited keys MUST
retain their values, distinguishing an empty override from an absent key.

## Removed

## Decisions

## Notes

Use a local child that reports presence and equality for synthetic
variables. Check inherited, overridden, blank, removed and conflicting names
and prove the parent is unaffected. Never inspect actual secrets.

Fail-first verification for GIT-012 passed in the evals phase. The new eval
observed both removal-listed keys in the child, including the key also supplied
in Env. The existing override cases passed.

Implement environment filtering in `packages/gitstore/internal/local/local.go`.
## Provenance

- evals 2026-12-26T02:41:14.712035199Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=20 failing=1 passing=19
- audit 2026-12-26T02:41:25.479812549Z agent=codex fireweed=0.3.1 playbook=5fb8f9f7ea35163f3d00e4c9bbb023f8590c203523f3202a154d6722a37edd35 tests=0 failing=0 passing=0
- impl 2026-12-26T03:14:42.900122722Z agent=codex fireweed=0.3.1 playbook=5f856d6bcab308b9ff1a8a7c03b9d2547744112aba81dd30dea8f61ec8062b03 tests=1743 failing=0 passing=1743

## Audit

No findings; checked GIT-012
