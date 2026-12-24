---
module: assets
---

## Motivation

[Issue #41](https://github.com/lurkshark/fireweed/issues/41) reports that
Cue had to maintain a list of temporarily unreachable cases manually.
Authors need a declaration example that keeps ordinary coverage enforced.

## Interface

## Added

### new:conditional-guidance
The author-change and evals playbooks MUST show a conditional_cases
declaration identifying a single JUnit case, ID, prerequisite slug and
reason. They MUST explain separate coverage and fail-first for reachable
behavior and mandatory execution when the prerequisite lands.

## Modified

## Removed

## Decisions

## Notes

Use the scene-book and reading-glossary example. Show the exact id,
classname, name, requires and reason keys accepted by
declare-conditional-cases. Explain that a command availability guard cannot
keep skipping after activation.
