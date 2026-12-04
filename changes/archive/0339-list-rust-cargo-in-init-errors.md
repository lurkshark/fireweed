---
bases:
    APP-055: 4e748363
module: app
phase: applied
run: 20261204T213927-e3e6538e1d6e47da9106ecb6
---

## Motivation

Users who omit required init inputs rely on the usage diagnostic to find an
available recipe. The built-in rust-cargo recipe needs to appear in that
diagnostic as well as in init help.

## Interface

Include rust-cargo in the required-input recipe choices reported by init.

## Added

## Modified

### APP-055
init MUST reject missing --recipe or --agent values, malformed options or extra
positional arguments with corrective U01 and exit 2 before creating files.
Missing-input messages MUST list valid recipe and agent choices, including the
rust-cargo recipe.

## Removed

## Decisions

## Notes

Apply after builtin-rust-cargo. Extend the existing public init usage eval with
the new choice and retain its checks for U01, exit 2, and absence of setup files.
The generic built-in init path already works for the new bundle. Include
rust-cargo in the existing built-in init CLI fixture so it also exercises
normal name-based selection independently of the missing-input case.

The focused APP-055 eval failed because both plain and JSON missing-input
diagnostics omitted `rust-cargo`. The named built-in selection case passed.
`fireweed verify list-rust-cargo-in-init-errors` accepted the fail-first
evidence in the evals phase. The diagnostic is defined by `initUsage` in
the implementation-writable `packages/app/internal/entry/entry.go`.
## Audit

No findings; checked APP-055
## Provenance

- evals 2026-12-04T21:49:26.280768Z agent=codex fireweed=0.3.0 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=416 failing=4 passing=412
- audit 2026-12-04T21:49:51.941122Z agent=codex fireweed=0.3.0 playbook=af82dfbbb21a41a13c693f48de95ff7540e3b1a20f18c8f6a1a65e0106b7dc96 tests=0 failing=0 passing=0
- impl 2026-12-04T21:58:47.604171Z agent=codex fireweed=0.3.0 playbook=5f856d6bcab308b9ff1a8a7c03b9d2547744112aba81dd30dea8f61ec8062b03 tests=416 failing=0 passing=416

