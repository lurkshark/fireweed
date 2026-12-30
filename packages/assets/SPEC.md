---
depends_on:
    - contracts
id_prefix: AST
interface:
    - api.go
    - model/**
name: assets
---

# assets

## Specs

### AST-001
Version MUST return the stable MAJOR.MINOR.PATCH release version recorded in
`packages/assets/internal/content/VERSION` at build time.

### AST-002
Playbook MUST return nonempty instructions for author-change, evals, audit, impl and regenerate, and reject unknown names.

### AST-003
Explain MUST describe the cause and corrective action for C01 (invalid configuration), C04 (non-normative text), C05 (foreign or duplicate spec/edit identities), C06 (invalid tags), C07 (missing Motivation or invalid change module target), C08 (missing/stale edit bases or absent targets), C09 (undeclared handles), X01 (boundary violations), X02 (missing/incomplete boundary hooks), X03 (reasoned boundary opt-out), X04 (unnecessary boundary enforcement), U01 (invalid arguments/options or unsupported commands), U02 (unknown or ambiguous requested names) and P2-01 (missing genuine fail-first evidence). Explain MUST reject unknown codes.

### AST-004
BuiltinRecipe MUST return the embedded recipes for go, typescript-pnpm, python-uv
and rust-cargo and reject unknown names.

### AST-005
The Go eval hook MUST run the requested module's Go tests and write JUnit testcase names, classnames, pass/fail/skip and elapsed seconds while preserving test failure exit status.

### AST-006
The Go boundaries hook MUST query FIREWEED_BIN modules --json and use its module dirs, depends_on and zone map with the workspace module path.

### AST-007
The Go bundle MUST provide module SPEC/api.go templates and version-1 baseline, undeclared, internal_eval, failing_eval and missing_id canary maps.

### AST-008
Help MUST identify fireweed and list every command in the design's CLI table,
including help, version, explain and playbook, grouped by purpose. It MUST
advertise help <command> and <command> --help, using `fireweed help init` as
the concrete example. It MUST keep command-specific option and configuration
descriptions on the command pages rather than the overview.

### AST-009
The audit playbook MUST restrict findings to exact spec clauses without assertions.

### AST-010
The audit playbook MUST restrict re-audits to IDs with prior findings.

### AST-011
The author playbook MUST require a user-visible or design basis for Motivation.

### AST-012
The author playbook MUST recommend narrowing costly specs with already_satisfied.

### AST-013
The Go bundle MUST contain instructions, api.go/evals/**/internal/** defaults, eval/boundaries/setup commands, go.sum worker_writable and project-relative recipe, hook, template and canary files.

### AST-014
Go recipe instructions MUST explain Go module and workspace setup.

### AST-015
Go recipe instructions MUST explain deriving the graph from FIREWEED_BIN modules --json.

### AST-016
The Go eval hook MUST retain started-but-unfinished tests and package or compile failures as visible failures rather than passing or empty evidence.

### AST-017
The Go boundaries hook MUST report module-prefixed violations for imports of undeclared modules.

### AST-018
The Go boundaries hook MUST report module-prefixed violations for eval imports reaching beyond retained interface packages, including own internal implementation.

### AST-019
Clean module fixtures MUST pass the Go boundaries hook.

### AST-020
The Go bundle templates and canary snippets MUST be substitutable with name, prefix, package, go_module, module_dir and other_dir.

### AST-021
Rendered Go baseline modules MUST compile and pass.

### AST-022
Each supplied Go canary MUST expose its named violation through the corresponding Go hook.

### AST-023
Go hooks MUST pass cleanly after the supplied canary is removed.

### AST-024
Explain MUST describe the cause and a corrective action for C02 (invalid module graph), C03 (unreadable or malformed documents/items), C12 (invalid metadata or zones) and C13 (queue identity errors).

### AST-025
Explain MUST describe the cause and a corrective action for C10 (missing enforced coverage), C11 (eval-hook/JUnit contract failures) and E01 (failed enforced testcases).

### AST-026
Explain MUST describe the cause and a corrective action for P01 (operational preconditions, including lifecycle, new-change and init), P02 (claims), P03 (unapproved state alteration), P04 (approval warning), P05 (stale bases), P06 (blocked change), P07 (unapproved-work bound), P09 (audit submissions) and Z01 (forbidden phase-zone edits).

### AST-027
Explain MUST describe the cause and a corrective action for C14 (doctor hook/canary setup, detection or recovery failures), C15 (agent probe failures or usage limits, and the shared-auditor-command warning) and C16 (missing/stale managed guidance or playbook embedded_base metadata).

### AST-028
The audit playbook MUST show a passing ## Audit example with No findings on one
line and Checked IDs: plus at least two illustrative IDs on the next line. It
MUST instruct the auditor to replace those with the actual checked IDs.

### AST-029
The evals playbook MUST instruct eval_fix workers to correct only evals, retain
coverage of listed IDs and require all module evals to pass instead of fail first.

### AST-030
The audit playbook MUST instruct eval_fix auditors to check that corrected tests
still assert the listed specs.

### AST-031
The impl playbook MUST instruct eval_fix workers to edit only the current change
file, leaving implementation unchanged.

### AST-032
Explain MUST describe P10 as a non-blocking regenerate warning that no passing
module drill is newer than its latest applied implementation. It MUST advise
running a module drill and reviewing and committing its report.

### AST-033
Explain MUST describe C07 as including eval_fix combined with fixes or spec
edits. It MUST advise separating eval-fix work from fix or spec changes.

### AST-034
Explain MUST describe H01 as a worker phase commit changing a protected path or project playbook override.
It MUST advise restoring that edit and separating human-owned setup or override work into an author commit outside worker phases.

### AST-035
Explain MUST describe H02 as an impl-to-applied commit changing evals or interface files.
It MUST advise making those edits in the evals step before implementation and reworking the affected phase history before rerunning history checks.

### AST-036
Explain MUST describe H03 as modifying, deleting or renaming an existing append-only path.
It MUST advise restoring the original path/content and adding a new file for new data.

### AST-037
Explain MUST describe H04 as modifying an archived change file, while allowing archived-file deletion for a revert.
It MUST advise restoring the archive and authoring follow-up work as a pending change.

### AST-038
Explain MUST describe B01 as a budget warning when summed JUnit testcase seconds for evaluated modules exceed budgets.verify_time, whose default is 15m.
It MUST advise reviewing expensive or redundant eval work while preserving required assertions.

### AST-039
Explain MUST describe B02 as a budget warning when a spec's testcase count exceeds budgets.cases_per_spec, whose default is 15.
It MUST advise consolidating redundant cases while preserving required behavioral assertions.

### AST-040
Explain MUST describe B03 as a budget warning when eval lines divided by disposable lines exceed budgets.eval_ratio, whose default is 4, including positive eval lines with zero disposable lines.
It MUST advise simplifying redundant eval or fixture code while preserving required assertions.

### AST-041
Explain MUST describe P08 as a warning that recently applied changes form a chain in which each one reworks spec IDs the previous one added or modified.
It MUST advise reviewing that chain with the project owner before continuing.

### AST-042
Explain MUST describe B04 as a warning for binary files or files larger than 256 KB newly added to a disposable zone, reported by pr-body.
It MUST advise reviewing these opaque additions and removing or replacing unnecessary generated or vendored artifacts.

### AST-043
The evals playbook MUST instruct workers to keep temporary stub behavior replaceable during implementation without editing frozen interface files.
It MUST require workers to identify the implementation-writable files for missing behavior before completing evals.

### AST-044
Go recipe instructions MUST show a retained api.go function delegating to a temporary stub in a new internal/ file.
The example MUST explain that implementation replaces the disposable stub while leaving the retained facade unchanged.

### AST-045
The evals, impl and regenerate playbooks MUST instruct workers to record only previously unspecified behavioral choices in Decisions, using one or two sentences per choice, and to put verification, debugging and recovery records in Notes.

### AST-046
Each of those playbooks MUST include short illustrative examples classifying a lasting behavioral choice as a Decision and a verification or recovery event as a Note.

### AST-047
The Go recipe instructions and module SPEC template MUST explain that a letter immediately before a spec prefix prevents ID matching, showing Test_GRT_001_Name as a matching name for GRT-001 and TestGRT001 as a name that does not match.

### AST-048
CommandHelp("gc") MUST document that gc prunes stale claims, attempt refs for
archived changes and drill refs older than gc.drill_max_age. It MUST identify
gc.drill_max_age as a positive Go duration in fireweed.yaml with default 720h
(30 days).

### AST-049
BuiltinRecipe for typescript-pnpm and python-uv MUST provide nonempty instructions, interface/evals/disposable defaults, eval/boundaries/setup commands, protected glue, language lockfile worker_writable entries and project-relative instruction, hook, module-template and canary files.

### AST-050
The additional recipe instructions MUST explain stack prerequisites and workspace setup, using pnpm workspaces with package exports for TypeScript and uv workspaces with an import linter for Python. They MUST explain deriving the module graph from FIREWEED_BIN modules --json rather than maintaining another dependency graph.

### AST-051
The additional recipes' module templates and canary snippets MUST support name, prefix, package, module_dir and other_dir substitutions used by doctor.

### AST-052
Each additional recipe MUST provide a version-1 canary map containing baseline, undeclared, internal_eval, failing_eval and missing_id entries.

### AST-053
Rendered baseline modules for typescript-pnpm and python-uv MUST pass their declared eval and boundaries hooks.

### AST-054
Each additional recipe's eval hook MUST run the requested module's language evals and write JUnit testcase names, classnames, pass/fail/skip and elapsed seconds while preserving test failure exit status.

### AST-055
The additional eval hooks MUST retain started-but-unfinished tests and collection or compile failures as visible failures rather than passing or empty evidence.

### AST-056
The additional boundaries hooks MUST query FIREWEED_BIN modules --json and derive their checks from its module directories, depends_on and resolved zone map.

### AST-057
The additional boundaries hooks MUST report module-prefixed violations for imports of undeclared modules and for eval imports reaching beyond retained interfaces, including their own implementation.

### AST-058
Each supplied additional-recipe canary MUST expose its named violation through the corresponding hook. The hooks MUST pass cleanly again after the canary is removed.

### AST-059
Explain MUST describe C20 as a warning for a SPEC.md file outside the configured modules globs and advise adding a matching glob or moving or renaming the file.

### AST-060
Explain MUST describe C17 as a spec item over spec_limits.max_clauses normative keywords or max_words words, C18 as a sentence repeated in three or more spec items, and C19 as a module Decisions section over spec_limits.max_decision_words, each as a warning with a corrective action.

### AST-061
CommandHelp MUST return a command page containing its purpose, usage syntax,
descriptions of its accepted arguments and options, and at least one invocation
example for each command listed by Help. Each page MUST document --help, -h
and --json and point to related command help. Unknown command names MUST return
an error naming the rejected command.

### AST-062
CommandHelp("help") MUST describe the overview, help <command>, <command> help,
<command> --help and <command> -h forms, and the schema-1 JSON envelope.
It MUST explain exit statuses 0 (success or empty queue), 1 (failed checks or
blocked execution), 2 (usage or configuration failure) and 3 (clean early stop).

### AST-063
CommandHelp("playbook") MUST list author-change, evals, audit, impl and
regenerate with their purposes and show how to read one. CommandHelp("explain")
MUST describe diagnostic-code lookup with a concrete code example and point to
playbook help for workflow guidance.

### AST-064
The author-change playbook MUST instruct authors to use unique change-local new:<slug> handles for Added specs and combine changes when one would need another's handle. It MUST direct authors to run fireweed stamp <change> for Modified or Removed specs and resolve stale conflicts rather than overwrite stale bases.

### AST-065
The TypeScript/pnpm and Python/uv recipe instructions MUST each show a retained interface delegating to a temporary stub in a new disposable implementation file. Each example MUST explain that implementation replaces the stub without editing the retained interface.

### AST-066
Explain("C07") MUST describe invalid fixes/eval_fix/already_satisfied lists or targets and non-heading content in Removed as invalid change structure. It MUST advise correcting the listed identities or moving removal commentary into Motivation or Notes.

### AST-067
Explain("P05") MUST distinguish a warning that HEAD lacks the locally resolved base tip from a stale spec-hash rejection, and advise reviewing and updating the branch before continuing a potentially stale queue.

### AST-068
Explain("P02") MUST describe duplicate runs on different machines as a conflict in the archived change's run identity. It MUST advise aborting the merge, using fireweed commits <change> to identify the incoming duplicate's commits, reverting those commits on the incoming branch, then merging again. It MUST warn that choosing one archive side can retain both implementations.

### AST-069
CommandHelp("drill") MUST document --agent <alias>, identify agent.commands as the alias mapping and agent.default as the default selector, and show an example selecting a named command.

### AST-070
CommandHelp("doctor") MUST identify agent.default and audit.agent as the configured probe selectors and explain that audit inherits the worker default when its selector is omitted.

### AST-071
The evals playbook MUST direct workers to exercise their module's public
behavior that consumers depend on and to build ordinary dependency state
through public operations. It MUST direct workers to assert structured
diagnostic codes and subjects when contracted, and to inspect typed values before encoding
when type affects callers.

### AST-072
The author-change playbook MUST direct authors to specify, in terms testable
through the producing interface, how callers or users can distinguish failure
outcomes that require different actions. It MUST direct authors to specify what
changes or remains available after failure when that affects the next action.
It MUST advise requiring exact wording only when the interface promises it.

### AST-073
Each built-in recipe's global boundaries command MUST run without a module selection
and check all modules returned by FIREWEED_BIN modules --json. It MUST attribute
each detected violation to its source module.

### AST-074
The author-change playbook MUST direct authors to specify which inputs govern an
operation when more than one source can supply them. It MUST direct authors to state
fallback, merge or preservation behavior when callers rely on it.

### AST-075
The evals playbook MUST guide workers to test source selection through the supplying
public interface by making a competing input conflicting or invalid when the
contract permits ignoring it.

### AST-076
The evals playbook MUST guide workers to assert the contracted result of structured
outputs and assert exact representation only when required by the spec. For a
regression caused by incidental format or order, it MUST advise using a second
valid representation to exercise the distinction.

### AST-077
Help MUST briefly describe Fireweed as a CLI for spec-driven development in Git.
It MUST explain that coding agents write evals and implementation in separate
steps that Fireweed verifies and records in Git.

### AST-078
Help MUST direct users starting a Git project to `fireweed help init` to choose
a recipe and worker. It MUST instruct them to run `fireweed init`, follow the
printed recipe instructions, and describe the project in `SYSTEM.md`. It MUST
direct them to commit the setup before running `fireweed doctor`.

### AST-079
The rust-cargo recipe MUST provide a Cargo workspace and module templates, zoned
as a retained library interface, integration evals, and disposable implementation.
It MUST supply setup, eval, and boundaries hooks, protect its glue, and permit
workers to update the workspace Cargo.lock.

### AST-080
The rust-cargo instructions MUST explain toolchain prerequisites and scratch
setup, naming spec-linked integration evals, and adding a disposable stub behind
a retained signature.

### AST-081
CommandHelp for init MUST list rust-cargo as a built-in recipe.

### AST-082
The Rust eval hook MUST run the requested crate's integration tests and write
JUnit testcase names, classnames, results including ignored tests, and durations
to the requested report path. It MUST preserve test failure exit status.

### AST-083
The project-wide Rust boundaries hook MUST read FIREWEED_BIN modules --json and
report Cargo path dependencies on undeclared Fireweed modules. It MUST report
integration evals that compile source outside their own tests directory, and
prefix each violation with its Fireweed module name.

### AST-084
The Rust bundle MUST supply version-1 Doctor canaries for a covered baseline,
an undeclared module dependency, an eval that reaches past the retained
interface, a failing spec-linked eval, and an unmapped eval. Each nonbaseline
canary MUST trigger its corresponding check, which MUST recover after removal.

### AST-085
CommandHelp for init MUST show the generated Codex stdin preset and a
migration replacing the inline prompt argument with a final dash and listing
its alias under agent.stdin. It MUST explain worker and auditor selection,
wrapper stdin forwarding, and continued support for existing custom shell,
argv and prompt_file templates.

### AST-086
The audit playbook MUST show complete Audit examples for a pass, a missing
assertion, multiple findings, an untestable clause and a passing re-audit.
Each example MUST parse through contracts.ParseAudit with the illustrated
outcome.

### AST-087
The audit playbook MUST require an ID, exact double-quoted clause, spaced
dash and nonempty explanation per finding. It MUST instruct re-auditors to
reconsider only previously disputed IDs while copying the full required list
on a pass. Explain for P09 MUST show how to repair a missing explanation.

### AST-088
Help MUST list recover and CommandHelp for recover MUST document `recover
<change> --attempt N --reason TEXT`, status inspection, preconditions, retry
after interruption and correction through normal verification. Start help
MUST distinguish ordinary --from-attempt from explicit blocked recovery.

### AST-089
The impl playbook MUST show a fireweed-challenge JSON fence in Notes with
ID, eval path, assertion, expected, observed and reproduction fields and
forbid editing frozen tests or issuing a verdict. Evals and audit playbooks
MUST explain scoped correction, original fail-first and independent
re-audit.

### AST-090
Help MUST list review-challenge and its command page MUST describe reviewer
and independent auditor configuration, review outcomes, interruption
recovery and the difference from a passing eval_fix.

### AST-091
CommandHelp for next and run MUST show how to opt into compact input with
agent.context, return to the full default, and set agent.max_prompt_bytes.
It MUST explain retained worker inputs, on-demand inventories, restricted
auditor access and refusal when required content or feedback exceeds the
budget.

### AST-092
CommandHelp for done and verify MUST describe a manual path with optional
worker quick feedback and one controller done for full verification and
transition. It MUST explain that quick checks cannot authorize a commit and
that explicit verify, repeated done and CI perform fresh checks.

### AST-093
The author-change and evals playbooks MUST show a conditional_cases
declaration identifying a single JUnit case, ID, prerequisite slug and
reason. They MUST explain separate coverage and fail-first for reachable
behavior and mandatory execution when the prerequisite lands.

### AST-094
Help MUST list cache and CommandHelp for cache MUST document usage, dry-run
planning, explicit cleanup, ownership and active-use protection. Doctor help
MUST distinguish controller access, sandbox access and skipped checks.

### AST-095
Go recipe instructions MUST show opt-in build.cache, tools and environment
overrides and removals without enabling them by default.

### AST-096
The author-change playbook MUST show a timing or API example distinguishing
an observable Spec with ID and eval, a durable @spec-linked Decision and a
verification Note. It MUST explain shared links and explicit retirement
through Removed decisions without dropping an obligation or its coverage.

### AST-097
Help MUST list decisions and its command page MUST show module lookup by
spec ID and by origin, describing shared, unscoped and superseded results
and how to inspect full context.

### AST-098
CommandHelp for delegate MUST contrast manual start, context, verify and
done with resumable dispatch and describe command audit. Its Codex loop
MUST show each independent empty-history session's inputs, required
selections and replies through findings and re-audit. It MUST show packet
text for either hosted mode and, only when needed for trusted delivery,
the supplied path with instructions to read only that packet, avoid
further tools, file access and edits, and return Audit Markdown.

### AST-099
The guide MUST distinguish host declarations from Fireweed input, zone
and transition checks, explaining that hosts report fresh history and
actual restrictions and that trusted instructions cannot enforce tool or
file limits. It MUST explain refusal, interruption, stale completion and
owner recovery. It MUST identify the command-only scope of doctor, drills
and challenge review.

### AST-100
The guide MUST state that claims, invocations, saved attempts and
uncommitted edits exist only in the local clone and are lost with its
container. It MUST explain that a new clone can resume only from pushed phase
commits and that Fireweed never pushes. It MUST tell coordinators to allow
delegate complete the full verification time.

### AST-101
The next guide MUST include an argv example of acpx exec using
{prompt_file}, explicit model, effort and adapter write mode, quiet output,
unattended permission and authentication policy, and zero client prompt
retries. It MUST explain the difference between a fresh invocation and
transcript retention.

### AST-102
The guide MUST explain how command status, partial logs and usage matching
reach Fireweed and which protocol events remain opaque. It MUST distinguish
client tool flags from an adapter sandbox and describe independent
credentials and restricted audit inputs. It MUST warn that a denied
permission request can fail an invocation after its edits are complete and
that raw JSON output can make the doctor reply check pass without a reply.

### AST-103
CommandHelp for delegate MUST show complete JSON objects for a request, a
worker completion and a successful audit completion. Together they MUST use
the exact fields fresh_history, cancellation, models, efforts,
workspace_confined, tools_disabled, filesystem_disabled,
stopped_invocation_id, session, role, model, effort, outcome and audit.

### AST-104
The guide MUST state which fields are required and when to send
stopped_invocation_id and audit. It MUST list the accepted roles worker and
audit, and the outcomes success, launch_failure, exit_failure, canceled,
timeout and usage_limit. It MUST say that other fields are rejected.

### AST-105
The guide MUST tell coordinators to submit a completion before the invocation
deadline and explain that verification can continue after it. It MUST explain
that a failed verification on the last attempt saves the work and blocks the
change, and that the owner uses recover to resume it.

### AST-106
Delegate help MUST show mode trusted in a hosted audit mapping with
distinct command aliases, model and effort for each role, and a matching
request with tools_disabled and filesystem_disabled false. It MUST explain
that omitting the mapping selects command audit, while omitting mode in
the mapping or specifying strict selects strict delivery. It MUST require
both flags true only for strict and rule out fallback to trusted.

### AST-107
Help MUST list worker-mode as a read command. CommandHelp for worker-mode
MUST show `fireweed worker-mode --json` and explain mode, source and
audit. It MUST show how to leave FIREWEED_WORKER_MODE unset locally for
command workers and set it to delegate in Codex Cloud without editing
the project configuration.

### AST-108
The worker-mode page MUST document the exact values command and delegate,
rejection of empty or unknown values, and the absence of automatic
environment detection. It MUST show a one-invocation command override
and explain that explicit delegate operations remain available in
either mode.

### AST-109
The worker-mode page MUST direct coordinators to check the mode before
claiming work, use next or run in command mode and follow
`fireweed help delegate` in delegate mode. It MUST explain that the host
launches fresh sessions and that an existing delivery requires delegate
status before resuming. It MUST direct coordinators to stop on an
unavailable mode instead of switching automatically.

### AST-110
The worker-mode page MUST explain that delegation requires a hosted worker
mapping and leaves the project's audit policy intact. It MUST distinguish
disabled audit, command audit requiring a usable CLI, strict isolation
and explicitly trusted delivery. It MUST distinguish a configuration
report from a check of host capabilities.

### AST-111
The next and run pages MUST each explain that FIREWEED_WORKER_MODE=delegate
stops command execution and point to fireweed worker-mode and fireweed
help delegate. The delegate page MUST show how to select delegation with
FIREWEED_WORKER_MODE and inspect it with fireweed worker-mode.

## Decisions

[0014-go-setup-bundle] Recipe files use .fireweed/recipes/go.md, .fireweed/hooks.go,
.fireweed/templates/module/SPEC.md and api.go.tmpl, and
.fireweed/canaries/canaries.yaml. Setup runs go mod download after the project has
a Go module; the recipe instructions explain that prerequisite.

- additional-language-recipes: The TypeScript eval hook uses Node's built-in TypeScript test runner through pnpm. Python modules are importable packages at their module directories in a uv workspace, and their eval hook uses unittest through uv.

- builtin-rust-cargo: The Rust recipe uses one Cargo package per Fireweed module. It reports
integration tests with nextest and checks compile-time source ownership for the
default features and host target.
