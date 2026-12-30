---
bases:
    PRJ-103: ddec23ac
    PRJ-104: abe24d94
module: project
phase: applied
run: 20261229T012350-c3f93cfb211026ea09389a16
---

## Motivation

Native subagents can run an independent audit without a second CLI login,
but some hosts cannot disable tools or filesystem access. Projects that
trust the auditor to follow instructions need an explicit choice that
leaves existing command and isolated audits unchanged. A misspelling
should surface in fireweed check before a coordinator requests work.

## Interface

Keep ResolveHostPolicy and HostPolicy. Extend AuditDelivery with
AuditTrusted ("trusted") in project and its retained model. Keep
AuditToolFree ("tool-free") for strict delivery and retain AuditCommand
and AuditDisabled.

## Added

### PRJ-106
Check MUST report a non-warning C01 for an invalid agent.host.audit.mode
in fireweed.yaml, naming the setting without its value. It MUST accept
omission and both valid modes under PRJ-104 without requiring delegation
in command-only projects.

## Modified

### PRJ-103
ResolveHostPolicy MUST disable delegation when agent.host is absent. With
a worker mapping, which may be empty, it MUST select agent.default and
retain configured commands for ordinary execution. With delegation and
audit enabled it MUST return AuditCommand for absent agent.host.audit,
AuditToolFree for an audit mapping with mode omitted or set to strict,
and AuditTrusted only for explicit mode trusted.

### PRJ-104
Each hosted role MUST accept optional nonempty model and effort strings as
required selections. ResolveHostPolicy MUST allow mode only in the hosted
audit mapping, accepting exactly the strings strict and trusted. It MUST
reject invalid mode values, a present host without a worker mapping,
nonmapping roles, unknown host fields, invalid role settings and invalid
alias references with C01 naming the offending setting without its value.

## Removed

## Decisions

## Notes

Load fixture YAML and assert the resolved delivery, aliases and required
selections. Compare an omitted audit mapping, an empty mapping and both
explicit modes. Exercise valid explicit modes under PRJ-103 and PRJ-104
for fail-first. Repeat with identical models and distinct aliases. Check
that ordinary command and profile resolution still use the original shell
and argv templates, including default inheritance outside delegation.

Exercise Check on fixture YAML and ResolveHostPolicy on decoded mappings.
Try null, an empty string, a boolean, a collection, command, wrong case,
surrounding spaces and a private unknown value. Expect C01 naming
agent.host.audit.mode without echoing the value. Keep static validation
focused on the mode. Leave general role and alias resolution to
ResolveHostPolicy. Reject mode on the worker and distinguish a null audit
role from omission. Retain PRJ-105 coverage for disabled audit and missing
or shared auditor aliases.

Eval verification passed with fail-first evidence for PRJ-103, PRJ-104
and PRJ-106. The current resolver rejected both explicit modes and named the
audit mapping for malformed values. Check returned no mode diagnostic for
the invalid fixtures. The PRJ-105 cases passed.

The retained interface declares `AuditTrusted`. The resolver behavior
belongs under `packages/project/internal/fixture/host_policy.go`, and the
static check can be wired through `packages/project/internal/queue/validate.go`
or `packages/project/internal/fixture/load.go`. The existing entry points
compile and produce baseline results without a disposable stub.
## Audit

No findings; checked PRJ-106, PRJ-103, PRJ-104
## Provenance

- evals 2026-12-29T01:27:40.835027084Z agent=codex fireweed=0.3.1 playbook=8166530e0229b7590dd653f9fa89410297de4d1dc86a99a4be123a7c6c8208a6 tests=463 failing=14 passing=449
- audit 2026-12-29T01:28:00.631243704Z agent=codex fireweed=0.3.1 playbook=d07165ee60a1dfc33c7fb7539847425d0d782bf03907a858ad0efd72bb5ac5e3 tests=0 failing=0 passing=0
- impl 2026-12-29T02:00:51.145709882Z agent=codex fireweed=0.3.1 playbook=207a5c2f00b27912675d61410b96197c1266336521f13d85cf071b47c901ffad tests=2076 failing=0 passing=2076

