---
module: app
---

## Motivation

[Issue #35](https://github.com/lurkshark/fireweed/issues/35) reports that
Cue’s inline Codex profile could not launch large automatic
phases. Newly initialized projects should work without a manual wrapper.

## Interface

## Added

### new:codex-stdin-preset
For each Codex preset selected by init as worker or explicit auditor, init
MUST register `["codex", "exec", "-"]` and include its alias in the
agent.stdin list. It MUST leave inherited audit selection implicit and
exclude Claude and custom templates from that list.

### new:large-codex-lifecycle
On a newly initialized Codex project, next MUST deliver each full evals,
restricted audit and implementation prompt of at least 2 MiB exactly on
stdin without a prompt-sized argument or environment entry, and complete the
change when the agents and checks succeed.

## Modified

## Removed

## Decisions

## Notes

Use init, a temporary Git project, local hooks and a fake codex executable.
Pad permitted content common to all three phases, compare bytes including
quotes, Unicode, newlines and placeholder text, and prove audit isolation.
Check inherited and explicit Codex alongside a custom command. Keep APP-053
and APP-054 intact. Build on stream-agent-prompts and
assert-codex-profile-semantics.
