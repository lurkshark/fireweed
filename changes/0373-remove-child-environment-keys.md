---
bases:
    GIT-012: 68ec35c3
module: gitstore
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
