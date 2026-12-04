---
bases:
    APP-055: 4e748363
module: app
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
