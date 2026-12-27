---
module: app
---

## Motivation

[Issue #48](https://github.com/lurkshark/fireweed/issues/48) asks for visible per-role progress and actionable stops without
breaking ordinary command users or exposing a protocol transcript.

## Interface

Accept --acp-worker and --acp-audit independently on next and run. Pass
the selections to run-acp-phases. Present event summaries through the
existing phase outcomes and retain the established schema-1 envelope.

## Added

### new:acp-switches
next and run MUST forward only explicitly selected ACP roles, preserving
existing options and command defaults. Repeated or misplaced ACP switches
MUST fail with U01 and exit 2 before dispatch. Invalid selected profiles
MUST identify the setting with C01 and exit 2 without launching a peer.

### new:acp-feedback
Plain execution MUST surface ordered safe progress and actionable failures
with alias, phase, attempt, transport, log reference when available and
next action. JSON MUST emit one schema-1 response retaining ordered events,
verification history and failure diagnostics with null failure data.
Both forms MUST exclude raw protocol messages and credentials.

### new:acp-exits
The CLI MUST preserve exit 0 for verified success, 1 for failed turns,
blocks or failed verification, and 3 for existing clean usage or time
stops. It MUST distinguish missing auth, rejected settings, permission
denial, protocol errors, disconnect, timeout and cancellation without
misclassifying a peer exit as a clean stop.

## Modified

## Removed

## Decisions

## Notes

Use guide-native-acp examples with fake executables on PATH. Run a
two-role success, a worker with a command auditor, a denied audit and
an interrupted run after one applied change. Check retained work, no
transcript or environment sentinel in output, one JSON document and a
budget warning that remains visible alongside tool progress. Exercise
unavailable adapter, wrong version, malformed frame, usage-pattern
match and --for expiry. Command-only flags and doctor --no-agent keep
their contracts. No live model calls, downloads or credentials.

This closes the proposed native milestone. Session reuse, ACP servers,
interactive approval, provider-specific authentication and additional
client tools remain outside it.
