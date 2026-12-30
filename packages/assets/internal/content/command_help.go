package content

import "fmt"

const commonHelpOptions = `
Common options
  --help, -h  Show this command's help page.
  --json      Return output in the schema-1 JSON envelope.
`

const manualVerificationHelp = `
Manual submission
Follow the project's worker verification instructions. For optional feedback
during implementation, the worker can run fireweed verify --quick. Quick checks
cannot authorize a phase commit.

The controller runs fireweed done once for full verification and the phase
transition. Fireweed commits the transition when verification succeeds. If
verification fails during done, the controller should retry fireweed done
after the worker corrects the reported issues.

Each done runs fresh full verification for the submitted phase, including on
retry. An explicit fireweed verify runs fresh checks for its selected scope.
CI also runs fresh checks.
`

const commandWorkerHelp = `
With FIREWEED_WORKER_MODE=delegate, Fireweed refuses to launch command
workers. Check fireweed worker-mode and follow fireweed help delegate.
`

const automaticContextHelp = `
Automatic context
To opt into compact prompts, set agent.context to compact in the approved
fireweed.yaml. Merge these settings into the existing agent section.

  agent:
    context: compact
    max_prompt_bytes: 131072

Full mode is the default. To return to it, set agent.context to full or omit
the setting. Full mode includes the contents of relevant files in the prompt.

Compact worker prompts include the change, the projected spec, the public
interface, SYSTEM.md, and the phase playbook. Workers use an inventory of
paths and byte sizes to open other relevant files on demand in their checkout.

The audit prompt includes the change, projected spec, and audit playbook.
The restricted audit workspace contains only the change, projected spec, and
target module's eval files, plus its own Git metadata. Full mode inlines the
eval contents. Compact mode lists eval paths and byte sizes for the auditor
to open on demand in that workspace.

Context mode controls prompt content independently of how each alias receives
its prompt via agent.stdin, {prompt}, or {prompt_file}. For manual inspection,
use fireweed context <change> and add --full to include file contents.

Set the optional agent.max_prompt_bytes to a positive integer to limit each
worker or auditor prompt in bytes in either mode. If the complete prompt with
required content and any retry feedback exceeds the limit, Fireweed stops
before launching the agent and preserves the held work. Increase or remove
the limit in the approved configuration and retry.
`

func CommandHelp(name string) (string, error) {
	page, ok := commandPages[name]
	if !ok {
		return "", fmt.Errorf("unknown command %q", name)
	}
	return page + commonHelpOptions, nil
}

var commandPages = map[string]string{
	"help": `Show the Fireweed command overview or the help page for one command.
Works outside a project.

Usage
  fireweed help [--json]
  fireweed --help [--json]
  fireweed -h [--json]
  fireweed help <command> [--json]
  fireweed <command> help [--json]
  fireweed <command> --help [--json]
  fireweed <command> -h [--json]

The first three forms show the overview. The remaining forms take a command
name and show its page. Square brackets mark optional inputs.

Examples
  fireweed help
  fireweed help agents-md
  fireweed doctor --help

JSON output is one object with schema set to 1, data for the command result,
and a diagnostics array. Help text is a string in data. Usage and configuration
failures return null data and diagnostics with codes and messages.

Exit statuses
  0  Success or empty queue.
  1  Failed checks or blocked execution.
  2  Usage or configuration failure.
  3  Clean early stop on a time or agent usage limit.

See fireweed help explain for diagnostic codes and fireweed help playbook for
workflow instructions.
`,
	"version": `Print the installed Fireweed binary version. Works outside a project.

Usage
  fireweed version [--json]

Example
  fireweed version --json

See fireweed help init for project setup.
`,
	"init": `Initialize Fireweed in the current directory, which must lack fireweed.yaml.
Creates configuration and recipe files, scaffolds SYSTEM.md if needed, updates
AGENTS.md and .gitignore, and prints setup instructions. It runs no hooks or agents.

Usage
  fireweed init --recipe <recipe> --agent <agent> [--audit-agent <agent>] [--no-app] [--json]

Options
  --recipe <recipe>       Required recipe selection. Built-ins are go,
                          typescript-pnpm, python-uv, and rust-cargo. Use none
                          for a minimal setup with hooks, templates, and canaries
                          left for you to configure. A local recipe directory path,
                          such as ./recipe or ../recipe, must contain
                          recipe.yaml and recipe.md. An optional files/
                          directory supplies project files to copy.
  --agent <agent>         Required worker command. Use codex, claude, or a quoted
                          shell command template containing {prompt} for inline
                          prompt text or {prompt_file} for the prompt file path.
  --audit-agent <agent>   Optional separate auditor command. It accepts the same
                          forms as --agent. Auditing is enabled and falls back
                          to the worker command when this option is omitted.
  --no-app                Skip scaffolding the default packages/app module.

Example
  fireweed init --recipe go --agent codex --audit-agent claude

Codex stdin preset
The Codex preset for --agent codex uses codex exec - to read the prompt from
stdin. The generated fireweed.yaml includes these worker settings.

  agent:
    default: worker
    commands:
      worker: [codex, exec, "-"]
    stdin: [worker]

Both agent.default and audit.agent select aliases from agent.commands.
Set agent.default to select the worker and audit.agent to select the auditor.
When audit.agent is omitted, the auditor inherits the worker default.
With --audit-agent codex, init also lists the auditor alias in agent.stdin.

Migrating an existing inline Codex command
In fireweed.yaml, replace the final {prompt} argument with a dash (-) and
explicitly add that command's alias to agent.stdin. Keep the alias, its flags,
and your other commands. For example, if my-codex ends in {prompt} and uses
-s workspace-write, update the existing agent settings as follows.

  agent:
    commands:
      my-codex: [codex, exec, -s, workspace-write, "-"]
    stdin: [my-codex]

For stdin aliases, agent.wrap must forward stdin to the agent. The command
and wrapper must be free of {prompt} and {prompt_file} for those aliases.
Existing custom shell and argv templates, including templates using
{prompt_file}, continue to work for aliases outside agent.stdin.

Run fireweed doctor to probe the selected agents and check prompt delivery.

See fireweed help doctor to check the setup and fireweed help new-module to
scaffold additional modules.
`,
	"doctor": `Check a Git project's configuration, managed AGENTS.md guidance, and playbook
overrides. Run setup, hook canaries and recovery checks, and worker and auditor
probes in a temporary worktree. The caller's checkout stays unchanged.

Usage
  fireweed doctor [--no-agent] [--json]

Option
  --no-agent  Skip worker and auditor probes. Hook canary and recovery checks still run.

The worker probe uses the alias selected by agent.default in fireweed.yaml.
The auditor probe uses the alias selected by audit.agent. When audit.agent is
omitted, the auditor uses the worker default. Both aliases refer to commands
in agent.commands.

With a managed build cache, Doctor checks required tools on PATH, the configured
free-space floor, and controller write access. A separate worker probe checks
write access from inside the configured sandbox. With --no-agent, Doctor still
runs the controller checks and reports the worker sandbox check as skipped.

Example selector values (dotted paths)
  agent.default: codex-gpt-6-1-sol-high
  audit.agent: codex-gpt-6-astra-medium

Example
  fireweed doctor --no-agent

See fireweed help cache to inspect cache usage, fireweed help ci for deterministic
checks, and fireweed help agents-md to refresh managed guidance.
`,
	"new-module": `Scaffold a module in an initialized project. Writes SPEC.md and other files
from the project's module templates into a new directory under a configured
module glob such as packages/*. It runs no hooks or agents.

Usage
  fireweed new-module <name> --prefix <prefix> [--json]

Input
  <name>             Required unused lowercase module name. Start with a letter.
                     Use letters and digits, with hyphens between segments.
  --prefix <prefix>  Required unused spec ID prefix. Start with an uppercase
                     letter and use uppercase letters and digits.

Example
  fireweed new-module ledger --prefix LED

See fireweed help modules to inspect existing names and prefixes.
`,
	"new-change": `Create the next numbered change file in the project's pending queue.
Prints the new path and runs no hooks or agents.

Usage
  fireweed new-change <module> <slug> [--json]

Arguments
  <module>  Required name of an existing module.
  <slug>    Required unused slug containing only lowercase letters, digits,
            and hyphens.

Example
  fireweed new-change ledger add-balance

See fireweed help playbook for authoring instructions and fireweed help stamp
to record the base hashes after drafting spec edits.
`,
	"stamp": `Record base hashes for Modified and Removed specs against the projection
before the selected pending change. Updates the change file in the project and
runs no hooks or agents. Added handles receive their IDs at start.

Usage
  fireweed stamp <change> [--json]

Argument
  <change>  Required pending change slug, filename, or repository-relative path.

Example
  fireweed stamp add-balance

See fireweed help check for queue validation and fireweed help show for stale
base details.
`,
	"list": `List the project's pending change queue in order, with each change's module,
phase, blocked reason, and audit rounds. Read-only.

Usage
  fireweed list [--json]

Example
  fireweed list --json

See fireweed help status for queue eligibility and project-wide details.
`,
	"status": `Summarize project state, including why changes are waiting, blocked changes,
audit rounds, quarantines, boundary opt-outs, drift since the last drill,
unapproved changes, and budget metrics and warnings. Read-only.

Usage
  fireweed status [--json]

Example
  fireweed status

See fireweed help list for the pending queue and fireweed help drill for
reconstruction results.
`,
	"show": `Inspect a project's current specs, projected specs, archived spec history,
or stale change bases. Read-only.

Usage
  fireweed show <module> [<ID>] [--projected | --history] [--json]
  fireweed show --stale <change> [--json]

Arguments and options
  <module>          Required module name for the spec and history views.
  <ID>              Optional spec item ID. Omit it for the whole module.
  --projected       Show specs as they would read after applying the pending queue.
  --history         Show archived changes and provenance for the module or item.
  --stale <change>  Compare recorded bases with the preceding projection for one
                    pending change, selected by slug, filename, or repository-relative
                    path. Shows the stamped text when it can be recovered.

The --projected, --history, and --stale modes are mutually exclusive.

Examples
  fireweed show ledger LED-001 --history
  fireweed show --stale add-balance

See fireweed help modules to find module names and fireweed help stamp for
recording base hashes.
`,
	"decisions": `Look up a module's retained and historical decisions in a Git project. Read-only.

Usage
  fireweed decisions <module> [--id ID | --origin SLUG] [--json]

Argument and options
  <module>       Required name of an existing module.
  --id ID        Find choices linked to a spec ID in that module.
  --origin SLUG  Find choices introduced by the change with this slug.

Use at most one filter. Omit both to see the module's full decision list.

Examples
  fireweed decisions frames --id FRM-014
  fireweed decisions frames --origin round-preview

A shared decision links to multiple IDs and appears once with all its links.
Unmarked choices appear under unscoped results, including in an --id lookup.
Only explicit @spec markers assign links. Superseded results identify the
change that retired each choice.

For full context, open the archived change at the reported path to read its
Motivation and Provenance. Use fireweed show <module> <ID> to read the current
spec item. See fireweed help show for spec history and fireweed help playbook
for authoring guidance.
`,
	"worker-mode": `Run fireweed worker-mode before claiming work. This read-only command
reports project configuration. It does not check host capabilities
or CLI credentials. For a held change it uses the approved configuration.

Usage
  fireweed worker-mode [--json]

Example
  fireweed worker-mode --json

Keep the same fireweed.yaml on your laptop and in Codex Cloud. Leave
FIREWEED_WORKER_MODE unset locally for command workers. In Codex Cloud,
set FIREWEED_WORKER_MODE=delegate in the environment.

Fireweed accepts only the exact values command and delegate. Empty and
unknown values are errors. Fireweed never detects the environment
automatically. To use a command worker for one invocation, run
  FIREWEED_WORKER_MODE=command fireweed next

Reading the result
  mode    Selects the command or delegate workflow.
  source  Either default (unset) or environment (explicit selection).
  audit   How the project delivers work to the auditor.

In command mode, use fireweed next for one change or fireweed run for
the queue. In delegate mode, follow fireweed help delegate. The host
launches fresh sessions. Explicit fireweed delegate operations remain
available in either mode under the project's delegation policy.

For a pending delivery, check fireweed delegate status <change> before
resuming. If the selected mode is unavailable, stop. Do not switch modes
automatically.

Delegation requires an agent.host.worker mapping, which can be empty.
The worker selection leaves the approved audit policy unchanged.
  disabled  No audit runs.
  command   The auditor needs a working CLI and credentials. This applies
            to enabled audits in command mode and to delegated work when
            agent.host.audit is absent.
  strict    The host must disable tools and filesystem access for the
            auditor. This is the default for a hosted audit mapping.
  trusted   The project explicitly opts into relying on instructions
            with agent.host.audit.mode set to trusted.
`,
	"modules": `Show the project's resolved module dependency graph and zone map, including
directories and ID prefixes. When this worktree holds a change, the command
uses its approved projected graph. Read-only.

Usage
  fireweed modules [--json]

Example
  fireweed modules --json

See fireweed help show for module specs.
`,
	"context": `Show worker context for the current phase of a change claimed by this
worktree in a Git project. Includes the change, projected spec, interface,
SYSTEM.md, and playbook, with paths and sizes for other relevant files. Read-only.

Usage
  fireweed context <change> [--full] [--json]

Argument and option
  <change>  Required held change slug, filename, or repository-relative path.
  --full    Include the contents of the other relevant files.

Example
  fireweed context add-balance --full

See fireweed help start to claim a change and fireweed help playbook for
step instructions.
`,
	"explain": `Look up a diagnostic code to learn what caused it and how to address it.
Works outside a project.

Usage
  fireweed explain <code> [--json]

Argument
  <code>  Required code from a Fireweed diagnostic, such as C10.

Example
  fireweed explain C10

See fireweed help playbook for workflow guidance.
`,
	"playbook": `Read built-in workflow instructions for authoring, lifecycle steps, or
reconstruction. Works outside a project.

Usage
  fireweed playbook <name> [--json]

Argument
  <name>  Required playbook name. Choose one of the following.

  author-change  Draft a change with a clear motivation and observable specs.
  evals          Write tests and collect fail-first evidence when required.
  audit          Review evals for assertions that cover the changed specs.
  impl           Implement the change in disposable code and verify it.
  regenerate     Rebuild disposable code from the retained specs, interface, and evals.

Example
  fireweed playbook author-change

See fireweed help context for the playbook and files for an active step.
`,
	"check": `Run static validation of project configuration, specs, changes, and the
pending queue. It runs no hooks or agents. By default it only reports diagnostics.

Usage
  fireweed check [--fix] [--json]

Option
  --fix  Fill missing bases for Modified and Removed items in pending change
         files before validation. Existing hashes are preserved.

Example
  fireweed check --fix

See fireweed help stamp for stamping one change and fireweed help ci for
running evals and other deterministic checks.
`,
	"coverage": `Run a project's eval hook for one module, map JUnit testcases to spec IDs,
and check required coverage and passing results. Uses a temporary JUnit report.
It invokes no agents and leaves the change phase as it is.

Usage
  fireweed coverage <module> [--with-change <change>] [--json]

Argument and option
  <module>                Required name of the module to evaluate.
  --with-change <change>  Check against the projection through a pending change
                          selected by slug, filename, or repository-relative path.
                          By default, check current specs.

Example
  fireweed coverage ledger --with-change add-balance

See fireweed help verify for checks on an active change.
`,
	"check-commits": `Check a Git project's history for violations of protected paths, phase
zones, append-only files, and archived change files (H01–H04). Read-only.

Usage
  fireweed check-commits <range> [--json]
  fireweed check-commits [--json]

Argument
  <range>  Optional Git revision range. By default, check from the merge base
           with the configured base ref through HEAD, using the locally stored
           remote-tracking ref when available and the local branch otherwise.

Example
  fireweed check-commits main..HEAD

See fireweed help ci to combine history checks with other checks, and
fireweed help explain for diagnostic guidance.
`,
	"ci": `Run the Git project's deterministic checks. Validates specs and changes,
checks history, runs every module's evals and configured boundary checks, and
runs doctor canaries in scratch by default. Agent probes are disabled.

Usage
  fireweed ci [<range>] [--no-doctor] [--json]

Argument and option
  <range>      Optional Git revision range for history checks. Defaults to the
               range from the merge base with the configured base ref to HEAD.
  --no-doctor  Skip doctor canaries and their setup. Other checks still run.

Example
  fireweed ci main..HEAD

See fireweed help check-commits for history checks and fireweed help doctor
for setup diagnostics.
`,
	"pr-body": `Print a pull request description for a range in the Git project, including
change summaries, audit results, spec decisions, and review or budget warnings.
Read-only.

Usage
  fireweed pr-body <range> [--json]

Argument
  <range>  Required Git revision range in the form <from>..<to>.

Example
  fireweed pr-body main..HEAD

See fireweed help check-commits to validate the same history.
`,
	"start": `Claim the first eligible queued change in a clean Git worktree and print its
step context. Records the phase, run, and assigned spec IDs in the change file.
Starting a fresh regeneration change also removes the module's disposable files.
Start runs no hooks or agents and makes no commit.

Usage
  fireweed start <change> [--from-attempt <N>] [--json]

Argument and option
  <change>            Required slug, filename, or repository-relative path of the
                      first eligible change in the queue.
  --from-attempt <N>  Restore saved work for an eligible, unblocked change's
                      current phase from attempt N, a positive integer.

For a blocked change, see fireweed help recover for explicit recovery.

Example
  fireweed start add-balance

See fireweed help context for step inputs and fireweed help verify for checks.
`,
	"recover": `Restore a saved attempt for a blocked change and reclaim its recorded phase.
Fireweed commits the removal of the block and records your recovery reason.
The restored work still goes through normal phase verification.

Usage
  fireweed recover <change> --attempt N --reason TEXT [--json]

Argument and options
  <change>       Required slug, filename, or repository-relative path of a
                 blocked pending change.
  --attempt N    Required positive integer identifying a compatible saved attempt.
  --reason TEXT  Required nonblank reason for recovering the change. Quote a
                 reason with spaces so it is passed as a single argument.

Run fireweed status to inspect the block and choose a compatible saved attempt.
Compatibility depends on the recorded run, phase, and current base. If the
block has no saved attempt, there is no work for recover to restore. Ask the
change author to review the block reason and any Questions.

To begin recovery, use a clean, unclaimed worktree. The change must be unclaimed
and first eligible under the ordinary queue rules with its block treated as
cleared. The shared-base limit on unapproved work still applies.

Example
  fireweed recover scene-book --attempt 2 --reason "Address the saved audit findings"

If recovery is interrupted, check fireweed status and retry the same command
from the same worktree with the same attempt number and reason.

After recovery, correct the issue in the restored work and run fireweed verify
<change>. Use fireweed done <change> to submit the phase through the usual checks.

See fireweed help status to inspect the queue and fireweed help verify for
the checks on the held phase.
`,
	"review-challenge": `Review a disputed frozen eval assertion for a blocked change. Fireweed runs
the configured reviewer in an isolated workspace with the saved evidence,
projected spec, change and disputed eval. The reviewer supplies a verdict and
rationale.

Usage
  fireweed review-challenge <change> [--json]

Argument
  <change>  Required slug, filename, or repository-relative path of a pending
            change with a saved challenge awaiting review.

Use a clean worktree with no claim on the change. The change must be eligible
for review under the queue rules and have a compatible saved attempt.

Set challenge.reviewer in the approved fireweed.yaml to an alias in
agent.commands. The reviewer must be independent of the implementation worker
and use a distinct alias and command.

Eval correction requires enabled auditing (audit.enabled defaults to true).
Explicitly set audit.agent to an alias in agent.commands. The auditor must
be independent of the implementation worker and use a distinct alias and
command. Opening a correction uses one of the change's remaining audit returns.

Review outcomes
  implementation  Restore the saved implementation attempt for correction.
                  The frozen evals stay intact. Fix the implementation and
                  run fireweed verify.
  eval            Open scoped correction of the disputed eval file on the
                  pre-implementation baseline. Fireweed requires fresh
                  fail-first evidence for the original obligations, then an
                  independent re-audit before replay and full verification.
  spec            Keep the change blocked for a spec conflict and record the
                  issue in Questions for the author.

A passing eval_fix requires all module evals to pass. Challenge correction
reopens the original change and requires fresh fail-first evidence.

Example
  fireweed review-challenge add-balance

If review is interrupted, check fireweed status. If review is still pending,
retry the same review-challenge command. Fireweed retains the saved attempt
and evidence. If replay is pending after a passing re-audit, run fireweed next
to resume it.

See fireweed help status to inspect the change and fireweed help next to
continue the correction or replay.
`,
	"verify": `Run checks for the current step of a held change in the Git project. Runs
applicable eval and boundary hooks, and can write run reports. It invokes no
agents and makes no phase commit.

Usage
  fireweed verify [<change>] [--quick] [--json]

Argument and option
  <change>  Optional slug, filename, or repository-relative path. Defaults to
            the change held by this worktree.
  --quick   Skip dependent-module evals and boundary checks in implementation.

Example
  fireweed verify --quick
` + manualVerificationHelp + `
See fireweed help done to submit the phase and advance on success.
`,
	"done": `Complete the held change's current step in the Git project. Runs full
verification, including applicable hooks, then commits the phase transition.
Completing implementation applies spec and Decision edits and archives the
change. It runs no agents.

Usage
  fireweed done [<change>] [--json]

Argument
  <change>  Optional slug, filename, or repository-relative path. Defaults to
            the change held by this worktree.

Example
  fireweed done
` + manualVerificationHelp + `
See fireweed help verify for standalone checks.
`,
	"next": `Run the configured agents and verification hooks through the steps of one
change in a Git project. Resume the change held by this worktree or start the
first eligible queued change. Records phase commits and archives the change on
success. An empty or entirely waiting queue is a no-op.

Usage
  fireweed next [--allow-unmerged] [--json]

Option
  --allow-unmerged  Start a change without approval on either base branch.
                    By default it must be on the local or shared base.

Example
  fireweed next
` + commandWorkerHelp + automaticContextHelp + `
Optional acpx command
To opt in, put preinstalled, version-pinned copies of acpx (0.27.4 for
this example) and the codex-acp adapter on PATH. Merge this argv example
into the approved fireweed.yaml. The model and config option IDs are
examples that must be supported by your adapter and account.

  agent:
    default: external
    commands:
      external: [acpx, --agent, codex-acp, --auth-policy, fail,
        --deny-all, --non-interactive-permissions, fail, --no-fs,
        --no-terminal, --prompt-retries, "0", --format, quiet,
        --model, gpt-5.4, exec, --config-option, mode=workspace-write,
        --config-option, reasoning_effort=high, --file, "{prompt_file}"]

Keep external outside agent.stdin so acpx reads the prompt from Fireweed's
temporary file. With this alias, acpx exec starts a fresh ACP session for each
Fireweed attempt and applies the requested settings before sending the prompt.
The session has no prior conversation history and acpx leaves no resumable
session record. The adapter or provider may still retain a transcript of
the fresh session.

Review local and project acpx per-tool policies, which can override the
--deny-all default. The --no-fs and --no-terminal flags disable ACP client
filesystem and terminal capabilities. The adapter's sandbox governs its
native tools. In workspace-write mode, codex-acp can still ask the client
for approval. A denied permission request can make acpx fail with exit 5
even after the edits are complete. Fireweed treats that as an invocation
failure and holds the phase if no usage limit matches.

Select a separate auditor alias via audit.agent with independent credentials.
Fireweed restricts the command auditor's project inputs to the change,
projected spec, target module evals and audit playbook. Use a sandbox wrapper
that confines the auditor's reads to the restricted inputs it receives.

Fireweed receives the subprocess exit status and appends stdout and stderr,
including partial output from a failed or interrupted attempt, to local run
logs under .fireweed/runs. Keep these logs private. Fireweed detects a usage
limit when a nonzero exit accompanies a configured limit_patterns match in
the final 20 output lines. acpx uses exit 3 for a timeout. That exit code
alone is insufficient to trigger a Fireweed usage stop.

ACP capability negotiation, permission requests, session updates and
protocol cancellation remain opaque to Fireweed. Use quiet output for
doctor probes. Raw JSON can echo the prompt containing FIREWEED_DOCTOR_OK
and make the doctor reply check pass on exit 0 without an agent reply.

acpx CLI guide https://github.com/openclaw/acpx/blob/v0.27.4/docs/CLI.md
codex-acp permissions https://github.com/agentclientprotocol/codex-acp/blob/main/docs/permissions.md

See fireweed help run to process multiple changes and fireweed help status
to see why changes are waiting.
`,
	"run": `Process the Git project's queue until no eligible change remains, a bound
is reached, or execution stops. A blocked change leaves independent changes
eligible to run. The final result reports the block as a failure.
Runs agents and verification hooks, commits phase transitions, and archives
applied changes.

Usage
  fireweed run [--allow-unmerged] [--max <N>] [--for <duration>] [--json]

Options
  --allow-unmerged  Start changes without approval on either base branch.
                    By default a change must be on the local or shared base.
  --max <N>         Apply at most N changes. N must be a positive integer.
  --for <duration>  Set a time limit for the whole run. Use a positive Go
                    duration such as 1h30m. A clean time stop returns exit 3.

Example
  fireweed run --max 3 --for 1h
` + commandWorkerHelp + automaticContextHelp + `
See fireweed help next for single-change execution.
`,
	"delegate": `Coordinate fresh host sessions for one approved, held change. The coordinator
dispatches work, and Fireweed checks the result and owns phase transitions.

Set FIREWEED_WORKER_MODE=delegate to select this workflow. Check the
selection and audit delivery with fireweed worker-mode.

Usage
  fireweed delegate status <change> [--json]
  fireweed delegate request <change> [--json]
  fireweed delegate complete <id> [--json]
  fireweed delegate cancel <id> [--json]
  fireweed delegate audit <change> [--json]

Use a change slug, filename, or repository-relative path for <change>. Use the
invocation ID returned by request or status for <id>.

  status    Inspect the recorded phase, invocation, remaining attempts and
            next action from the same checkout. Read-only.
  request   Read one JSON object with host capabilities from stdin. Return the
            coordinator envelope and a local file path for the role payload.
  complete  Read one JSON object with the session facts and outcome from stdin.
            Report the session ID, role, actual model and effort, and terminal
            outcome. Include Audit Markdown only for a successful verdict session.
  cancel    Invalidate an outstanding invocation or resolve an interrupted
            completion. Inspect the returned action to see what work remains.
  audit     Run one restricted command audit when selected by configuration.

Example
  fireweed delegate status add-balance --json

Manual and delegated work
In the manual path, fireweed start claims the change and assigns spec IDs.
Use fireweed context to supply the current step and fireweed verify for
feedback as needed. The controller runs fireweed done for full verification
and Fireweed records the phase commit when the step passes. Use delegate for
a durable dispatch ID, host capability checks and duplicate delivery handling.

Delegate makes dispatch resumable by invocation ID. If a completion reply
is lost, use status to recover the recorded result. Exact duplicate delivery
returns that result without running verification again.

Example trusted configuration in the approved fireweed.yaml

  agent:
    default: writer
    commands:
      writer: [local-worker, "{prompt_file}"]
      critic: [local-auditor, "{prompt_file}"]
    host:
      worker: {model: gpt-6.2-sol, effort: high}
      audit: {model: gpt-6.3-astra, effort: high, mode: trusted}
  audit: {enabled: true, agent: critic}

Use model and effort selections your host supports. The host launches the
selected role with the settings from the approved configuration. The separate
command aliases remain available for command execution.

With auditing enabled, omit agent.host.audit to select command audit. When
that audit is due, run fireweed delegate audit <change> once and inspect the
result. Fireweed invokes the configured audit.agent in its restricted audit
workspace.

In the agent.host.audit mapping, omit mode or explicitly set mode to strict
to select strict delivery. Set mode to trusted to select trusted delivery.

Request JSON
Send one object on stdin to fireweed delegate request <change>. Set
fresh_history to true for every hosted session. Workers also require
cancellation to be true. Only strict hosted audit requires both tools_disabled
and filesystem_disabled to be true. In trusted mode either or both may be
false. Omitted capabilities count as unavailable. When agent.host requires a
model or effort, include the configured identifier in the corresponding models
or efforts array. Use workspace_confined to report whether the host confines
workers to the checkout.

Omit stopped_invocation_id from the first request. For a replacement,
send stopped_invocation_id with the old invocation ID only after confirming
that its session has stopped and status calls for the stop report.

Example first request for the trusted configuration above

  {"fresh_history": true, "cancellation": true,
   "models": ["gpt-6.2-sol", "gpt-6.3-astra"], "efforts": ["high"],
   "workspace_confined": false, "tools_disabled": false,
   "filesystem_disabled": false}

Example first strict request with model example and effort high for both roles

  {"fresh_history": true, "cancellation": true, "models": ["example"],
   "efforts": ["high"], "workspace_confined": false,
   "tools_disabled": true, "filesystem_disabled": true}

Example strict replacement request with a confirmed stop

  {"fresh_history": true, "cancellation": true, "models": ["example"],
   "efforts": ["high"], "workspace_confined": false,
   "tools_disabled": true, "filesystem_disabled": true,
   "stopped_invocation_id": "<id>"}

Completion JSON
Every completion requires session, role, model, effort and outcome.
The accepted roles are worker and audit. The accepted outcomes are success,
launch_failure, exit_failure, canceled, timeout and usage_limit. The
invocation status is spelled cancelled. Send the audit field only for a
successful hosted audit, with the auditor's full Audit Markdown. Fireweed
rejects other JSON fields in requests and completions.

Example worker completion for the strict configuration

  {"session": "session-1", "role": "worker", "model": "example",
   "effort": "high", "outcome": "success"}

Example successful strict audit completion

  {"session": "session-2", "role": "audit", "model": "example",
   "effort": "high", "outcome": "success",
   "audit": "## Audit\n\nNo findings\nChecked IDs: LED-001, LED-002\n"}

Codex coordinator loop (pseudocode)

  fireweed start <change> once for the approved change
  repeat:
    inspect fireweed delegate status <change> --json for this run
    stop on applied, blocked, owner review, a clean time or usage stop,
      uncertainty or loss of authority
    if an invocation is pending:
      reconnect to the recorded session and deliver its terminal result
      if it cannot be reconnected, follow cancellation and recovery below
      continue with status
    if command audit is due:
      run fireweed delegate audit <change> --json once
    otherwise, when status calls for a hosted attempt:
      send host capabilities on stdin to fireweed delegate request <change> --json
      save the invocation ID outside the checkout before launching the session
      read the selected role and required model and effort from the request result
      for an audit, read AuditMode from the request result before launching the auditor
      start only the selected role with its payload as described below
      save the host session identifier with the invocation ID immediately after launch
      wait for the session to finish, leaving time to submit before the deadline
      if the deadline passes, follow cancellation and recovery below and return to status
      submit the session facts and outcome to fireweed delegate complete <id> --json on stdin
    follow the returned action, or inspect delegate status after a failed call
    honor the remaining attempts and any stop for the owner

For each attempt, including retries, start an independent empty-history Codex
session with the required model and effort. Keep the coordinator's conversation
and control envelope out of every role session.

The worker receives its role payload, the held checkout and the permitted
tools. The payload provides the change, projected spec, retained interface,
SYSTEM.md, phase playbook, zone limits and any retry feedback. The worker
leaves its edits in the checkout and reports its outcome to the coordinator.
The coordinator alone submits completion and Fireweed decides whether the
phase advances.

Fireweed sets AuditMode in the request result from the held change's approved
configuration. Never select the audit mode via stdin or infer it from the
host's capabilities.

Send the audit packet text in either strict or trusted mode. The self-contained
packet contains the change, projected spec, target module evals, audit playbook,
verdict instructions and any applicable audit feedback. Keep worker context and
checkout details out of the audit session. For strict delivery, the host must
disable tools and filesystem access for the session.

Only for trusted delivery, if needed, give the auditor the supplied packet path
(payload_path in the request result). Include these instructions before the
first read.

  Read only the packet at the supplied path. Avoid further tools, file access
  and edits. Return only Audit Markdown beginning with ## Audit. If you cannot
  read the packet, stop and report the failure without exploring the checkout.

For inline delivery, review only the supplied text and refrain from using
tools, accessing files or making edits. In either hosted mode, the reply
instructions override the audit playbook's direction to edit the change file.
The auditor returns only the ## Audit section on success. The coordinator
reports the actual session facts and outcome, and includes the verdict in the
audit field only on successful completion of the hosted audit session.

Example round with five fresh sessions

  A  The evals worker receives the initial evals payload, writes the tests in
     the checkout and reports its outcome. Fireweed checks fail-first evidence.
  B  The auditor receives the audit packet and returns a finding for LED-002
     with the exact clause.

     ## Audit
     - LED-002: "A withdrawal MUST reject an overdraft." — No eval asserts rejection when a withdrawal exceeds the balance.

  C  A fresh evals worker gets that finding in the correction payload, adds
     the assertion in the checkout and reports its outcome.
  D  A fresh auditor receives the updated audit packet. Re-audit checks only
     IDs with prior findings, here LED-002. On a pass it returns the full
     required Checked IDs list, including IDs that already passed.

     ## Audit
     No findings
     Checked IDs: LED-001, LED-002

  E  After the pass, the impl worker receives the implementation payload,
     leaves its edits in the checkout and reports its outcome.

If verification fails and the returned action permits a retry, request a new
session. Fireweed supplies the applicable verification feedback in its payload.
If verification fails on the last attempt, Fireweed saves the work and blocks
the change. The owner uses fireweed recover <change> --attempt N --reason TEXT
to resume the blocked change.

What the host declares and what Fireweed checks
The host reports fresh history, available model and effort settings,
cancellation support and the tool and filesystem restrictions it actually
enforces. Fresh history describes the session input. Providers may retain
session data. Worker confinement is an optional host claim. Fireweed checks
approved inputs, checkout zone edits and phase transitions. Zone checks inspect
the checkout and cannot restrict what a worker reads or writes elsewhere.
Trusted instructions cannot enforce tool or file access limits.

Fireweed refuses the request before dispatch if required host capabilities
are missing. For a strict audit, stop if the host cannot disable both tools
and filesystem access. Fireweed will never fall back from strict to trusted.
Use a host that can meet the approved mode and required settings for the
selected role.
Doctor agent probes, drills and challenge review are command-only. Use the
configured commands for those operations and next for reviewed eval
correction or replay.

Cancellation and owner recovery
On restart, use delegate status before starting a session. If the coordinator
stopped between launch and recording the session identifier, find any session
started for that invocation ID and stop it. Confirm the old session has
terminated before requesting replacement work. Use delegate cancel to
invalidate the old ID and supply the confirmed stop for it on the next request
if status requires that report. Cancellation in Fireweed invalidates delivery.
The host is responsible for stopping the session and its activity.

Fireweed binds each invocation to its checkout, claim, run and phase. It
rejects stale completion for a cancelled, expired or mismatched invocation.
Inspect delegate status from the original checkout to reconcile the recorded
result and next action. Take blocked work and review stops to the owner. See
fireweed help recover for explicitly restoring a blocked attempt.

Submit the completion before the invocation deadline. Once Fireweed admits
the completion, verification can continue after the deadline.
Allow delegate complete the full verification time. If the host has a short
foreground command limit, run completion in the background and collect its
exit status and output when it finishes. If the process is killed during
verification, delegate status reports interrupted completion. The owner
resolves it with delegate cancel after confirming completion has stopped,
then inspects status again before resuming.

Offline transfer and restart example
In this offline example, a fake host receives a role payload containing a
2 MiB fixture file. The coordinator then cancels the invocation and resumes
the held change. In an approved local test checkout, use full context for
a fixture that includes the file in its prompt. Set payload_path from the
request result and use a received_path outside the checkout. Stream via
stdin and compare the bytes at the receiver with the source payload.

  cat < "$payload_path" > "$received_path"
  cmp "$payload_path" "$received_path"

Leave the fake session waiting after receipt. Restart the coordinator, recover
the pending ID with delegate status, stop the fake session and confirm it has
exited. Cancel the invocation with delegate cancel <id>, inspect status and
resume by requesting a fresh invocation if allowed. Send any required stop
confirmation with the request. The replacement receives its own payload file.

Clone lifetime
Claims, invocations, saved attempts and uncommitted edits exist only in the
local clone and are lost with its container. A new clone can resume only from
pushed phase commits. Fireweed never pushes. Push those commits only with the
owner's instruction.

See fireweed help start, fireweed help context, fireweed help verify and
fireweed help done for the manual path. See fireweed help next for command
execution and fireweed playbook audit for the restricted audit instructions.
`,
	"release": `Drop a change claim held by this worktree. Requires a Git project. Working
files, recorded change state, and HEAD stay as they are. Runs no hooks or agents.

Usage
  fireweed release <change> [--json]

Argument
  <change>  Required slug, filename, or repository-relative path of the change
            claimed by this worktree.

Example
  fireweed release add-balance

See fireweed help start to claim work and fireweed help abandon to undo an
unapplied change.
`,
	"commits": `List full commit IDs for the change's phase transitions on the current
branch, newest first. Requires a Git project and is read-only.

Usage
  fireweed commits <change> [--json]

Argument
  <change>  Required repository-relative path, filename, or unambiguous slug
            for a pending or archived change.

Example
  fireweed commits add-balance

See fireweed help check-commits to check history rules.
`,
	"abandon": `Undo the phase commits for an unapplied change and remove its pending file
in one new commit. Requires a clean Git worktree. The change must be unclaimed
or claimed by this worktree. Runs no hooks or agents.

Usage
  fireweed abandon <change> [--json]

Argument
  <change>  Required slug, filename, or repository-relative path for the pending change.

Example
  fireweed abandon add-balance

See fireweed help commits to inspect the affected commits and fireweed help
release to drop just the claim.
`,
	"drill": `Measure whether a module can be rebuilt from retained material. Requires a
clean Git worktree with no live change claims. Runs setup and reconstruction
in scratch spaces, then runs the module's evals and the evals of all its
dependents. Writes .fireweed/drills/<module>.md and retains accepted rebuilt
code in a drill ref.

Usage
  fireweed drill <module> [--agent <alias>] [--json]

Argument and option
  <module>         Required name of an existing module to rebuild.
                   The invoking implementation and HEAD stay in place.
  --agent <alias>  Select a worker command for this drill. If omitted, drill
                   uses the alias selected by agent.default.

Define aliases in the agent.commands mapping in fireweed.yaml. Each alias
looks up a command template that supplies the model and effort.

Examples
  fireweed drill ledger
  fireweed drill contracts --agent opencode-deepseek-v4-1-flash-high

See fireweed help playbook for reconstruction guidance and fireweed help gc
for drill ref retention.
`,
	"cache": `Inspect usage and manage Fireweed-owned build caches for the current Git project.

Usage
  fireweed cache [--json]
  fireweed cache clean [--dry-run] [--json]

Run fireweed cache to report cache keys, paths, sizes in bytes, and whether
each entry is active. Linked worktrees share the repository's cache store.

  --dry-run  Show a read-only cleanup plan listing inactive, owned entries.
             Use this option with cache clean.

To remove eligible entries, run fireweed cache clean. Cleanup rechecks
ownership and removes only entries owned by this repository. It skips entries
in active use by any linked worktree, even if a dry run listed them earlier.
The command reports the entries it actually removed.

Examples
  fireweed cache
  fireweed cache clean --dry-run
  fireweed cache clean

See fireweed help doctor to check access to the configured cache.
`,
	"gc": `In a Git project, gc prunes stale claims, attempt refs for archived changes, and drill refs older than gc.drill_max_age.
Set gc.drill_max_age to a positive Go duration in fireweed.yaml.
The gc.drill_max_age default is 720h (30 days).
Prints pruned Git refs and leaves working files alone. Runs no hooks or agents.

Usage
  fireweed gc [--json]

Example
  fireweed gc --json

See fireweed help release to drop a claim owned by this worktree.
`,
	"migrate": `Check the project's file format. This version validates format 1 and reports
that it is current. Other format versions return an error. Runs no hooks or
agents and changes no files.

Usage
  fireweed migrate [--json]

Example
  fireweed migrate

See fireweed help check for static validation.
`,
	"agents-md": `Refresh the Fireweed managed guidance in the project's AGENTS.md.
Creates the file if needed and preserves text outside the managed markers.
Runs no hooks or agents.

Usage
  fireweed agents-md --write [--json]

Option
  --write  Required to write or update the managed block.

Example
  fireweed agents-md --write

See fireweed help doctor to check managed guidance and other project setup.
`,
}
