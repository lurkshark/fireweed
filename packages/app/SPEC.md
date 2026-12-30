---
depends_on:
    - contracts
    - gitstore
    - assets
    - project
    - checks
    - workflow
    - runner
id_prefix: APP
name: app
---

# app

## Specs

### APP-001
The CLI MUST run help, version, explain <code> and playbook <name> successfully
outside a project, returning the corresponding assets text on stdout with exit
0 and empty stderr. These commands MUST also work in a directory containing an
invalid fireweed.yaml.

### APP-002
Each information command MUST accept --json and emit one JSON object with schema
1, string data equal to its plain text result, and an empty diagnostics array.
It MUST return exit 0 and leave stderr empty.

### APP-003
Unknown commands or options and missing or extra arguments MUST return exit 2 with a nonempty corrective U01 diagnostic.

### APP-004
modules MUST report the validated graph from the held approved snapshot while this worktree owns a change, even when live configuration, module specs or queued documents are malformed or missing. Without an owned claim it MUST report the validated current graph.

### APP-005
new-change <module> <slug> MUST use the discovered project root to create the project API's queued skeleton and print its repository-relative path with exit 0.

### APP-006
stamp <change> MUST discover the root, invoke project.Stamp and print confirmation with exit 0, accepting the existing change aliases and leaving Added handles unassigned.

### APP-007
check MUST invoke project.Check and exit 0 when no error diagnostics remain, or exit 1 with all diagnostics when static checks fail.

### APP-008
Without --history or --stale, show <module> [ID] MUST return the current module document or selected item, using the whole-queue project projection with --projected.

### APP-009
Without --from-attempt, start <change> MUST discover the root, invoke
workflow.Start and print first-step workflow.Context with exit 0, assigning IDs,
run and phase without committing.

### APP-010
verify [change] MUST invoke workflow with the actual invoking executable as Bin, returning 0 for success, 1 for failed checks or blocked state and 2 for usage or configuration errors; plain success names the resulting phase.

### APP-011
context <change> [--full] MUST return the held workflow.Context text, using compact or full behavior as requested, with exit 0 and empty diagnostics.

### APP-012
coverage MUST evaluate current module spec text by default, the held approved projected spec text when --with-change selects the held change, or the requested live projection's spec text for another queued change. While held, execution MUST use the approved configuration, module graph, zones and hooks, including for another selected projection. It MUST set FIREWEED_BIN to the actual executable.


### APP-013
Unknown explain codes or playbook names MUST return exit 2 with a nonempty corrective U02 diagnostic.

### APP-014
gc and migrate listed by help MUST dispatch supported maintenance operations instead of reporting that they are unimplemented or under construction.

### APP-015
Failed --json requests MUST use the schema-1 envelope with null data and a diagnostic containing code and message.

### APP-016
modules MUST discover the nearest ancestor fireweed.yaml.

### APP-017
modules --json MUST return schema 1 with array data containing name, id_prefix, dir, depends_on and resolved zone arrays, plus empty diagnostics on success.

### APP-018
modules MUST return exit 0 on success or exit 2 for missing or invalid project inputs, with a corrective failure diagnostic: C01 for configuration, C02 for graph, C03 for document syntax or C12 for metadata errors.

### APP-019
new-change MUST return exit 2 with corrective diagnostics U01 for invalid arguments or slug, U02 for an unknown module and C13 for duplicate slugs, preserving existing files.

### APP-020
new-change --json MUST use schema 1 with string path data on success, or null data and code/message diagnostics on failure.

### APP-021
stamp MUST return exit 2 for usage or configuration errors and exit 1 for stamping rejections, with code/message diagnostics.

### APP-022
stamp --json MUST return schema 1 with string confirmation data on success, or null data and diagnostics on failure.

### APP-023
check MUST return exit 2 for usage or configuration errors with code/message diagnostics.

### APP-024
check --json MUST return schema 1 with string summary data on success, null data on failure and the reported diagnostics.

### APP-025
Without --history, show --json MUST return identical text as schema-1 string data with empty diagnostics and exit 0 on success.

### APP-026
show MUST return exit 2 with code/message diagnostics for unknown or ambiguous module or item, invalid arguments or configuration errors.

### APP-027
start MUST preserve reported warnings and return exit 1 for lifecycle rejection or exit 2 for usage or configuration errors, with corrective code/message diagnostics.

### APP-028
start --json MUST return schema 1 with context string data on success or null data on failure.

### APP-029
done [change] MUST invoke full workflow.Done with the actual invoking executable as Bin, returning 0 for success, 1 for failed checks or blocked state and 2 for usage or configuration errors; plain success names the resulting phase.

### APP-030
verify --quick MUST use quick checks without committing.

### APP-031
verify and done --json MUST return schema 1 with result data on success or null on failure and reported code/message diagnostics.

### APP-032
context --json MUST return identical workflow.Context text as schema-1 string data.

### APP-033
context MUST return exit 2 for usage or configuration errors and exit 1 for held-state lookup failures, with corrective code/message diagnostics and null JSON data.

### APP-034
coverage MUST map results to IDs and require coverage and pass, returning exit 0 on success or exit 1 on failed checks.

### APP-035
coverage MUST return exit 2 with corrective diagnostics for usage, configuration or unknown module/change errors.

### APP-036
coverage --json MUST return schema 1 with report data on success, null on failure and code/message diagnostics.

### APP-037
Existing static failures exposed by the CLI MUST report the D006 code that the failing Diagnostic carries or that contracts.ErrorCode returns for the failing error: C01 configuration, C02 graph, C03 syntax, C04 normative text, C05 identities, C06 tags, C07 change structure, C08 bases, C09 handles, C12 metadata or C13 queue identity.

### APP-038
CLI lookup rejections for unknown names or ambiguous projected change-local handles MUST use U02. Invalid graphs, module spec identities and other static validation failures MUST retain their D006 static codes.

### APP-039
Existing operational precondition failures without a more specific D006 cause MUST report P01.

### APP-040
For workflow or checks failures carrying an assigned code, the CLI MUST preserve that code and reported warnings.

### APP-041
init MUST create fireweed.yaml in the current directory with format version 1, a binary range >=MAJOR.MINOR, <MAJOR.(MINOR+1) derived from assets.Version, base main, remote origin and modules [packages/*].

### APP-042
init MUST write the selected recipe's module_defaults, hooks, protected and worker_writable values into the generated configuration.

### APP-043
init MUST create an editable SYSTEM.md project scaffold when absent and retain an existing SYSTEM.md unchanged.

### APP-044
init MUST create or update the fireweed managed AGENTS.md block, pointing to author-change and context, while preserving text outside the markers.

### APP-045
init --recipe <name> MUST accept any currently available recipe returned by assets.BuiltinRecipe(name) and copy its Files into their project-relative destinations without changing their contents.

### APP-046
Successful init MUST print the selected recipe's instructions on stdout and return exit 0 with empty stderr.

### APP-047
init --recipe none MUST write minimal setup without language hooks, templates or canaries and print the eval, boundaries and setup hook contract.

### APP-048
init --recipe ./directory MUST load recipe.yaml module_defaults, hooks, protected and worker_writable metadata and recipe.md instructions from that directory.

### APP-049
init with a local recipe MUST copy the directory's files/ contents into matching project-relative destinations and copy its instructions to .fireweed/recipes/local.md.

### APP-050
By default init MUST create a normal packages/app module named app with prefix APP and no dependencies, rendering available module templates with name app, prefix APP and package app.

### APP-051
init --no-app MUST skip creation of the app module.

### APP-052
When the selected recipe supplies no module templates, init MUST create a minimal app SPEC.md with empty Specs and Decisions sections.

### APP-053
init MUST store the worker command in agent.commands and set agent.default to its alias. It MUST keep codex and claude presets as argv lists and preserve a custom template containing {prompt} or {prompt_file} as a shell string.

### APP-054
init MUST enable audit by default. When --audit-agent is supplied, it MUST accept the same presets and custom forms as --agent and set audit.agent to the alias of that command in agent.commands. Otherwise it MUST omit the audit selector so audit inherits the worker default.

### APP-055
init MUST reject missing --recipe or --agent values, malformed options or extra
positional arguments with corrective U01 and exit 2 before creating files.
Missing-input messages MUST list valid recipe and agent choices, including the
rust-cargo recipe.

### APP-056
init MUST return U02 and exit 2 for an unknown recipe name, C03 for unreadable or malformed local recipe documents, and C12 for invalid local recipe metadata types, without creating setup files.

### APP-057
init MUST refuse an existing fireweed.yaml with P01 and exit 2, preserving existing project files.

### APP-058
init MUST refuse conflicting generated recipe or module files with P01 and exit 2 rather than overwrite them.

### APP-059
init MUST retain existing .gitignore entries and ensure .fireweed/runs/ is ignored so lifecycle reports do not become forbidden worktree edits.

### APP-060
init MUST copy setup and print instructions without executing configured agents or hooks.

### APP-061
init --json MUST return schema 1 with instruction text as string data and empty diagnostics on success, or null data and code/message diagnostics on failure, with empty stderr.

### APP-062
doctor MUST discover the nearest ancestor fireweed.yaml and invoke checks.Doctor for that project root.

### APP-063
doctor MUST supply the actual invoking executable as DoctorRequest.Bin so scratch hooks query the running NEW CLI.

### APP-064
doctor --no-agent MUST skip configured worker and audit commands while retaining hook canary and recovery checks.

### APP-065
Plain doctor output MUST identify each reported probe's outcome and retain reported diagnostic codes, warning status and named failure details.

### APP-066
doctor MUST return exit 0 when no error diagnostics remain, including warning-only results, exit 1 for static or probe failures, and exit 2 for usage or configuration-loading errors.

### APP-067
doctor --json MUST emit schema 1 with an object containing a checks array on success or null data on failure, retaining code/message/path/warning diagnostics and leaving stderr empty. Each canary check MUST use its probe name as name and keep the hook scope in detail.

### APP-068
agents-md --write MUST discover the nearest ancestor fireweed.yaml and refresh AGENTS.md at that project root.

### APP-069
agents-md --write MUST regenerate the current fireweed managed block while preserving text outside its markers exactly.

### APP-070
agents-md --write MUST create AGENTS.md when absent or append the managed block when neither marker exists.

### APP-071
agents-md --write MUST reject unpaired managed-block markers with corrective P01 and exit 2, preserving the existing text.

### APP-072
agents-md --write MUST print confirmation and exit 0 on success, or exit 2 with corrective U01 for usage, C01 for missing/invalid fireweed.yaml or P01 for operational file/setup failures.

### APP-073
agents-md --write --json MUST emit schema 1 with confirmation string data and empty diagnostics on success, or null data and code/message diagnostics on failure, leaving stderr empty.

### APP-074
In command mode next MUST discover the nearest ancestor fireweed.yaml
and invoke runner.Next for that project, supplying the actual invoking
executable as Bin. With delegate selected it MUST refuse with U01 and
exit 2 before claiming, starting work or spending attempts, directing
the caller to fireweed worker-mode and fireweed help delegate.

### APP-075
next MUST accept --allow-unmerged, passing true only when present. It MUST
reject extra positional arguments and unsupported options with corrective U01
and exit 2; --allow-unmerged MUST be rejected for unrelated implemented commands.

### APP-076
Plain next MUST identify the applied change or empty queue after successful
runner completion. On a clean usage stop it MUST name the held change and show
the wait/budget reason with instructions for resuming it.

### APP-077
next MUST return exit0 for an applied change or empty queue, exit1 for ordinary
runner execution or lifecycle failure, exit2 for usage or configuration errors,
and exit3 for a clean usage stop.

### APP-078
next failure diagnostics MUST report the code that contracts.ErrorCode
returns for the returned error, or P01 when it returns none, and include a
corrective action.

### APP-079
next --json MUST emit schema1 and leave stderr empty. It MUST use object data
containing change, run, phase and empty on success or a clean usage stop, with
a nonempty reason reporting completed wait, next wait and budget on a stop.
On failure it MUST use null data with code/message diagnostics.

### APP-080
In command mode run MUST discover the nearest ancestor fireweed.yaml
and invoke runner.Run for that project with the actual invoking
executable as Bin. With delegate selected it MUST reject queue execution
with U01 and exit 2 before claiming, starting work or spending attempts,
pointing to fireweed worker-mode and fireweed help delegate.

### APP-081
run --max N MUST accept a positive integer and supply it as Max, using zero
when --max is absent. It MUST reject missing, noninteger or nonpositive values,
extra positional arguments and unsupported options with corrective U01 and
exit 2; --max MUST be rejected for unrelated implemented commands.

### APP-082
run MUST accept --allow-unmerged and supply AllowUnmerged true only when the
flag is present, using false by default.

### APP-083
After successful runner completion, plain run MUST identify applied changes
and their count, including whether the queue is empty or Max left queued work.
On a clean usage stop it MUST retain the applied names/count and show the
wait/budget reason with instructions for resuming.

### APP-084
run MUST return exit0 for successful queue completion, Max termination or an
empty queue, exit1 for execution or lifecycle failure including any earlier
blocked change, exit2 for usage or configuration errors, and exit3 for a clean
time or usage stop.

### APP-085
run failure diagnostics MUST report the code that contracts.ErrorCode
returns for the returned error, or P01 when it returns none, and include a
corrective action.

### APP-086
run --json MUST emit schema1 and leave stderr empty. It MUST use object data
containing applied change/run/phase summaries, empty and limited on success or
a clean usage stop, with a nonempty reason reporting completed wait, next wait
and budget on a stop. On failure it MUST use null data with code/message
diagnostics.

### APP-087
start <change> --from-attempt N MUST discover the project root and invoke
workflow.StartFromAttempt with the selected change and N. On success it MUST
return workflow.Context in the existing plain or JSON start shape with exit 0.

### APP-088
For start, --from-attempt MUST require one positive integer and reject missing,
noninteger, nonpositive or repeated values with corrective U01 and exit 2 before
mutation. Its value diagnostics MUST describe valid start usage. Other commands
MUST reject --from-attempt with U01 and exit 2.

### APP-089
run --for D MUST require one positive Go duration and pass it as RunRequest.For,
using zero when absent. It MUST reject missing, malformed, nonpositive or repeated
values and use by other commands with corrective U01 and exit2 before mutation,
showing valid run usage.

### APP-090
On a clean runner time stop, run MUST return exit3 with retained applied summaries
and a nonempty reason naming the time limit. Plain output MUST include the
applied count and resume guidance. JSON MUST use the existing schema1 run object
with reason and empty/limited flags, leaving stderr empty.

### APP-091
release <change> MUST discover the nearest project root and invoke
workflow.Release for the named change. On success it MUST print confirmation
with exit0, preserving work, runtime state and HEAD while dropping only the
owned claim.

### APP-092
release MUST return exit1 with the workflow cause code and corrective action
when claim release fails, including missing or foreign claims. It MUST return
exit2 with a corrective diagnostic for usage or project configuration errors.

### APP-093
release --json MUST emit schema1 with confirmation string data and empty
diagnostics on success, or null data with code/message diagnostics on failure.
It MUST leave stderr empty.

### APP-094
commits <change> MUST discover the nearest project root and invoke
workflow.Commits. Plain success MUST print the returned object IDs one per line
in returned order with exit0, returning empty output when the list is empty.

### APP-095
commits MUST return exit2 with corrective U01 for usage errors, U02 for selector
errors, and the existing cause code for project configuration errors. Other
workflow failures MUST return exit1 retaining their cause code and a corrective
action.

### APP-096
commits --json MUST emit schema1 with an array of returned object IDs, including
an empty array for no commits, and empty diagnostics on success. On failure it
MUST emit null data with code/message diagnostics. It MUST leave stderr empty.

### APP-097
abandon <change> MUST discover the nearest project root and invoke workflow.Abandon for the named change.
Plain success MUST print confirmation naming the change and returned full commit object ID with exit0.

### APP-098
abandon MUST return exit2 with corrective U01 for usage errors, U02 for selector errors, and the existing cause code for project configuration errors.
Other workflow failures MUST return exit1 retaining their cause code and a corrective action.

### APP-099
abandon --json MUST emit schema1 with confirmation string data and empty diagnostics on success.
On failure it MUST emit null data with code/message diagnostics.
It MUST leave stderr empty.

### APP-100
new-module <name> --prefix <P> MUST discover the nearest project root and create the named module from .fireweed/templates/module in a new directory matched by the configured module globs.
It MUST use that project-owned copy rather than replace it with embedded templates.

### APP-101
Module creation MUST render template contents using name, prefix, package, module_dir and go_module substitutions, removing a terminal .tmpl suffix from output filenames.
The resulting SPEC.md MUST declare the requested module name and prefix and be loadable as part of the project graph.

### APP-102
new-module MUST reject an existing module name, existing ID prefix or occupied destination before writing module files, preserving the existing module and destination contents.

### APP-103
new-module MUST return exit2 with corrective U01 for invalid arguments and options, the existing cause code for project errors, C03 for missing or malformed templates, and P01 for conflicting module identity or destination.
It MUST reject requests before writing module files when these errors are present.

### APP-104
Successful new-module MUST return exit0 and print the repository-relative module directory.
With --json it MUST emit schema1 string data equal to that directory and empty diagnostics; failures MUST emit null data and code/message diagnostics with empty stderr.

### APP-105
check-commits [range] MUST discover the nearest project root and call checks.History with the supplied range, or an empty range when omitted to use the configured local base.
Plain success MUST return exit0, report the number of checked commits, and list each squashed change with its full commit object ID and change path.

### APP-106
check-commits MUST return exit1 for history-rule violations and report every returned H01–H04 diagnostic with its affected path, full commit object ID and corrective action.

### APP-107
check-commits MUST return exit2 with corrective U01 for invalid arguments/options and the existing cause code for project configuration errors.
Operational history failures MUST return exit1 with their existing cause code, or P01 when uncoded, and a corrective action.

### APP-108
Successful check-commits --json MUST emit schema1 object data with commits in returned order and squashed entries containing commit and change, using empty arrays when appropriate and empty diagnostics.
Failures MUST emit null data with code/message diagnostics.
It MUST leave stderr empty.

### APP-109
ci [range] MUST discover the nearest project root and run static project checks plus history checks on the supplied range, or the configured local-base range when omitted.
Static or history errors MUST prevent a successful CI result.

### APP-110
ci MUST run evals for every discovered module and require passing coverage of its current specs, regardless of verify_dependents.
The configured boundary checks MUST also pass for CI to succeed.

### APP-111
ci MUST run doctor canaries by default with agent probes disabled.
With --no-doctor it MUST skip the doctor canaries while retaining the other deterministic checks.

### APP-112
Successful ci MUST return exit0 with a confirmation.
Usage and project configuration errors MUST return exit2 with corrective guidance, using U01 for usage and the existing cause code for configuration.
Deterministic check failures MUST return exit1 retaining their cause codes and corrective guidance.

### APP-113
Successful ci --json MUST emit schema1 confirmation-string data and collected diagnostics, including warnings.
Failures MUST emit null data with code/message diagnostics.
It MUST leave stderr empty.

### APP-114
list MUST discover the nearest project root and list project.Queue entries in returned order.
Plain success MUST return exit0 and identify every queued change by slug, path and module, with empty output for an empty queue.

### APP-115
Each listed entry MUST report its phase, using queued when the phase is absent.
It MUST report the blocked reason and audit rounds, using an empty reason and zero rounds when absent.

### APP-116
Usage and project configuration errors MUST return exit2 with corrective guidance, using U01 for usage and the existing cause code for configuration.
Queue failures MUST return exit1 with their existing cause code and corrective guidance.

### APP-117
Successful list --json MUST emit schema1 ordered-array data with slug, path, module, phase, blocked and audit_rounds fields, including an empty array for an empty queue, and empty diagnostics.
Failures MUST emit null data with code/message diagnostics.
It MUST leave stderr empty.

### APP-118
status MUST discover the nearest project root and expose workflow.Status for it.
Successful status MUST return exit0, including empty queues and warning-only reports.

### APP-119
Plain status MUST identify every queued entry in returned order by slug, path and module, with its phase, blocked reason, audit rounds, waiting change and blocking rule.
It MUST report an empty queue explicitly when there are no entries.

### APP-120
Plain status MUST identify discovered module names, prefixes, directories, dependencies and resolved zones.
It MUST report quarantines with module/ID/reason, boundary opt-outs with module/reason, each module's drift, the unapproved count and each archived change's phase-commit count from the returned report.

### APP-121
Plain status MUST show every returned module cost with its JUnit seconds, testcase counts per spec, eval lines and disposable lines.
Modules without a recorded cost MUST not receive a fabricated measurement.

### APP-122
Successful status --json MUST emit schema1 object data containing modules, queue, quarantines, boundary_opt_outs, drift_since_drill, unapproved, phase_commits and metrics.
Empty array/map containers MUST appear as arrays/maps rather than null.
It MUST leave stderr empty.

### APP-123
JSON module rows MUST use the existing name, id_prefix, dir, depends_on and zones shape.
Queue rows MUST use slug, path, module, phase, blocked, audit_rounds, waiting_on and waiting_rule.
Quarantine and opt-out rows MUST use module/id/reason and module/reason fields respectively.

### APP-124
JSON metrics MUST use module, seconds, cases_per_spec, eval_lines and disposable_lines fields.
The cases_per_spec, drift_since_drill and phase_commits maps MUST retain their returned identifier/count associations.

### APP-125
status MUST retain the returned diagnostic codes and messages, including budget and P08 warnings.
JSON diagnostics MUST retain path when present and warning status; plain output MUST show each diagnostic code and message.

### APP-126
Usage and project configuration errors MUST return exit2 with corrective guidance, using U01 for usage and the existing configuration cause code.
Status failures MUST return exit1 with corrective guidance, retaining assigned cause codes and using P01 for an unavailable base ref.
JSON failures MUST use null data with code/message diagnostics and empty stderr.

### APP-127
pr-body MUST discover the nearest project root and expose workflow.PRBody for the supplied explicit range.
Requested endpoint data MUST remain authoritative when later HEAD or working-tree metadata differs.

### APP-128
Plain pr-body MUST print the report Body and show every returned diagnostic code and message.
Successful reports MUST return exit0, including empty selections and warning-only reports.

### APP-129
Successful pr-body --json MUST emit schema1 with string data equal to the report Body and retained diagnostic codes, messages, warning status and path when present.
It MUST leave stderr empty.

### APP-130
Missing or extra ranges and invalid options MUST return exit2 with U01 and corrective guidance.
Project discovery or endpoint configuration-loading failures MUST return exit2 with the existing cause code or C01 and corrective guidance.
Unresolvable ranges MUST return exit1 with P01, the range resolution cause and corrective guidance.

### APP-131
JSON pr-body failures MUST emit null data with cause-code/message diagnostics and empty stderr.

### APP-132
show <module> [ID] --history MUST discover the nearest project root, call project.SpecHistory with the optional ID filter and return its entries in order with exit0.
Plain output MUST include each archive path, module, matching IDs, implementation date, Motivation, added and removed Decisions and complete Provenance.
Empty history MUST print an explicit no-history message with exit0.

### APP-133
Successful show --history --json MUST emit schema1 with ordered array data, empty diagnostics and empty stderr.
Each row MUST contain path, module, ids, motivation, decisions, removed_decisions, provenance and implementation_date, the latter an RFC3339 timestamp or an empty string when undated.
Empty history MUST use an empty array.

### APP-134
--history MUST be accepted only with show and MUST reject combination with --projected, using exit2 and a corrective U01 diagnostic for either misuse.

### APP-135
History MUST return exit2 for lookup failures with U02 naming the rejected module or ID, or for missing or malformed project configuration with C01.
Other project.SpecHistory failures MUST return exit1 retaining their cause code and corrective guidance.
Failure output MUST contain code/message diagnostics: JSON uses null data and empty stderr; plain output uses empty stdout and stderr diagnostics.

### APP-136
drill <module> MUST discover the nearest project root and invoke runner.Drill with that Root, the requested Module and the actual invoking executable as Bin. It MUST leave Timeout unset so configured backend bounds apply.

### APP-137
A successful drill MUST return exit 0 with empty stderr and plain output identifying the module, passing result, project-relative native report path and retained rebuilt-code ref.

### APP-138
Successful drill --json MUST return exit 0 with schema 1 object data containing module, result, report, ref and base_commit string fields associated with the runner result. It MUST emit empty diagnostics and empty stderr.

### APP-139
drill MUST reject missing or extra module arguments with exit 2 and corrective U01, and an unknown module with exit 2 and corrective U02 naming it. These rejections MUST invoke neither setup/eval hooks nor agents.

### APP-140
drill project-discovery or configuration-loading failures MUST return exit 2 with corrective diagnostics retaining their cause code or C01 when uncoded. JSON MUST use schema 1 with null data and empty stderr; plain failures MUST use empty stdout and stderr diagnostics.

### APP-141
Ordinary runner.Drill failures MUST return exit 1 with corrective diagnostics retaining the cause code or P01 when uncoded. Diagnostics MUST identify the native report and rebuilt ref when those artifacts exist. JSON MUST use schema 1 with null data and empty stderr; plain failures use empty stdout and stderr diagnostics.

### APP-142
A clean runner.IsUsageStop error with drill Result stopped MUST return exit 3 with the stop reason and any native report/ref identifiers. JSON MUST use schema 1 object data containing module, result, report, ref, base_commit and reason, with empty diagnostics and stderr; plain output MUST name the stopped module and reason.

### APP-143
show --stale <change> MUST discover the nearest project root and query project.StaleSpecs for the pending change selector.
For each recovered entry in returned order, it MUST identify the spec and display a line diff from Before to Current, distinguishing removed and added lines.

### APP-144
For an unrecovered stale entry, show --stale MUST identify the spec, display its RecordedHash and Current text, and indicate that stamped text was unavailable.
It MUST NOT present an unverified historical text as a recovered diff.

### APP-145
The CLI MUST accept show --stale with exactly one change selector and reject its combination with --history or --projected.
Use of --stale outside show or invalid stale-view arguments MUST return exit 2 with corrective U01 guidance describing valid show --stale usage.

### APP-146
show --stale MUST return exit 2 for change lookup failures, retaining U02 for an unknown selector or C13 for an ambiguous slug and naming the rejected selector.
Project discovery or configuration errors MUST return exit 2 retaining their cause code or C01 when uncoded; other query failures MUST return exit 1 retaining their cause code or P01.

### APP-147
check --fix MUST fill missing Modified and Removed bases across the pending queue using project.StampMissing before ordinary project.Check diagnostics.
Every existing bases entry, including valid and stale hashes, MUST remain unchanged; stale conflicts MUST still produce C08 and exit 1.

### APP-148
check --fix MUST use check's existing plain/JSON success and diagnostic shapes, returning exit 0 only when no error remains.
Stamping rejections MUST return exit 1 with their cause code and corrective guidance; project discovery or configuration errors MUST retain exit 2.

### APP-149
The CLI MUST accept check --fix without positional arguments and reject --fix with other commands.
Invalid fix-command usage MUST return exit 2 with corrective U01 guidance describing valid check --fix usage before mutation.

### APP-150
gc MUST discover the nearest project root, invoke workflow.GC and return exit 0 on success. Plain output MUST list the sorted full pruned ref names or explicitly report that no refs were pruned.

### APP-151
Successful gc --json MUST emit schema 1 object data containing a pruned array of sorted full deleted ref names, including an empty array when nothing was pruned, with empty diagnostics and stderr.

### APP-152
gc MUST return exit 2 for project discovery or configuration failures, retaining the cause code or C01 when uncoded. Other cleanup failures MUST return exit 1 retaining the cause code or P01 when uncoded. Failures MUST give corrective diagnostics, with null data and empty stderr in JSON mode.

### APP-153
migrate MUST discover the nearest project root and validate a format-1 project with project.Check before reporting already current with exit 0. The format-1 operation MUST leave working files, index, HEAD and refs unchanged.

### APP-154
migrate --json MUST emit schema 1 with string data equal to the plain confirmation on success or null data on failure. It MUST retain diagnostic codes and messages, with empty stderr.

### APP-155
migrate MUST return exit 2 for usage, project discovery or loading failures and unsupported format versions, using U01 for usage, C01 for unsupported formats and the existing loading cause code otherwise. Static validation errors MUST return exit 1 with their existing cause codes. All failures MUST include corrective guidance.

### APP-156
The CLI MUST return assets.Help for help, --help and -h, and assets.CommandHelp
for help <command>, <command> help, <command> --help and <command> -h, with
exit 0 and empty stderr for supported commands. These forms MUST work outside
a project and with an invalid fireweed.yaml, without requiring the command's
ordinary arguments or options.

### APP-157
Every successful help form MUST accept --json and emit the schema-1 envelope
with string data identical to the corresponding plain output, an empty
diagnostics array and empty stderr.

### APP-158
An unknown command requested through a help form MUST return exit 2 with U02,
the rejected name and guidance to fireweed help. Extra arguments or unsupported
options in a help request MUST return exit 2 with corrective U01 guidance
showing a valid help form. JSON failures MUST use the existing schema-1 null
data and diagnostics envelope with empty stderr.

### APP-159
new-module MUST accept names matching `[a-z][a-z0-9]*(?:-[a-z0-9]+)*` and prefixes matching `[A-Z][A-Z0-9]*`, with each match covering the entire value. Values outside those ASCII grammars MUST produce corrective U01 and exit 2 before writing module files.


### APP-160
coverage --with-change selecting the held change MUST accept its canonical slug, queued basename or repository-relative path and work despite malformed or missing live configuration, module specs or change documents. Default coverage and coverage selecting another change MUST report the existing cause when their required live spec text or projection cannot be read, without running an eval hook.


### APP-161
Successful init MUST create changes/ and changes/archive/ as directories, including with --no-app and every supported recipe selection. Existing queue and archive directories and their contents MUST be retained.

### APP-162
If changes or changes/archive is occupied by a regular file, init MUST reject with P01 and exit 2 before writing setup files. The diagnostic MUST identify the conflicting path.

### APP-163
For commands using live project configuration, the CLI MUST require project.CheckCompatibility to accept that configuration before command effects or hook/agent execution. A compatibility rejection MUST return exit 2 with C01 and corrective guidance.

### APP-164
While a change is owned, modules, coverage, next and run MUST check compatibility against the held approved configuration used by their operations. Compatibility admission MUST NOT add live-config parsing to their approved-snapshot paths or replace live configuration required by other commands with a held snapshot. An approved-configuration rejection MUST return exit 2 with C01 and corrective guidance before command effects or hook/agent execution.

### APP-165
Help forms, version, explain and playbook MUST retain their specified standalone behavior. init and migrate MUST retain their setup and format-validation preconditions. pr-body MUST preserve APP-127's endpoint authority without compatibility admission against live configuration or the recorded endpoint, including when live configuration is malformed.

### APP-166
drill --agent <alias> MUST pass the supplied alias to runner.Drill as AgentAlias. A missing, empty or repeated --agent value MUST return exit 2 and corrective U01 before running hooks or agents.

### APP-167
An unknown drill agent alias MUST return exit 2 with U02 naming the alias and pointing to the agent.commands mapping in the project configuration. In JSON mode, drill MUST emit this diagnostic in a schema 1 envelope with null data and empty stderr.

### APP-168
After normal project discovery, context for a selected change owned by the caller's
worktree MUST return the held context even when live fireweed.yaml is malformed or
its binary pin excludes the running binary.

### APP-169
After normal project discovery, release for a selected claim owned by the caller's
worktree MUST release that claim even when live fireweed.yaml is malformed or its
binary pin excludes the running binary.

### APP-170
When verify or done selects a change owned by the caller's worktree, compatibility
admission MUST use that change's held approved configuration without parsing live
fireweed.yaml for admission. An incompatible approved configuration MUST return
exit 2 with C01 and corrective guidance before running hooks or changing phase.

### APP-171
For each Codex preset selected by init as worker or explicit auditor, init
MUST register `["codex", "exec", "-"]` and include its alias in the
agent.stdin list. It MUST leave inherited audit selection implicit and
exclude Claude and custom templates from that list.

### APP-172
On a newly initialized Codex project, next MUST deliver each full evals,
restricted audit and implementation prompt of at least 2 MiB exactly on
stdin without a prompt-sized argument or environment entry, and complete the
change when the agents and checks succeed.

### APP-173
For each blocked change, status MUST include the saved attempt numbers,
compatibility and reasons from workflow.Status in text and schema-1 queue
rows. It MUST show a usable recover command for a compatible attempt, or
explain why none is available.

### APP-174
`recover <change> --attempt N --reason TEXT` MUST invoke workflow.Recover
from the discovered project root. On success it MUST return exit 0 with
change, run, held phase, attempt and next verification action in plain
output or schema-1 object data.

### APP-175
recover MUST reject a missing, repeated or invalid option, nonpositive
attempt or blank reason with corrective U01 and exit 2 before mutation. It
MUST return exit 2 for lookup or configuration errors and 1 for lifecycle
refusal, preserving cause codes and null JSON failure data.

### APP-176
next and run MUST expose the safe ordered runner outcomes in text and
schema-1 JSON, including alias, attempt, cause, claim, remedy and available
log or attempt reference. Failures MUST retain null data and place the extra
facts in diagnostics without changing existing cause codes, exit
classifications or clean-stop fields.

### APP-177
For an oversized legacy launch next and run MUST name the selected alias,
phase, transport, prompt bytes and a concrete edit to that alias for stdin
or prompt_file delivery. They MUST omit raw stderr, environment values,
expanded commands and prompt contents
from default agent failure output.

### APP-178
next, run and status MUST show the pending partition and distinguish blocked
or waiting work from an empty queue in text and JSON. next and run MUST
identify invocation-only applied counts and distinguish a batch limit from
completion, preserving existing schema-1 fields and reporting unavailable
counts explicitly.

### APP-179
`review-challenge <change>` MUST call runner.ReviewChallenge with the
discovered root and invoking binary, accepting no caller-supplied verdict.
It MUST report change, attempt, disposition, rationale and next action in
plain output or schema-1 data, returning 0 for a resolved review, 1 for a
block or failure and 2 for usage, lookup or configuration errors.

### APP-180
status MUST identify pending challenge reviews and pending replay separately
from ordinary recovery in text and JSON, including the supported next
command. Failed review commands MUST preserve cause codes, saved reference
when available and null JSON data.

### APP-181
Following an eval verdict, next MUST complete scoped correction, independent
re-audit, replay and ordinary verified application without manual Git edits.
Following an implementation verdict it MUST require correction of the
implementation with frozen tests intact.

### APP-182
next and run MUST display the selected mode and measured prompt bytes for
each phase attempt in plain output and schema-1 outcomes. On a budget
refusal they MUST report the phase, actual and configured sizes and
corrective setting in diagnostics, leaving the claim available for
resumption.

### APP-183
When done receives failing verification reports it MUST identify each
failing module, testcase, referenced IDs and available failure detail in
plain and schema-1 diagnostics with retained warnings and cause codes. It
MUST keep null failure data and direct the operator to correct the work and
retry done.

### APP-184
After successful manual verification done MUST identify the resulting phase
and summarize executed, failed and skipped case counts by evaluated module
in plain output. It MUST retain full result data in JSON and surface
reported warnings in both modes.

### APP-185
coverage and ci MUST distinguish deferred cases, ordinary skips and executed
passes in plain and schema-1 output, identifying deferred assertions by both
changes, testcase, requirement and reason. status MUST expose the workflow
declaration states separately from executed results.

### APP-186
ci MUST reconstruct active obligations from committed change documents
without local attempt refs or reports and require each due case to execute
and pass. It MUST fail on unresolved obligations in a drained queue.
coverage and ci MUST preserve the discovery or failure cause with both
change slugs and requirement ID.

### APP-187
init with a local recipe MUST copy a valid optional build policy from
recipe.yaml into fireweed.yaml, retaining null removals and explicit string
values. It MUST refuse invalid policies with C01 and exit 2 before creating
files and leave unconfigured projects opted out.

### APP-188
`cache` MUST report project cache usage and `cache clean --dry-run` MUST
present the inactive owned cleanup plan without deletion. Text and schema-1
results MUST identify keys, paths, bytes and activity, including empty or
disabled state without exposing environment values.

### APP-189
Only explicit `cache clean` without --dry-run MUST request removal through
project cleanup, reporting actual removals and preserving active entries. It
MUST return exit 0 on success, 2 for usage or configuration errors and 1 for
cleanup refusal with the underlying cause and null JSON failure data.

### APP-190
`decisions <module> [--id ID | --origin SLUG]` MUST display
project.Decisions results in plain text or ordered schema-1 array data with
exit 0. It MUST show text, linked IDs, origin, available provenance and
removal attribution, distinguishing active, unscoped and superseded choices.

### APP-191
decisions MUST reject combined, missing-value or repeated filters with U01
and unknown selectors with U02, returning exit 2 with corrective guidance.
It MUST retain null data on JSON failures and distinguish a valid empty
selection from a lookup error.

### APP-192
Within one plain run invocation the CLI MUST display each new B01–B03
warning at its first occurrence with code, measured module scope, spec ID
where applicable, value and limit. It MUST surface new or changed values,
thresholds and affected IDs before the next agent invocation or return,
without suppressing errors.

### APP-193
Plain run MUST summarize unchanged repetitions by warning identity with a
repeat count and a path to retained details, including on early exit. It
MUST announce resolution at the next comparable measurement and display
recurrence as new. Unevaluated modules or different B01 module sets MUST NOT
imply resolution.

### APP-194
run --json MUST preserve every ordered verification record and warning from
the runner, including repeats and failed runs, using diagnostics on failure
with null data. Standalone commands MUST show their warnings independently
of earlier invocations. Presentation MUST preserve exit codes and warning
severity.

### APP-195
delegate request MUST accept host capabilities for a held change and
return the envelope and local payload path without printing prompt bytes
as content. It MUST report strict or trusted for hosted audits only,
in plain output and data.envelope.AuditMode separately from declared
capabilities and Fireweed checks. delegate status MUST recover the current
ID, phase, remaining allowance and next action without dispatch or mutation,
including after a lost final response.

### APP-196
delegate complete MUST correlate the reported session and outcome with
the supplied ID, accepting verdict text only for host audit. delegate
audit MUST run one command audit only when selected. delegate cancel
MUST invalidate the named delivery, or resolve its interrupted completion,
and explain what work remains.

### APP-197
Success and clean stops MUST return schema-1 object data, and matching plain
output, distinguishing reported session facts from verified outcomes and
including claim, attempts, warnings and next action. Failures MUST have null
JSON data and safe diagnostics directing the caller to delegate status. Exit
codes MUST be 0 for success, 1 for failed checks or dispatch, 2 for invalid
input or configuration and 3 for a clean time or usage stop.

### APP-198
When a delegate operation fails, its diagnostic MUST give the reported cause
and identify the affected path, spec ID or setting when there is one. It MUST
include any remedy the operation supplies. It MUST exclude prompt content,
verdict text, and captured agent or hook output.

### APP-199
When the latest settled attempt failed verification, delegate status MUST
report its cause in the data and plain output until another invocation is
reserved. The content limits for delegate failure diagnostics MUST apply.

### APP-200
When a held phase has no attempts left and no unsettled invocation, delegate
status and cancel MUST name the delegate request or audit command that saves
and blocks the change. They MUST say that it starts no work and keep any
required stop report.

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

## Decisions

[0074-doctor-setup-commands] Doctor CLI leaves request Timeout unset, using the backend's existing defaults;
no new timeout flag is introduced. Successful doctor JSON checks use fields name,
module, passed and detail, with diagnostics in the outer envelope.

[0112-new-module-command] Creation uses the first configured module glob ending in a single wildcard
component under a literal parent, placing the requested name in that component;
a configuration with no such destination is reported as C01 before writing.
The package substitution replaces name hyphens with underscores; go_module is
read from go.mod when present and is otherwise empty.

[0127-show-history-command] History JSON uses lowercase keys and preserves project query section strings;
plain output labels each section and identifies undated entries explicitly.

- init-prompt-file-commands: Local recipes use recipe.yaml metadata, recipe.md instructions and a files/ project-relative payload; none uses empty language defaults and a generic module scaffold.

- recover-command: Blocked status JSON rows use `saved_attempts` with `number`, `compatible`
and `reason` per attempt, and provide `recover_command` or `recovery_reason`.
Recover success JSON uses `change`, `run`, `phase`, `attempt` and `next_action`.

- show-execution-outcomes: For next and run, schema 1 puts `outcomes`, `queue_summary` and the run `stop`
in result data or, on execution failure, on the primary diagnostic. Outcomes
use snake-case runner fields and values, with the runner action in `action`.

- show-execution-outcomes: `queue_summary` has a `state` of `empty`, `eligible`, `no_eligible` or
`unavailable`, plus `pending` counts (null when unavailable) and, for next/run,
an invocation-only `applied_count`.

- drive-host-delegation: The stdin objects use flat snake-case fields. Request uses
`fresh_history`, `cancellation`, `models`, `efforts`, `workspace_confined`,
`tools_disabled`, `filesystem_disabled` and optional `stopped_invocation_id`.
Complete uses `session`, `role`, `model`, `effort`, `outcome` and optional `audit`
for Audit Markdown.
