package queue

import (
	"fmt"
	"maps"
	"os"
	"path"
	"slices"
	"strings"

	"github.com/lurkshark/fireweed/packages/contracts"
	"github.com/lurkshark/fireweed/packages/project/internal/fixture"
	"github.com/lurkshark/fireweed/packages/project/internal/source"
	"github.com/lurkshark/fireweed/packages/project/model"
)

type conditionalDeclaration struct {
	model.ConditionalCase
	path string
}

type conditionalRegistry struct {
	applied      map[string]bool // Entries with false values are pending.
	declarations []conditionalDeclaration
	problems     []error
}

func ConditionalCases(root, through string, implementation bool) ([]model.ConditionalCase, error) {
	snapshot, err := fixture.Load(root)
	if err != nil {
		return nil, err
	}
	changes, err := workingQueue(snapshot)
	if err != nil {
		return nil, err
	}
	var selected []model.Change
	var implementing string
	if through != "" {
		index, err := selectChange(changes, through)
		if err != nil {
			return nil, err
		}
		selected = changes[:index+1]
		if implementation {
			implementing = changes[index].Slug
		}
	}

	p, err := newProjection(snapshot)
	if err != nil {
		return nil, err
	}
	registry := loadConditionalRegistry(root, changes)
	for _, change := range selected {
		if err := p.apply(change); err != nil {
			return nil, err
		}
		registry.add(change, p)
	}
	registry.validateLinks()
	if len(registry.problems) != 0 {
		return nil, registry.problems[0]
	}

	cases := make([]model.ConditionalCase, 0, len(registry.declarations))
	for _, declaration := range registry.declarations {
		obligation := declaration.ConditionalCase
		index, exists := p.modules[obligation.Module]
		if exists && containsItem(p.items[index], obligation.ID) {
			obligation.Due = registry.applied[obligation.Requires] || obligation.Requires == implementing
			cases = append(cases, obligation)
		}
	}
	return cases, nil
}

func loadConditionalRegistry(root string, pending []model.Change) *conditionalRegistry {
	registry := &conditionalRegistry{applied: make(map[string]bool, len(pending))}
	for _, change := range pending {
		registry.applied[change.Slug] = false
	}
	const archive = "changes/archive"
	files, err := source.Files(root, archive)
	if err != nil {
		registry.problems = append(registry.problems, err)
		return registry
	}
	for _, file := range files {
		_, slug, ok := source.ChangeName(file)
		if !ok {
			continue
		}
		registry.applied[slug] = true
		change := model.Change{Slug: slug, Path: path.Join(archive, file)}
		if err := readArchivedConditionalChange(root, &change); err != nil {
			registry.problems = append(registry.problems, err)
			continue
		}
		registry.add(change, nil)
	}
	return registry
}

func readArchivedConditionalChange(root string, change *model.Change) error {
	data, err := os.ReadFile(source.Path(root, change.Path))
	if err != nil {
		return source.FileError("C03", change.Path, err)
	}
	doc, err := contracts.ParseDocument(string(data))
	if err != nil {
		return source.DocumentError(change.Path, err)
	}
	change.Document = doc
	if _, present := doc.Frontmatter["conditional_cases"]; !present {
		return nil
	}
	change.Module, _ = doc.Frontmatter["module"].(string)
	change.Added, err = source.Items(doc, "Added")
	if err != nil {
		return source.DocumentError(change.Path, err)
	}
	change.Modified, err = source.Items(doc, "Modified")
	if err != nil {
		return source.DocumentError(change.Path, err)
	}
	return nil
}

func (registry *conditionalRegistry) add(change model.Change, p *projection) {
	raw, present := change.Document.Frontmatter["conditional_cases"]
	if !present {
		return
	}
	records, ok := raw.([]any)
	if !ok {
		registry.problems = append(registry.problems, source.FileError("C07", change.Path,
			fmt.Errorf("conditional_cases must be a list of mappings")))
		return
	}
	for i, record := range records {
		obligation, err := parseConditionalCase(change, record)
		if err == nil && !conditionalTarget(change, obligation.ID, p) {
			err = fmt.Errorf("id %q must name an enforced Added, Modified or fixes target in this change", obligation.ID)
		}
		if err != nil {
			registry.problems = append(registry.problems, source.FileError("C07", change.Path,
				fmt.Errorf("conditional_cases entry %d: %w", i+1, err)))
			continue
		}
		registry.declarations = append(registry.declarations, conditionalDeclaration{obligation, change.Path})
	}
}

func parseConditionalCase(change model.Change, raw any) (model.ConditionalCase, error) {
	var obligation model.ConditionalCase
	record, ok := raw.(map[string]any)
	if !ok {
		return obligation, fmt.Errorf("must be a mapping with string keys")
	}
	obligation.Change = change.Slug
	obligation.Module = change.Module
	if strings.TrimSpace(change.Module) == "" {
		return obligation, fmt.Errorf("module must be a nonempty string")
	}
	type field struct {
		key   string
		value *string
	}
	fields := []field{
		{"id", &obligation.ID}, {"classname", &obligation.Classname}, {"name", &obligation.Name},
		{"requires", &obligation.Requires}, {"reason", &obligation.Reason},
	}
	for _, field := range fields {
		value, ok := record[field.key].(string)
		if !ok {
			return obligation, fmt.Errorf("%s must be a string", field.key)
		}
		if field.key != "classname" && strings.TrimSpace(value) == "" {
			return obligation, fmt.Errorf("%s must be nonempty", field.key)
		}
		*field.value = value
	}
	if len(record) != len(fields) {
		for _, key := range slices.Sorted(maps.Keys(record)) {
			if !slices.ContainsFunc(fields, func(field field) bool { return field.key == key }) {
				return obligation, fmt.Errorf("unknown field %q", key)
			}
		}
	}
	return obligation, nil
}

func conditionalTarget(change model.Change, id string, p *projection) bool {
	if p != nil {
		index := p.modules[change.Module]
		if !hasProjectedTarget(change, p.snapshot.Modules[index], p.items[index], id) {
			return false
		}
	}
	for _, edit := range slices.Concat(change.Added, change.Modified) {
		if edit.ID == id {
			return edit.Tag == ""
		}
	}
	fixes, _ := change.Document.Frontmatter["fixes"].([]any)
	if strings.HasPrefix(id, "new:") || !slices.Contains(fixes, any(id)) {
		return false
	}
	// The archive records the fixes target even if later changes alter or remove it.
	if p == nil {
		return true
	}
	return slices.ContainsFunc(p.items[p.modules[change.Module]], func(item contracts.Item) bool {
		return item.ID == id && item.Tag == ""
	})
}

func (registry *conditionalRegistry) validateLinks() {
	type caseIdentity struct{ module, classname, name string }
	seen := make(map[caseIdentity]conditionalDeclaration)
	edges := make(map[string][]conditionalDeclaration)
	for _, declaration := range registry.declarations {
		key := caseIdentity{declaration.Module, declaration.Classname, declaration.Name}
		if earlier, exists := seen[key]; exists {
			registry.problems = append(registry.problems, source.FileError("C07", declaration.path,
				fmt.Errorf("duplicate conditional_cases testcase in module %q with classname %q and name %q, already declared by %s",
					key.module, key.classname, key.name, earlier.path)))
		} else {
			seen[key] = declaration
		}
		if _, known := registry.applied[declaration.Requires]; !known {
			registry.problems = append(registry.problems, source.FileError("C07", declaration.path,
				fmt.Errorf("conditional_cases requires unknown change %q", declaration.Requires)))
			continue
		}
		edges[declaration.Change] = append(edges[declaration.Change], declaration)
	}

	visited := make(map[string]bool)
	active := make(map[string]int)
	var stack []string
	var visit func(string)
	visit = func(slug string) {
		if visited[slug] {
			return
		}
		visited[slug] = true
		active[slug] = len(stack)
		stack = append(stack, slug)
		for _, edge := range edges[slug] {
			if start, cyclic := active[edge.Requires]; cyclic {
				cycle := append(slices.Clone(stack[start:]), edge.Requires)
				registry.problems = append(registry.problems, source.FileError("C07", edge.path,
					fmt.Errorf("conditional_cases requires cycle: %s", strings.Join(cycle, " -> "))))
			} else {
				visit(edge.Requires)
			}
		}
		stack = stack[:len(stack)-1]
		delete(active, slug)
	}
	for _, declaration := range registry.declarations {
		visit(declaration.Change)
	}
}
