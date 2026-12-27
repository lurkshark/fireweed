---
module: assets
---

## Motivation

[Issue #48](https://github.com/lurkshark/fireweed/issues/48) asks which external-agent needs the existing command interface
can meet. A project with a local adapter can try one fresh session per
attempt without waiting for a native client.

## Interface

Extend CommandHelp for next with an opt-in acpx example using the current
agent.commands format and a local executable. Keep the built-in presets,
doctor probes and prompt transport rules unchanged.

## Added

### new:acpx-command
The next guide MUST include an argv example of acpx exec using
{prompt_file}, explicit model and effort, unattended permission and
authentication policy, and zero client prompt retries. It MUST explain
the difference between a fresh invocation and transcript retention.

### new:acpx-boundaries
The guide MUST explain how command status, partial logs and usage matching
reach Fireweed and which protocol events remain opaque. It MUST distinguish
client tool flags from an adapter sandbox and describe independent
credentials and restricted audit inputs.

## Modified

## Removed

## Decisions

## Notes

First milestone for #48. An existing command can move large prompts,
start a temporary session and fail on rejected settings. Example with
preinstalled, version-pinned executables and illustrative option IDs.

    agent:
      default: external
      commands:
        external: [acpx, --agent, codex-acp, --auth-policy, fail,
          --deny-all, --non-interactive-permissions, fail, --no-fs,
          --no-terminal, --prompt-retries, "0", --format, json,
          --model, gpt-5.4, exec, --config-option, reasoning_effort=high,
          --file, "{prompt_file}"]

Parse sample YAML and inspect argv without launching a real client.
Keep the alias off agent.stdin. Review local and project acpx policy,
which can override permission defaults. Supply a separate bounded auditor
with a wrapper confining reads. An adapter can still use native tools.

[acpx 0.27.4 CLI](https://github.com/openclaw/acpx/blob/v0.27.4/docs/CLI.md)
documents temporary exec records, file input and exits 0 success,
1 agent/protocol/runtime, 2 usage, 3 timeout, 4 missing session,
5 permission denial and 130 interruption. Fireweed sees child status
and appends stdout/stderr to local logs. JSON from the child is still
opaque. Exit 3 alone is not a Fireweed usage stop. RUN-008 uses configured
final-line patterns. Keep logs private. A subprocess cannot guarantee
the provider discarded a transcript.

Owner decision before the native tranche starting with resolve-acp-profiles:
is direct capability negotiation, event reporting and turn cancellation
worth maintaining a client? The command example is useful independently.
