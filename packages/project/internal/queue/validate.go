package queue

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/lurkshark/fireweed/packages/contracts"
	"github.com/lurkshark/fireweed/packages/project/internal/decisiontext"
	"github.com/lurkshark/fireweed/packages/project/internal/fixture"
	"github.com/lurkshark/fireweed/packages/project/model"
)

type staticCheck struct {
	diagnostics []model.Diagnostic
	maxClauses  int
	maxWords    int
}

func Check(root string) []model.Diagnostic {
	check := staticCheck{}
	snapshot, err := fixture.LoadForCheck(root)
	if err != nil {
		check.report(err)
		return check.diagnostics
	}
	for _, module := range snapshot.Modules {
		check.zoneOverlap(path.Join(module.Dir, "SPEC.md"), module)
	}
	p, err := newProjection(snapshot)
	if err != nil {
		check.report(err)
		return check.diagnostics
	}
	limits := snapshot.Config["spec_limits"].(map[string]any)
	check.maxClauses = limits["max_clauses"].(int)
	check.maxWords = limits["max_words"].(int)
	for i, module := range snapshot.Modules {
		file := path.Join(module.Dir, "SPEC.md")
		for _, item := range p.items[i] {
			if !ownsID(module, item.ID) {
				check.error("C05", file, "foreign spec ID "+item.ID)
			}
			check.validateItem(file, item)
		}
		decisions, _ := contracts.Section(module.Document.Body, "Decisions")
		check.validateDecisionLinks(file, decisions, func(id string) bool {
			return ownsID(module, id) && containsItem(p.items[i], id)
		})
		if count := len(strings.Fields(decisions)); count > limits["max_decision_words"].(int) {
			check.warn("C19", file, fmt.Sprintf("module %s has %d words in Decisions (limit %d)", module.Name, count, limits["max_decision_words"]))
		}
	}
	check.outsideSpecs(snapshot)

	changes, err := workingQueue(snapshot)
	if err != nil {
		check.report(err)
		return check.diagnostics
	}
	conditional := loadConditionalRegistry(root, changes)
	for _, change := range changes {
		check.validateChange(p, change)
		index := p.modules[change.Module]
		previous := p.snapshot.Modules[index].Zones
		err := p.apply(change)
		module := p.snapshot.Modules[index]
		check.validateChangeTargets(change, module, p.items[index], err == nil)
		var resolvesDecisionLink func(string) bool
		if err == nil {
			resolvesDecisionLink = func(id string) bool {
				return hasProjectedTarget(change, module, p.items[index], id)
			}
		}
		decisions, _ := contracts.Section(change.Document.Body, "Decisions")
		check.validateDecisionLinks(change.Path, decisions, resolvesDecisionLink)
		if err != nil {
			// Base validation already reported each missing preceding item.
			if code, _, _ := contracts.ErrorCode(err); code != "C08" {
				check.report(err)
			}
			return check.diagnostics
		}
		conditional.add(change, p)
		// Only the changed module can introduce an overlap in this projection.
		if !slices.Equal(previous.Evals, module.Zones.Evals) || !slices.Equal(previous.Disposable, module.Zones.Disposable) {
			check.zoneOverlap(change.Path, module)
		}
	}
	conditional.validateLinks()
	for _, err := range conditional.problems {
		check.report(err)
	}
	check.repeatedSentences(p.items)
	return check.diagnostics
}

func (check *staticCheck) report(err error) {
	code, subject, _ := contracts.ErrorCode(err)
	check.error(code, subject, err.Error())
}

func (check *staticCheck) error(code, path, message string) {
	check.diagnostics = append(check.diagnostics, model.Diagnostic{Code: code, Path: path, Message: message})
}

func (check *staticCheck) warn(code, path, message string) {
	check.diagnostics = append(check.diagnostics, model.Diagnostic{Code: code, Path: path, Message: message, Warning: true})
}

var normative = regexp.MustCompile(`\b(?:MUST|SHOULD)\b`)
var handleReference = regexp.MustCompile(`new:[a-z0-9-]+`)

func ownsID(module model.Module, id string) bool {
	prefix, _, _ := strings.Cut(id, "-")
	return prefix == module.IDPrefix
}

func (check *staticCheck) validateTag(file string, item contracts.Item) {
	kind, reason, _ := strings.Cut(item.Tag, ":")
	if item.Tag != "" && item.Tag != "review" &&
		(kind != "quarantine" || strings.TrimSpace(reason) == "") {
		check.error("C06", file, "invalid review/quarantine tag on "+item.ID)
	}
}

func (check *staticCheck) validateItem(file string, item contracts.Item) {
	check.validateTag(file, item)
	clauses := len(normative.FindAllStringIndex(item.Body, -1))
	if clauses == 0 {
		check.error("C04", file, "non-normative spec body for "+item.ID)
	}
	words := len(strings.Fields(item.Body))
	if clauses > check.maxClauses || words > check.maxWords {
		check.warn("C17", file, fmt.Sprintf("%s has %d normative keywords and %d words (limits %d and %d)",
			item.ID, clauses, words, check.maxClauses, check.maxWords))
	}
}

func (check *staticCheck) validateChange(p *projection, change model.Change) {
	motivation, _ := contracts.Section(change.Document.Body, "Motivation")
	if strings.TrimSpace(motivation) == "" {
		check.error("C07", change.Path, "missing Motivation")
	}
	check.validateRemovedContent(change)
	index := p.modules[change.Module]
	module := p.snapshot.Modules[index]
	seen := make(map[string]bool)
	handles := make(map[string]bool)
	for _, item := range change.Added {
		if strings.HasPrefix(item.ID, "new:") {
			handles[item.ID] = true
		}
	}
	for _, edits := range []struct {
		items   []contracts.Item
		added   bool
		removed bool
	}{
		{items: change.Added, added: true}, {items: change.Modified}, {items: change.Removed, removed: true},
	} {
		for _, item := range edits.items {
			if seen[item.ID] {
				check.error("C05", change.Path, "duplicate edit identity "+item.ID)
			}
			seen[item.ID] = true
			if !ownsID(module, item.ID) && !(edits.added && handles[item.ID]) {
				check.error("C05", change.Path, "foreign module ID "+item.ID)
			}
			if edits.removed {
				check.validateTag(change.Path, item)
			} else {
				check.validateItem(change.Path, item)
			}
		}
	}
	text, err := contracts.RenderDocument(change.Document)
	if err != nil {
		check.error("C03", change.Path, err.Error())
		return
	}
	for _, handle := range handleReference.FindAllString(text, -1) {
		if !handles[handle] {
			check.error("C09", change.Path, "reference to undeclared handle "+handle)
			handles[handle] = true
		}
	}
	check.validateBases(change, assignedItems(p.items[index]))
}

func (check *staticCheck) validateChangeTargets(change model.Change, module model.Module, projected []contracts.Item, projectionOK bool) {
	fields := change.Document.Frontmatter
	_, hasFixes := fields["fixes"]
	for _, field := range []string{"fixes", "eval_fix", "already_satisfied"} {
		raw, present := fields[field]
		if !present {
			continue
		}
		var problems []string
		if field == "eval_fix" && (hasFixes || len(change.Added)+len(change.Modified)+len(change.Removed) > 0) {
			problems = append(problems, "eval_fix cannot be combined with fixes or spec edits")
		}
		values, ok := raw.([]any)
		if !ok {
			problems = append(problems, field+" must be a list of nonempty strings")
		}
		for i, value := range values {
			id, ok := value.(string)
			switch {
			case !ok || strings.TrimSpace(id) == "":
				problems = append(problems, fmt.Sprintf("entry %d in %s must be a nonempty string", i+1, field))
			case field == "already_satisfied":
				if !containsItem(change.Added, id) && !containsItem(change.Modified, id) {
					problems = append(problems, fmt.Sprintf("already_satisfied target %q must name an Added or Modified item in this change", id))
				}
			case projectionOK && !hasProjectedTarget(change, module, projected, id):
				problems = append(problems, fmt.Sprintf("%s target %q is absent from the projected Specs of module %q", field, id, module.Name))
			}
		}
		if len(problems) > 0 {
			check.error("C07", change.Path, strings.Join(problems, ". "))
		}
	}
}

func hasProjectedTarget(change model.Change, module model.Module, projected []contracts.Item, id string) bool {
	if strings.HasPrefix(id, "new:") {
		// Projected handles from earlier changes are local to those changes.
		return containsItem(change.Added, id)
	}
	return ownsID(module, id) && containsItem(projected, id)
}

func containsItem(items []contracts.Item, id string) bool {
	return slices.ContainsFunc(items, func(item contracts.Item) bool { return item.ID == id })
}

func (check *staticCheck) validateDecisionLinks(file, section string, resolves func(string) bool) {
	for _, raw := range decisiontext.Entries(section) {
		entry, err := decisiontext.Parse(raw)
		if err != nil {
			check.error("C07", file, fmt.Sprintf("%s Decisions: %v", file, err))
			continue
		}
		for _, id := range entry.IDs {
			if resolves != nil && !resolves(id) {
				check.error("C07", file, fmt.Sprintf("%s Decisions reference %q is absent from the module's Specs", file, id))
			}
		}
	}
}

func (check *staticCheck) validateRemovedContent(change model.Change) {
	section, _ := contracts.Section(change.Document.Body, "Removed")
	// The item parser validates headings but drops text before the first one.
	for _, line := range strings.Split(section, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		if !strings.HasPrefix(line, "### ") {
			check.error("C07", change.Path, "Removed has text before any item heading. Move it to Motivation or Notes.")
		}
		break
	}
	for _, item := range change.Removed {
		if strings.TrimSpace(item.Body) != "" {
			check.error("C07", change.Path, fmt.Sprintf("Removed item %s has body text. Move it to Motivation or Notes.", item.ID))
		}
	}
}

func (check *staticCheck) validateBases(change model.Change, previous map[string]contracts.Item) {
	mapping, err := bases(change)
	if err != nil {
		check.report(err)
	}
	for _, edit := range baseEdits(change) {
		item, exists := previous[edit.ID]
		if !exists {
			check.report(missingSpec(change, edit.ID))
			continue
		}
		if err != nil {
			continue
		}
		value := mapping[edit.ID]
		switch {
		case value == nil || value == "":
			check.error("C08", change.Path, "missing base for "+edit.ID)
		case recordedHash(value) != contracts.SpecHash(item):
			check.error("C08", change.Path, "stale base for "+edit.ID)
		}
	}
}
