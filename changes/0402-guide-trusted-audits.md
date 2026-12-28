---
bases:
    AST-098: 9f937df2
    AST-099: 3ee43aa0
module: assets
---

## Motivation

Coordinators using native Codex subagents need to know when they may
supply a packet path and what to report when the host cannot disable
tools or file access. The current delegate guide requires enforced
isolation for every hosted audit.

## Interface

Update CommandHelp("delegate") for select-hosted-audit-mode and
deliver-trusted-audits. Extend the examples from document-delegate-json.
Keep the shared audit playbook and ordinary command guides unchanged.

## Added

### new:audit-mode-examples
Delegate help MUST show a trusted configuration with distinct command
aliases, model and effort for each role, and a matching request with
tools_disabled and filesystem_disabled false. It MUST explain that omitting
the hosted audit mapping selects command audit, while omitting mode within
the mapping or specifying strict selects strict delivery. It MUST explain
that strict requires both limits and never falls back to trusted.

## Modified

### AST-098
CommandHelp for delegate MUST contrast manual start, context, verify and
done with resumable dispatch and describe command audit. Its Codex loop
MUST show each fresh independent session's inputs, required selections and
replies through findings and re-audit. It MUST show strict delivery as
text and trusted delivery as text or, when necessary, a supplied packet
path with instructions to read only that packet, avoid further tools,
file access and edits, and return Audit Markdown.

### AST-099
The guide MUST distinguish truthful host declarations about fresh history
and access limits from Fireweed input, zone and transition checks, explaining
that explicit trusted mode relies on instructions and cannot enforce what
the auditor reads or which tools it uses. It MUST explain refusal,
interruption, stale completion and owner recovery. It MUST identify the
command-only scope of doctor, drills and challenge review.

## Removed

## Decisions

## Notes

Use this as an illustrative configuration. Keep model names out of policy.

    agent:
      default: writer
      commands:
        writer: [local-worker, "{prompt_file}"]
        critic: [local-auditor, "{prompt_file}"]
      host:
        worker: {model: gpt-6.2-sol, effort: high}
        audit: {model: gpt-6.3-astra, effort: high, mode: trusted}
    audit: {enabled: true, agent: critic}

    {"fresh_history": true, "cancellation": true,
     "models": ["gpt-6.2-sol", "gpt-6.3-astra"], "efforts": ["high"],
     "workspace_confined": false, "tools_disabled": false,
     "filesystem_disabled": false}

Parse the examples and check that the declared selections match. Keep the
strict example and qualify every instruction that currently requires
disabled tools and files or forbids a packet path. The coordinator checks
the delivery mode before launch. Never infer it from capability flags.

Check that the loop starts a fresh session even on retry, without inherited
conversation, worker context or the control envelope. For path delivery
give the auditor the restriction before it reads the packet. Pass only
the resulting Markdown verdict in the audit field of a successful
completion. A coordinator unable to trust the session should stop.
