---
module: gitstore
---

## Motivation

[Issue #48](https://github.com/lurkshark/fireweed/issues/48) needs a local request and response conversation. Fixed stdin
in Run cannot wait for a negotiated session ID before sending a prompt.

## Interface

Add Exchange alongside Run. Accept command directory, complete argv,
environment overrides and removals, context, timeout and a caller dialogue
with child stdout reader and stdin writer. Return status and captured
stderr separately from the dialogue error. Do not add protocol types.

## Added

### new:duplex-stdio
Exchange MUST let the caller read and write multiple interleaved messages
before closing stdin, while draining stderr independently. It MUST apply
Run's argv, directory and environment rules and preserve partial stderr
and exit status on failure.

### new:duplex-stop
Exchange MUST close input on dialogue completion and reap the child.
Timeout, context cancellation or dialogue failure MUST stop the process
group and unblock pending pipe operations. The caller MUST be able to
distinguish launch, exit, deadline, cancellation and dialogue errors
without captured streams in error text.

## Modified

## Removed

## Decisions

## Notes

Use a local bounded helper that prints a nonce, waits for a reply then
sends another response. Include an early reader exit, stderr larger than
a pipe, EOF, nonzero exit, blocked read and write, and a child waiting
with a descendant. Use context-aware dialogue code and existing process
group conventions. Test Env and UnsetEnv in the child. Use public calls
only. Preserve GIT-005, GIT-011 and GIT-012 for Run. No terminal, network
client, persistent server or general backend registry is needed.
