---
eval_fix:
    - APP-172
module: app
phase: applied
run: 20261225T025911-bd8e54d44ce7b676b2591005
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
## Audit

No findings; checked APP-172
## Provenance

- evals 2026-12-25T03:05:52.40034378Z agent=manual fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=427 failing=0 passing=427
- audit 2026-12-25T03:06:17.654813099Z agent=codex fireweed=0.3.1 playbook=5fb8f9f7ea35163f3d00e4c9bbb023f8590c203523f3202a154d6722a37edd35 tests=0 failing=0 passing=0
- impl 2026-12-25T03:19:43.411708856Z agent=codex fireweed=0.3.1 playbook=5f856d6bcab308b9ff1a8a7c03b9d2547744112aba81dd30dea8f61ec8062b03 tests=427 failing=0 passing=427

