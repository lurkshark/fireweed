---
module: project
phase: applied
run: 20261225T230517-0ae419ea079acf32bd22b307
---

## Motivation

[Issue #41](https://github.com/lurkshark/fireweed/issues/41) reports that
pronunciation coverage depended on a future glossary command. Authors need
to identify the exact assertion and prerequisite in records that survive
assignment, restart and archive moves.

## Interface

Expose ConditionalCases for a project and selected projection, returning
declaring change, module, ID, exact JUnit classname and name, prerequisite
slug, reason and due state. Use a conditional_cases frontmatter list of
mappings with keys id, classname, name, requires and reason.

## Added

### PRJ-093
Check MUST accept a case declaration on an enforced Added, Modified or fixes
ID of the declaring change, including a local Added handle. It MUST reject
malformed records, duplicate module and testcase identities, or missing
names, prerequisites or reasons with C07 naming the change and field. An
empty string classname MUST be allowed.

### PRJ-094
Check MUST reject unknown prerequisite slugs and cycles including
self-reference across pending and archived declarations with C07 identifying
the changes. It MUST allow references to later pending changes without
changing ordinary queue eligibility or module dependencies.

### PRJ-095
ConditionalCases MUST reconstruct declarations from current pending and
archived change documents applicable to the requested projection, ignoring
unrelated future declarations. It MUST mark an obligation due when its
prerequisite is applied or selected for implementation verification,
irrespective of worker-reported availability. It MUST retire declarations
for legitimately removed requirements without changing historical records.

## Modified

## Removed

## Decisions

## Notes

Use a fixture with a forward reference, a shared prerequisite and a cycle
across changes. Assert the projected ID after Start’s textual replacement
using equivalent assigned documents. Test missing prerequisites after
abandonment and historical entries whose original spec has been removed. Do
not allow cross-change handles or infer prerequisites from a test name.

Evals verification found genuine failures for all three IDs. The current
Check omits conditional-case C07 diagnostics, and ConditionalCases reaches
the disposable lookup stub. The prior project evals pass independently.
The implementation step can replace `internal/queue/conditional_cases.go`
and integrate validation in `internal/queue/validate.go` under `packages/project`.
## Audit

No findings; checked PRJ-093, PRJ-094, PRJ-095
## Provenance

- evals 2026-12-25T23:11:51.79913326Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=377 failing=23 passing=354
- audit 2026-12-25T23:12:04.81698087Z agent=codex fireweed=0.3.1 playbook=5fb8f9f7ea35163f3d00e4c9bbb023f8590c203523f3202a154d6722a37edd35 tests=0 failing=0 passing=0
- impl 2026-12-25T23:47:44.507416471Z agent=codex fireweed=0.3.1 playbook=5f856d6bcab308b9ff1a8a7c03b9d2547744112aba81dd30dea8f61ec8062b03 tests=1675 failing=0 passing=1675

