package lifecycle

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/lurkshark/fireweed/packages/contracts"
	"github.com/lurkshark/fireweed/packages/project"
)

func Context(root, selector string, full bool) (string, error) {
	state, held, err := loadHeld(root, selector)
	if err != nil {
		return "", err
	}
	root = state.Snapshot.Root
	changeScope := state.Change
	if !full {
		approved, err := held.approvedDocument()
		if err != nil {
			return "", err
		}
		changeScope, err = parseChange(state.Change, approved)
		if err != nil {
			return "", coded("P02", held.Path, err)
		}
	}
	module := moduleNamed(state.Snapshot, changeScope.Module)
	doc := module.Document
	if !full {
		doc.Body = compactDecisions(doc, changeScope)
	}
	spec, err := contracts.RenderDocument(doc)
	if err != nil {
		return "", err
	}
	change, err := os.ReadFile(disk(root, state.Change.Path))
	if err != nil {
		return "", err
	}
	book, err := playbook(root, playbookName(state))
	if err != nil {
		return "", err
	}

	var body strings.Builder
	fmt.Fprintf(&body, "# Change\n%s\n\n# Projected spec\n%s\n", change, spec)
	var other []contextFile
	body.WriteString("\n# Interface\n")
	err = walkModule(state.Snapshot, module, func(file string, entry fs.DirEntry) error {
		info, err := entry.Info()
		if err != nil {
			return err
		}
		switch fileZone(state.Snapshot, module, file) {
		case "interface":
			data, err := os.ReadFile(disk(root, file))
			if err != nil {
				return err
			}
			fmt.Fprintf(&body, "\n## %s\n%s\n", file, data)
		case "spec", "protected":
		default:
			other = append(other, contextFile{file, info.Size(), info.Mode().IsRegular()})
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	system, err := os.ReadFile(disk(root, "SYSTEM.md"))
	if err != nil && !os.IsNotExist(err) {
		return "", err
	}
	fmt.Fprintf(&body, "\n# SYSTEM.md\n%s\n# Playbook\n%s\n", system, book)
	if state.ClaimOID != "" && (state.Phase == "evals" || state.Phase == "impl") {
		fmt.Fprintf(&body, "To declare a block, set `blocked` to a nonempty reason in the YAML frontmatter of `%s` and write your questions under `## Questions`. The controller will save the attempt and record the block.\n", state.Change.Path)
	}
	if scope := correction(state.Change.Document); scope != nil && state.Phase == "evals" {
		fmt.Fprintf(&body, "This reviewed correction is for %s. Edit only `%s` and the editable change sections. Verify on the pre-implementation baseline.\n", scope.ID, scope.Path)
	}
	body.WriteString("\n# Other relevant files\n")
	if !full {
		fmt.Fprintf(&body, "\nSee `%s` for the complete retained Decisions.\n\n", path.Join(module.Dir, "SPEC.md"))
	}
	for _, file := range other {
		fmt.Fprintf(&body, "- %s (%d bytes)\n", file.path, file.size)
		if full && file.regular {
			data, err := os.ReadFile(disk(root, file.path))
			if err != nil {
				return "", err
			}
			fmt.Fprintf(&body, "%s\n", data)
		}
	}
	return body.String(), nil
}

func compactDecisions(doc contracts.Document, change project.Change) string {
	fields := change.Document.Frontmatter
	regenerate, _ := fields["regenerate"].(bool)
	affected := itemIDs(slices.Concat(change.Added, change.Modified, change.Removed))
	affected = append(affected, stringsOf(fields["fixes"])...)
	affected = append(affected, stringsOf(fields["eval_fix"])...)
	decisions, found := contracts.Section(doc.Body, "Decisions")
	if !found || regenerate || len(affected) == 0 {
		return doc.Body
	}

	// The approved projection contains the inline retained record. Read its
	// entries directly so compact Context does not depend on the live archive.
	var selected []string
	var entry []string
	flush := func() {
		if len(entry) != 0 && contextDecisionMatches(entry[0], affected) {
			selected = append(selected, strings.Join(entry, "\n"))
		}
		entry = entry[:0]
	}
	for _, line := range strings.Split(decisions, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "- ") {
			flush()
		}
		if trimmed != "" {
			entry = append(entry, line)
		}
	}
	flush()
	return contracts.ReplaceSection(doc.Body, "Decisions", "\n"+strings.Join(selected, "\n\n")+"\n\n")
}

var (
	contextDecisionAttribution = regexp.MustCompile(`^(?:\[[0-9]{4,}-[a-z0-9-]+\]|[a-z0-9-]+:)[ \t]+`)
	contextDecisionID          = regexp.MustCompile(`^(?:[A-Z0-9]+-[0-9]+|new:[a-z0-9-]+)$`)
)

func contextDecisionMatches(firstLine string, affected []string) bool {
	line := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(firstLine), "- "))
	attribution := contextDecisionAttribution.FindString(line)
	line = strings.TrimSpace(strings.TrimPrefix(line, attribution))
	marker, opened := strings.CutPrefix(line, "@spec(")
	links, suffix, closed := strings.Cut(marker, ")")
	if !opened || !closed || (suffix != "" && strings.TrimLeftFunc(suffix, unicode.IsSpace) == suffix) {
		return true
	}
	matched := false
	for _, id := range strings.Split(links, ",") {
		id = strings.TrimSpace(id)
		if !contextDecisionID.MatchString(id) {
			return true
		}
		matched = matched || slices.Contains(affected, id)
	}
	return matched
}

type contextFile struct {
	path    string
	size    int64
	regular bool
}

func walkModule(snapshot project.Snapshot, module project.Module, visit func(string, fs.DirEntry) error) error {
	if module.Name == "" {
		return fmt.Errorf("module is absent from the project")
	}
	return filepath.WalkDir(disk(snapshot.Root, module.Dir), func(file string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(snapshot.Root, file)
		if err != nil {
			return err
		}
		name := filepath.ToSlash(rel)
		if entry.IsDir() {
			if name != module.Dir && (path.Base(name) == ".git" || ownerOf(snapshot, name+"/").Name != module.Name) {
				return filepath.SkipDir
			}
			return nil
		}
		return visit(name, entry)
	})
}
