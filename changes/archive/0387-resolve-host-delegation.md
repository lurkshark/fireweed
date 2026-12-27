---
module: project
phase: applied
run: 20261227T221900-df175b635be749773964af52
---

## Motivation

[Issue #47](https://github.com/lurkshark/fireweed/issues/47) asks a coordinator with its own sessions to supply workers without
a nested login. A project must choose the permitted roles before handing
out any input.

## Interface

Expose ResolveHostPolicy(config) using the approved configuration. Return
the enabled state, worker and auditor aliases, requested model and effort
per hosted role, and audit delivery. Reuse the existing role aliases for
accountability. The caller selects delegation explicitly.

## Added

### PRJ-103
ResolveHostPolicy MUST treat an absent agent.host as disabled. With a
worker mapping, which may be empty, it MUST select agent.default and use
command audit unless agent.host.audit is a mapping requesting a tool-free
verdict. It MUST retain configured commands for ordinary execution.

### PRJ-104
Each hosted role MUST accept optional nonempty model and effort strings as
required selections. ResolveHostPolicy MUST reject a present agent.host
without a worker mapping, unknown host fields, invalid role settings or an
invalid alias reference with C01 naming the setting without its value.

### PRJ-105
With delegation and audit enabled, ResolveHostPolicy MUST reject an omitted
audit.agent with C01 instead of inheriting agent.default. Hosted audit MUST
require enabled audit and an audit.agent distinct from agent.default.

## Modified

## Removed

## Decisions

## Notes

Start with agent.host.worker set to an empty mapping. Test a project with
only a command auditor available locally, then add agent.host.audit with
the same model as the worker and a different alias. A host mapping
never enables a disabled audit. A project with audit disabled retains
its ordinary phase sequence unless an incompatible host audit was requested. Command resolution
still follows PRJ-086 through PRJ-092, including audit inheritance in
ordinary mode. Delegated command audit does not inherit, because the host
may lack the local writer command. Reject agent.host set to null, an empty
mapping, only audit, or a null worker. Do not probe executables or derive requirements from shell
text. Use synthetic values to check redaction and preserve old projects.
## Provenance

- evals 2026-12-27T22:23:11.74543116Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=446 failing=26 passing=420
- audit 2026-12-27T22:23:22.998915931Z agent=codex fireweed=0.3.1 playbook=af82dfbbb21a41a13c693f48de95ff7540e3b1a20f18c8f6a1a65e0106b7dc96 tests=0 failing=0 passing=0
- impl 2026-12-27T22:54:28.108313636Z agent=codex fireweed=0.3.1 playbook=5f856d6bcab308b9ff1a8a7c03b9d2547744112aba81dd30dea8f61ec8062b03 tests=1887 failing=0 passing=1887

## Audit

No findings; checked PRJ-103, PRJ-104, PRJ-105
