---
module: checks
---

## Motivation

[Issue #35](https://github.com/lurkshark/fireweed/issues/35) shows that the
short fixed-reply doctor probes can pass before a large real launch fails. A
transport check should work offline and avoid sending megabytes to an agent.

## Interface

Add named transport checks to Doctor’s existing results. Use the selected
project profile for both the offline check and the ordinary fixed-reply
probe.

## Added

### new:offline-prompt-probe
With agent checks enabled, Doctor MUST exercise each selected prompt
delivery with a 2 MiB synthetic payload and a local byte-checking receiver
in place of the wrapper and agent. It MUST report role, transport, bytes and
outcome separately from the real probe, marking commands without a prompt
route untested. NoAgent MUST skip this check.

### new:probe-input
Doctor MUST supply the exact fixed-reply prompt on stdin for stdin aliases
through the configured wrapper. It MUST keep one real short invocation per
resolved role and preserve legacy substitutions and inheritance warnings.

### new:transport-warning
A failed offline transport check MUST produce C15 naming a remedy without
payload contents. An inline argument-size failure MUST be a warning when
only the synthetic input is oversized. Invalid selected transport settings
MUST fail the affected probe before launching its command.

## Modified

## Removed

## Decisions

## Notes

Exercise the same expansion and delivery path with a local receiver,
including a placeholder contributed by the wrapper. Distinguish commands
that take no prompt as untested. Count real calls and bound their input
sizes. Cover an inherited alias, explicit file auditor, oversize inline
worker and --no-agent. Preserve CHK-063 through CHK-067 and CHK-081 through
CHK-083.
