---
bases:
    APP-195: a3880627
module: app
phase: applied
run: 20261230T045234-97fbea69b58a4e77f35d5a57
---

## Motivation

Coordinators must decide how to deliver a packet before starting the
auditor. A host can offer identical capabilities for strict and trusted
audits, so the flags in delegate request cannot identify that choice.

## Interface

Use HostEnvelope.AuditMode from deliver-trusted-audits. The existing
schema-1 envelope serializes runner fields directly. Keep their spelling
and the request and completion inputs, exit codes and payload transport.
Only the approved configuration selects the mode.

## Added

## Modified

### APP-195
delegate request MUST accept host capabilities for a held change and
return the envelope and local payload path without printing prompt bytes
as content. It MUST report strict or trusted for hosted audits only,
in plain output and data.envelope.AuditMode separately from declared
capabilities and Fireweed checks. delegate status MUST recover the current
ID, phase, remaining allowance and next action without dispatch or mutation,
including after a lost final response.

## Removed

## Decisions

## Notes

Reuse the CLI fixture after explain-delegate-stops. Add a separate APP-195
case. The existing lifecycle test also names unchanged APP-196 and APP-197,
so making that test fail would violate FLOW-183. JSON may already include
AuditMode after the runner change. Assert the plain mode for fail-first
and check the exact JSON key without the fixture's case folding.

Use separate approved strict and trusted fixtures with identical
capabilities. Read each pending request in both formats and check the same
ID and mode. Also exercise trusted with both denial flags false. The
fixture currently assumes both true for every auditor. Check actual
declarations and exclude prompt text and claims of verified isolation.
Worker envelopes omit AuditMode.

Try to select trusted via stdin on a strict project. Expect U01 and exit
2 for the unknown field. With only documented fields and insufficient
isolation, expect P01 and exit 1 before dispatch. Keep null JSON data,
the safe cause and status guidance on failure. For trusted delivery
submit a valid Markdown Audit from a fresh session and check that status
shows the ordinary verified transition. Retain the command audit case.

Eval verification passed with 570 passing cases and four fail-first
results, all mapped only to APP-195. Plain request output omitted the
approved mode in all three hosted-audit fixtures. The schema-1 mode,
request refusals, trusted completion, and status checks passed. The
missing plain rendering belongs in the implementation-writable
`packages/app/internal/entry/delegate.go`.
## Provenance

- evals 2026-12-30T05:06:01.875433243Z agent=codex fireweed=0.3.1 playbook=8166530e0229b7590dd653f9fa89410297de4d1dc86a99a4be123a7c6c8208a6 tests=574 failing=4 passing=570
- audit 2026-12-30T05:06:22.147601816Z agent=codex fireweed=0.3.1 playbook=d07165ee60a1dfc33c7fb7539847425d0d782bf03907a858ad0efd72bb5ac5e3 tests=0 failing=0 passing=0
- impl 2026-12-30T05:19:10.008676289Z agent=codex fireweed=0.3.1 playbook=207a5c2f00b27912675d61410b96197c1266336521f13d85cf071b47c901ffad tests=574 failing=0 passing=574

## Audit

No findings; checked APP-195
