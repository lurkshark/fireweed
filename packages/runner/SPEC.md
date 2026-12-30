---
depends_on:
    - contracts
    - gitstore
    - assets
    - project
    - checks
    - workflow
id_prefix: RUN
interface:
    - api.go
    - model/**
name: runner
---

# runner

## Specs

### RUN-001
InvokeAgent MUST select the command for the requested role from Snapshot.Config using project.ResolveAgentCommand and propagate any resolution error.

### RUN-002
InvokeAgent MUST run the selected command from Snapshot.Root.

### RUN-003
InvokeAgent MUST accept shell strings or argv for selected commands and expand {prompt}, {prompt_file} and {git_common_dir} once in command templates and wrapper argv. For shell placeholders outside shell quotes it MUST shell-quote substituted values; argv substitutions MUST preserve literal values. Placeholders already inside shell quotes are outside this contract.


### RUN-004
InvokeAgent MUST prepend the configured agent.wrap argv prefix for both worker and audit commands.

### RUN-005
InvokeAgent MUST set the command's FIREWEED_BIN environment variable to the request Bin.

### RUN-006
InvokeAgent MUST retain the command's stdout, stderr and exit code in AgentResult.

### RUN-007
InvokeAgent MUST use a positive request Timeout in preference to the configured timeout, using the configured timeout when the request is unset. It MUST stop the command's process group when that bound expires or its context is cancelled.

### RUN-008
InvokeAgent MUST set UsageLimit true exactly when a nonzero command exit has a configured limit_patterns match in its final 20 output lines.

### RUN-009
InvokeAgent MUST return command-launch, timeout or cancellation errors without discarding captured output.

### RUN-010
Next MUST return Empty true without invoking agents when workflow.Eligible
returns no changes, including an empty or entirely waiting queue.

### RUN-011
When workflow.Eligible returns changes, Next MUST select its first result and
start it through workflow.Start, propagating start failures without invoking
an agent.

### RUN-012
Unless AllowUnmerged is true, Next MUST reject a selected change absent from
both the local and shared base before claiming it or assigning IDs.

### RUN-013
For each phase Next MUST invoke the worker in the held checkout for evals
and impl and the auditor in its restricted input workspace using approved
configuration and request Bin and Timeout. It MUST select full workflow
context by default or compact Context for workers when agent.context is
compact. Audit prompts MUST include change, projected spec and audit
playbook without implementation content, with eval contents in full mode
or an eval inventory in compact mode.

### RUN-014
After each successful agent invocation, Next MUST run full verification of that attempt at most once and call workflow.Done, continuing until applied. A verification failure reported by Done MUST count as a failed attempt under RUN-021 and RUN-022. Next MUST return the applied state and the ordered phase invocation results.

### RUN-015
For a non-usage-limit agent invocation failure, Next MUST return an error and
captured invocation results without advancing the phase or releasing its held
claim.

### RUN-016
Run without a positive Max MUST continue single-change execution until no
eligible changes remain or its For bound stops it, returning applied NextResults
in execution order.

### RUN-017
With a positive Max, Run MUST apply at most Max changes per invocation. A later
Run invocation MUST continue the remaining queue without reapplying archived
changes.

### RUN-018
On successful return, Run MUST set Empty when no queued changes remain and set
Limited exactly when a positive Max stopped it with queued work remaining.

### RUN-019
Run MUST supply its Root, Bin, AllowUnmerged and Timeout to single-change
execution for every change it processes.

### RUN-020
If single-change execution fails while the calling worktree still holds the
change, Run MUST return the error with its cause and already-applied results
retained, leaving later changes unstarted.

### RUN-021
Next MUST limit each phase's verification-attempt sequence to the configured attempts count, defaulting to two when unset. Evals sequences separated by audit findings within one Next invocation MUST share one allowance, excluding usage-limit retries. Audit and impl sequences MUST retain separate allowances.

### RUN-022
When phase verification fails with an attempt remaining, Next MUST keep the
work and retry with the latest verification output. Within one Next phase
attempt sequence each worker retry MUST start with that sequence’s original
context in the selected mode, even after files change. Compact retries MUST
preserve prior findings and the applicable failed-case detail.

### RUN-023
For exhausted phase verification with the worktree's approved claim and an
unchanged HEAD, Next MUST save and block the step through the lifecycle,
leaving a clean unclaimed checkout and a state-only block commit.

### RUN-024
After that blocking succeeds, Next MUST return the blocked lifecycle State and
ordered captured invocations without changing the run, assigned IDs or current
phase. Its error MUST retain the last verification cause and identify the saved
attempt ref.

### RUN-025
When single-change execution returns an error after successfully saving and
blocking its change with a clean unclaimed checkout, Run MUST continue processing
eligible changes. Run MUST exclude that blocked change from Applied.

### RUN-026
If a change was blocked during Run, Run MUST return an error when eligible work
is exhausted or Max is reached. That error MUST retain a blocked change's
verification cause and saved attempt ref.

### RUN-027
When an evals or impl worker creates commits, Next MUST soft-reset the held checkout's HEAD to its phase base after invocation and before verification or returning an invocation failure, retaining the step's working-tree and index work.

### RUN-028
For each such recovery, Next MUST return a P05 warning in State.Diagnostics
identifying the phase and that work was retained. It MUST preserve these warnings
across phase advancement and on an invocation-failure return.

### RUN-029
Next MUST read limit_wait and limit_budget as durations, defaulting to 30m and
4h when unset. It MUST reject malformed durations, a nonpositive wait or negative
budget with an error whose contracts ErrorCode is C01 before claiming a fresh
change or invoking an agent.

### RUN-030
Subject to the usage budget and Run's For bound, an AgentResult with UsageLimit
true MUST make Next wait limit_wait and repeat the same phase attempt without
spending a failed attempt. It MUST retain earlier step work and captured
invocations, keeping existing verification feedback.

### RUN-031
When another usage wait would exceed limit_budget, Next MUST return a clean
usage-stop error identifying completed wait, next wait and budget. It MUST retain
the held State, work and ordered Steps without advancing, blocking, committing
or releasing the claim.

### RUN-032
Run MUST account for total usage wait across phases and changes in one
invocation. On a clean usage stop it MUST retain already-applied results and
propagate the stop classification.

### RUN-033
When the calling worktree already holds a queued step without a pending or
interrupted host invocation, Next MUST resume that owned State using its
approved snapshot without a fresh Start, retaining its run, phase, assigned
IDs and work. Existing approval and unapproved-work bounds MUST remain
enforced for starting another change.

### RUN-034
IsUsageStop MUST recognize clean usage-stop errors through wrapping and return
false for nil or ordinary failures.

### RUN-035
If Run blocked a change before a usage stop, it MUST return failure with the
blocking cause/ref and stop reason retained. IsUsageStop MUST return false for
that combined failure so the caller cannot report it as a clean stop.

### RUN-036
Run MUST treat For zero as unbounded and positive For as one elapsed-time
budget for the whole invocation, including agent and verification time across
phases and changes.

### RUN-037
When its For bound stops execution, Run MUST return a nonnil clean time-stop
error naming the limit, with already-applied results retained. A step interrupted
during agent invocation or verification MUST keep its work, claim, run, phase
and assigned IDs without advancing, blocking, committing or releasing that step.

### RUN-038
When a usage wait fits its usage budget but would pass Run's For deadline,
execution MUST return a clean time stop before waiting. It MUST preserve the
held step's work and identity.

### RUN-039
IsTimeStop MUST recognize clean time-stop errors through wrapping. It MUST
return false for nil, usage stops, ordinary failures and parent-context
cancellation.

### RUN-040
If Run blocked a change before a time stop, it MUST return ordinary failure
retaining the blocking cause/ref and time-stop reason. IsTimeStop MUST return
false for that combined failure.

### RUN-041
Next MUST return an error for which IsApprovalRequired reports true and contracts.ErrorCode returns P01 when the selected change file is on neither the local nor the shared base and AllowUnmerged is false.

### RUN-042
IsApprovalRequired MUST report false for Next errors caused by anything other than a missing approval.

### RUN-043
On a verification retry, Next MUST append a detail section identifying the module, classname, testcase name and Case.Failure for failed cases from every reported module, including dependents, subject to RUN-044.
It MUST select cases by lexical module name and then report order, excluding passing and skipped cases.

### RUN-044
The failed-case detail section MUST fit within 16,384 Unicode code points, including labels and truncation markers.
Each Case.Failure excerpt MUST contain at most its first 4,096 code points.
Shortened diagnostic text or omitted cases MUST be marked.

### RUN-045
Next MUST run every automatic audit invocation in a fresh temporary workspace containing only the current change, projected module SPEC.md and module eval files at project-relative paths, plus independent Git metadata.
It MUST omit the held checkout's other files, including implementation, interfaces, hooks and configuration.

### RUN-046
The audit workspace's Git metadata MUST contain none of the held repository's history, refs or saved attempts.
Audit-agent commits within this workspace MUST remain absent from the held checkout's history and refs.

### RUN-047
Next MUST use workflow's Audit edit rule to accept an Audit section edit to
the copied current change, including adjoining blank separators. It MUST
reject edits to the change's frontmatter and edits, additions, or deletions
outside the change file and the workspace's Git metadata. A rejected import
MUST copy none of the workspace edits to the held checkout.

### RUN-048
Next MUST copy permitted Audit edits back before retrying or returning,
including agent failures and time or usage stops. A formatting retry that
drops or changes a disputed finding MUST leave the prior Audit in place.
Import MUST NOT advance a phase or replace other held change contents.

### RUN-049
Next MUST remove every temporary audit workspace after invocation, including after invalid submissions, agent failures and time or usage stops.

### RUN-050
Drill MUST reject an unknown module, dirty invoking checkout or any live shared change claim before setup or agent invocation, leaving the invoking checkout and refs unchanged.

### RUN-051
Drill MUST create a detached scratch worktree at the invoking HEAD under the common Git directory's fireweed/worktrees directory and run the configured setup hook there with FIREWEED_BIN set to request Bin. Setup failure MUST prevent agent invocation and return its captured failure.

### RUN-052
Drill MUST delete only target-module files classified disposable by the approved zone precedence before reconstruction. It MUST retain every other target-module file and every other module's files in the verification worktree.

### RUN-053
Drill MUST invoke reconstruction in a separate workspace containing the invoking HEAD's tracked files except the target's disposable files, direct and transitive dependent modules' files, the changes directory, drill reports and paths matching `drill.exclude`. Its Git metadata MUST hold one fresh commit of the filtered inputs and none of the invoking repository's history, refs or saved attempts. Drill MUST run the configured setup hook there before agent invocation.

### RUN-054
The reconstruction prompt MUST include the target spec and Decisions, identify its retained interfaces and evals, and require rebuilding only disposable paths without reading outside the input workspace. It MUST give a command that runs the target's eval hook in that workspace. It MUST request separate Contradicted Decisions and Gaps sections in DRILL_NOTES.md, each gap naming the nearest spec ID or "no spec" and a target module.

### RUN-055
Drill MUST reject an attempt that modified or deleted any input file present after setup, before importing code. It MUST import only the target's rebuilt disposable files into the verification worktree, ignoring other files the worker or its eval runs created, without changing retained files or the invoking implementation.

### RUN-056
Drill MUST use the configured worker default or the command selected by AgentAlias. Every invocation MUST use the configured wrapper and timeout through InvokeAgent and retain its AgentResult in Steps in order. Non-usage failures and verification retries MUST share the configured attempts bound, retain rebuilt work and include the preceding reconstruction or own-eval failure in retry prompts.

### RUN-057
Drill MUST treat usage-limit responses as the same attempt, applying configured limit_wait and limit_budget without spending a failed attempt. An exhausted usage budget MUST return an IsUsageStop error with Result stopped; cancellation or timeout MUST return an error and stop reconstruction.

### RUN-058
After accepted reconstruction, Drill MUST run the target module's eval hook and require passing enforced cases and coverage through checks. It MUST retain the complete returned own report in Own, including failed testcase details when verification fails.

### RUN-059
Drill MUST evaluate every direct and transitive dependent in lexical module-name order regardless of verify_dependents, retaining each report in Dependents. Every dependent MUST satisfy passing enforced cases and coverage for a passing drill, even when own or another dependent's evals fail.

### RUN-060

After reconstruction has been invoked, Drill MUST write the current invocation's report to .fireweed/drills/<module>.md, replacing any previous report there, with date, base_commit, agent, model and result frontmatter and Own evals, Dependent evals, Contradicted Decisions and Gaps sections. Eval entries MUST identify module, testcase, spec IDs and result. Agent observations and verification failures MUST remain visible, with each gap identifying a nearest spec ID or "no spec" and target module.

### RUN-061
After accepted reconstruction, Drill MUST retain the rebuilt verification tree at `refs/fireweed/drills/<module>/<date>` and return that ref without moving the invoking HEAD, including on a usage stop during a later attempt. A passing result MUST require accepted reconstruction and passing own and all dependent evals. An ordinary failure MUST return a nonnil error with Result fail.

### RUN-062
Drill MUST remove its verification worktree and input workspace on success, agent or verification failure, invalid edits, usage stop and cancellation. Cleanup failure MUST be returned as an error rather than reported as a passing drill.

### RUN-063
InvokeAgent MUST persist the invocation's complete stdout and stderr, including partial output on command failure, timeout or cancellation, at .fireweed/runs/<run>/<phase>-<attempt>.log under its log project root. Repeated invocations at the same path MUST append without discarding earlier records. AgentResult.LogPath MUST identify that file by an absolute path.

### RUN-064
Next MUST assign each invocation the held change's run, current phase and one-based phase attempt, writing its log under the invoking project's .fireweed/runs directory. Audit logs MUST stay in that invoking project, outside the restricted audit input workspace.

### RUN-065
Drill MUST allocate one log run identity per invocation and reuse it across reconstruction retries and usage waits. Its logs MUST use phase drill, the current one-based reconstruction attempt and the invoking project's root, outside scratch and reconstruction input workspaces.

### RUN-066
InvokeAgent MUST accept a log project root, run, phase and positive one-based attempt in AgentRequest. Unset fields MUST default to Snapshot.Root, a fresh run identifier, request Role and attempt 1, respectively.

### RUN-067
InvokeAgent MUST create one temporary file containing the exact request Prompt only when {prompt_file} occurs in the selected command or wrapper templates, and expand that placeholder to its absolute path. The file MUST remain available through command execution and be removed afterward, including after launch failure, nonzero exit, timeout or cancellation.

### RUN-068
Drill retry prompts MUST NOT include dependent modules' eval output. When the target's own evals pass and only dependent evals fail, Drill MUST NOT retry reconstruction and MUST return Result fail with those dependent failures in the report.

### RUN-069
Each attempt's Agent observations entry MUST contain that attempt's agent stdout and the repository-relative path of its invocation log, and MUST NOT contain the attempt's stderr.

### RUN-070
When audit returns to evals after that allowance is exhausted, Next MUST save and block the held evals step through workflow.Block before invoking another worker. Its failure MUST identify the exhausted evals allowance and retained attempt ref, leaving the existing run, assigned IDs and audit findings recoverable.

### RUN-071
Next's audit prompt MUST include the complete invoking-project .fireweed/playbooks/audit.md text when present and the embedded audit playbook when absent.

### RUN-072
Next MUST retain warnings returned by workflow.Start in State.Diagnostics on subsequent returns, including successful application, usage stops, invocation failures and verification exhaustion. Retained diagnostics MUST preserve code, message, path and warning status without being duplicated by phase advancement.

### RUN-073
Drill MUST resolve its selected command before creating scratch workspaces or running hooks or agents and propagate the resolution error.

### RUN-074
Drill MUST derive Agent and Model from the selected command using the existing executable and model-flag conventions and write those values to the drill report.

### RUN-075
Drill MUST reject a malformed `drill.exclude` setting with C01 pointing to the setting before running setup or invoking the worker. Each entry MUST be a nonempty repository-relative pattern without `.` or `..` path components.

### RUN-076
If `drill.exclude` matches the target's spec or a retained target interface or eval file, Drill MUST return C01 identifying the conflicting path before running setup or invoking the worker.

### RUN-077
If the reconstruction workspace contains a path matching `drill.exclude` after setup, Drill MUST reject the input before invoking the worker and identify the matching path.

### RUN-078
When the primary error from Drill is a failed enforced testcase in the target or a dependent module, `contracts.ErrorCode` on the returned error MUST report E01 and the failed spec ID supplied by `checks.RequirePass`.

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

### RUN-082
Next MUST give the auditor the complete required pass list and separately
label IDs open for reconsideration, including on retries and re-audit. It
MUST include the selected playbook unchanged and the previous retained
findings on re-audit.

### RUN-083
When a P09 missing-explanation failure leaves an audit attempt, Next MUST
explicitly instruct the auditor to supply missing explanations only, listing
the original finding identities and a valid example in a fresh restricted
workspace. It MUST spend one ordinary retry without incrementing
audit_rounds for formatting.

### RUN-084
On that retry Next MUST reject a substitute pass or any changed ID, quote,
order or untestable flag with P09 before importing the replacement. It MUST
retain the disputed submission and use normal verification exhaustion and
blocking when out of attempts. A matching correction MUST undergo ordinary
Done checks.

### RUN-085
Next MUST distinguish launch failure, nonzero exit, timeout, usage limit,
verification failure, accepted audit findings and success in invocation
order, including retries. Each outcome MUST identify change, run, phase,
selected alias, attempt, resulting claim state and next action.

### RUN-086
An outcome MUST include transport, prompt bytes, available exit status,
repository-relative log when created and saved ref when present. It MUST
exclude prompt contents, environment values, raw streams and expanded
commands even when launch or log creation fails.

### RUN-087
Run MUST retain each Next outcome in order including blocked and interrupted
work alongside the applied results. Next and Run MUST report the final
pending partition when available and count only changes applied by this
invocation, excluding preexisting archives.

### RUN-088
Run MUST distinguish completion, a Max stop with work left, exhaustion with
blockers, held failure and time or usage stops. Reporting MUST preserve the
original cause, claim and applied results when queue inspection fails,
marking counts unavailable.

### RUN-089
ReviewChallenge MUST select only the approved challenge.reviewer alias from
agent.commands and refuse a missing reviewer or the implementation worker’s
alias or identical command with C01 before launch. It MUST use a fresh
review workspace containing the disputed evidence, change, projected spec
and relevant test, isolated from the held checkout and its Git history.

### RUN-090
ReviewChallenge MUST accept only a successful bounded reviewer response for
the pending attempt and ID with a nonempty rationale and one verdict of
implementation, eval or spec. It MUST submit that decision to workflow
without importing reviewer file edits. A failed, interrupted or invalid
response MUST leave the unresolved block and evidence retryable.

### RUN-091
Next MUST tell a correction worker the reviewed scope and rationale and use
an independent restricted audit invocation before requesting replay. It MUST
reject reuse of the implementation worker as correction auditor. It MUST
resume pending replay before invoking implementation and stop on replay
conflicts with the saved ref and recovery action.

### RUN-092
Compact audit prompts MUST list permitted eval paths and byte sizes relative
to the restricted workspace without inlining their bodies. Next MUST reject
links that could expose implementation through audit inputs before
invocation in either mode. It MUST preserve RUN-045 through RUN-049
isolation and import rules.

### RUN-093
Next MUST report mode and exact prompt bytes per phase attempt including
retry feedback. Before launching an over-budget prompt it MUST stop with P01
naming phase, measured bytes, agent.max_prompt_bytes limit and a remedy,
retaining held work without truncation. Invalid mode or budget MUST yield
C01 identifying the setting before invocation.

### RUN-094
InvokeAgent for ordinary workers MUST apply configured overrides and
removals and supply the managed cache path to the configured variable and
wrapper placeholder for the whole invocation. It MUST release active use on
every return. Next MUST stop before worker launch on cache acquisition
failure with a remedy and held work intact.

### RUN-095
Auditors and independent challenge reviewers MUST receive configured
removals without inherited access through the managed variable, wrapper
expansion or a copied cache. Reconstruction MUST keep the ordinary build
cache out of drill inputs. With no build policy existing environment and
wrapper behavior MUST remain unchanged.

### RUN-096
Drill MUST supply all retained inline Decisions, including shared @spec
entries and unscoped legacy choices, in the reconstruction prompt and target
SPEC.md even when automatic context is compact. It MUST keep retired
entries, changes and discarded target implementation out of those
reconstruction inputs.

### RUN-097
Next MUST preserve every completed verification’s budget observations and
diagnostics in invocation order, including retries, returns to evals and the
final failed attempt. It MUST distinguish an unevaluated phase from a
measured phase without warnings.

### RUN-098
Run MUST retain the ordered records from all processed changes including
blocks and early stops, associating each with change, phase and attempt. It
MUST preserve original warning severity and error outcomes.

### RUN-099
When an observer is supplied, Run MUST deliver each verification record
once before the next agent invocation or return. The ordered records MUST
match the returned history, including when the run stops early.

### RUN-100
RequestHost MUST reject a change absent from both the local and shared base
with P01, satisfying IsApprovalRequired, before reserving an invocation or
creating a payload. It MUST likewise refuse challenge review and pending
corrections or replays with P01 naming the supported path.

### RUN-101
RequestHost MUST require explicit host support for fresh history,
cancellation and any required model and effort before delivering a worker
prompt. It MUST refuse disabled delegation, missing required support or
unsupported execution policies with a named remedy and no dispatch. It MUST
report host declarations, including whether workers are confined to the
workspace, separately from checked facts.

### RUN-102
A worker payload MUST contain the approved evals or impl context and
permitted zones for the held checkout, respecting context mode, findings,
retry evidence and prompt budget. RequestHost MUST supply the full payload
without putting it in argv or environment. An over-budget prompt MUST stop
before dispatch without truncation.

### RUN-103
RequestHost MUST recover the same live request and original bytes after
restart without launching a worker. It MUST refuse changed protected
inputs or damaged payloads without refreshing the deadline. It MUST refuse to
redeliver a cancelled or settled payload without disturbing worker edits.

### RUN-104
CompleteHost MUST require a fresh reported session matching the reserved
role and required settings. It MUST submit success through FinishInvocation
and report claim state, action, diagnostics and measured budgets.
Host-reported success MUST NOT override a failed check or an owner stop.

### RUN-105
After failed verification the next worker request MUST have a fresh ID
and the original sequence context plus latest failure detail. Evals MUST
share its allowance across audit returns and restarts. Exhaustion MUST save
and block through workflow with the retained attempt reference before
further dispatch.

### RUN-106
When a submission matching a pending evals or impl invocation finds worker
commits on top of its phase base, CompleteHost MUST soft-reset to that base
before verification or return, retaining working-tree and index work, and
return the RUN-028 P05 warning. It MUST reject a HEAD that does not descend
from the phase base without moving it.

### RUN-107
While a host invocation is pending or its completion was interrupted, Next
and Run MUST refuse that claim with P01 identifying the invocation, without
launching an agent. After a delivered request ends unsettled, including by
timeout, cancellation, release or abandonment, RequestHost MUST require a
host report that the old session has stopped before another dispatch to that
checkout. A settled or invalidated request MUST cease exposing the prompt.

### RUN-108
Failure, cancellation, timeout and usage stop MUST remain distinguishable
with the claim and edits recoverable and no implicit relaunch. HostStatus
MUST distinguish waiting for a host from an interrupted settlement.
CancelHost MUST invalidate outstanding delivery without clearing spent
attempts or reporting remote process termination as verified.

### RUN-109
For strict and trusted audits the self-contained packet MUST contain
the change, projected target spec, full target evals, selected audit
playbook with pass and reconsideration scopes, and reply instructions
including any RUN-110 retry feedback. RequestHost MUST exclude all other
inputs including worker context and leave the envelope's Workspace empty.
It MUST refuse escaping links or an oversized packet before dispatch.

### RUN-110
Hosted instructions MUST require only a Markdown Audit section in reply
and override conflicting playbook directions. Trusted instructions MUST
restrict review to supplied material, permit reading the designated packet
at its supplied path only when needed for delivery, and forbid all edits
and other tool or filesystem access. Retries MUST include the latest
submission failure and, for missing explanations, the finding identities
and example required by RUN-083.

### RUN-111
CompleteHost MUST accept only a single Audit section for the outstanding
auditor ID and apply the ordinary Audit edit and verification rules. It
MUST reject worker submissions, outside edits and cross-session replay
without importing them. A formatting retry MUST preserve disputed findings.

### RUN-112
For command audit RunCommandAudit MUST invoke only the approved auditor
in the fresh restricted workspace of RUN-045 through RUN-049. It MUST
return its bounded outcome without running implementation. An unavailable
mode MUST stop without substitution.

### RUN-113
Command, strict and trusted audits MUST enforce the existing findings
scope, audit rounds and independent audit and impl allowances after
restart. A return to evals MUST deliver prior findings to a fresh worker.
An untestable clause or excess round MUST preserve Questions and stop at
the ordinary review block.

### RUN-114
When a verification failure leaves the phase with no attempts, CompleteHost
and RunCommandAudit MUST save and block the change through workflow before
returning. The result MUST report the blocked action, the retained attempt
reference and the original failure. If the block was interrupted, the next
RequestHost or RunCommandAudit MUST finish it without dispatching.

### RUN-115
After that block, HostStatus and exact redelivery to CompleteHost MUST report
the blocked action, the same attempt reference and the original failure. They
MUST NOT save another attempt, block again or repeat verification.

### RUN-116
For each hosted audit RequestHost MUST require FreshHistory for an
independent session and support for any required auditor model and effort.
It MUST require both ToolsDisabled and FilesystemDisabled for AuditToolFree
and accept every combination for AuditTrusted. Missing required support
MUST yield P01 identifying the requirement and remedy without reservation,
delivery or fallback.

### RUN-117
On initial delivery and recovery, RequestHost MUST set AuditMode from
the held approved snapshot, reporting strict for AuditToolFree, trusted
for AuditTrusted and an empty string for workers. It MUST preserve the
request's capability declarations, including false flags, separately from
Fireweed checks. It MUST NOT report isolation as verified.

## Decisions

[0075-bounded-agent-invocation] An unset configured timeout defaults to 90 minutes. limit_patterns are
case-insensitive literal substrings, using the final 20 lines of stdout followed
by stderr with terminal newline separators trimmed.

- agent-invocation-logs: Agent logs append length-labeled stdout and stderr records after each invocation, preserving both streams' bytes even without final newlines. A log write error is returned alongside any agent error while the captured result remains available.

- review-frozen-eval-challenges: [challenge-review-response] The reviewer writes a single JSON object to
stdout with string fields `attempt_oid`, `id`, `disposition` and
`rationale`. Its stderr is available for diagnostics.

- block-final-host-failure: @spec(RUN-114) Only a failed verification blocks at settlement. After a host failure or cancellation the old session might still be running, so blocking waits for the next request and any stop report it requires.
