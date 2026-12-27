---
module: assets
---

## Motivation

[Issue #47](https://github.com/lurkshark/fireweed/issues/47) asks how to drive Fireweed from a host such as Codex without
giving a worker control of its own approval.

## Interface

Add delegate to Help and CommandHelp. Include a reference coordinator
loop and example agent.host configuration. Preserve the manual and
command guides and the restricted audit playbook.

## Added

### new:host-guide
CommandHelp for delegate MUST contrast manual start, context, verify and
done with resumable dispatch. It MUST show a Codex coordinator loop for
a findings round and re-audit, specifying exactly what each session
receives and returns. It MUST describe the command auditor alternative.

### new:host-trust
The guide MUST distinguish host claims about fresh history and tool limits
from Fireweed input, zone and transition checks. It MUST explain refusal,
interruption, stale completion and owner recovery. It MUST identify the
command-only scope of doctor, drills and challenge review.

## Modified

## Removed

## Decisions

## Notes

The manual path supplies claims, assigned IDs, full verification in Done
and phase commits. It gives no durable dispatch ID, host capability check
or duplicate delivery handling. Use the checked path below for delegation.

    agent:
      default: writer
      commands:
        writer: [local-worker, "{prompt_file}"]
        critic: [local-auditor, "{prompt_file}"]
      host:
        worker: {model: example}
        audit: {model: example}
    audit: {enabled: true, agent: critic}

Omit host.audit for the command auditor. The local commands remain usable
with next, run, doctor and drill. A host need not run the writer command.

Reference loop for a Codex coordinator, expressed as pseudocode.

    start approved change once
    repeat:
      inspect delegate status for this run before dispatch
      stop on applied, blocked, review, uncertainty or loss of authority
      if an ID is pending:
        reconnect to the recorded session and deliver its result, or
        cancel, confirm termination and reconcile before retry
        continue
      if command audit is due: delegate audit once and inspect its outcome
      otherwise:
        send host capabilities on stdin to delegate request --json
        save the returned ID locally before creating a fresh session
        worker = role payload + checkout + permitted tools and zone limits
        auditor = self-contained audit payload only, no tools or files
        launch just the selected role with fresh history and required settings
        wait for completion or stop it at the deadline
        send outcome and session facts to delegate complete ID on stdin
        include Audit Markdown only for a successful verdict session
      follow the returned action, preserving retries and owner stops

Use the worker payload only for that session. For an auditor, pass the
verdict packet as text, never a path into the checkout. In the example
the session trace is evals A, audit B with a finding, evals C with the
finding, audit D with the narrowed scope, then impl E after a pass.
If verification fails, request a new session even for a retry.
A coordinator must never pass its conversation or control envelope into
a role. On Codex use an empty-history session, not a fork of this chat.
A shared checkout and instructions cannot enforce an auditor read boundary.
Stop if the host cannot disable tools. Do not claim a provider deleted
history. Show a 2 MiB file transfer, cancel and resume in an offline example.
