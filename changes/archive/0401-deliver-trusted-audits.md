---
bases:
    RUN-109: "76785163"
    RUN-110: "33265901"
    RUN-113: 20bd1dfd
module: runner
phase: applied
run: 20261230T033428-a806b4de9a45f332da2e175a
---

## Motivation

A coordinator using native subagents can provide a fresh auditor with the
required model and effort but cannot always enforce tool and file limits.
It needs to deliver the restricted packet without overstating those
capabilities or weakening strict audits.

## Interface

Use HostPolicy.AuditDelivery from select-hosted-audit-mode. Add the string
AuditMode to HostEnvelope for the coordinator. Keep ContextMode for prompt
selection and omit the empty AuditMode when encoding worker envelopes.
Reuse PayloadPath, HostCapabilities and CompleteHostRequest.AuditReply.
Keep the current invocation, cancellation and settlement interfaces.

## Added

### RUN-116
For each hosted audit RequestHost MUST require FreshHistory for an
independent session and support for any required auditor model and effort.
It MUST require both ToolsDisabled and FilesystemDisabled for AuditToolFree
and accept every combination for AuditTrusted. Missing required support
MUST yield P01 identifying the requirement and remedy without reservation,
delivery or fallback.

### RUN-117
On initial delivery and recovery, RequestHost MUST set AuditMode from
the held approved snapshot, reporting strict for AuditToolFree, trusted
for AuditTrusted and an empty string for workers. It MUST preserve the
request's capability declarations, including false flags, separately from
Fireweed checks. It MUST NOT report isolation as verified.

## Modified

### RUN-109
For strict and trusted audits the self-contained packet MUST contain
the change, projected target spec, full target evals, selected audit
playbook with pass and reconsideration scopes, and reply instructions
including any RUN-110 retry feedback. RequestHost MUST exclude all other
inputs including worker context and leave the envelope's Workspace empty.
It MUST refuse escaping links or an oversized packet before dispatch.

### RUN-110
Hosted instructions MUST require only a Markdown Audit section in reply
and override conflicting playbook directions. Trusted instructions MUST
restrict review to supplied material, permit reading the designated packet
at its supplied path only when needed for delivery, and forbid all edits
and other tool or filesystem access. Retries MUST include the latest
submission failure and, for missing explanations, the finding identities
and example required by RUN-083.

### RUN-113
Command, strict and trusted audits MUST enforce the existing findings
scope, audit rounds and independent audit and impl allowances after
restart. A return to evals MUST deliver prior findings to a fresh worker.
An untestable clause or excess round MUST preserve Questions and stop at
the ordinary review block.

## Removed

## Decisions

## Notes

Reuse the public delegated audit helpers. Keep failing trusted cases under
changed IDs only (FLOW-183). In particular, the existing explanation retry
test also names unchanged RUN-111. The fixture treats every mode except
"verdict" as command audit and its assertion assumes both flags true.
Parameterize those helpers without weakening the strict assertions. Share
held fixtures for refusal checks to stay within the runner time budget.
Use verdictCompletion and assertAuditOutcome for audits. Supply the
fixture root for status and cancellation. The worker helpers expect a
nonempty Workspace.

For omitted mode and explicit strict, withhold each isolation flag in
turn, then offer both. Check refusal even with workspace confinement and
on a pending request with reduced capabilities. Keep its ID and deadline.
Editing the checkout to trusted cannot authorize delivery. In trusted mode
vary the flags independently and check Declared, Checked and AuditMode.
Withhold FreshHistory, the required model or effort separately. Check P01,
no spent attempt and no command launch. Retain RUN-101 worker requirements.

Inspect PayloadPath with compact workers and a playbook requesting other
reads and edits. Check that trusted restrictions override it, including
on retry. Check the full eval bodies and exclude implementation,
interfaces, SYSTEM.md, foreign evals, worker prompts and the envelope.
Check escaping links and count instructions and feedback against the byte
limit. Recovery returns the same packet. Keep strict delivery text-only
with no path permission. The coordinator supplies the trusted path
separately. RunCommandAudit stays unavailable for both hosted modes.

Reject reused sessions, wrong settings, outside edits and extra reply
sections under RUN-104 and RUN-111. For a charged P09 retry submit a single
Audit section with a missing explanation. Preserve its finding through
repair, correction and scoped re-audit. Use enough attempts for all three
audits. A fresh pass with No findings and all Checked IDs advances once
to impl even on exact redelivery.

Keep existing round limits and Questions. Check that cancellation closes
the packet, rejects late completion and requires the stop report before
replacement. Preserve verify-admitted-deliveries and block-final-host-failure
for admitted results, including saved work and recovery on exhaustion.

The owner approved restarting this change from 0400 after the previous
implementation was blocked by the frozen interface. HostEnvelope.AuditMode
is now declared during evals. Assert its typed value directly as well as
the omission of the empty field in encoded worker envelopes.

Carry forward both observations from the earlier audit. For RUN-109,
verify the added clause within the projected spec itself in both modes.
The change text already includes that clause. For RUN-110, check on
initial delivery and retry that the only read permitted is at the supplied
packet path and only when needed for delivery. Permission to read any
path for verification must fail the check.

`fireweed verify deliver-trusted-audits --json` passed in evals with 414
passing cases and 17 fail-first cases. Those failures map to RUN-109,
RUN-110, RUN-113, RUN-116 and RUN-117. The baseline refuses trusted
delivery and reports an empty AuditMode for strict delivery. Focused
reruns confirmed the same failures after tightening the packet and
capability assertions. The workflow admitted-delivery deadline tests passed.
Verify reported the existing RUN-093 case-count warning.

The declared HostEnvelope field compiles against the baseline. The
implementation-writable delivery and recovery paths are in
`packages/runner/internal/next/host.go`, and the hosted instructions and
retry feedback are in `packages/runner/internal/next/host_audit.go`.
## Provenance

- evals 2026-12-30T03:56:58.191862245Z agent=codex fireweed=0.3.1 playbook=8166530e0229b7590dd653f9fa89410297de4d1dc86a99a4be123a7c6c8208a6 tests=431 failing=17 passing=414
- audit 2026-12-30T03:57:23.156699204Z agent=codex fireweed=0.3.1 playbook=d07165ee60a1dfc33c7fb7539847425d0d782bf03907a858ad0efd72bb5ac5e3 tests=0 failing=0 passing=0
- impl 2026-12-30T04:23:58.107146072Z agent=codex fireweed=0.3.1 playbook=207a5c2f00b27912675d61410b96197c1266336521f13d85cf071b47c901ffad tests=1008 failing=0 passing=1008

## Audit

No findings; checked RUN-116, RUN-117, RUN-109, RUN-110, RUN-113
