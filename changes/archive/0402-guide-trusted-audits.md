---
bases:
    AST-098: 9f937df2
    AST-099: 3ee43aa0
module: assets
phase: applied
run: 20261230T042417-f35cde08ef175be14c7b8feb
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

### AST-106
Delegate help MUST show mode trusted in a hosted audit mapping with
distinct command aliases, model and effort for each role, and a matching
request with tools_disabled and filesystem_disabled false. It MUST explain
that omitting the mapping selects command audit, while omitting mode in
the mapping or specifying strict selects strict delivery. It MUST require
both flags true only for strict and rule out fallback to trusted.

## Modified

### AST-098
CommandHelp for delegate MUST contrast manual start, context, verify and
done with resumable dispatch and describe command audit. Its Codex loop
MUST show each independent empty-history session's inputs, required
selections and replies through findings and re-audit. It MUST show packet
text for either hosted mode and, only when needed for trusted delivery,
the supplied path with instructions to read only that packet, avoid
further tools, file access and edits, and return Audit Markdown.

### AST-099
The guide MUST distinguish host declarations from Fireweed input, zone
and transition checks, explaining that hosts report fresh history and
actual restrictions and that trusted instructions cannot enforce tool or
file limits. It MUST explain refusal, interruption, stale completion and
owner recovery. It MUST identify the command-only scope of doctor, drills
and challenge review.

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

Parse the YAML and JSON from CommandHelp and compare selections. Retain
the strict request and completion examples from document-delegate-json.
Keep the first trusted request free of stopped_invocation_id. Check the
whole guide for unconditional isolation requirements, including the
refusal advice. Preserve the worker cancellation requirement, invocation
deadline, stop reports and owner recovery guidance.

The coordinator reads AuditMode from the request result before launch.
It never selects a mode via stdin or infers one from capabilities. Keep
the conversation and control envelope out of all sessions and worker
context out of audits. Use a fresh session even on retry. For path
delivery give the restriction before the first read. If the packet is
unreadable, stop instead of exploring the checkout. Submit the verdict
in audit only on successful completion. Keep the built-in playbook's
file-edit instruction subordinate to the hosted reply instructions.

The delegate evals parse the displayed configuration and requests and compare
the hosted selections. The baseline fails the new coverage for AST-098,
AST-099 and AST-106. The existing strict JSON, completion and deadline checks
pass. The implementation can update the delegate page in
`packages/assets/internal/content/command_help.go` through the existing
`CommandHelp` entry point.

Controller verification generated the expected failing cases for the three
assigned IDs. Full verification stopped at the unrelated AST-053 TypeScript
recipe baseline. A standalone rerun reproduced Node reporting `EPERM` from
`spawnSync`.
## Audit

No findings; checked AST-106, AST-098, AST-099
## Provenance

- evals 2026-12-30T04:30:54.529436313Z agent=codex fireweed=0.3.1 playbook=8166530e0229b7590dd653f9fa89410297de4d1dc86a99a4be123a7c6c8208a6 tests=216 failing=4 passing=212
- audit 2026-12-30T04:31:12.091070862Z agent=codex fireweed=0.3.1 playbook=d07165ee60a1dfc33c7fb7539847425d0d782bf03907a858ad0efd72bb5ac5e3 tests=0 failing=0 passing=0
- impl 2026-12-30T04:52:17.695035815Z agent=codex fireweed=0.3.1 playbook=207a5c2f00b27912675d61410b96197c1266336521f13d85cf071b47c901ffad tests=2305 failing=0 passing=2305

