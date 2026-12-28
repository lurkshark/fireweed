package next

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/lurkshark/fireweed/packages/assets"
	"github.com/lurkshark/fireweed/packages/contracts"
	"github.com/lurkshark/fireweed/packages/gitstore"
	"github.com/lurkshark/fireweed/packages/project"
	"github.com/lurkshark/fireweed/packages/runner/internal/invoke"
	"github.com/lurkshark/fireweed/packages/runner/internal/policy"
	"github.com/lurkshark/fireweed/packages/runner/internal/workspace"
	"github.com/lurkshark/fireweed/packages/runner/model"
	"github.com/lurkshark/fireweed/packages/workflow"
)

type auditInput struct {
	files      map[string]workspace.File
	heldChange workspace.File
	review     string
	prompt     string
}

func audit(ctx context.Context, state workflow.State, request model.AgentRequest, promptPolicy policy.Prompt, feedback string, repair *contracts.MissingAuditExplanationError) (invoke.AttemptResult, bool, error, error) {
	input, err := prepareAuditInput(state, promptPolicy.Mode)
	if err != nil {
		return invoke.AttemptResult{}, false, nil, err
	}
	return runAudit(ctx, state, request, promptPolicy, input, auditPrompt(input.prompt, feedback, repair), repair)
}

func prepareAuditInput(state workflow.State, mode string) (auditInput, error) {
	source, changePath := state.Snapshot.Root, state.Change.Path
	base, err := gitstore.ReadAt(source, state.PhaseBase, changePath)
	if err != nil {
		return auditInput{}, err
	}
	approved, err := contracts.ParseDocument(string(base))
	if err != nil {
		return auditInput{}, err
	}
	scope, correcting := approved.Frontmatter["eval_correction"]
	if correcting {
		if err := checkCorrectionAuditor(state, scope); err != nil {
			return auditInput{}, err
		}
	}

	var target project.Module
	for _, module := range state.Snapshot.Modules {
		if module.Name == state.Change.Module {
			target = module
			break
		}
	}
	if target.Name == "" {
		return auditInput{}, fmt.Errorf("audit module %q is missing", state.Change.Module)
	}
	change, err := readAuditInput(source, changePath)
	if err != nil {
		return auditInput{}, err
	}
	heldChange := change
	var review string
	if correcting {
		doc, err := contracts.ParseDocument(change.Data)
		if err != nil {
			return auditInput{}, err
		}
		review, _ = contracts.Section(doc.Body, "Challenge review")
		if review != "" {
			// The review rationale can quote evidence reserved for the reviewer.
			frontmatter := change.Data[:len(change.Data)-len(doc.Body)]
			change.Data = frontmatter + contracts.ReplaceSection(doc.Body, "Challenge review", "\nReview rationale is reserved for the correction worker.\n\n")
		}
	}
	spec, err := contracts.RenderDocument(target.Document)
	if err != nil {
		return auditInput{}, err
	}
	book, err := auditPlaybook(source)
	if err != nil {
		return auditInput{}, err
	}

	specPath := path.Join(target.Dir, "SPEC.md")
	inputs := map[string]workspace.File{changePath: change, specPath: {Data: spec, Mode: 0644}}
	var prompt strings.Builder
	fmt.Fprintf(&prompt, "# Change (%s)\n%s\n\n# Projected spec (%s)\n%s\n\n# Playbook\n%s\n",
		changePath, change.Data, specPath, spec, book)
	if err := writeAuditScope(&prompt, state, approved); err != nil {
		return auditInput{}, err
	}
	moduleDir, err := auditSourceInfo(source, target.Dir)
	if err != nil {
		return auditInput{}, err
	}
	if !moduleDir.IsDir() {
		return auditInput{}, fmt.Errorf("audit module path %q must be a directory", target.Dir)
	}
	compact := mode == "compact"
	prompt.WriteString("\n# Evals\n")
	if compact {
		prompt.WriteString("Open these files in the audit workspace to inspect their contents.\n\n")
	}
	err = filepath.WalkDir(workspace.Path(source, target.Dir), func(full string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(source, full)
		if err != nil {
			return err
		}
		name := filepath.ToSlash(rel)
		if entry.IsDir() {
			if name != target.Dir && (path.Base(name) == ".git" || workspace.Owner(state.Snapshot, name+"/").Name != target.Name) {
				return filepath.SkipDir
			}
			return nil
		}
		if workspace.Owner(state.Snapshot, name).Name != target.Name || workspace.Zone(state.Snapshot, target, name) != "evals" {
			return nil
		}
		file, err := readAuditInput(source, name)
		if err != nil {
			return err
		}
		inputs[name] = file
		if compact {
			fmt.Fprintf(&prompt, "- %s (%d bytes)\n", name, len(file.Data))
		} else {
			fmt.Fprintf(&prompt, "\n## %s\n%s\n", name, file.Data)
		}
		return nil
	})
	if err != nil {
		return auditInput{}, err
	}
	return auditInput{files: inputs, heldChange: heldChange, review: review, prompt: prompt.String()}, nil
}

func auditPrompt(base, feedback string, repair *contracts.MissingAuditExplanationError) string {
	if repair == nil {
		return base + feedback
	}
	var prompt strings.Builder
	prompt.WriteString(base)
	prompt.WriteString(feedback)
	writeAuditRepair(&prompt, repair.Findings)
	return prompt.String()
}

func runAudit(ctx context.Context, state workflow.State, request model.AgentRequest, promptPolicy policy.Prompt, input auditInput, prompt string, repair *contracts.MissingAuditExplanationError) (agent invoke.AttemptResult, invoked bool, invocationErr, stepErr error) {
	root, err := os.MkdirTemp("", "fireweed-audit-*")
	if err != nil {
		return agent, false, nil, err
	}
	defer func() {
		if err := os.RemoveAll(root); err != nil {
			stepErr = errors.Join(stepErr, fmt.Errorf("remove audit workspace: %w", err))
		}
	}()
	if err := workspace.Init(ctx, root); err != nil {
		return agent, false, nil, err
	}
	for name, file := range input.files {
		if err := file.Put(root, name); err != nil {
			return agent, false, nil, err
		}
	}
	if err := workspace.Seed(ctx, root); err != nil {
		return agent, false, nil, err
	}

	request.Snapshot.Root = root
	request.Prompt = prompt
	agent, invoked, invocationErr, stepErr = invokePhase(ctx, request, promptPolicy)
	if invoked {
		stepErr = importAudit(root, state.Snapshot.Root, state.Change.Path, input.files, input.heldChange, input.review, repair)
	}
	return agent, invoked, invocationErr, stepErr
}

func checkCorrectionAuditor(state workflow.State, scope any) error {
	config := state.Snapshot.Config
	profile, err := project.ResolveAgentProfile(config, "audit", "")
	if err == nil {
		enabled, configured := invoke.Mapping(config["audit"])["enabled"].(bool)
		if profile.UsesWorkerDefault || configured && !enabled {
			err = errors.New("eval correction requires enabled audit with a separate configured auditor")
		} else {
			worker, _ := invoke.Mapping(scope)["worker"].(string)
			err = invoke.RequireIndependent(config, profile, worker)
		}
	}
	if err != nil {
		return contracts.CodedError{Code: "P09", Subject: state.Change.Path, Cause: err}
	}
	return nil
}

func writeAuditScope(prompt *strings.Builder, state workflow.State, approved contracts.Document) error {
	root, change := state.Snapshot.Root, state.Change.Path
	required, open, err := workflow.AuditScope(root, change)
	if err != nil {
		return err
	}
	formatIDs := func(ids []string) string {
		if len(ids) == 0 {
			return "(none)"
		}
		return strings.Join(ids, ", ")
	}
	fmt.Fprintf(prompt, "\n# Audit scope\nRequired pass IDs: %s\nIDs open for reconsideration: %s\n",
		formatIDs(required), formatIDs(open))
	prompt.WriteString("For a pass, list every required pass ID in Checked IDs. Limit findings to the IDs open for reconsideration.\n")

	// The phase base keeps the previous round's findings even after a retry
	// imports a replacement verdict into the working copy.
	if rounds, _ := approved.Frontmatter["audit_rounds"].(int); rounds > 0 {
		findings, _ := contracts.Section(approved.Body, "Audit")
		fmt.Fprintf(prompt, "\n## Previous retained findings\n%s\n", strings.TrimSpace(findings))
	}
	return nil
}

func writeAuditRepair(prompt *strings.Builder, identities []contracts.AuditFindingIdentity) {
	prompt.WriteString("\n## Repair missing audit explanations\nSupply only the missing explanations in the Audit section. Keep existing explanations and preserve every finding's ID, exact quote, order and untestable flag.\n")
	var examples contracts.Audit
	for _, identity := range identities {
		explanation := "Describe the missing assertion here."
		if identity.Untestable {
			explanation = "Explain what prevents an assertion here."
		}
		examples.Findings = append(examples.Findings, contracts.AuditFinding{
			ID: identity.ID, Quote: identity.Quote, Untestable: identity.Untestable, Explanation: explanation,
		})
	}
	if example, err := contracts.RenderAudit(examples); err == nil {
		fmt.Fprintf(prompt, "Original finding identities in order, shown with example explanations. Use the actual reason for each missing explanation.\n\n%s", example)
	}
}

func auditPlaybook(root string) (string, error) {
	file, err := readAuditInput(root, ".fireweed/playbooks/audit.md")
	if errors.Is(err, fs.ErrNotExist) {
		return assets.Playbook("audit")
	}
	return file.Data, err
}

// Check every path component because Lstat protects only the final component.
func auditSourceInfo(root, name string) (fs.FileInfo, error) {
	var info fs.FileInfo
	for _, component := range strings.Split(name, "/") {
		root = filepath.Join(root, component)
		var err error
		info, err = os.Lstat(root)
		if err != nil {
			return nil, err
		}
		if info.Mode()&fs.ModeSymlink != 0 {
			return nil, fmt.Errorf("audit input %q uses a symbolic link at %q", name, root)
		}
	}
	return info, nil
}

func readAuditInput(root, name string) (workspace.File, error) {
	info, err := auditSourceInfo(root, name)
	if err != nil {
		return workspace.File{}, err
	}
	if !info.Mode().IsRegular() {
		return workspace.File{}, fmt.Errorf("audit input %q must be a regular file", name)
	}
	if stat, ok := info.Sys().(*syscall.Stat_t); ok && stat.Nlink > 1 {
		return workspace.File{}, fmt.Errorf("audit input %q has hard links", name)
	}
	data, err := os.ReadFile(workspace.Path(root, name))
	return workspace.File{Data: string(data), Mode: info.Mode()}, err
}

type auditRepairRejection struct{ cause error }

func (e auditRepairRejection) Error() string { return e.cause.Error() }
func (e auditRepairRejection) Unwrap() error { return e.cause }

func importAudit(root, heldRoot, changePath string, inputs map[string]workspace.File, heldChange workspace.File, review string, repair *contracts.MissingAuditExplanationError) error {
	reject := func(err error) error {
		return contracts.CodedError{Code: "P09", Subject: changePath, Cause: fmt.Errorf("invalid audit workspace submission: %w", err)}
	}
	var candidate string
	seen := 0
	err := workspace.Walk(root, func(name string, entry fs.DirEntry) error {
		if entry.IsDir() {
			return nil
		}
		original, ok := inputs[name]
		if !ok {
			return fmt.Errorf("added file %s", name)
		}
		file, err := workspace.Read(root, name)
		if err != nil {
			return err
		}
		seen++
		if name == changePath && file.Mode == original.Mode {
			candidate = file.Data
			return nil
		}
		if original != file {
			return fmt.Errorf("modified input %s", name)
		}
		return nil
	})
	if err != nil {
		return reject(err)
	}
	if seen != len(inputs) {
		return reject(fmt.Errorf("deleted input files"))
	}
	original := inputs[changePath]
	unchanged := candidate == original.Data
	if unchanged && repair == nil {
		return nil
	}
	approved, err := contracts.ParseDocument(original.Data)
	if err != nil {
		return reject(err)
	}
	submitted, err := contracts.ParseDocument(candidate)
	if err != nil {
		return reject(err)
	}
	frontmatter := original.Data[:len(original.Data)-len(approved.Body)]
	if frontmatter != candidate[:len(candidate)-len(submitted.Body)] {
		return reject(fmt.Errorf("change frontmatter was modified"))
	}
	body, err := workflow.ApplyAuditEdit(approved.Body, submitted.Body)
	if err != nil {
		return reject(err)
	}
	current, err := readAuditInput(heldRoot, changePath)
	if err != nil {
		return err
	}
	if current != heldChange {
		return reject(fmt.Errorf("held change was modified during audit"))
	}
	if repair != nil {
		verdict, _ := contracts.Section(body, "Audit")
		if !slices.Equal(auditFindingIdentities(verdict), repair.Findings) {
			return auditRepairRejection{reject(errors.New(auditRepairFailure))}
		}
	}
	if unchanged {
		return nil
	}
	if review != "" {
		body = contracts.ReplaceSection(body, "Challenge review", review)
	}
	return workspace.Write(heldRoot, changePath, []byte(frontmatter+body), original.Mode.Perm())
}

func auditFindingIdentities(body string) []contracts.AuditFindingIdentity {
	verdict, err := contracts.ParseAudit(body)
	var missing *contracts.MissingAuditExplanationError
	if errors.As(err, &missing) {
		return missing.Findings
	}
	identities := make([]contracts.AuditFindingIdentity, 0, len(verdict.Findings))
	for _, finding := range verdict.Findings {
		identities = append(identities, contracts.AuditFindingIdentity{
			ID: finding.ID, Quote: finding.Quote, Untestable: finding.Untestable,
		})
	}
	return identities
}
