---
module: assets
phase: applied
run: 20261228T114746-c49234383ce0777e54b8bf48
---

## Motivation

[Issue #47](https://github.com/lurkshark/fireweed/issues/47) asks how to drive Fireweed from a host such as Codex without
giving a worker control of its own approval.

## Interface

Add delegate to Help and CommandHelp. Include a reference coordinator
loop and example agent.host configuration. Preserve the manual and
command guides and the restricted audit playbook.

## Added

### AST-098
CommandHelp for delegate MUST contrast manual start, context, verify and
done with resumable dispatch. It MUST show a Codex coordinator loop for
a findings round and re-audit, specifying exactly what each session
receives and returns. It MUST describe the command auditor alternative.

### AST-099
The guide MUST distinguish host claims about fresh history and tool limits
from Fireweed input, zone and transition checks. It MUST explain refusal,
interruption, stale completion and owner recovery. It MUST identify the
command-only scope of doctor, drills and challenge review.

### AST-100
The guide MUST state that claims, invocations, saved attempts and
uncommitted edits exist only in the local clone and are lost with its
container. It MUST explain that a new clone can resume only from pushed phase
commits and that Fireweed never pushes. It MUST tell coordinators to allow
delegate complete the full verification time.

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
        save the returned ID outside the checkout before creating a session
        worker = role payload + checkout + permitted tools and zone limits
        auditor = self-contained audit payload only, no tools or files
        launch just the selected role with fresh history and required settings
        save the session identifier with that ID immediately after launch
        wait for completion or stop it at the deadline
        send outcome and session facts to delegate complete ID on stdin
        include Audit Markdown only for a successful verdict session
      follow the returned action, or delegate status after a failed call,
        preserving retries and owner stops

Use the worker payload only for that session. For an auditor, pass the
verdict packet as text, never a path into the checkout. In the example
the session trace is evals A, audit B with a finding, evals C with the
finding, audit D with the narrowed scope, then impl E after a pass.
If verification fails, request a new session even for a retry.
If a restart falls between launch and saving the session identifier, find and
stop any session started for that ID, then cancel and request again. Do not
report a session as stopped without checking.
Run delegate complete in the background when the host limits how long a
foreground command may run. If it is killed, delegate status reports an
interrupted completion. The owner resolves it with delegate cancel.
Pushing phase commits to survive a reclaimed container needs the owner's
instruction.
Worker confinement is a host claim and is not required. Zone checks inspect
the checkout and do not constrain what a worker reads or writes elsewhere.
A coordinator must never pass its conversation or control envelope into
a role. On Codex use an empty-history session, not a fork of this chat.
A shared checkout and instructions cannot enforce an auditor read boundary.
Stop if the host cannot disable tools. Do not claim a provider deleted
history. Show a 2 MiB file transfer, cancel and resume in an offline example.

The Help overview and command-page registration can be implemented in
`packages/assets/internal/content/content.go` and `packages/assets/internal/content/command_help.go`.
Both are implementation-writable. The existing public help functions expose
the new text.

Fail-first verification found that Help omits delegate and CommandHelp returns
an unknown-command error for AST-098, AST-099 and AST-100. Existing TypeScript
recipe evals also encountered subprocess EPERM errors in this sandbox.
## Audit

No findings; checked AST-098, AST-099, AST-100
## Provenance

- evals 2026-12-28T11:55:10.688393346Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=205 failing=3 passing=202
- audit 2026-12-28T11:55:29.908723853Z agent=codex fireweed=0.3.1 playbook=af82dfbbb21a41a13c693f48de95ff7540e3b1a20f18c8f6a1a65e0106b7dc96 tests=0 failing=0 passing=0
- impl 2026-12-28T12:48:48.376174435Z agent=codex fireweed=0.3.1 playbook=5f856d6bcab308b9ff1a8a7c03b9d2547744112aba81dd30dea8f61ec8062b03 tests=2234 failing=0 passing=2234

