---
bases:
    RUN-109: "76785163"
    RUN-110: "33265901"
    RUN-113: 20bd1dfd
module: runner
---

## Motivation

A coordinator using native subagents can provide a fresh auditor with the
required model and effort but cannot always enforce tool and file limits.
It needs to deliver the restricted packet without overstating those
capabilities or weakening strict audits.

## Interface

Use the approved policy from select-hosted-audit-mode. Add AuditMode to
HostEnvelope for the coordinator, with values "strict" and "trusted" for
audits and no value for workers. Keep ContextMode for prompt selection.
Reuse PayloadPath, HostCapabilities and CompleteHostRequest.AuditReply.
Keep the current invocation, cancellation and settlement interfaces.

## Added

### new:audit-capabilities
For every hosted audit RequestHost MUST require host support for a fresh
independent session with empty history and the configured model and effort.
It MUST require both ToolsDisabled and FilesystemDisabled for strict
delivery and accept either or both as false only for approved trusted
delivery. Missing required support MUST yield P01 identifying the
requirement without dispatch or substitution.

### new:audit-envelope
On initial delivery and recovery, RequestHost MUST identify the approved
hosted audit mode in the envelope independently of the capabilities offered.
It MUST preserve the host's actual declarations, including false tool and
filesystem flags, separately from Fireweed checks. It MUST NOT report
isolation as verified.

## Modified

### RUN-109
For strict and trusted audits the self-contained packet MUST include only
the change, projected target spec, full target evals, selected audit
playbook with pass and reconsideration scopes, and reply instructions.
RequestHost MUST exclude worker context and leave the envelope's Workspace
field empty. It MUST refuse escaping links or an oversized payload before
dispatch.

### RUN-110
Hosted instructions MUST require only a Markdown Audit section in reply,
overriding playbook edit directions. Trusted instructions MUST limit review
to the packet, allow reading it at the supplied path only if needed for
delivery, and forbid all other tool use, filesystem access and edits.
Retries MUST include the latest submission failure and, for missing
explanations, the finding identities and example required by RUN-083.

### RUN-113
Command, strict and trusted audits MUST enforce the existing findings
scope, audit rounds and independent audit and impl allowances after
restart. A return to evals MUST deliver prior findings to a fresh worker.
An untestable clause or excess round MUST preserve Questions and stop at
the ordinary review block.

## Removed

## Decisions

## Notes

Extend the public delegated audit fixtures with a fake host. For omitted
mode and explicit strict, deny each isolation capability in turn, including
with workspace confinement. Expect no reservation or command launch. Allow
both flags false for trusted, then offer both and check that the mode stays
trusted. Withhold fresh history, the required model or effort separately.
Try a conflicting checkout setting against the approved configuration.

Inspect the packet with compact workers and an overriding playbook asking
for edits. Include both eval bodies and exclude implementation, interfaces,
SYSTEM.md, foreign evals, worker prompts and the control envelope on every
attempt. Check link and size refusals. Recover the same ID, bytes and
deadline. Read only the returned PayloadPath to simulate delivery. The
coordinator can also pass those bytes inline.

Exercise RUN-104 and RUN-111 with a reused worker session, mismatched
settings, outside edits and malformed Markdown. Check P09 repair retains
disputed findings. Drive a trusted finding through correction and a fresh
scoped re-audit. Submit one passing `## Audit` with No findings and the full
Checked IDs list. Expect one verified advance to impl even after redelivery.
Reuse the existing restart, round limit, cancellation, late completion and
final failure fixtures, including recovery after block-final-host-failure.
Keep command audit and strict verdict coverage.
