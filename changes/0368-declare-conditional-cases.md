---
module: project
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

### new:conditional-declaration
Check MUST accept a case declaration on an enforced Added, Modified or fixes
ID of the declaring change, including a local Added handle. It MUST reject
malformed records, duplicate module and testcase identities, or missing
names, prerequisites or reasons with C07 naming the change and field. An
empty string classname MUST be allowed.

### new:case-dependencies
Check MUST reject unknown prerequisite slugs and cycles including
self-reference across pending and archived declarations with C07 identifying
the changes. It MUST allow references to later pending changes without
changing ordinary queue eligibility or module dependencies.

### new:case-register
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
