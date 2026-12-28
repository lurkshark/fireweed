---
module: assets
phase: applied
run: 20261228T140339-47c17d1809fb9b659b50503c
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

### AST-101
The next guide MUST include an argv example of acpx exec using
{prompt_file}, explicit model, effort and adapter write mode, quiet output,
unattended permission and authentication policy, and zero client prompt
retries. It MUST explain the difference between a fresh invocation and
transcript retention.

### AST-102
The guide MUST explain how command status, partial logs and usage matching
reach Fireweed and which protocol events remain opaque. It MUST distinguish
client tool flags from an adapter sandbox and describe independent
credentials and restricted audit inputs. It MUST warn that a denied
permission request can fail an invocation after its edits are complete and
that raw JSON output can make the doctor reply check pass without a reply.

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
          --no-terminal, --prompt-retries, "0", --format, quiet,
          --model, gpt-5.4, exec, --config-option, mode=workspace-write,
          --config-option, reasoning_effort=high, --file, "{prompt_file}"]

Parse sample YAML and inspect argv without launching a real client.
Keep the alias off agent.stdin. Review local and project acpx policy,
which can override permission defaults. Supply a separate bounded auditor
with a wrapper confining reads. An adapter can still use native tools.

[acpx 0.27.4 CLI](https://github.com/openclaw/acpx/blob/v0.27.4/docs/CLI.md)
documents temporary exec records, file input and exits 0 success,
1 agent/protocol/runtime, 2 usage, 3 timeout, 4 missing session,
5 permission denial and 130 interruption. Fireweed sees child status
and appends stdout/stderr to local logs. JSON from the child would still be
opaque. Exit 3 alone is not a Fireweed usage stop. RUN-008 uses configured
final-line patterns. Keep logs private. A subprocess cannot guarantee
the provider discarded a transcript.

A trial of acpx 0.27.4 with a fake local agent showed two effects. JSON
output echoes the prompt, so FIREWEED_DOCTOR_OK appeared with exit 0 even
though the agent sent no text. Quiet output did not contain it. With
--deny-all, one denied request returned exit 5 after the agent had finished
its edit, which Next treats as an invocation failure under RUN-015.

The mode option and workspace-write value are specific to codex-acp and are
described in its [permissions guide](https://github.com/agentclientprotocol/codex-acp/blob/main/docs/permissions.md).
In that mode Codex can still ask the client for approval. Its agent mode
sends requests to an automatic reviewer, which may approve more than
--deny-all would. Leave that choice to the user.

Native ACP is deferred under #48. This change covers command-mode
documentation only. Record any gaps in capability negotiation, event
reporting or cancellation on the issue before revisiting native support.

Evals exercise `assets.CommandHelp("next")` and inspect the example as YAML
and argv. The sample above passes the argv assertions in isolation. The five
new cases fail against the current help, and controller `fireweed verify`
records fail-first evidence for AST-101 and AST-102. The same module run
reports unrelated TypeScript recipe failures where Node's `spawnSync`
returns `EPERM` in this sandbox.

Add the guide during implementation in the disposable file
`packages/assets/internal/content/command_help.go`.
## Audit

No findings; checked AST-101, AST-102
## Provenance

- evals 2026-12-28T14:09:09.404342364Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=210 failing=5 passing=205
- audit 2026-12-28T14:09:32.998526591Z agent=codex fireweed=0.3.1 playbook=af82dfbbb21a41a13c693f48de95ff7540e3b1a20f18c8f6a1a65e0106b7dc96 tests=0 failing=0 passing=0
- impl 2026-12-28T14:39:22.862483822Z agent=codex fireweed=0.3.1 playbook=5f856d6bcab308b9ff1a8a7c03b9d2547744112aba81dd30dea8f61ec8062b03 tests=2246 failing=0 passing=2246

