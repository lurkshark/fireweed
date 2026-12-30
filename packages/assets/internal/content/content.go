package content

import (
	_ "embed"
	"fmt"
	"strings"
)

//go:embed VERSION
var embeddedVersion string

var version = strings.TrimSpace(embeddedVersion)

func Version() string { return version }

var help = `fireweed ` + version + `

Fireweed is a CLI for spec-driven development in Git. Coding agents write
evals and implementation in separate steps. Fireweed verifies each step
and records it in Git.

Use fireweed help <command> or fireweed <command> --help for usage.

Getting started in a Git project
  1. Read fireweed help init to choose a recipe and worker.
  2. Run fireweed init with your selections and follow the printed recipe
     instructions.
  3. Describe your project in SYSTEM.md.
  4. Commit the setup before running fireweed doctor.

Setup         init, doctor
Authoring     new-module, new-change, stamp
Reading       list, status, show, decisions, modules, context, worker-mode
Checks        check, coverage, check-commits, ci, pr-body
Lifecycle     start, recover, verify, done, next, run, release, commits, abandon,
              review-challenge, delegate
Regeneration  drill
Maintenance   cache, gc, migrate, agents-md
Information   help, version, explain, playbook
`

func Help() string { return help }

const conditionalCaseGuidance = `Use conditional_cases in the change's YAML frontmatter when a single eval
depends on a behavior that another change will introduce. For example, this
entry in scene-book links a pronunciation eval to the reading-glossary change.
Copy the exact classname and name from the eval hook's JUnit report. The case
must map to the declared spec ID. Use the prerequisite change's slug in requires
and explain why the behavior is temporarily unreachable in reason.

~~~yaml
conditional_cases:
  - id: CUE-014
    classname: cue/evals
    name: Test_CUE_014_GlossaryPronunciation
    requires: reading-glossary
    reason: The pronunciation eval needs the glossary command added by reading-glossary.
~~~

Before the prerequisite lands, the eval hook must still report the exact JUnit
case, even if it is skipped. Keep separate coverage for reachable behavior
with another non-skipped eval mapped to the same ID. Collect fail-first evidence
for reachable behavior when the change requires it.

The declared case must run and pass when Fireweed verifies the prerequisite's
implementation and after the prerequisite is applied. Fireweed rejects a skip
from a command availability guard once the case is due.
`

var playbooks = map[string]string{
	"author-change": `# Author change
Read the design, SYSTEM.md and the module spec before writing a change. Give its Motivation a user-visible need or a clause of the design or SYSTEM.md; a probe showing a theoretical failure is insufficient. State each observable behavior at the module interface and keep the change focused. If a requirement costs more than it is worth, narrow or remove the spec and use already_satisfied for behavior the current implementation already meets.

When more than one source can supply inputs to an operation, specify at the supplying module's interface which inputs govern. State any fallback rules, how inputs merge, or which existing settings are preserved when callers rely on that behavior.

When a caller or user must respond differently to two failure outcomes, specify how they can tell those outcomes apart at the interface that produces them. State what remains available or changes after failure when it affects the next action. Make the distinction testable through that interface. Require exact wording only when the interface promises it.

Use a unique change-local new:<slug> handle for each Added spec. Use lowercase letters, digits and hyphens in the slug. If one change needs a handle from another change, combine the changes into one. For example, declare new:lockout under Added in the same change that refers to it in Interface.

Run fireweed stamp <change> after drafting edits under Modified or Removed. If a base is stale, inspect the conflict with fireweed show --stale <change>. Reconcile the edit with the current projected spec before running fireweed stamp again.

## Specs, Decisions and Notes

Keep rounding that callers rely on in an observable Spec with an ID and a
matching eval. Record a previously unspecified durable choice in Decisions
in one or two sentences. Put verification, debugging and recovery in Notes.

- **Spec** FRM-014 FrameAt MUST round timestamps down to whole frames at the
  supplied frame rate.
- **Eval** Test_FRM_014_FrameRounding asserts that FrameAt returns frame 1
  for 70 ms at 24 frames per second and frame 3 for 125 ms at the same rate.
- **Decision** Under Decisions, write the linked entry below.
- **Note** Reran the frame rounding eval and confirmed it passed.

~~~markdown
## Decisions

- @spec(FRM-014) Use the project frame rate when initializing a new preview.
~~~

Start each linked entry with an @spec marker. For one choice shared by
FRM-014 and FRM-015, use one marker with both IDs, @spec(FRM-014,FRM-015).
If the spec is declared under Added as the change-local new:frame-rounding
handle, link it with @spec(new:frame-rounding) in the same change.

Existing unmarked entries remain readable as unscoped choices.

To retire a choice that no longer applies, quote the exact entry from the
module's Decisions under Removed decisions in a later change. Include the
origin and @spec marker if present. Keep the rounding obligation and retain
eval coverage for FRM-014 as long as callers still rely on it.

~~~markdown
## Removed decisions

- round-preview: @spec(FRM-014) Use the project frame rate when initializing a new preview.
~~~

` + conditionalCaseGuidance + `
Do not commit during a worker step.`,
	"evals": `# Write evals
Read the change, projected spec and public interface. Add tests for every assigned added, modified or fixed spec ID in the evals zone.

Exercise the module's public behavior that consumers depend on through its public interface. Build ordinary dependency state through public operations. Assert structured diagnostic codes and subjects when the public contract defines them. When the type affects callers, inspect typed values before encoding.

Test source selection through the supplying module's public interface. If the contract permits ignoring a competing input, make that input conflicting or invalid and assert the result from the selected source. For example, if an explicit config path makes the default file inactive, put malformed YAML in the default file and assert that loading returns the settings from the explicit file.

For structured outputs, assert the values and relationships the spec promises. Assert the exact representation, including wording or layout, only when the spec requires it. When a regression depends on incidental format or order, exercise it with a second valid representation. For example, load equivalent YAML with the same fields in reverse order and assert that both inputs yield the same settings.

Run the tests against the current implementation and record genuine fail-first evidence: at least one test for each ID must fail, unless the change marks it already_satisfied. Keep implementation out of this step and do not commit.

` + conditionalCaseGuidance + `
Keep temporary stub behavior in disposable files that remain implementation-writable. Implementation must be able to replace each stub without editing frozen interface files. Before completing evals, identify the implementation-writable files for each missing behavior; create a disposable stub file if needed.

For eval_fix, correct only evals, retain coverage of listed IDs, and require all module evals to pass; fail-first is not required.

When a challenge review opens an eval correction, use the scope and rationale
from the controller. Edit only the disputed eval file and the ordinary editable
sections of the change. Preserve coverage outside the dispute. Run fireweed
verify on the pre-implementation baseline to collect fresh fail-first evidence
for all originally required IDs. An independent re-audit must pass before
Fireweed replays the saved implementation.

Decisions contain only previously unspecified behavioral choices. Write one or two sentences per choice in Decisions. Put verification, debugging and recovery records in Notes.
Decision: When a lookup matches more than one item, return an ambiguity error.
Note: Verification passed after rerunning the module tests.`,
	"impl": `# Implement
Read the change, projected spec, public interface and evals. Implement only the assigned behavior in the module's disposable code. Keep the public interface, evals, specs and protected files unchanged. Run fireweed verify to check the work; fireweed owns phase commits, so do not commit.

For eval_fix, edit only the current change file and leave implementation unchanged.

If you dispute an assertion after a passing audit, record the evidence in the
change. Do not edit frozen tests or issue a verdict. Use one fireweed-challenge
JSON fence with an enforced spec ID, a repository-relative path to the frozen
eval, and the assertion, expected result, observed result, and reproduction
steps. On submission, Fireweed saves the implementation attempt and blocks the
change for independent review.

For example, 19–26 ms at the 16 kHz source rate is the half-open interval
[304,416). Keep the 336 frames at 48 kHz in a separate timebase for the
resampled output. Report a discrepancy like this under ## Notes, using the
values from your own investigation.

~~~fireweed-challenge
{
  "id": "AUD-017",
  "path": "packages/audio/evals/clip_test.go",
  "assertion": "Test_AUD_017_SourceFrames compares the source frame interval for a 19–26 ms clip resampled from 16 kHz to 48 kHz.",
  "expected": "The frozen assertion expects source interval [912,1248).",
  "observed": "The implementation returns source interval [304,416) and 336 output frames at 48 kHz.",
  "reproduction": "Run go test ./packages/audio/evals -run '^Test_AUD_017_SourceFrames$' with the candidate implementation. Compare the reported source bounds with the clip timestamps multiplied by the 16 kHz input rate."
}
~~~

Decisions contain only previously unspecified behavioral choices. Write one or two sentences per choice in Decisions. Put verification, debugging and recovery records in Notes.
Decision: When a lookup matches more than one item, return an ambiguity error.
Note: Verification passed after rerunning the module tests.`,
	"regenerate": `# Regenerate
Read the module spec, Decisions, public interface and evals. Rebuild disposable implementation files from those sources after the controller removes the old files. Run the module's evals and dependent evals through fireweed verify. Do not consult deleted code, prior implementations or history, and do not commit.

Decisions contain only previously unspecified behavioral choices. Write one or two sentences per choice in Decisions. Put verification, debugging and recovery records in Notes.
Decision: When a lookup matches more than one item, return an ambiguity error.
Note: Verification passed after rerunning the module tests.`,
}

func Playbook(name string) (string, error) {
	if name == "audit" {
		return auditPlaybook()
	}
	if body, ok := playbooks[name]; ok {
		return body, nil
	}
	return "", fmt.Errorf("unknown playbook %q", name)
}

var explanations = map[string]string{
	"B01": "Budget warning: summed JUnit testcase seconds for evaluated modules exceed budgets.verify_time (default 15m). Review expensive or redundant eval work while preserving required assertions.",
	"B02": "Budget warning: a spec's testcase count exceeds budgets.cases_per_spec (default 15). Consolidate redundant cases while preserving required behavioral assertions.",
	"B03": "Budget warning: eval lines divided by disposable lines exceed budgets.eval_ratio (default 4); positive eval lines with zero disposable lines also trigger this warning. Simplify redundant eval or fixture code while preserving required assertions.",
	"B04": "Warning: pr-body reports binary files or files larger than 256 KB newly added to a disposable zone as opaque additions. Review these opaque additions and remove or replace unnecessary generated or vendored artifacts.",
	"C01": "The project configuration is invalid: fireweed.yaml is missing or has an invalid required setting. Edit the configuration file to correct the reported field, then run fireweed check again.",
	"C02": "The module graph is invalid because of an empty module name, a duplicate module name, an empty module prefix, a duplicate module prefix, or a dependency that names an unknown module or creates a cycle. Correct module names and prefixes in SPEC.md so they are nonempty and unique. Correct the module dependency in SPEC.md so it names an existing module and the graph is acyclic.",
	"C03": "A document or spec item is unreadable or malformed. Repair the document syntax or restore the missing file, then check it again.",
	"C04": "The spec item is non-normative because its body lacks MUST or SHOULD wording. Rewrite the spec with a MUST or SHOULD requirement that states the expected behavior.",
	"C05": "A spec ID uses a foreign module prefix or duplicates another ID, or a change has a duplicate edit identity. Change a foreign ID to use the owning module prefix, assign a unique unused ID for a duplicate spec ID, or remove or combine the repeated edit.",
	"C06": "The spec has an invalid review or quarantine tag. Correct the tag to use a valid review or quarantine form, or remove it.",
	"C07": "The change has a missing Motivation section or its body is empty, or the pending change module target is missing or invalid. Add a Motivation explaining the user-visible or design need, and set the pending change module to an existing module. An eval_fix change mixed with fixes or spec edits is also invalid. Separate eval-fix work from fixes or spec changes. " +
		"When present, the fixes, eval_fix and already_satisfied fields must be lists of nonempty strings. " +
		"Targets in fixes and eval_fix must name specs in the target module's projected Specs or new handles declared under Added in this change. Targets in already_satisfied must name Added or Modified items in this change. Correct the listed identities to match those targets. " +
		"Removed accepts only spec item headings. Move removal commentary into Motivation or Notes.",
	"C08": "An edit base is missing or stale, or its target ID is absent from the preceding projection. Stamp or update the base against the preceding projection, and correct or remove an edit whose target is absent.",
	"C09": "A change references an undeclared handle. Declare the handle in Added, or correct or remove the reference.",
	"C10": "Required coverage is missing a mapped non-skipped testcase for an enforced spec ID. Add and map a non-skipped testcase to that ID, then rerun the eval; the testcase may pass or fail while coverage is established.",
	"C11": "An eval hook's JUnit report or testcase mapping is invalid or missing, or its exit status disagrees with the reported results; hook launch or setup may also have failed. Fix the hook, report or mapping, then rerun the eval and check that the exit status matches the results.",
	"C12": "Module metadata or a zone definition is invalid or missing, or local recipe metadata is invalid. Correct the metadata field or define a valid zone in the module specification; repair invalid local recipe metadata in recipe.yaml.",
	"C13": "A duplicate queue slug or an unparseable numeric queue prefix makes the queue identity invalid; tied numeric positions are allowed. Choose an unused slug with a valid numeric prefix.",
	"C14": "Doctor could not prepare or clean up its scratch worktree, found a missing or invalid hook, template or canary, found a canary that failed to detect its violation, or encountered a recovery failure after a canary run. Fix the scratch worktree setup if reported, or repair the named hook, template or canary, then rerun doctor to confirm detection and recovery.",
	"C15": "A worker or audit agent probe failed because its command failed or is unavailable, its model is invalid or unavailable, or login failed; a usage limit may also stop the probe. Check and fix the configured command, model and login, or wait for the usage limit to reset and check access before rerunning doctor. Warning: the audit uses a shared agent command, leaving a shared-command blind spot; configure an independent audit command.",
	"C16": "Managed guidance in AGENTS.md is missing or stale, or a playbook override has a missing or stale embedded_base. Run agents-md --write to restore the managed guidance; review and update the playbook override's embedded_base against the current embedded playbook.",
	"C17": "Fireweed issues this warning when a spec item has more than spec_limits.max_clauses (default 3) normative keywords or more than spec_limits.max_words (default 80) words. Split the item into smaller specs or narrow it to one observable behavior.",
	"C18": "Fireweed issues this warning when the same normalized sentence appears in three or more spec items across the project. Move the repeated sentence into SYSTEM.md as a convention and remove the copies from the spec items.",
	"C19": "Fireweed issues this warning when a module's Decisions section exceeds spec_limits.max_decision_words (default 300). Drop stale decisions through Removed decisions or turn lasting decisions into specs.",
	"C20": "Fireweed issues this warning when a SPEC.md file is outside the configured module globs. Add a matching glob to modules in fireweed.yaml, move the file to a path matched by an existing glob, or rename the file if it serves another purpose.",
	"E01": "An enforced testcase failed or reported an error. Fix the failing test or implementation, then rerun the eval.",
	"H01": "A worker phase commit changed a protected path or a project playbook override. Restore the edit. Separate human-owned setup and human-owned override work into an author commit outside worker phases.",
	"H02": "An impl-to-applied commit changed evals or interface files. Make eval edits and interface edits in the evals step before implementation. Rework the affected phase history before rerunning history checks.",
	"H03": "Modifying an existing append-only path, deleting an existing append-only path, or renaming an existing append-only path violates its append-only rule. Restore the original path and original content. Add a new file for new data.",
	"H04": "Modifying an archived change file violates archive history. Deleting an archived change file is allowed for a revert. Restore the archive and author follow-up work as a pending change.",
	"X01": "A boundary violation was reported for an import crossing a module dependency or interface boundary. Fix the import or declare the required dependency.",
	"X02": "A required boundaries hook is missing, or a configured boundary hook failed to complete. Configure a boundaries hook for the module; fix and rerun the hook if it fails or times out.",
	"X03": "Warning: a module declares a boundaries opt-out with a reason. Review the reason and remove the opt-out when it no longer applies; configure a boundary hook if enforcement is needed.",
	"X04": "Warning: no boundary enforcement is required, and the boundaries hook is absent. No action is needed; configure a boundaries hook if a module later needs enforcement.",
	"U01": "An invalid argument or option, or an unsupported command, was requested. Check fireweed help and use the supported command syntax and options.",
	"U02": "An unknown lookup name was given to explain or playbook, an unknown or ambiguous requested module, item or change was given to a lookup, or a projected local handle is ambiguous. Select a valid name or code from the listed explain codes or playbook names; specify an existing, fully qualified module, item or change ID to resolve a requested lookup. An unknown recipe name was requested for init. Choose a supported recipe name or select a readable local recipe directory.",
	"P01": "A lifecycle or new-change operational precondition is missing or unmet for the requested operation. Init can also fail when existing files conflict with initialization or a filesystem permission or setup precondition prevents writing the project. Resolve the conflicting existing file or path, or fix the filesystem permission or setup issue. Complete the required precondition and retry from the expected state.",
	"P02": "A change claim is missing, held by another owner, or unreadable or undecodable because its claim data is invalid. If no claim exists, start an eligible change. If claim data is unreadable, undecodable, or invalid, seek approved human review and recovery before retrying. If another owner holds the claim, wait for the holder to release it or coordinate with that holder to resolve ownership before retrying. " +
		"Duplicate runs of the same change on different machines can cause a Git merge conflict in the archived change's run ID. Choosing one side of the archive conflict can retain both implementations. " +
		"Abort the merge. On the incoming branch, use fireweed commits <change> to identify the duplicate run's commits. Revert those commits on the incoming branch with git revert, then merge again.",
	"P03": "The working state has an unapproved alteration. Restore the approved state or have the alteration reviewed and approved through the normal workflow.",
	"P04": "Warning: approval for this change is not recorded on the base branch. Obtain approval through review before unattended execution.",
	"P05": "A change base is stale or mismatches the intended state. Refresh the base through the approved workflow, or restore the intended state through that workflow. " +
		"Fireweed rejects a change when its recorded spec hash is stale. " +
		"When HEAD lacks the locally resolved base tip, Fireweed issues a warning. The queue may be stale. Review and update the branch before continuing with the queue.",
	"P06":   "The change is blocked by unresolved Questions. Review the Questions and resolve them before continuing the change.",
	"P07":   "The shared-base unapproved-work bound has been reached. Review the shared work and synchronize the shared base after approval before starting more unapproved changes.",
	"P08":   "Fireweed warns when recently applied changes form a chain in which each change after the first reworks spec IDs that the previous change added or modified. Review the chain with the project owner before continuing.",
	"P10":   "Non-blocking regenerate warning: no passing module drill is newer than the module's latest applied implementation. Run a module drill, then review and commit its report.",
	"P2-01": "Genuine fail-first evidence is missing for an assigned spec ID: its new eval did not fail against the pre-implementation code. Write or correct a test assertion for the specified behavior, rerun the eval before implementing it, and record the failing result.",
	"Z01":   "A forbidden phase-zone edit changed a file outside the authorized zone. Restore the forbidden edit or move the work to the appropriate authorized phase and zone.",
}

func Explain(code string) (string, error) {
	if code == "P09" {
		return explainAuditSubmission()
	}
	if body, ok := explanations[code]; ok {
		return body, nil
	}
	return "", fmt.Errorf("unknown diagnostic code %q", code)
}
