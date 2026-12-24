---
audit_rounds: 1
module: runner
phase: applied
run: 20261224T055407-d1102cb0a7b1fafa6d66f3e0
---

## Motivation

[Issue #35](https://github.com/lurkshark/fireweed/issues/35) reports two
failed launches while Cue’s automatic context was growing. The same input
worked through stdin. A configured agent must receive every byte without
exposing the prompt in a launch error.

## Interface

Expose transport and prompt byte count on AgentResult, including on launch
failure. Use project.ResolveAgentProfile and gitstore.Request.Input for
stdin. Keep InvokeAgent callers and explicit Drill selection working.

## Added

### RUN-079
For a profile selecting stdin, InvokeAgent and Drill MUST deliver the exact
prompt bytes followed by EOF through the wrapped command’s stdin. They MUST
keep prompt data out of argv, environment and temporary files. Other
profiles MUST retain existing command, wrapper and placeholder behavior.

### RUN-080
With a large stdin prompt, InvokeAgent MUST return on early reader exit,
timeout or cancellation without waiting for remaining input to drain. It
MUST preserve exit status, captured output and the process failure or
cancellation cause without including prompt text in error diagnostics.

### RUN-081
InvokeAgent MUST report transport and prompt byte count even on failure. For
an argument-size launch failure it MUST identify the phase, transport and
byte count and suggest a working stdin or prompt_file configuration,
preserving the launch cause without printing the expanded command.

## Modified

## Removed

## Decisions

## Notes

Send 2 MiB including quotes, Unicode, blank lines and literal placeholders
to a local byte-comparing reader through a wrapper. Have another reader
confirm a short prefix before closing stdin with bytes still pending.
Cover early close, nonzero exit, cancellation and timeout with bounded
fixtures. Check no
leftover prompt files. Force an OS size error with a legacy inline argument
and assert Next retains its claim, work and run under RUN-015. Exercise an
explicit drill alias different from the default.

The focused runner evals compiled and failed against the current behavior.
RUN-079's wrapped byte comparison and explicit drill reader received empty
stdin. RUN-080's readers could not verify the prefix before early close,
nonzero exit, cancellation or timeout. RUN-081 received the OS argument-size
cause, but the invocation result omitted transport and byte count and the
diagnostic omitted recovery guidance. The Next fixture retained its claim,
run, assigned ID and staged work.

The existing shell, argv, wrapper and prompt-file evals cover legacy
substitution behavior. The new result fields are declared in the interface.
Implement transport, cancellation and launch diagnostics in
`packages/runner/internal/invoke/agent.go` and carry the selected profile from
`packages/runner/internal/drill/drill.go` for explicit drills.

The RUN-081 audit correction requires actionable launch guidance. The eval
accepts replacing `{prompt}` with `{prompt_file}`, or removing `{prompt}` and
listing the selected alias in `agent.stdin`. Both oversized launch fixtures
compiled and failed on the corrected assertion against the current runner.

## Audit

No findings; checked RUN-079, RUN-080, RUN-081
## Provenance

- evals 2026-12-24T06:03:44.692165959Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=239 failing=17 passing=222
- audit 2026-12-24T06:04:20.673223015Z agent=codex fireweed=0.3.1 playbook=af82dfbbb21a41a13c693f48de95ff7540e3b1a20f18c8f6a1a65e0106b7dc96 tests=0 failing=0 passing=0
- evals 2026-12-24T06:11:34.500682568Z agent=codex fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=239 failing=17 passing=222
- audit 2026-12-24T06:12:06.16951936Z agent=codex fireweed=0.3.1 playbook=af82dfbbb21a41a13c693f48de95ff7540e3b1a20f18c8f6a1a65e0106b7dc96 tests=0 failing=0 passing=0
- impl 2026-12-24T06:25:11.475810037Z agent=codex fireweed=0.3.1 playbook=5f856d6bcab308b9ff1a8a7c03b9d2547744112aba81dd30dea8f61ec8062b03 tests=655 failing=0 passing=655

