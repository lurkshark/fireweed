---
module: runner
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

### new:verdict-only-input
Hosted audit MUST require fresh history and enforced absence of tools
and filesystem access before delivery. Its self-contained payload MUST
include only the change, projected target spec, target evals, selected audit
playbook with pass and reconsideration scopes, and reply instructions. It
MUST refuse escaping links or an oversized payload before dispatch.

### new:verdict-only-instructions
Reply instructions MUST tell the auditor to return the Audit section as its
reply, taking precedence over embedded or custom playbook text that asks for
a file edit. On a retry they MUST include the latest audit submission failure
and, for missing explanations, the finding identities and example required by
RUN-083. They MUST NOT include worker context.

### new:verdict-only-output
CompleteHost MUST accept only a single Audit section for the outstanding
auditor ID and apply the ordinary Audit edit and verification rules. It
MUST reject worker submissions, outside edits and cross-session replay
without importing them. A formatting retry MUST preserve disputed findings.

### new:delegated-command-audit
For command audit RunCommandAudit MUST invoke only the approved auditor
in the fresh restricted workspace of RUN-045 through RUN-049. It MUST
return its bounded outcome without running implementation. An unavailable
mode MUST stop without substitution.

### new:delegated-convergence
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
