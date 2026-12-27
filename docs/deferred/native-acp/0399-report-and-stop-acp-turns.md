---
module: runner
---

## Motivation

[Issue #48](https://github.com/lurkshark/fireweed/issues/48) needs actionable progress and reliable termination when an
adapter asks for permission, stalls or loses the connection mid-turn.

## Interface

Extend InvokeACP from negotiate-acp-turns with an optional ordered event
observer and partial result. Include safe event kinds, tool status,
phase, attempt, outcome, log path and available process status. Do not
forward provider text as a trusted control signal.

## Added

### new:acp-progress
InvokeACP MUST report recognized session updates in arrival order before
the terminal result, keeping message and tool status distinct. It MUST
retain partial event evidence in the local attempt log on failure.
Events, errors and logs MUST omit prompt bodies, tool arguments, raw
frames, environment values and provider diagnostic text.

### new:acp-refusal
An unattended permission request MUST receive a cancelled outcome and
stop the attempt without granting access. InvokeACP MUST distinguish
permission, authentication, rejected settings, non-success stop reasons,
malformed protocol and disconnect, with corrective action. It MUST NOT
retry, login or launch a fallback command.

### new:acp-interruption
On cancellation or timeout during a live prompt InvokeACP MUST attempt
session/cancel without waiting past the bound and stop the adapter
process group. It MUST retain partial evidence and distinguish caller
cancellation, deadline and peer cancellation even if the peer ignores
cancellation.

### new:acp-usage
InvokeACP MUST classify a terminal adapter error as usage-limited only
when its error message matches an approved limit pattern, excluding
authentication and permission failures. It MUST ignore matching text
in ordinary updates and stderr. It MUST return the usage indication
without a second prompt.

## Modified

## Removed

## Decisions

## Notes

Use an offline peer sending notifications between replies, split frames,
an unknown notification, an unexpected tool request, authentication
required (-32000), refusal, malformed JSON, EOF and an ignored cancel.
Include a peer that exits zero without a prompt response. Assert no
client file or terminal operation runs. Check private log append under
the invoking run using synthetic secret sentinels in stderr and updates.
Keep a count and bounded safe summary, never a transcript. Accommodate
cancellation races by checking receipt where the peer remains writable
and process cleanup even under a blocked write.

[Prompt turns](https://agentclientprotocol.com/protocol/v1/prompt-turn)
specify stop reasons and permission cancellation. A provider quota
signal is adapter-specific. Keep RUN-008 unchanged for command exits.
