---
module: assets
---

## Motivation

[Issue #43](https://github.com/lurkshark/fireweed/issues/43) reports three
full suite runs for a single unchanged manual submission. The existing
combined command can avoid that cost if the controller and worker know who
runs the full check.

## Interface

## Added

### new:manual-checks
CommandHelp for done and verify MUST describe a manual path with optional
worker quick feedback and one controller done for full verification and
transition. It MUST explain that quick checks cannot authorize a commit and
that explicit verify, repeated done and CI perform fresh checks.

## Modified

## Removed

## Decisions

## Notes

Check both help pages, including retry after a failed done. Preserve
project-specific worker verification instructions and RUN-014. Do not
suggest workers run lifecycle mutators.
