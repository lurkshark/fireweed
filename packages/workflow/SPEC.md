---
depends_on:
    - contracts
    - gitstore
    - assets
    - project
    - checks
id_prefix: FLOW
interface:
    - api.go
    - model/**
name: workflow
---

# workflow

## Specs

### FLOW-001
Start MUST atomically create the local claim for the selected queued change.

### FLOW-002
Verify MUST reject edits forbidden by the approved projected phase zones before
running hooks, checking differences since the held phase base. For a held
step, Verify and Done MUST return an error whose contracts.ErrorCode is Z01
for an edit to protected fireweed.yaml even when loading the edited live file
would return C01.

### FLOW-003
Done MUST require full verification to succeed before committing a phase transition.

### FLOW-004
Successful impl Done MUST apply Added, Modified and Removed spec edits to the module's SPEC.md.

### FLOW-005
Context MUST include the change, all projected Specs, interface contents,
SYSTEM and matching playbook. Compact context MUST include active Decisions
linked to affected IDs, shared matches and all unscoped entries, with a path
to the complete retained record, plus paths and sizes for other relevant
files. Full context MUST include all retained Decisions and the contents of
the other relevant regular files.

### FLOW-006
Start MUST include the approved projected project snapshot in its returned State.

### FLOW-007
Start MUST replace each local Added handle throughout the change with the next
available spec ID for its module. IDs of current and previously removed specs
MUST remain reserved, including specs Removed by the starting change.

### FLOW-008
Start MUST assign a unique run identifier when starting an unstarted change.

### FLOW-009
Start MUST report P04 as a warning when neither the local base nor the shared base contains the change file.

### FLOW-010
Start MUST reject a worktree containing uncommitted changes.

### FLOW-011
Start MUST reject a requested change unless it is the first change returned by
Eligible. With no requested target, Start MUST start that first eligible
change. When Eligible returns no change, Start MUST reject with P01.

### FLOW-012
Start MUST return the canonical absolute worktree root in State.Snapshot.Root.

### FLOW-013
Start MUST set phase to evals when starting an unstarted spec change.

### FLOW-014
Start MUST leave HEAD unchanged.

### FLOW-015
Start MUST reject with P07 when the shared-base unapproved archive count reaches authoring.max_unapproved, whose default is 5.

### FLOW-016
Start MUST reject a competing worktree that attempts to claim the same change.

### FLOW-017
Current MUST resolve only a claim owned by the calling worktree.

### FLOW-018
Start MUST use the current HEAD as the initial phase base of its claim.

### FLOW-019
For a resolvable queued change held by the calling worktree, Current MUST return the project snapshot approved at Start. When supplied the held change's repository-relative path, Current MUST do so even when the live project configuration is malformed or incompatible with the running Fireweed version. Approved MUST expose the same snapshot independently of live project and queue parsing.

### FLOW-020
Verify MUST reject an unapproved alteration of the active change's author fields before running a hook.

### FLOW-021
Verify MUST reject an unapproved alteration of the active change's recorded runtime state before running a hook.

### FLOW-022
Whenever Verify runs the target module's evals it MUST require coverage of every enforced current spec.

### FLOW-023
During evals Verify for spec and fix changes MUST require genuine fail-first
evidence for every enforced change ID that is not already_satisfied.
Review-tagged specs MUST be excluded from fail-first requirements.

### FLOW-024
During impl Verify MUST reject a failing current-module testcase that references a non-quarantined spec.

### FLOW-025
Full impl Verify MUST select dependents using verify_dependents, defaulting
to direct. It MUST also evaluate each module with a conditional case due on
the implementing change exactly once regardless of that setting, requiring
the activated assertion to execute and pass before application.

### FLOW-026
Full impl Verify MUST reject a failed enforced testcase from a selected dependent module.

### FLOW-027
Full impl Verify MUST require boundary verification to succeed.

### FLOW-028
Verify MUST select hooks from the held approved projected project snapshot.

### FLOW-029
Quick Verify MUST skip dependent-module evals.

### FLOW-030
Quick Verify MUST skip boundary verification.

### FLOW-031
Verify MUST leave HEAD unchanged.

### FLOW-032
Done MUST commit a successfully verified evals phase and advance it to audit when audit is enabled.

### FLOW-033
Done MUST commit a successfully verified evals phase and advance it to impl when audit.enabled is false.

### FLOW-034
Audit Done MUST discard a finding whose spec ID is absent or whose quoted clause is not an exact substring of that spec.

### FLOW-035
On re-audit after findings, Done MUST discard findings for IDs without
retained findings in the preceding round. For the first audit after an
independently authorized eval correction it MUST accept findings only
for the reviewed ID, keeping every other previously passed ID closed.

### FLOW-036
Audit Done MUST require every enforced ID in the change's Added, Modified,
fixes or eval_fix entries to appear in a No findings submission's checked-ID list.

### FLOW-037
Retained testable audit findings within the round limit MUST return the change to evals.

### FLOW-038
An audit return to evals MUST increment and persist audit_rounds.

### FLOW-039
Audit Done MUST block the change when retained findings would exceed audit.max_rounds, whose default is 2.

### FLOW-040
Audit Done MUST block the change when a retained finding marks its quoted clause untestable.

### FLOW-041
Audit Done MUST require No findings with a complete checked-ID list before advancing to impl.

### FLOW-042
When audit blocks a change, Done MUST include the blocking findings in its Questions section.

### FLOW-043
Audit blocking MUST release the calling worktree's held change claim.

### FLOW-044
Successful impl Done MUST apply the change's set values to module metadata.

### FLOW-045
Successful impl Done MUST apply Decisions attributed to the change slug and remove entries quoted in Removed decisions.

### FLOW-046
Each successful Done MUST advance the phase base to its new commit.

### FLOW-047
Successful impl Done MUST release only the exact held claim upon application.

### FLOW-048
Failed Done verification MUST leave the phase unadvanced and create no commit.

### FLOW-049
Impl Done MUST require the applied project to pass static validation before committing.

### FLOW-050
Successful impl Done MUST move the active change to the archive with phase applied and commit it together with the application.

### FLOW-051
Each successful Done MUST append one provenance line containing phase,
date, manual or configured agent, version, playbook hash and result counts.
For delegated work it MUST identify the configured alias and host delivery
without treating reported session facts as verified. It MUST preserve
existing nonblank provenance lines unchanged and in order, allowing
normalization of blank separators.

### FLOW-052
Successful Done MUST retain evaluated modules' reports, including their eval-hook stdout and stderr, under `.fireweed/runs/<run>/`. Each evaluated module's report MUST be readable as a JSON `checks.Report` at `<phase>/<module>.json` within that run directory. For module names equal to `costs` without regard to case, the report MUST use `<phase>/reports/<module>.json` and coexist with the phase's `costs.json`.


### FLOW-053
State MUST expose the held projected snapshot so composing commands use the approved graph during hooks.

### FLOW-054
Start MUST reject a dirty worktree or an ineligible queue with an error whose contracts ErrorCode is P01.

### FLOW-055
Verify and Done MUST reject an unsupported phase with an error whose contracts ErrorCode is P01.

### FLOW-056
Start and Current MUST report existing claim ownership or contention failures with an error whose contracts ErrorCode is P02.

### FLOW-057
Verify and Done MUST reject unapproved author, runtime or audit-state alterations with an error whose contracts ErrorCode is P03 before running hooks.

### FLOW-058
Start, Verify and Done MUST reject a stale base with an error whose contracts ErrorCode is P05, retaining the underlying cause in its chain.

### FLOW-059
During audit, Verify MUST apply Done's audit-submission checks. Verify and Done MUST reject malformed or incomplete submissions with an error whose contracts ErrorCode is P09.

### FLOW-060
Done MUST return its existing blocked-change error with contracts ErrorCode P06 while preserving the committed blocking state and claim release.

### FLOW-061
Start MUST distinguish an explicit unknown change selector from queue eligibility. Lifecycle operations MUST return U02 for unknown explicit change selectors, naming the rejected value and listing valid slugs for the operation.

### FLOW-062
Lifecycle operations MUST preserve assigned static, eval, zone and boundary
causes when returning their existing failures, except for lifecycle stale-base
classification P05.
When full implementation verification returns an X01 boundary failure, the
error MUST include the selected unsuppressed violation's module-attributed
message.

### FLOW-063
Block MUST require the calling worktree's current claim with unchanged approved
metadata and phase. It MUST reject a changed HEAD rather than blocking a stale
phase base.

### FLOW-064
Block MUST save the held step's tracked and untracked work as a commit at the
next unused positive refs/fireweed/attempts/<slug>/<n>, preserving prior
attempt refs. It MUST exclude generated run artifacts under `.fireweed/runs/`
even when Git does not ignore them. BlockResult MUST identify the ref and its
commit OID.

### FLOW-065
After saving the attempt, Block MUST restore the step's tracked files,
untracked files and index to the phase base, removing the step's edits from
the checkout. It MUST leave generated run artifacts under `.fireweed/runs/`
on disk with their contents unchanged.

### FLOW-066
Block MUST commit only the held change's assigned IDs, run, current phase and
requested blocked reason over the phase base. The block commit MUST preserve
the approved author and already-committed audit content and exclude step work.

### FLOW-067
On successful blocking, Block MUST release the current claim and return the
blocked State with no held ClaimOID. The resulting working tree MUST be clean
apart from untracked generated run artifacts under `.fireweed/runs/`.

### FLOW-068
Eligible MUST return unblocked queued changes not held back by earlier blocked
changes, in queue order. Empty or entirely waiting queues MUST return an empty
result without an error.

### FLOW-069
Eligible MUST omit a later change targeting the same module as an earlier
blocked change.

### FLOW-070
Eligible MUST omit a later change whose module depends directly or transitively
on an earlier blocked change's module.

### FLOW-071
When a later change has a nonempty Interface section, Eligible MUST omit it if
an earlier blocked change's module depends directly or transitively on its
module. With an empty Interface, that dependency change MUST remain eligible
unless another blocking rule applies.

### FLOW-072
For each candidate, Eligible MUST apply the blocking rules to the graph
projected through that candidate, including preceding queued set edits and its
own set edits.

### FLOW-073
StartFromAttempt MUST resume a committed phase with the same clean-worktree,
eligibility and claim-ownership preconditions as Start. It MUST preserve the
existing run, phase and assigned IDs and leave HEAD unchanged.

### FLOW-074
StartFromAttempt MUST restore the saved step's modified, deleted and newly
added files from refs/fireweed/attempts/<canonical-slug>/<attempt> into the
working tree without reverting later independent changes.

### FLOW-075
While restoring saved worker-editable body sections for the resumed phase,
StartFromAttempt MUST preserve the current change's approved author fields,
runtime state and controller-written provenance.

### FLOW-076
StartFromAttempt MUST reject a non-positive attempt number or missing saved
attempt ref with P01 before claiming or writing the change.

### FLOW-077
For an unstarted change with no Added, Modified or Removed specs, fixes or
eval_fix, and regenerate not true, Start MUST set phase to impl.

### FLOW-078
For an eval_fix change, Verify MUST permit evals-phase edits only in the target
module's evals zone and the current change file. During impl it MUST permit
edits only to that change file.

### FLOW-079
During evals for an eval_fix change, Verify MUST require all target-module
evals to pass rather than fail first, with every listed eval_fix ID covered by
at least one referencing testcase.

### FLOW-080
Start MUST set phase to impl for an unstarted change with regenerate true.

### FLOW-081
Before returning from successful Start of an unstarted regenerate change,
Fireweed MUST delete only the target module's files classified as disposable
by the approved projected zone map, retaining all other files. When claiming a
regenerate change with an already recorded phase, Start MUST retain its existing
disposable files.

### FLOW-082
For a regenerate change, Start MUST emit warning P10 when the module has no
passing drill dated after its latest applied change's implementation Provenance.
A newer passing drill MUST suppress that warning.

### FLOW-083
For a held regenerate change in impl, Context MUST supply the regenerate
playbook in place of the ordinary impl playbook.

### FLOW-084
Release MUST drop only the named claim owned by the calling worktree while
preserving its working files, HEAD and recorded change state.

### FLOW-085
Release MUST reject a missing claim or a claim owned by another worktree with
P02, leaving refs unchanged.

### FLOW-086
Release MUST accept the same unambiguous change path, filename and slug
selectors as Current.

### FLOW-087
Commits MUST return the full object IDs, newest first, of commits reachable
from HEAD that change the selected change document's phase relative to their
first parent, following its pending and archive paths. Selection MUST use file
contents rather than commit messages.

### FLOW-088
Commits MUST resolve pending or archived changes by repository-relative path,
filename or unambiguous slug. It MUST reject missing or ambiguous selectors
with U02.

### FLOW-089
Abandon MUST undo the unapplied change's phase-commit effects identified by Commits and delete its pending change file in one commit, returning that commit's full object ID.

### FLOW-090
Abandon MUST reject a dirty working tree with P01 before changing files, HEAD or refs.

### FLOW-091
Abandon MUST allow an unclaimed change or a claim owned by the calling worktree.
It MUST reject a foreign claim with P02 before changing files, HEAD or refs.
On success it MUST release the selected owned claim.

### FLOW-092
Abandon MUST reject an applied archived change with P01.
After git revert returns that change to the pending queue, Abandon MUST allow dropping it under the same preconditions.

### FLOW-093
Abandon MUST retain saved attempt refs unchanged.

### FLOW-094
The Abandon commit MUST not assign a new phase value.

### FLOW-095
After successful Abandon, its assigned but unapplied spec IDs MUST be available for subsequent Start allocation.

### FLOW-096
Abandon MUST accept the same unambiguous repository-relative path, filename and slug selectors as Commits, rejecting missing or ambiguous selectors with U02.

### FLOW-097
Each Verify that evaluates modules, including through Done, MUST retain a cost snapshot under its existing run/phase directory and return those module costs in Result.Costs.
The snapshot MUST identify the run, phase and UTC recording time, replacing the previous cost snapshot for that run/phase.

### FLOW-098
Each evaluated module's cost MUST report its name, summed JUnit testcase seconds and number of matching testcases per spec ID, counting each testcase once per matching ID.
It MUST report eval and disposable line counts for regular files selected by the held approved projected zone map, counting an unterminated final line and excluding higher-priority zones.

### FLOW-099
Verify and Done MUST return warnings B01 for total evaluated-module seconds above budgets.verify_time (default15m), B02 for each spec's testcase count above budgets.cases_per_spec (default15), and B03 for each module's eval/disposable line ratio above budgets.eval_ratio (default4).
Warnings MUST identify measurement and limit without affecting verification success or failure.
Positive eval lines with zero disposable lines MUST exceed the ratio limit.

### FLOW-100
Costs MUST return the retained run/phase cost snapshots in recording-time order with their module values and budget diagnostics, or an empty slice when none exist.
The retained values MUST reflect the evaluated state even if source files or budget settings later change.

### FLOW-101
Status MUST return every project.Queue entry in queue order with slug, path, module, phase, blocked reason and audit rounds.
Absent phase, reason and rounds MUST appear as queued, empty string and zero respectively.

### FLOW-102
For an unblocked queued change targeting an earlier blocked change's module, Status MUST name that earlier change in WaitingOn with WaitingRule same_module.

### FLOW-103
For an unblocked queued change whose module depends directly or transitively on an earlier blocked change's module, Status MUST name that earlier change with WaitingRule depends_on_blocked.

### FLOW-104
For an unblocked queued change with a nonempty Interface section, Status MUST name an earlier blocked change with WaitingRule interface_dependency when that blocked module depends directly or transitively on the candidate's module.
An empty Interface MUST not trigger this rule.

### FLOW-105
Status MUST determine waiting reasons using the graph projected through each candidate, including preceding and candidate set edits.
Blocked entries and unblocked entries unaffected by the blocking rules MUST have empty WaitingOn and WaitingRule.

### FLOW-106
Status MUST expose the discovered modules with their declared identities, dependency graph and resolved zones.

### FLOW-107
Status MUST list every currently quarantined spec with its module, ID and quarantine reason.

### FLOW-108
Status MUST list every module with boundaries_opt_out and its authored reason.

### FLOW-109
Status MUST report each module's count of applied archived changes whose implementation Provenance date is later than its latest drill report date.
With no drill report, it MUST count all that module's applied archived changes, including zero when there are none.

### FLOW-110
Status MUST count applied changes archived on HEAD whose change file is absent
from the locally known configured remote/base ref, falling back to the local
base when the remote ref is absent. The base and remote MUST use the existing
configured/default base-ref resolution. If neither ref exists, Status MUST
return an error identifying the unavailable base.

### FLOW-111
Status MUST warn with P08 when the most recently applied change ends a chain of three or more applied changes in which each modifies, removes, fixes or eval-fixes a spec ID that its predecessor added or modified. A change's predecessor is the latest of the ten applied changes before it that added or modified such an ID. The warning MUST name the chain's change files and shared IDs.

### FLOW-112
Status MUST report the number of phase-changing commits reachable from HEAD for each applied archived change, matching Commits for that change.

### FLOW-113
Status MUST expose the latest retained ModuleCost for every module with recorded costs, together with the saved budget diagnostics associated with those selected measurements.
Modules without a cost record MUST not receive a fabricated measurement.

### FLOW-114
PRBody MUST render a Markdown description for an explicit Git commit range, identifying its resolved endpoints.
Project configuration, module/spec metadata and change documents MUST come from the range endpoint rather than later HEAD or working-tree edits.

### FLOW-115
PRBody MUST identify each pending or archived change present at the endpoint whose document identity was touched in the range, including its path, module and change kind.
An empty selection MUST be reported explicitly.

### FLOW-116
For every selected change, PRBody MUST include its recorded eval result counts from Provenance and identify its eval-file edits.

### FLOW-117
PRBody MUST identify interface edits, new disposable stubs added in evals, module manifest/other-file edits and worker_writable edits associated with each selected change.

### FLOW-118
PRBody MUST identify preserved-file edits associated with selected changes.

### FLOW-119
PRBody MUST list every review-tagged Added or Modified spec of each selected change with its ID and normative text.
It MUST not list an unrelated pre-existing review spec as changed.

### FLOW-120
PRBody MUST include each selected change's audit_rounds and recorded audit findings, including findings in earlier phase commits that were corrected before the endpoint.

### FLOW-121
PRBody MUST include the selected changes' added and removed Decisions.

### FLOW-122
PRBody MUST list all quarantined endpoint specs with module, ID and reason, every endpoint boundary opt-out with module and reason, and every blocked pending endpoint change with its reason.

### FLOW-123
PRBody MUST show the latest retained measurements and associated B01–B03 diagnostics for modules represented at the endpoint, without fabricating missing measurements.
Saved local cost snapshots MUST remain the measurement source rather than later file counts or recalculated budgets.

### FLOW-124
PRBody MUST list every binary file and every file larger than 256 KB newly added to a disposable zone between the range endpoints, identifying path and byte size.
Each such file MUST produce a B04 warning in Diagnostics and the Markdown body; ordinary smaller text additions MUST not produce B04.

### FLOW-125
An empty or unresolvable range MUST return an error with P01 and the rejected range or resolution cause.
A valid empty range MUST return a report rather than an error.

### FLOW-126
PRBody MUST return an error for which IsEndpointConfigError reports true when the project at the range endpoint fails to load.

### FLOW-127
IsEndpointConfigError MUST report false when PRBody fails because the range cannot be resolved.

### FLOW-128
GC MUST prune refs/fireweed/claims entries whose recorded worktree is missing
or is no longer registered with the same Git common directory, while
retaining claims for live registered worktrees. If the recorded path is a
symlink alias that resolves to such a worktree, GC MUST retain its claim.

### FLOW-129
GC MUST prune refs/fireweed/attempts/<slug>/* only for changes present in changes/archive, retaining attempt refs for unapplied changes.

### FLOW-130
GC MUST prune refs/fireweed/drills/<module>/<date> when the UTC timestamp encoded in the native drill ref name is older than gc.drill_max_age relative to GCRequest.Now, or current UTC time when Now is zero, retaining refs at or newer than the cutoff.

### FLOW-131
GC MUST read gc.drill_max_age as a positive Go duration, defaulting to 720h (30 days) when unset. An invalid configured value MUST return C01 before any pruning.

### FLOW-132
GC MUST return the sorted full names of only its successfully deleted refs. It MUST leave all other refs, HEAD, index and working files unchanged.

### FLOW-133
For a valid queue, Current(root, "") MUST return an error whose contracts ErrorCode is P02 and whose text is `worktree holds no change` when the calling worktree owns none of its change claims.

### FLOW-134
During full impl Verify, mapped testcase failures in valid reports MUST NOT
stop evaluation of the remaining selected modules.
Verify MUST return every completed module's report in Result.Reports.
Cancellation, timeouts, hook execution errors, and invalid or missing reports
MAY stop further evaluation.

### FLOW-135
A phase commit created by Done MUST exclude generated run artifacts under
`.fireweed/runs/`, including when Git does not ignore those files.

### FLOW-136
Done MUST mark errors returned by its full verification step, including audit-phase zone violations, so callers can distinguish them from precondition and phase-transition errors. Marking MUST preserve the original error text, cause and `contracts.ErrorCode`, along with the verification result. `IsVerificationFailure` MUST recognize the marker through error wrapping.

### FLOW-137
For a held evals or impl step with a nonempty `blocked` reason and nonempty `## Questions`, Done MUST save the attempt and block the change before it can advance. The block commit MUST preserve the reason and Questions alongside the approved lifecycle state. Done MUST release the claim and return P06.

### FLOW-138
Context for a held evals or impl step MUST tell the worker how to declare a block using the current change's `blocked` reason and `## Questions`.

### FLOW-139
Approved MUST return the calling worktree's held approved snapshot and canonical change slug and repository-relative queued path, with found true, even when working configuration, module specs or change documents are malformed, changed or missing. It MUST use the canonical worktree root in the returned snapshot.

### FLOW-140
Approved MUST return found false without an error when the calling worktree owns no claim, including when another worktree owns a claim. It MUST return an error whose contracts.ErrorCode is P02 for unreadable or malformed claim data rather than report an approved snapshot.


### FLOW-141
On a successful Start or StartFromAttempt, when the base ref selected by gitstore.BaseRef is not an ancestor of the starting HEAD, the returned State.Diagnostics MUST contain a P05 warning naming that ref and explaining that the queue may be stale. This warning MUST NOT by itself reject or advance the change.

### FLOW-142
Start and StartFromAttempt MUST omit the base-tip P05 warning when the selected base tip is equal to or an ancestor of the starting HEAD.

### FLOW-143
Context MUST use the complete text of .fireweed/playbooks/<name>.md when that override exists, selecting the held phase name or regenerate under FLOW-083. When the override is absent it MUST use the corresponding assets.Playbook text.

### FLOW-144
The playbook hash appended by Done MUST be the full hexadecimal SHA-256 of the exact override or embedded text selected for that completed phase under the Context playbook-selection rule.

### FLOW-145
In audit phase, Verify and Done MUST compare the submitted body with the
approved body under the ApplyAuditEdit rule. A change to protected body
content, including a blank line away from the Audit boundary, MUST fail with
P03.

### FLOW-146
When audit Done retains a finding, it MUST preserve the finding line's text apart
from surrounding whitespace in the recorded Audit section. If the finding blocks the
change, its line in Questions MUST retain the same text.

### FLOW-147
ApplyAuditEdit MUST accept an Audit section edit and any changes to blank
separator lines immediately adjoining that edit. It MUST return the body
with the submitted Audit edit applied to the original, preserving the
original content and separators outside Audit. It MUST reject changes
elsewhere in the body and submissions with multiple Audit sections.

### FLOW-148
AuditScope MUST derive the complete pass list from the approved change and
projected specs following FLOW-036. It MUST return the full list for initial
review and only IDs with retained findings for a re-audit following an
audit return to evals.

### FLOW-149
For a finding missing its explanation, Verify and Done MUST return P09
preserving the typed missing-explanation cause and identifying the ID,
missing explanation and a valid example with the original quote. They MUST
leave the claim, HEAD, phase and audit_rounds unchanged.

### FLOW-150
Verify and Done MUST reject mixed pass and finding submissions, malformed
checked IDs and passes naming unknown IDs with P09. Discarded findings alone
MUST NOT authorize implementation. With a complete valid pass, Done MUST
preserve the normalized one-line archived form.

### FLOW-151
For blocked changes Status MUST list saved attempt numbers in ascending
order and distinguish compatible attempts from missing or incompatible
evidence using the current run, phase and base. It MUST distinguish a block
without a saved attempt from one with recoverable work.

### FLOW-152
Recover MUST require a blocked pending change, positive saved attempt,
nonblank reason and clean unclaimed checkout. It MUST enforce Start’s
ownership, P07 and queue rules as if only that change’s blocked flag were
absent. It MUST reject claim conflicts with P02 and other invalid recovery
inputs with P01 before mutation, preserving specific approval and stale-base
errors.

### FLOW-153
Recover MUST reject missing attempts, different runs or phases, changed
approved obligations, incompatible phase inputs and conflicting saved edits
before changing files, index, HEAD or claims. It MUST allow later
independent commits with a compatible base.

### FLOW-154
Recover MUST commit only removal of the block and a recovery record naming
the original reason, selected attempt number and OID, phase and supplied
rationale. It MUST hold that same phase at the resulting commit with
unchanged run, IDs, author fields, rounds, committed Questions and Provenance.
Recovery MUST NOT count as a pass.

### FLOW-155
Recover MUST restore the selected attempt’s edits, additions and deletions
and only the phase-editable change sections under FLOW-075. It MUST preserve
later independent work, current approved state, recovery history and all
saved refs.

### FLOW-156
On interruption Recover MUST retain the attempt and leave either the
original blocked state or a resumable recovery identified by Status.
Repeating the same request MUST finish an interrupted recovery without
duplicate records or overwriting intervening edits.

### FLOW-157
QueueSummary and Status MUST count each pending change once, as blocked for
a recorded block, otherwise active for a live claim, waiting for a projected
blocking rule, or eligible otherwise. They MUST exclude archives and report
the sum as the pending total.

### FLOW-158
QueueSummary MUST distinguish an empty queue from pending work with no
eligible entries and from a queue with eligible work. Its waiting
classification MUST follow FLOW-102 through FLOW-105 even when earlier
pending graph edits affect dependencies.

### FLOW-159
For a held spec or fix implementation with a passed audit, Done MUST
recognize a fenced JSON object labelled fireweed-challenge in Notes naming
an enforced change ID, eval path, assertion, expected and observed values
and reproduction evidence. It MUST reject missing fields, unknown
obligations or paths outside the target eval zone with P01 and retain normal
approval and zone checks.

### FLOW-160
On a valid challenge Done MUST save the full implementation under FLOW-064,
restore the phase base and release the claim with a P06 review block. It
MUST commit the dispute identity and attempt reference without copying
implementation evidence into ordinary audit inputs. It MUST preserve the
original run, approved obligations, audit and Provenance.

### FLOW-161
Status and saved challenge lookup MUST expose the pending review and
identify its saved attempt. Ordinary recovery and phase advancement MUST
refuse to bypass pending review with P06. Lookup MUST distinguish missing or
mismatched evidence with P01.

### FLOW-162
Review MUST require a clean unclaimed eligible recovery base, matching
pending challenge and saved OID, a rationale and the configured
challenge.reviewer distinct from the implementation worker. It MUST reject a
stale, duplicate or self-issued decision without mutation. A valid decision
MUST record reviewer, disposition, attempt and rationale.

### FLOW-163
For an implementation defect Review MUST restore the original attempt to
held impl for correction without changing evals. For a spec conflict it MUST
retain a P06 block and record the question. For an eval defect it MUST hold
evals on the pre-implementation baseline with the saved implementation
absent.

### FLOW-164
Review MUST refuse an eval correction without enabled independent audit
or when no audit return allowance remains. Opening a correction MUST
consume one return from the existing audit_rounds bound. The original
audit, fail-first evidence and saved attempt MUST remain available
alongside the correction results after restart.

### FLOW-165
During correction Verify and Done MUST permit only the reviewed eval file
and ordinary editable change sections, rejecting other paths with Z01. They
MUST preserve the original obligations, implementation baseline and
previously passing coverage outside the dispute. They MUST require ordinary
fail-first evidence for all originally required IDs before returning to
audit.

### FLOW-166
After correction AuditScope MUST reopen the disputed ID while retaining
prior passes on other IDs. Done MUST require a fresh independent audit pass
with the complete checked list before replay, preserving round counts and
blocking rules. A prior pass, disabled audit or implementation worker
submission MUST NOT authorize replay.

### FLOW-167
After a passing correction audit, replay MUST restore only compatible saved
implementation work to held impl without overwriting corrected evals or
controller records. Conflicts or interruptions MUST retain the saved attempt
and identify a retryable state without a partial application commit. Done
MUST require fresh full verification of the combined tree before
application.

### FLOW-168
For unchanged work Done MUST run the complete applicable verification
exactly once per call, including after a prior quick or full Verify. A
failed check MUST leave no phase commit and a corrected submission MUST
receive fresh full verification.

### FLOW-169
If an otherwise allowed input is added, deleted or changed after full
verification starts but before the commit snapshot, Done MUST refuse unverified
work with P03 and identify the changed path. It MUST retain the claim and
edits for correction without advancing the phase. Controller-generated
reports and prescribed transition edits MUST NOT invalidate verification.

### FLOW-170
Verify and Done MUST classify declared cases for evaluated modules using the
approved projection, retaining the separate deferred results. They MUST
enforce nondeferred coverage and fail-first for reachable behavior, and
reject a deferral that leaves an enforced obligation without executed
coverage.

### FLOW-171
Status MUST list pending deferred and due declarations separately, naming
module, requirement, testcase, declaring change, prerequisite and reason. It
MUST distinguish activation from evidence of execution without assuming a
pass from an archive move.

### FLOW-172
For compact Context the affected set MUST include Added, Modified, Removed,
fixes and eval_fix IDs of the held change. If the set is empty or the change
regenerates the module, Context MUST include all retained choices. It MUST
include a shared match only once and keep superseded history out of the
active list.

### FLOW-173
Verify and Done MUST expose B01 for the evaluated module set, B02 per
measured module and spec and B03 per measured module as structured
observations even below threshold. Observations MUST retain the actual limit
and measurement under FLOW-099, including the line counts for a zero
denominator.

### FLOW-174
Costs MUST return saved observations with their corresponding phase snapshot
unaffected by later budgets or file changes. It MUST keep older snapshots
without structured observations readable without inventing thresholds or
resolving missing measurements.

### FLOW-175
ReserveInvocation MUST bind a new ID to the owning worktree, exact claim,
run, change, phase, attempt, phase base and approved inputs. Concurrent
reservations MUST yield a single outstanding invocation. Repeating an
identical request MUST recover it without advancing the attempt.

### FLOW-176
Invocation MUST recover the outstanding identity and remaining deadline
after restart without editing files or refs. It MUST distinguish a
pending, cancelled, expired or consumed ID from an unknown one and reject
a foreign worktree with P02 without revealing the payload.

### FLOW-177
CancelInvocation MUST invalidate only the matching pending request,
preserving the claim, edits and spent allowances. Expiry, release or
abandonment MUST prevent a late completion even after reacquisition.
Reissuing after invalidation MUST use a different ID and retain spent
attempts for the same run.

### FLOW-178
Spent attempts MUST persist across restart, release and reacquisition of
the same run. When the owner clears a recorded block through Recover, a
reviewed challenge or removal of its blocked reason, the held phase MUST
open a new attempt allowance. Clearing a block MUST NOT change audit_rounds
or reuse an earlier invocation ID.

### FLOW-179
FinishInvocation MUST reject stale, expired, wrong-role or mismatched
submissions before importing anything or running hooks. It MUST recheck
the claim, base and protected inputs while allowing phase-permitted edits.
An outstanding reservation MUST prevent unrelated Done or Block calls
from consuming that attempt.

### FLOW-180
An admitted success MUST follow the same full verification and transition
as Done exactly once, including zone, audit, challenge and concurrent-edit
checks. A verification failure MUST retain evidence and work without
committing an advance. A reported host failure MUST NOT authorize Done.

### FLOW-181
Duplicate or concurrent completion MUST produce at most one transition and
one verification charge. Invocation MUST recover a recorded result after
response loss. An interrupted completion with uncertain effects MUST stop
until CancelInvocation resolves it, with evidence and remaining allowance
intact, without repeating hooks or a commit automatically.

### FLOW-182
For an interrupted completion with no completion still running,
CancelInvocation MUST record the transition as the result when its phase
commit exists. Otherwise it MUST invalidate the ID and retain the claim,
edits and evidence. It MUST charge an attempt only when a verification
outcome was recorded.

### FLOW-183
During evals for spec and fix changes, Verify MUST reject with E01 a failed
case referencing an unchanged enforced spec even when all required
fail-first evidence is present. Unchanged excludes Added, Modified and
fixes IDs. Review and quarantine tags are exempt from this check.

### FLOW-184
When FinishInvocation accepts a host usage stop before verification it
MUST settle the ID as a host failure and restore that reservation's
allowance exactly once. Invocation and the next reservation MUST reflect
the restored allowance across restart without restoring previously spent
attempts. A retry MUST use a fresh ID.

### FLOW-185
FinishInvocation MUST apply the invocation deadline when it admits a
submission. After admitting a success it MUST continue verification and the
phase transition past that deadline, passing the reserved timeout to Done.
It MUST NOT record a verification failure because the deadline passed.

## Decisions

[0012-manual-lifecycle] Provenance lines begin `- <phase>` and use `playbook=<full SHA-256>` plus `tests=N failing=N passing=N` for the reports verified by that Done call.

[0119-verification-costs] Cost snapshots use .fireweed/runs/<run>/<phase>/costs.json beside existing module
reports; repeated verification in that phase replaces its snapshot, as it does
the module reports. Each regular file's line count is newline count plus one
when nonempty content lacks a trailing newline.

[0120-status-report] When several earlier changes hold one entry, report the first in queue order,
with same-module, dependent and interface-dependency precedence. Applied order
uses implementation Provenance dates, newest first with archive path as the
tie-breaker; a drill report date counts regardless of result. Budget diagnostics
from selected snapshots are returned once each, rather than recomputed from
later settings or source edits. PhaseCommits keys are archived change filenames
without .md.

[0123-pr-body-report] Selected changes are identities touched by range commits and present at its end;
removed change documents are absent from that endpoint report. Review context for
a selected change includes its phase commits reachable at the endpoint, so a
range covering only its final phase retains earlier eval/stub/audit information.
Binary follows Git's text/binary classification; 256 KB is262144 bytes, with
strictly larger text files warned. File categories use that phase's declared
metadata; endpoint exceptions use the endpoint's declarations.
Cost measurements use a Cost/Metric Markdown section with one row per measured
module: module, seconds, cases per spec (`ID: count`), eval lines, disposable lines.

- recover-blocked-attempts: Append recovery records to the controller-owned `## Recovery` section.

- expose-budget-observations: For B03 with positive eval lines and zero disposable lines, the observed
value is null, both line counts are recorded, and the budget is exceeded.
When both line counts are zero, the observed ratio is zero.

- verify-admitted-deliveries: @spec(FLOW-185) The invocation deadline limits the host session. Verification keeps the hook timeouts that Done already applies, so an admitted result needs no second deadline.
