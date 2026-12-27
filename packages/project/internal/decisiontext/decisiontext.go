// Package decisiontext reads inline choices using the paragraph and list entry
// boundaries used when applying Decisions.
package decisiontext

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"

	"github.com/lurkshark/fireweed/packages/project/model"
)

func Entries(section string) []string {
	var entries []string
	var lines []string
	flush := func() {
		if len(lines) != 0 {
			entries = append(entries, strings.Join(lines, "\n"))
			lines = lines[:0]
		}
	}
	for _, line := range strings.Split(section, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "- ") {
			flush()
		}
		if trimmed != "" {
			lines = append(lines, strings.TrimSuffix(line, "\r"))
		}
	}
	flush()
	return entries
}

var (
	legacyAttribution = regexp.MustCompile(`^\[[0-9]{4,}-([a-z0-9-]+)\][ \t]+`)
	slugAttribution   = regexp.MustCompile(`^([a-z0-9-]+):[ \t]+`)
	markerStart       = regexp.MustCompile(`^@spec\b`)
	reference         = regexp.MustCompile(`^(?:[A-Z0-9]+-[0-9]+|new:[a-z0-9-]+)$`)
)

// Parse extracts leading metadata. If a marker is malformed, its original
// text remains available to callers that read legacy archives.
func Parse(raw string) (model.DecisionEntry, error) {
	text := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(raw), "- "))
	entry := model.DecisionEntry{Text: text, Scope: model.DecisionUnscoped}
	attribution := legacyAttribution.FindStringSubmatch(text)
	if attribution == nil {
		attribution = slugAttribution.FindStringSubmatch(text)
	}
	if attribution != nil {
		entry.Origin = attribution[1]
		text = strings.TrimSpace(text[len(attribution[0]):])
		entry.Text = text
	}
	if !markerStart.MatchString(text) {
		return entry, nil
	}
	line, _, _ := strings.Cut(text, "\n")
	start, opened := strings.CutPrefix(line, "@spec(")
	links, suffix, closed := strings.Cut(start, ")")
	if !opened || !closed || (suffix != "" && strings.TrimLeftFunc(suffix, unicode.IsSpace) == suffix) {
		return entry, fmt.Errorf("malformed @spec marker in %q", line)
	}
	choice := strings.TrimSpace(text[len("@spec(")+len(links)+1:])
	if choice == "" || markerStart.MatchString(choice) {
		return entry, fmt.Errorf("expected decision text after @spec(%s)", links)
	}
	var ids []string
	seen := make(map[string]bool)
	for _, id := range strings.Split(links, ",") {
		id = strings.TrimSpace(id)
		if !reference.MatchString(id) {
			return entry, fmt.Errorf("invalid reference %q in @spec(%s)", id, links)
		}
		if !seen[id] {
			ids = append(ids, id)
			seen[id] = true
		}
	}
	entry.Text = choice
	entry.IDs = ids
	entry.Scope = model.DecisionScoped
	return entry, nil
}
