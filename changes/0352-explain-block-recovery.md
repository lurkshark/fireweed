---
module: assets
---

## Motivation

[Issue #37](https://github.com/lurkshark/fireweed/issues/37) shows why the
start help alone could not guide an operator from a released block to its
saved audit.

## Interface

## Added

### new:recover-help
Help MUST list recover and CommandHelp for recover MUST document `recover
<change> --attempt N --reason TEXT`, status inspection, preconditions, retry
after interruption and correction through normal verification. Start help
MUST distinguish ordinary --from-attempt from explicit blocked recovery.

## Modified

## Removed

## Decisions

## Notes

Include a runnable example for scene-book and explain why a block without an
attempt needs author attention. Exercise the common command-page
requirements of AST-061.
