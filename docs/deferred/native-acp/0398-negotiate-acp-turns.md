---
module: runner
---

## Motivation

[Issue #48](https://github.com/lurkshark/fireweed/issues/48) needs confirmation of required session settings and exact prompt
delivery. A successful child exit alone cannot establish either.

## Interface

Expose InvokeACP using AgentRequest, resolve-acp-profiles and
exchange-child-stdio. Return transport acp, byte count, bounded progress
facts and a typed terminal cause. Use a fresh local stdio peer for each
call. Keep InvokeAgent for command profiles.

## Added

### new:acp-session
InvokeACP MUST negotiate ACP version 1 with client filesystem and terminal
capabilities disabled. It MUST establish one fresh session with the
absolute role workspace and empty mcpServers before prompting. It MUST
reject incompatible versions or missing required capabilities without
sending prompt content.

### new:acp-options
InvokeACP MUST select required model then reasoning_effort using offered
option IDs and refreshed session settings, checking the resulting values
before prompting. Unsupported or rejected selections MUST fail without
fallback. Required Codex ephemeral mode MUST be advertised and requested
at session creation or fail closed.

### new:acp-prompt
InvokeACP MUST deliver one exact multiline text block through
session/prompt for the new session without prompt data in argv or
environment. It MUST correlate responses with requests and updates with
the session. It MUST require a matching end_turn and clean process
completion for success.

## Modified

## Removed

## Decisions

## Notes

Use a bounded fake peer speaking newline-delimited UTF-8 JSON-RPC 2.0.
Test a 2 MiB Unicode prompt with embedded line breaks and quotes, duplicate
response, wrong session, disjoint request IDs and a model change that
removes a previously offered effort. Do not call session/load or resume.
Close a session only if advertised, close stdin, wait within the request
deadline and release resources. Verify success even when close is absent.

[ACP v1 setup](https://agentclientprotocol.com/protocol/v1/session-setup)
and [options](https://agentclientprotocol.com/protocol/v1/session-config-options)
define the session and option exchanges. Wire version 1 is stable per the
[protocol repository](https://github.com/agentclientprotocol/agent-client-protocol).
The schema release has a separate version. [coder/acp-go-sdk v0.20.0](https://github.com/coder/acp-go-sdk/tree/v0.20.0)
targets schema 1.32.0 and wire 1. Its go.mod requires Go 1.21 with no
other modules, compatible with this project's Go 1.23 floor.

If native ACP resumes, prefer the SDK's typed client connection and
generated protocol types. This reduces maintenance of JSON-RPC framing,
request correlation and protocol updates. Keep process supervision,
audit isolation, retry accounting and verification in Fireweed.
Check extension metadata, cancellation, session close and log redaction
against a fake peer before adopting a pinned version. Have the owner
approve the dependency and prepare go.mod separately before execution.
