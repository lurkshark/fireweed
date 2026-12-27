---
module: assets
---

## Motivation

[Issue #48](https://github.com/lurkshark/fireweed/issues/48) asks operators to see what a native client can enforce and what
still depends on a specific adapter, provider or external sandbox.

## Interface

Extend CommandHelp for next, run and doctor with the opt-in switches from
run-acp-phases and a tested configuration example. Keep the independent
command-only route from document-acpx-command-mode.

## Added

### new:acp-guide
Help for next and run MUST show independent ACP worker and auditor
selection, an example profile and a version-1 exchange including updates,
cancellation and cleanup. It MUST explain required setting refusal, fresh
attempts and the difference between session history and log retention.

### new:acp-trust
The guides MUST explain that the external process owns provider access
and its own tools, including how to confine audit reads and handle missing
authentication. Doctor help MUST disclose that its command probes do not
test native ACP. The guides MUST describe command-only drills, challenge
recovery and the separate host path.

## Modified

## Removed

## Decisions

## Notes

A profile supplements an existing command alias. For example, add these
settings to a project with registered writer and critic commands, a
trusted role-confining wrapper and audit enabled.

    agent:
      default: writer
      commands:
        writer: [writer-cli, "{prompt_file}"]
        critic: [critic-cli, "{prompt_file}"]
      acp:
        writer:
          argv: [codex-acp]
          model: gpt-5.4
          effort: high
          codex_ephemeral: true
        critic:
          argv: [codex-acp]
          codex_ephemeral: true
    audit: {enabled: true, agent: critic}

Use next --acp-worker for a command auditor, or run --acp-worker
--acp-audit for both. No flags selects the original commands.

    initialize(protocolVersion=1, no client FS or terminal) -> capabilities
    session/new(cwd=absolute role root, mcpServers=[]) -> sessionId, configOptions
    session/set_config_option(model) -> refreshed configOptions
    session/set_config_option(reasoning_effort) -> confirmed currentValue
    session/prompt(sessionId, one text block) -> session/update events
    session/request_permission -> cancelled outcome, fail closed
    normal response -> end_turn
    interruption -> session/cancel, bounded shutdown
    session/close if supported -> close stdin and reap peer

For a required ephemeral session check the initialize response at
agentCapabilities.sessionCapabilities._meta.ephemeral before setting
_meta.codex.ephemeral to true in session/new. Each retry starts over.
Check the actual catalog and reject unsupported values. A fresh session
alone says nothing about transcript deletion.

Released codex-acp 2.18.0 documents
[settings](https://github.com/agentclientprotocol/codex-acp/blob/17f365649b0fdda2a473268d67d3b62ad8539430/docs/session-options.md),
[ephemeral mode](https://github.com/agentclientprotocol/codex-acp/blob/17f365649b0fdda2a473268d67d3b62ad8539430/docs/ephemeral-sessions.md)
and [permissions](https://github.com/agentclientprotocol/codex-acp/blob/17f365649b0fdda2a473268d67d3b62ad8539430/docs/permissions.md).
Neither workspace-write nor client tool denial proves read confinement.
An operator-supplied sandbox must exclude the original checkout from
auditor reads. Use a trusted, preinstalled adapter and independent login.
Test help with offline parsing. Optional owner-approved compatibility
checks in a disposable fixture are separate from verification and CI.
