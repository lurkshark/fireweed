---
bases:
    FLOW-025: 8dae6e42
module: workflow
---

## Motivation

[Issue #41](https://github.com/lurkshark/fireweed/issues/41) reports
deferred tests tracked by hand until Cue’s glossary landed. The
prerequisite’s own implementation verification must activate those tests
even outside the ordinary dependent selection.

## Interface

Include declaration state in StatusReport and per-case results in
verification Result. Use project’s conditional registry bound to the
approved changes and the checks conditional case operation.

## Added

### new:conditional-verification
Verify and Done MUST classify declared cases for evaluated modules using the
approved projection, retaining the separate deferred results. They MUST
enforce nondeferred coverage and fail-first for reachable behavior, and
reject a deferral that leaves an enforced obligation without executed
coverage.

### new:conditional-status
Status MUST list pending deferred and due declarations separately, naming
module, requirement, testcase, declaring change, prerequisite and reason. It
MUST distinguish activation from evidence of execution without assuming a
pass from an archive move.

## Modified

### FLOW-025
Full impl Verify MUST select dependents using verify_dependents, defaulting
to direct. It MUST also evaluate each module with a conditional case due on
the implementing change exactly once regardless of that setting, requiring
the activated assertion to execute and pass before application.

## Removed

## Decisions

## Notes

Drive a glossary prerequisite across modules with verify_dependents set to
none. Cover quick checks followed by full Done, a skip while the command is
still unavailable, a missing or failing case and a passing correction. Check
retained reports and errors identify both changes. Preserve original
fail-first for the reachable scene behavior, no duplicate runs and the
no-commit rule on failure.
