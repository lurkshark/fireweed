---
bases:
    APP-195: a3880627
module: app
---

## Motivation

Coordinators must decide how to deliver a packet before starting the
auditor. A host can offer identical capabilities for strict and trusted
audits, so the flags in delegate request cannot identify that choice.

## Interface

Expose the AuditMode from deliver-trusted-audits in the existing schema-1
request envelope and plain output. Keep the request and completion inputs,
exit codes and payload transport unchanged. Only approved configuration
selects the mode.

## Added

## Modified

### APP-195
delegate request MUST accept host capabilities for a held change and
return the envelope and local payload path without printing prompt bytes
as content. For hosted audits it MUST show strict or trusted delivery in
plain output and the JSON envelope separately from declared capabilities
and Fireweed checks. delegate status MUST recover the current ID, phase,
remaining allowance and next action without dispatch or mutation,
including after a lost final response.

## Removed

## Decisions

## Notes

Extend the delegate CLI fixture after explain-delegate-stops. Read the
same pending request in both formats. Compare strict and trusted with
identical capabilities, then request trusted with both denial flags false.
Check their reported values, the mode and the absence of prompt text or
any assertion of verified isolation. A worker has no audit mode.

Try to select trusted via stdin on a strict project. Expect the existing
unknown-field refusal. With only the documented fields and insufficient
isolation, expect refusal before dispatch. For trusted delivery, submit a
valid Markdown Audit from a fresh session and check that delegate status
shows the ordinary verified transition. Retain the command audit case.
