---
module: app
---

## Motivation

[Issue #39](https://github.com/lurkshark/fireweed/issues/39) reports large
differences between interactive and automatic inputs. Operators need the
mode and measured size to decide whether to change the input budget.

## Interface

## Added

### new:context-measurements
next and run MUST display the selected mode and measured prompt bytes for
each phase attempt in plain output and schema-1 outcomes. On a budget
refusal they MUST report the phase, actual and configured sizes and
corrective setting in diagnostics, leaving the claim available for
resumption.

## Modified

## Removed

## Decisions

## Notes

Use select-automatic-context. Check default and compact retries, a
pre-launch refusal and a clean usage stop. Confirm no raw prompt or
environment leaks and no change to the existing failure envelope.
