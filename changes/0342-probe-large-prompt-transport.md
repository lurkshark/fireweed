---
audit_rounds: 1
module: checks
phase: audit
run: 20261224T062512-f554b8d85909fffe2676eabb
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

### CHK-087
With agent checks enabled, Doctor MUST exercise each selected prompt
delivery with a 2 MiB synthetic payload and a local byte-checking receiver
in place of the wrapper and agent. It MUST report role, transport, bytes and
outcome separately from the real probe, marking commands without a prompt
route untested. NoAgent MUST skip this check.

### CHK-088
Doctor MUST supply the exact fixed-reply prompt on stdin for stdin aliases
through the configured wrapper. It MUST keep one real short invocation per
resolved role and preserve legacy substitutions and inheritance warnings.

### CHK-089
A failed offline transport check MUST produce C15 naming a remedy without
payload contents. An inline argument-size failure MUST be a warning when
only the synthetic input is oversized. Invalid selected transport settings
MUST fail the affected probe before launching its command.

## Modified

## Removed

## Decisions

Doctor repeats the UTF-8 string `λЖϟӜ` to form the 2 MiB synthetic payload.
A passing transport check includes the hexadecimal SHA-256 digest of the
bytes the local receiver read and checked.

## Notes

Exercise the same expansion and delivery path with a local receiver,
including a placeholder contributed by the wrapper. Distinguish commands
that take no prompt as untested. Count real calls and bound their input
sizes. Cover an inherited alias, explicit file auditor, oversize inline
worker and --no-agent. Preserve CHK-063 through CHK-067 and CHK-081 through
CHK-083.

Fail-first against the current implementation covered CHK-087 (missing named
transport checks), CHK-088 (the inherited alias received no prompt on stdin),
and CHK-089 (missing transport remedies and launches with invalid settings).
The NoAgent control passed. All three items can be implemented in the
disposable `packages/checks/internal/engine/` zone, where `doctor.go` owns
agent selection and probe execution.
## Provenance

- evals 2026-12-24T06:36:18.287522101Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=151 failing=8 passing=143
- audit 2026-12-24T06:41:41.757098991Z agent=manual fireweed=0.3.1 playbook=af82dfbbb21a41a13c693f48de95ff7540e3b1a20f18c8f6a1a65e0106b7dc96 tests=0 failing=0 passing=0
- evals 2026-12-24T06:51:17.3512051Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=151 failing=8 passing=143

## Audit

- CHK-087: "2 MiB synthetic payload and a local byte-checking receiver" — No assertion verifies that the local receiver received and checked the 2 MiB payload. Full clause: “With agent checks enabled, Doctor MUST exercise each selected prompt delivery with a 2 MiB synthetic payload and a local byte-checking receiver in place of the wrapper and agent.”
- CHK-089: "payload contents." — The diagnostic length assertion permits a C15 message containing a payload excerpt. Full clause: “A failed offline transport check MUST produce C15 naming a remedy without payload contents.”
