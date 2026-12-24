---
module: runner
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

### new:stream-prompt
For a profile selecting stdin, InvokeAgent and Drill MUST deliver the exact
prompt bytes followed by EOF through the wrapped command’s stdin. They MUST
keep prompt data out of argv, environment and temporary files. Other
profiles MUST retain existing command, wrapper and placeholder behavior.

### new:stream-stop
With a large stdin prompt, InvokeAgent MUST return on early reader exit,
timeout or cancellation without waiting for remaining input to drain. It
MUST preserve exit status, captured output and the process failure or
cancellation cause without including prompt text in error diagnostics.

### new:oversized-launch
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
