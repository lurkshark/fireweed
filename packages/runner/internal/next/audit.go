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

	"github.com/lurkshark/fireweed/packages/assets"
	"github.com/lurkshark/fireweed/packages/contracts"
	"github.com/lurkshark/fireweed/packages/gitstore"
	"github.com/lurkshark/fireweed/packages/project"
	"github.com/lurkshark/fireweed/packages/runner/internal/invoke"
	"github.com/lurkshark/fireweed/packages/runner/internal/workspace"
	"github.com/lurkshark/fireweed/packages/runner/model"
	"github.com/lurkshark/fireweed/packages/workflow"
)

func audit(ctx context.Context, state workflow.State, request model.AgentRequest, feedback string, repair *contracts.MissingAuditExplanationError) (agent invoke.AttemptResult, invoked bool, invocationErr, stepErr error) {
	root, err := os.MkdirTemp("", "fireweed-audit-*")
	if err != nil {
		return agent, false, nil, err
	}
	defer func() {
		if err := os.RemoveAll(root); err != nil {
			stepErr = errors.Join(stepErr, fmt.Errorf("remove audit workspace: %w", err))
		}
	}()

	var target project.Module
	for _, module := range state.Snapshot.Modules {
		if module.Name == state.Change.Module {
			target = module
			break
		}
	}
	if target.Name == "" {
		return agent, false, nil, fmt.Errorf("audit module %q is missing", state.Change.Module)
	}
	source := state.Snapshot.Root
	changePath := state.Change.Path
	change, err := workspace.Read(source, changePath)
	if err != nil || !change.Mode.IsRegular() {
		return agent, false, nil, fmt.Errorf("read regular audit change %s: %w", changePath, errors.Join(err, fs.ErrInvalid))
	}
	spec, err := contracts.RenderDocument(target.Document)
	if err != nil {
		return agent, false, nil, err
	}
	book, err := auditPlaybook(source)
	if err != nil {
		return agent, false, nil, err
	}

	specPath := path.Join(target.Dir, "SPEC.md")
	inputs := map[string]workspace.File{changePath: change, specPath: {Data: spec, Mode: 0644}}
	var prompt strings.Builder
	fmt.Fprintf(&prompt, "# Change (%s)\n%s\n\n# Projected spec (%s)\n%s\n\n# Playbook\n%s\n",
		changePath, change.Data, specPath, spec, book)
	if err := writeAuditScope(&prompt, state); err != nil {
		return agent, false, nil, err
	}
	prompt.WriteString("\n# Evals\n")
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
		if workspace.Zone(state.Snapshot, target, name) != "evals" {
			return nil
		}
		file, err := workspace.Read(source, name)
		if err != nil {
			return err
		}
		inputs[name] = file
		fmt.Fprintf(&prompt, "\n## %s\n%s\n", name, file.Data)
		return nil
	})
	if err != nil {
		return agent, false, nil, err
	}
	if err := workspace.Init(ctx, root); err != nil {
		return agent, false, nil, err
	}
	for name, file := range inputs {
		if err := file.Put(root, name); err != nil {
			return agent, false, nil, err
		}
	}
	if err := workspace.Seed(ctx, root); err != nil {
		return agent, false, nil, err
	}

	request.Snapshot.Root = root
	prompt.WriteString(feedback)
	if repair != nil {
		writeAuditRepair(&prompt, repair.Findings)
	}
	request.Prompt = prompt.String()
	agent, invocationErr = invoke.Attempt(ctx, request)
	stepErr = importAudit(root, source, changePath, inputs, repair)
	return agent, true, invocationErr, stepErr
}

func writeAuditScope(prompt *strings.Builder, state workflow.State) error {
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
	base, err := gitstore.ReadAt(root, state.PhaseBase, change)
	if err != nil {
		return err
	}
	approved, err := contracts.ParseDocument(string(base))
	if err != nil {
		return err
	}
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
	data, err := os.ReadFile(workspace.Path(root, ".fireweed/playbooks/audit.md"))
	if os.IsNotExist(err) {
		return assets.Playbook("audit")
	}
	return string(data), err
}

type auditRepairRejection struct{ cause error }

func (e auditRepairRejection) Error() string { return e.cause.Error() }
func (e auditRepairRejection) Unwrap() error { return e.cause }

func importAudit(root, heldRoot, changePath string, inputs map[string]workspace.File, repair *contracts.MissingAuditExplanationError) error {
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
	current, err := workspace.Read(heldRoot, changePath)
	if err != nil {
		return err
	}
	if current != original {
		return reject(fmt.Errorf("held change was modified during audit"))
	}
	if repair != nil {
		verdict, _ := contracts.Section(body, "Audit")
		if !slices.Equal(auditFindingIdentities(verdict), repair.Findings) {
			return auditRepairRejection{reject(errors.New("explanation repair must preserve every finding's ID, exact quote, order and untestable flag"))}
		}
	}
	if unchanged {
		return nil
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
