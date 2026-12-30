---
already_satisfied:
    - APP-208
bases:
    APP-074: 7618dbe5
    APP-080: cfa770bf
module: app
phase: applied
run: 20261230T081801-350b3f279310218a2815d43c
---

## Motivation

I want to use signed-in command agents on my laptop and opt into native
subagents in Codex Cloud without editing the project between runs. A
coordinator that misses a written instruction can otherwise claim work
and spend an attempt launching a CLI that has no credentials. I also
need to see when the configured auditor still requires that CLI.

## Interface

Add the read-only project command `fireweed worker-mode [--json]` and
check FIREWEED_WORKER_MODE before entering the next and run loops.
Use the pages from guide-worker-mode. Keep app.Run, the runner APIs
and the delegate protocol unchanged.

The coordinator reads the selection and drives the appropriate workflow.
Only the host can create its native subagents. Selecting delegate does
not grant approval, supply capabilities or change any project setting.

## Added

### APP-201
For worker-mode, next and run the CLI MUST select command when
FIREWEED_WORKER_MODE is absent and otherwise accept only the exact
values command and delegate. It MUST resolve the selection on each
invocation independently of available executables, host identity and
the presence of hosted roles.

### APP-202
If FIREWEED_WORKER_MODE is set to anything except command or delegate,
including an empty string, worker-mode, next and run MUST return exit 2
and C01 naming the variable and both valid choices without echoing the
supplied value. They MUST leave the checkout and claims untouched and
run no hooks or agents.

### APP-203
worker-mode MUST report mode, source (default when unset, environment
otherwise) and audit in plain text and as the same named string fields
in schema-1 JSON data. Success MUST return exit 0 with no diagnostics.
The query MUST leave files, index and refs unchanged and run no hooks
or agents.

### APP-204
worker-mode MUST use the nearest project configuration, substituting
the approved snapshot while this worktree owns a change even if the
live configuration is missing or malformed. It MUST check compatibility
of the selected configuration and return exit 2 with corrective C01
for an incompatible version or missing project.

### APP-205
In command mode worker-mode MUST report audit as command when enabled
and disabled otherwise, without requiring hosted roles. In delegate mode
it MUST report the delivery selected by project.ResolveHostPolicy as
disabled, command, strict for tool-free delivery, or trusted for
explicitly trusted delivery.

### APP-206
When delegate is selected but delegation is disabled, worker-mode MUST
return exit 2 with C01 identifying the missing hosted worker setting.
For invalid host policy it MUST preserve the C01 setting diagnostic.
It MUST NOT fall back to command on either failure.

### APP-207
worker-mode MUST reject extra arguments, unknown options and repeated
`--json` with corrective U01 and exit 2. JSON output for worker-mode
and mode-related next or run refusals MUST use schema 1 with empty
stderr. Failures MUST carry null data and code/message diagnostics.

### APP-208
Explicit delegate operations MUST remain usable under their existing
approval, policy and capability checks even with command selected or
an invalid FIREWEED_WORKER_MODE. The variable MUST NOT change manual
lifecycle commands, help, doctor probes, drills or challenge review.

## Modified

### APP-074
In command mode next MUST discover the nearest ancestor fireweed.yaml
and invoke runner.Next for that project, supplying the actual invoking
executable as Bin. With delegate selected it MUST refuse with U01 and
exit 2 before claiming, starting work or spending attempts, directing
the caller to fireweed worker-mode and fireweed help delegate.

### APP-080
In command mode run MUST discover the nearest ancestor fireweed.yaml
and invoke runner.Run for that project with the actual invoking
executable as Bin. With delegate selected it MUST reject queue execution
with U01 and exit 2 before claiming, starting work or spending attempts,
pointing to fireweed worker-mode and fireweed help delegate.

## Removed

## Decisions

## Notes

Resolve the variable from the invoking process. No new YAML key, CLI
flag, per-user file or vendor detection is needed. For a deliberate
one-off command use `FIREWEED_WORKER_MODE=command fireweed next`.
Ordinary command admission, including reviewed corrections and replay,
still applies. Handle help and invalid arguments before mode selection.
The mode conflict is a usage error even for an empty queue or with
--allow-unmerged. It does not translate queue limits into host requests.

Keep the query about configuration. For example, with an enabled audit
and an approved trusted auditor the same checkout can produce either
of these data objects.

    {"mode":"command","source":"default","audit":"command"}
    {"mode":"delegate","source":"environment","audit":"trusted"}

Name agent.host.worker when delegation is missing. Follow the held
configuration lookup used by modules. A successful report cannot
promise dispatch. RequestHost still checks approval, supported execution
policies, fresh history, cancellation, required settings and isolation.
Omitting the hosted auditor still selects command audit when enabled.
Changing the preference cannot cancel or replace an outstanding session.

Use public CLI fixtures with explicit environment settings and fake
agents. Isolate the ordinary app evals from an inherited Cloud preference
in the test harness, keeping the CLI subprocess path responsive to the
test's setting. Exercise absent, explicit command, delegate, empty,
wrong case, surrounding spaces and a private unknown value. Compare
plain and JSON results, including help and invalid usage.

Test from a subdirectory, then hold a change and replace the live
configuration with a conflicting policy, malformed text or no file.
Cover missing host, invalid alias and each audit delivery. Compare
files, index, refs, attempt state and fake call logs across queries
and refusals on eligible and already held work. Exercise a pending
delegate status and completion after switching the environment.

Give APP-074 and APP-080 separate refusal cases. Leave existing mixed-ID
success tests passing. The scope item is already satisfied because the
existing explicit operations ignore this variable. Test that separately
from new refusals so it stays green. Keep failures off unchanged IDs
under FLOW-183.

Against the previous CLI, the query returned unknown command, and
next and run reached a bounded fake agent even in delegate mode. The
explicit delegation and command-only scope cases passed. The missing
selection, query and admission checks belong in packages/app/internal/entry.
## Provenance

- evals 2026-12-30T08:26:35.506552781Z agent=manual fireweed=0.3.1 playbook=5e05bacdae954379b468564c11429c5532016e26a7afbcd418f9bdb9441e151c tests=589 failing=13 passing=576
- audit 2026-12-30T08:27:27.054756237Z agent=manual fireweed=0.3.1 playbook=af82dfbbb21a41a13c693f48de95ff7540e3b1a20f18c8f6a1a65e0106b7dc96 tests=0 failing=0 passing=0
- impl 2026-12-30T08:34:57.537566427Z agent=manual fireweed=0.3.1 playbook=5f856d6bcab308b9ff1a8a7c03b9d2547744112aba81dd30dea8f61ec8062b03 tests=589 failing=0 passing=589

## Audit

No findings; checked APP-074, APP-080, APP-201, APP-202, APP-203, APP-204, APP-205, APP-206, APP-207, APP-208
