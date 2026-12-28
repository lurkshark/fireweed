---
module: runner
phase: applied
run: 20261228T104133-4abaf623c61da0ef4ac2ee4a
---

## Motivation

[Issue #47](https://github.com/lurkshark/fireweed/issues/47) needs independent re-audit when the host can provide either an
isolated verdict session or only a worker and an external command auditor.

## Interface

Extend RequestHost and CompleteHost to audit. Add RunCommandAudit for the
approved command mode of a held delegated run. Use the same completion
accounting as settle-host-worker-results. The host verdict is Markdown for
the Audit section alone and never a replacement change file.

## Added

### RUN-109
Hosted audit MUST require fresh history and enforced absence of tools
and filesystem access before delivery. Its self-contained payload MUST
include only the change, projected target spec, target evals, selected audit
playbook with pass and reconsideration scopes, and reply instructions. It
MUST refuse escaping links or an oversized payload before dispatch.

### RUN-110
Reply instructions MUST tell the auditor to return the Audit section as its
reply, taking precedence over embedded or custom playbook text that asks for
a file edit. On a retry they MUST include the latest audit submission failure
and, for missing explanations, the finding identities and example required by
RUN-083. They MUST NOT include worker context.

### RUN-111
CompleteHost MUST accept only a single Audit section for the outstanding
auditor ID and apply the ordinary Audit edit and verification rules. It
MUST reject worker submissions, outside edits and cross-session replay
without importing them. A formatting retry MUST preserve disputed findings.

### RUN-112
For command audit RunCommandAudit MUST invoke only the approved auditor
in the fresh restricted workspace of RUN-045 through RUN-049. It MUST
return its bounded outcome without running implementation. An unavailable
mode MUST stop without substitution.

### RUN-113
Both audit modes MUST enforce the existing findings scope, audit rounds
and independent audit and impl allowances after restart. A return to evals MUST
deliver prior findings to a fresh worker. An untestable clause or excess
round MUST preserve Questions and stop at the ordinary review block.

## Modified

## Removed

## Decisions

## Notes

Test both paths using the same fixture through evals, a finding, a
correction, scoped re-audit and implementation. In verdict mode include
all permitted eval bodies even for compact workers. No tool can open an
inventory. Test a shared-workspace host with read access, a symlink to
implementation, invalid Markdown and repeated session identity. Read the
payload with the built-in playbook and with a project override. Return a
finding without an explanation and check that the retry payload is enough to
repair it. In
command mode use a bounded fake auditor to inspect independent Git history,
verify cleanup on failure and reject changes outside Audit. Audit edits
pass through ApplyAuditEdit, AuditScope and P09. Preserve owner stops.
Use fresh sessions even when worker and auditor models are identical.

RUN-109 and RUN-110 can use the restricted input and prompt helpers in
`packages/runner/internal/next/audit.go` from hosted delivery in `host.go`.
RUN-111 can extend `host_settlement.go` and the hosted retry path. RUN-112 can
replace the disposable stub in `command_audit.go` and reuse the restricted
workspace helpers in `audit.go`. RUN-113 can share the existing hosted
reservation and settlement accounting across both audit modes.

The focused runner evals establish fail-first evidence for RUN-109 through
RUN-113. They reach a held audit through hosted eval completion. The baseline
refuses hosted audit delivery, settles a worker submission carrying an Audit
reply, and reaches the command-audit stub. The shared fixture also
completed a calibration through the existing workflow API, including the
scoped P09 failure, the passing re-audit, and implementation retry.

Controller verify passed the evals step. The report has 389 passing and 31
expected failing cases. It recorded the existing RUN-093 B02 warning for 17
cases against the limit of 15.
## Provenance

- evals 2026-12-28T11:03:20.060411323Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=420 failing=33 passing=387
- audit 2026-12-28T11:03:43.720073116Z agent=codex fireweed=0.3.1 playbook=af82dfbbb21a41a13c693f48de95ff7540e3b1a20f18c8f6a1a65e0106b7dc96 tests=0 failing=0 passing=0
- impl 2026-12-28T11:47:33.741332172Z agent=codex fireweed=0.3.1 playbook=5f856d6bcab308b9ff1a8a7c03b9d2547744112aba81dd30dea8f61ec8062b03 tests=969 failing=0 passing=969

## Audit

No findings; checked RUN-109, RUN-110, RUN-111, RUN-112, RUN-113
