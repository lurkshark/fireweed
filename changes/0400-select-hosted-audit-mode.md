---
bases:
    PRJ-103: ddec23ac
    PRJ-104: abe24d94
module: project
---

## Motivation

Native subagents can run an independent audit without a second CLI login,
but some hosts cannot disable tools or filesystem access. Projects that
trust the auditor to follow instructions need an explicit choice that
leaves existing command and isolated audits unchanged.

## Interface

Keep ResolveHostPolicy and HostPolicy. Extend AuditDelivery with
AuditTrusted ("trusted") in project and its retained model. Keep
AuditToolFree ("tool-free") for strict delivery and retain AuditCommand
and AuditDisabled.

## Added

## Modified

### PRJ-103
ResolveHostPolicy MUST disable delegation when agent.host is absent. With
a worker mapping, which may be empty, it MUST select agent.default and
retain configured commands for ordinary execution. For enabled audit it
MUST select command delivery when agent.host.audit is absent, strict
delivery for a mapping with mode omitted or set to strict, and trusted
delivery only for an explicit mode of trusted.

### PRJ-104
Each hosted role MUST accept optional nonempty model and effort strings as
required selections. ResolveHostPolicy MUST accept mode only on
agent.host.audit and only as the exact string strict or trusted. It MUST
reject a present agent.host without a worker mapping, unknown host fields,
invalid role settings or invalid alias references with C01 naming the
setting without its value.

## Removed

## Decisions

## Notes

Load fixture YAML and assert the resolved delivery, aliases and required
selections. Compare an omitted audit mapping, an empty mapping and both
explicit modes. Repeat with identical models and distinct aliases. Check
that ordinary command and profile resolution still use the original shell
and argv templates, including default inheritance outside delegation.

For invalid modes try null, an empty string, a boolean, a collection,
wrong case, surrounding spaces and a private unknown value. Expect C01
naming agent.host.audit.mode without echoing the value. Reject mode on
the worker. Keep PRJ-105 coverage for disabled audit and missing or shared
auditor aliases with trusted delivery.
