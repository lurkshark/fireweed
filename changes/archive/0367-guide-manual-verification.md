---
module: assets
phase: applied
run: 20261225T222248-a9c41b34d6534fe81fc78d77
---

## Motivation

[Issue #43](https://github.com/lurkshark/fireweed/issues/43) reports three
full suite runs for a single unchanged manual submission. The existing
combined command can avoid that cost if the controller and worker know who
runs the full check.

## Interface

## Added

### AST-092
CommandHelp for done and verify MUST describe a manual path with optional
worker quick feedback and one controller done for full verification and
transition. It MUST explain that quick checks cannot authorize a commit and
that explicit verify, repeated done and CI perform fresh checks.

## Modified

## Removed

## Decisions

## Notes

Check both help pages, including retry after a failed done. Preserve
project-specific worker verification instructions and RUN-014. Do not
suggest workers run lifecycle mutators.

`go test ./packages/assets/evals -run '^Test_AST_092_ManualVerificationHelp$' -count=1`
failed on the current `done` and `verify` help pages. The controller's
`fireweed verify guide-manual-verification` accepted the fail-first evidence
for AST-092. Its report also recorded existing TypeScript recipe eval failures
because Node child-process launches returned EPERM in this environment.

The implementation step can update both help pages in
`packages/assets/internal/content/command_help.go`.
## Provenance

- evals 2026-12-25T22:26:46.923123497Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=191 failing=3 passing=188
- audit 2026-12-25T22:26:58.940006972Z agent=codex fireweed=0.3.1 playbook=5fb8f9f7ea35163f3d00e4c9bbb023f8590c203523f3202a154d6722a37edd35 tests=0 failing=0 passing=0
- impl 2026-12-25T23:03:30.481554372Z agent=codex fireweed=0.3.1 playbook=5f856d6bcab308b9ff1a8a7c03b9d2547744112aba81dd30dea8f61ec8062b03 tests=1841 failing=0 passing=1841

## Audit

No findings; checked AST-092
