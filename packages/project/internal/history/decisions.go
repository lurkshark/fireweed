package history

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/lurkshark/fireweed/packages/contracts"
	"github.com/lurkshark/fireweed/packages/project/internal/decisiontext"
	"github.com/lurkshark/fireweed/packages/project/internal/source"
	"github.com/lurkshark/fireweed/packages/project/model"
)

type decisionArchive struct {
	slug, path string
	document   contracts.Document
}

type decisionKey struct {
	origin, text, ids string
}

type decisionIndex struct {
	entries   []model.DecisionEntry
	positions map[decisionKey]int
}

func Decisions(root, module, id, origin string) ([]model.DecisionEntry, error) {
	selected, err := historyModule(root, module)
	if err != nil {
		return nil, err
	}
	archives, err := decisionArchives(root, module)
	if err != nil {
		return nil, err
	}
	index := decisionIndex{positions: make(map[decisionKey]int)}
	current, _ := contracts.Section(selected.Document.Body, "Decisions")
	for _, raw := range decisiontext.Entries(current) {
		entry, _ := decisiontext.Parse(raw)
		entry.Retained = true
		index.add(entry)
	}
	origins := make(map[string]decisionArchive, len(archives))
	for _, archive := range archives {
		origins[archive.slug] = archive
		added, _ := contracts.Section(archive.document.Body, "Decisions")
		for _, raw := range decisiontext.Entries(added) {
			entry, _ := decisiontext.Parse(raw)
			if entry.Origin == "" {
				entry.Origin = archive.slug
			}
			index.add(entry)
		}
	}
	for _, archive := range archives {
		removed, _ := contracts.Section(archive.document.Body, "Removed decisions")
		for _, raw := range decisiontext.Entries(removed) {
			index.retire(raw, archive)
		}
	}

	_, knownOrigin := origins[origin]
	knownID := id == ""
	entries := make([]model.DecisionEntry, 0)
	for _, entry := range index.entries {
		linked := slices.Contains(entry.IDs, id)
		knownID = knownID || linked
		knownOrigin = knownOrigin || entry.Origin == origin
		if (origin != "" && entry.Origin != origin) || (id != "" && entry.Scope == model.DecisionScoped && !linked) {
			continue
		}
		if archive, ok := origins[entry.Origin]; ok {
			entry.Path = archive.path
			entry.Provenance, _ = contracts.Section(archive.document.Body, "Provenance")
		}
		entries = append(entries, entry)
	}
	if !knownID {
		knownID, err = knownDecisionSpec(selected, archives, id)
		if err != nil {
			return nil, err
		}
		if !knownID {
			return nil, source.Failure("U02", id, fmt.Errorf("unknown spec %q in module %q", id, module))
		}
	}
	if origin != "" && !knownOrigin {
		return nil, source.Failure("U02", origin, fmt.Errorf("unknown decision origin %q in module %q", origin, module))
	}
	return entries, nil
}

func decisionArchives(root, module string) ([]decisionArchive, error) {
	files, err := source.Files(root, archiveDir)
	if err != nil {
		return nil, err
	}
	var archives []decisionArchive
	for _, name := range files {
		_, slug, ok := source.ChangeName(name)
		if !ok {
			continue
		}
		file := path.Join(archiveDir, name)
		doc, err := readArchiveDocument(root, file)
		if err != nil {
			return nil, err
		}
		if doc.Frontmatter["module"] == module {
			archives = append(archives, decisionArchive{slug: slug, path: file, document: doc})
		}
	}
	return archives, nil
}

func knownDecisionSpec(module model.Module, archives []decisionArchive, id string) (bool, error) {
	current, err := source.Items(module.Document, "Specs")
	if err != nil {
		return false, source.DocumentError(path.Join(module.Dir, "SPEC.md"), err)
	}
	matches := func(item contracts.Item) bool { return item.ID == id }
	if slices.ContainsFunc(current, matches) {
		return true, nil
	}
	for _, archive := range archives {
		for _, section := range []string{"Added", "Modified", "Removed"} {
			items, err := source.Items(archive.document, section)
			if err != nil {
				return false, source.FileError("C03", archive.path, err)
			}
			if slices.ContainsFunc(items, matches) {
				return true, nil
			}
		}
	}
	return false, nil
}

func keyFor(entry model.DecisionEntry) decisionKey {
	// Applying a change trims each line of a choice. Use the same comparison
	// while keeping the original text and link order in the returned entry.
	lines := strings.Split(entry.Text, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimSpace(line)
	}
	ids := slices.Clone(entry.IDs)
	slices.Sort(ids)
	return decisionKey{entry.Origin, strings.Join(lines, "\n"), strings.Join(ids, ",")}
}

func (index *decisionIndex) add(entry model.DecisionEntry) int {
	key := keyFor(entry)
	if position, exists := index.positions[key]; exists {
		return position
	}
	position := len(index.entries)
	index.positions[key] = position
	index.entries = append(index.entries, entry)
	return position
}

func (index *decisionIndex) retire(raw string, archive decisionArchive) {
	// Removed decisions may quote the inline entry as a blockquote or list item.
	lines := strings.Split(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(raw), "- ")), "\n")
	for i, line := range lines {
		lines[i] = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), ">"))
	}
	quote, _ := decisiontext.Parse(strings.Trim(strings.Join(lines, "\n"), `"`))
	if quote.Text == "" {
		return
	}
	key := keyFor(quote)
	position, found := index.positions[key]
	if !found && key.origin == "" {
		position, found = index.unattributedRemoval(key)
	}
	if !found {
		position = index.add(quote)
	}
	entry := &index.entries[position]
	if !entry.Retained && entry.RemovedBy == "" {
		entry.RemovedBy = archive.slug
		entry.RemovedPath = archive.path
	}
}

func (index *decisionIndex) unattributedRemoval(quote decisionKey) (int, bool) {
	match := -1
	for key, position := range index.positions {
		if key.text != quote.text || key.ids != quote.ids || index.entries[position].Retained {
			continue
		}
		if match >= 0 {
			return 0, false // The quote alone cannot identify which origin retired.
		}
		match = position
	}
	return match, match >= 0
}
