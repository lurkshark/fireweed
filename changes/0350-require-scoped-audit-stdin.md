---
module: app
eval_fix:
    - APP-172
---

## Motivation

Now that repair-audit-formatting has applied, dropping the complete scope
section in transit could look like the former audit layout. APP-172 calls
for an exact check of the full prompt in both initialized Codex modes.

## Interface

## Added

## Modified

## Removed

## Decisions

## Notes

Remove the unscoped expectation from app-audit-scope-stdin. Build only the
complete scoped prompt from the restricted inputs and the known APP-001
scope. Compare raw stdin byte for byte in every phase, keeping the 2 MiB
payload, invocation, environment, isolation and successful lifecycle checks.
