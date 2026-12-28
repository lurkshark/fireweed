package next

import (
	"fmt"
	"os"
	"path"
	"slices"
	"strings"

	"github.com/lurkshark/fireweed/packages/checks"
	"github.com/lurkshark/fireweed/packages/contracts"
	"github.com/lurkshark/fireweed/packages/gitstore"
	"github.com/lurkshark/fireweed/packages/runner/internal/invoke"
	"github.com/lurkshark/fireweed/packages/runner/internal/workspace"
	"github.com/lurkshark/fireweed/packages/workflow"
)

func checkHostZones(state workflow.State) error {
	if state.Head != state.PhaseBase {
		return hostPrecondition(state.Change.Path, "HEAD changed from the approved phase base. Restore the held base before requesting a hosted invocation")
	}
	root, change := state.Snapshot.Root, state.Change
	edits, err := gitstore.Changes(root, state.PhaseBase)
	if err != nil {
		return err
	}
	edits = slices.DeleteFunc(edits, func(edit gitstore.Change) bool {
		return strings.HasPrefix(edit.Path, ".fireweed/runs/") &&
			(edit.OldPath == "" || strings.HasPrefix(edit.OldPath, ".fireweed/runs/"))
	})
	interfaceSection, _ := contracts.Section(change.Document.Body, "Interface")
	zone := checks.ZoneRequest{
		Snapshot: state.Snapshot, Module: change.Module, Phase: state.Phase, Base: state.PhaseBase,
		ChangePath: change.Path, InterfaceDeclared: strings.TrimSpace(interfaceSection) != "", Changes: edits,
	}
	if evalFix, _ := invoke.Strings(change.Document.Frontmatter["eval_fix"]); len(evalFix) > 0 {
		zone.Phase = "audit"
		if state.Phase == "evals" {
			isEval := func(path string) bool {
				owner := workspace.Owner(state.Snapshot, path)
				return owner.Name == change.Module && workspace.Zone(state.Snapshot, owner, path) == "evals"
			}
			zone.Changes = slices.DeleteFunc(edits, func(edit gitstore.Change) bool {
				return isEval(edit.Path) && (edit.OldPath == "" || isEval(edit.OldPath))
			})
		}
	}
	if diagnostics := checks.Zones(zone); len(diagnostics) > 0 {
		d := diagnostics[0]
		return contracts.CodedError{Code: d.Code, Subject: d.Path, Cause: fmt.Errorf("%s. Restore the approved inputs before requesting a hosted invocation", d.Message)}
	}
	return nil
}

func hostProtectedInputs(state workflow.State) (string, error) {
	if err := checkHostZones(state); err != nil {
		return "", err
	}
	root, change := state.Snapshot.Root, state.Change
	// Fingerprint the context files explicitly, including an ignored playbook
	// override that would be absent from Git's changed-path listing.
	var inputs []string
	for _, name := range []string{change.Path, "SYSTEM.md", hostPlaybookPath(state)} {
		file, err := workspace.Read(root, name)
		if os.IsNotExist(err) && name != change.Path {
			inputs = append(inputs, "")
			continue
		}
		if err != nil {
			return "", err
		}
		if !file.Mode.IsRegular() {
			return "", hostPrecondition(name, "%s must be a regular file for hosted worker delivery", name)
		}
		if name == change.Path {
			// The worker may edit these sections. The workflow checks the
			// original approval when reserving the invocation.
			document, err := contracts.ParseDocument(file.Data)
			if err != nil {
				return "", err
			}
			delete(document.Frontmatter, "blocked")
			document.Body = protectedHostChangeBody(document.Body)
			file.Data, err = contracts.RenderDocument(document)
			if err != nil {
				return "", err
			}
		}
		inputs = append(inputs, hostDigest([]byte(file.Data)))
	}
	return hostDigest([]byte(strings.Join(inputs, "\n"))), nil
}

func hostPlaybookPath(state workflow.State) string {
	name := state.Phase
	if regenerate, _ := state.Change.Document.Frontmatter["regenerate"].(bool); regenerate && name == "impl" {
		name = "regenerate"
	}
	return path.Join(".fireweed/playbooks", name+".md")
}

func protectedHostChangeBody(body string) string {
	for _, name := range []string{"Decisions", "Questions", "Notes"} {
		if _, found := contracts.Section(body, name); !found {
			continue
		}
		const marker = "\x00fireweed-host-section\x00\n"
		body = contracts.ReplaceSection(body, name, marker)
		index := strings.Index(body, marker)
		start := strings.LastIndex(strings.TrimSuffix(body[:index], "\n"), "\n") + 1
		body = body[:start] + body[index+len(marker):]
	}
	lines := strings.Split(body, "\n")
	lines = slices.DeleteFunc(lines, func(line string) bool { return strings.TrimSpace(line) == "" })
	return strings.Join(lines, "\n")
}

func hostZones(state workflow.State) string {
	var prompt strings.Builder
	change := state.Change
	fmt.Fprintf(&prompt, "\n# Permitted edits\nWork in the held checkout. Record decisions, questions, and notes in %s. Leave phase transitions and commits to the coordinator.\n", change.Path)
	for _, module := range state.Snapshot.Modules {
		if module.Name != change.Module {
			continue
		}
		fmt.Fprintf(&prompt, "Apply the approved zone rules under %s. Project and module protections take precedence.\n", module.Dir)
		zones := module.Zones
		if evalFix, _ := invoke.Strings(change.Document.Frontmatter["eval_fix"]); len(evalFix) > 0 {
			if state.Phase == "evals" {
				writeHostPatterns(&prompt, "Evals", zones.Evals)
			}
			break
		}
		switch state.Phase {
		case "evals":
			writeHostPatterns(&prompt, "Evals", zones.Evals)
			if section, _ := contracts.Section(change.Document.Body, "Interface"); strings.TrimSpace(section) != "" {
				writeHostPatterns(&prompt, "Declared interface", zones.Interface)
			}
			writeHostPatterns(&prompt, "New files only in disposable patterns", zones.Disposable)
			prompt.WriteString("Other unclassified paths in the target module are writable.\n")
		case "impl":
			writeHostPatterns(&prompt, "Disposable", zones.Disposable)
			writeHostPatterns(&prompt, "Preserved", zones.Preserve)
			writeHostPatterns(&prompt, "New files only in append-only patterns", zones.AppendOnly)
			prompt.WriteString("Other unclassified paths in the target module are writable. Keep frozen evals and interfaces intact.\n")
		}
		writable, _ := invoke.Strings(state.Snapshot.Config["worker_writable"])
		writeHostPatterns(&prompt, "Project worker-writable patterns outside modules", writable)
		break
	}
	return prompt.String()
}

func writeHostPatterns(prompt *strings.Builder, label string, patterns []string) {
	if len(patterns) > 0 {
		fmt.Fprintf(prompt, "- %s: %s\n", label, strings.Join(patterns, ", "))
	}
}
