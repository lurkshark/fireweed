---
module: project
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

### new:host-policy
ResolveHostPolicy MUST treat an absent agent.host as disabled. With a
worker mapping it MUST select agent.default and use command audit unless
agent.host.audit is a mapping requesting a tool-free verdict. It MUST
retain configured commands for ordinary execution.

### new:host-requirements
Each hosted role MUST accept optional nonempty model and effort strings as
required selections. ResolveHostPolicy MUST reject unknown host fields,
invalid role settings or an invalid alias reference with C01 naming the
setting without its value. Hosted audit MUST require enabled audit and a
distinct explicit audit.agent.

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
ordinary mode. Do not probe executables or derive requirements from shell
text. Use synthetic values to check redaction and preserve old projects.
