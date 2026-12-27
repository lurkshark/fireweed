package evals_test

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/lurkshark/fireweed/packages/project"
)

const (
	decisionSpecPath      = "packages/alpha/SPEC.md"
	decisionArchiveDir    = "changes/archive/"
	sharedDecisionArchive = decisionArchiveDir + "0001-shared-routing.md"
	firstDecisionArchive  = decisionArchiveDir + "0002-first-route.md"
	secondDecisionArchive = decisionArchiveDir + "0003-second-route.md"
	legacyDecisionArchive = decisionArchiveDir + "0004-legacy-order.md"
	oldDecisionArchive    = decisionArchiveDir + "0005-old-separator.md"
	retirementArchive     = decisionArchiveDir + "0006-retire-routes.md"

	sharedDecision    = "Resolve the name before calling either route."
	repeatedDecision  = "Use stable route names."
	legacyDecision    = "Keep older records in insertion order."
	unattributedText  = "Keep the original spelling in the display.\nUse it in the export as well."
	oldDecision       = "Use a tab separator."
	foreignDecision   = "Choose beta's own destination."
	decisionFillCount = 320
)

const sharedDecisionProvenance = "- evals 2026-01-01T09:00:00Z agent=fixture tests=2\n" +
	"- impl 2026-01-02T09:00:00Z agent=fixture\n"

func pendingDecisionChange(t *testing.T, root, filename, added, removed, decisions string) {
	t.Helper()
	queued(t, root, filename, "", "Update the way routes are recorded.\n", added, "", removed)
	file := "changes/" + filename
	put(t, root, file, strings.Replace(string(staleRead(t, root, file)), "## Decisions\n", "## Decisions\n\n"+decisions+"\n", 1))
}

func decisionIndexFixture(t *testing.T) string {
	t.Helper()
	root := fixture(t)
	var inline strings.Builder
	inline.WriteString("\n## Decisions\n\n- shared-routing: @spec(ALP-001,ALP-002) " + sharedDecision + "\n")
	inline.WriteString("- second-route: @spec(ALP-001) " + repeatedDecision + "\n\n")
	inline.WriteString("[0004-legacy-order] " + legacyDecision + "\n\n" + unattributedText + "\n\n")
	for i := range decisionFillCount {
		fmt.Fprintf(&inline, "- @spec(ALP-003) Record batch %d with its input name, selected destination, current region, local queue name, retry budget, last successful destination, and the final response from the service.\n", i+1)
	}
	put(t, root, decisionSpecPath, alphaSpecHeader+`### ALP-001
Alpha MUST resolve the primary route.

### ALP-002
Alpha MUST resolve fallback names.

### ALP-003
Alpha MUST record batch metadata.

### ALP-005
Alpha MUST report queued jobs.
`+inline.String())
	put(t, root, "packages/beta/SPEC.md", betaSpecHeader+"### BET-001\nBeta MUST choose a destination.\n\n## Decisions\n\n"+
		"- beta-routing: @spec(BET-001) "+foreignDecision+"\n")

	// These documents model the change archives and current SPEC.md after Done.
	// Both route changes used the same choice text and spec ID. The archived
	// removal quotes only the entry with the first change's attribution.
	historyArchive(t, root, sharedDecisionArchive, "alpha", "Give both routes a common lookup.\n", "", "", "",
		"@spec(ALP-001,ALP-002) "+sharedDecision+"\n", "", sharedDecisionProvenance)
	historyArchive(t, root, firstDecisionArchive, "alpha", "Choose names for primary routes.\n",
		"### ALP-001\nAlpha MUST resolve the primary route.\n", "", "",
		"- @spec(ALP-001) "+repeatedDecision+"\n", "", "- impl 2026-01-03T09:00:00Z agent=first\n")
	historyArchive(t, root, secondDecisionArchive, "alpha", "Choose names for alternate routes.\n", "", "", "",
		"@spec(ALP-001) "+repeatedDecision+"\n", "", "- impl 2026-01-04T09:00:00Z agent=second\n")
	historyArchive(t, root, legacyDecisionArchive, "alpha", "Preserve the old order.\n", "",
		"### ALP-003\nAlpha MUST record batch metadata.\n", "", legacyDecision+"\n", "", "- impl 2026-01-05T09:00:00Z agent=legacy\n")
	historyArchive(t, root, oldDecisionArchive, "alpha", "Choose a separator.\n",
		"### ALP-004\nAlpha MUST separate route fields.\n", "", "",
		"@spec(ALP-004) "+oldDecision+"\n", "", "- impl 2026-01-06T09:00:00Z agent=old\n")
	historyArchive(t, root, retirementArchive, "alpha", "Retire the original route policy and separator.\n", "", "", "### ALP-004\n", "",
		"> \"first-route: @spec(ALP-001) "+repeatedDecision+"\"\n\n> \"old-separator: @spec(ALP-004) "+oldDecision+"\"\n",
		"- impl 2026-01-07T09:00:00Z agent=retiring\n")
	historyArchive(t, root, decisionArchiveDir+"0007-beta-routing.md", "beta", "Route beta separately.\n", "", "", "",
		"@spec(BET-001) "+foreignDecision+"\n", "", "")
	pendingDecisionChange(t, root, "0008-pending-route.md", "", "", "@spec(ALP-001) A proposed route choice.\n")
	return root
}

func decisionsFor(t *testing.T, root, module, id, origin string) []project.DecisionEntry {
	t.Helper()
	got, err := project.Decisions(root, module, id, origin)
	if err != nil {
		t.Fatalf("Decisions(%q, %q, %q): %v", module, id, origin, err)
	}
	return got
}

func requireDecision(t *testing.T, entries []project.DecisionEntry, text, origin string) project.DecisionEntry {
	t.Helper()
	var match project.DecisionEntry
	count := 0
	for _, entry := range entries {
		if strings.TrimSpace(entry.Text) == text && entry.Origin == origin {
			match = entry
			count++
		}
	}
	if count != 1 {
		t.Fatalf("found %d entries for %q from %q among %d entries; want one", count, text, origin, len(entries))
	}
	return match
}

func Test_PRJ_100_DecisionsSelectModuleIDAndOrigin(t *testing.T) {
	root := decisionIndexFixture(t)
	all := decisionsFor(t, root, "alpha", "", "")
	if len(all) != decisionFillCount+6 {
		t.Errorf("module query returned %d decisions; want %d", len(all), decisionFillCount+6)
	}
	beta := decisionsFor(t, root, "beta", "", "")
	if len(beta) != 1 {
		t.Errorf("beta query returned %d decisions; want one", len(beta))
	}
	requireDecision(t, beta, foreignDecision, "beta-routing")

	for _, tc := range []struct {
		id    string
		count int
	}{{"ALP-001", 5}, {"ALP-002", 3}, {"ALP-005", 2}} {
		t.Run(tc.id, func(t *testing.T) {
			entries := decisionsFor(t, root, "alpha", tc.id, "")
			if len(entries) != tc.count {
				t.Errorf("ID query returned %d decisions; want %d", len(entries), tc.count)
			}
			for _, entry := range entries {
				if entry.Scope == project.DecisionScoped && !slices.Contains(entry.IDs, tc.id) {
					t.Errorf("ID query included unrelated scoped choice %+v", entry)
				}
			}
			if tc.id != "ALP-005" {
				entry := requireDecision(t, entries, sharedDecision, "shared-routing")
				if entry.Scope != project.DecisionScoped || len(entry.IDs) != 2 ||
					!slices.Contains(entry.IDs, "ALP-001") || !slices.Contains(entry.IDs, "ALP-002") {
					t.Errorf("shared choice scope and IDs = (%q, %v); want both linked IDs", entry.Scope, entry.IDs)
				}
			}
			if tc.id == "ALP-001" {
				for _, origin := range []string{"first-route", "second-route"} {
					entry := requireDecision(t, entries, repeatedDecision, origin)
					if entry.Scope != project.DecisionScoped || !slices.Equal(entry.IDs, []string{"ALP-001"}) {
						t.Errorf("choice from %q has wrong scope or IDs: %+v", origin, entry)
					}
				}
			}
			for _, legacy := range []project.DecisionEntry{
				requireDecision(t, entries, legacyDecision, "legacy-order"),
				requireDecision(t, entries, unattributedText, ""),
			} {
				if legacy.Scope != project.DecisionUnscoped || len(legacy.IDs) != 0 {
					t.Errorf("legacy choice acquired inferred scope or IDs: %+v", legacy)
				}
			}
		})
	}

	origin := decisionsFor(t, root, "alpha", "", "shared-routing")
	if len(origin) != 1 {
		t.Errorf("origin query returned %d decisions; want one from the change with only Decisions", len(origin))
	}
	requireDecision(t, origin, sharedDecision, "shared-routing")
}

func Test_PRJ_100_DecisionsRejectUnknownSelectors(t *testing.T) {
	root := decisionIndexFixture(t)
	for _, tc := range []struct{ module, id, origin, rejected string }{
		{"missing-module", "", "", "missing-module"},
		{"alpha", "ALP-999", "", "ALP-999"},
		{"alpha", "BET-001", "", "BET-001"},
		{"alpha", "", "missing-origin", "missing-origin"},
		{"alpha", "", "beta-routing", "beta-routing"},
	} {
		t.Run(tc.rejected, func(t *testing.T) {
			_, err := project.Decisions(root, tc.module, tc.id, tc.origin)
			requirePathError(t, err, "U02", tc.rejected)
		})
	}
}

func Test_PRJ_101_DecisionsKeepOriginAndRetirementSeparate(t *testing.T) {
	root := decisionIndexFixture(t)
	for _, path := range []string{sharedDecisionArchive, firstDecisionArchive, secondDecisionArchive, legacyDecisionArchive, oldDecisionArchive, retirementArchive} {
		before := staleRead(t, root, path)
		t.Cleanup(func() {
			if after := staleRead(t, root, path); !bytes.Equal(after, before) {
				t.Errorf("lookup changed archived bytes at %s", path)
			}
		})
	}
	// SpecHistory still selects by spec edits and returns the original section.
	history, err := project.SpecHistory(root, "alpha", "ALP-001")
	if err != nil || len(history) != 1 || history[0].Path != firstDecisionArchive ||
		strings.TrimSpace(history[0].Decisions) != "- @spec(ALP-001) "+repeatedDecision {
		t.Errorf("SpecHistory(ALP-001) = %+v, %v; want the original decision section from %s", history, err, firstDecisionArchive)
	}

	entries := decisionsFor(t, root, "alpha", "ALP-001", "")
	for _, want := range []struct {
		text, origin, path, provenance string
		retained                       bool
	}{
		{sharedDecision, "shared-routing", sharedDecisionArchive, sharedDecisionProvenance, true},
		{repeatedDecision, "first-route", firstDecisionArchive, "- impl 2026-01-03T09:00:00Z agent=first", false},
		{repeatedDecision, "second-route", secondDecisionArchive, "- impl 2026-01-04T09:00:00Z agent=second", true},
		{legacyDecision, "legacy-order", legacyDecisionArchive, "- impl 2026-01-05T09:00:00Z agent=legacy", true},
		{unattributedText, "", "", "", true},
	} {
		entry := requireDecision(t, entries, want.text, want.origin)
		if entry.Retained != want.retained || entry.Path != want.path || strings.TrimSpace(entry.Provenance) != strings.TrimSpace(want.provenance) {
			t.Errorf("choice from %q has wrong retained state or originating archive metadata: %+v", want.origin, entry)
		}
		if want.retained {
			if entry.RemovedBy != "" || entry.RemovedPath != "" {
				t.Errorf("retained choice from %q has retirement attribution: %+v", want.origin, entry)
			}
		} else if entry.RemovedBy != "retire-routes" || entry.RemovedPath != retirementArchive {
			t.Errorf("superseded choice from %q has wrong retirement attribution: %+v", want.origin, entry)
		}
	}
	historical := decisionsFor(t, root, "alpha", "ALP-004", "")
	old := requireDecision(t, historical, oldDecision, "old-separator")
	if old.Retained || old.Scope != project.DecisionScoped || !slices.Equal(old.IDs, []string{"ALP-004"}) ||
		old.Path != oldDecisionArchive || old.RemovedBy != "retire-routes" || old.RemovedPath != retirementArchive {
		t.Errorf("decision linked to a removed requirement has wrong history: %+v", old)
	}

}

func requireDecisionC07(t *testing.T, root, path, reference string) {
	t.Helper()
	diagnostics := project.Check(root)
	for _, d := range diagnostics {
		if !d.Warning && d.Code == "C07" && d.Path == path && strings.Contains(d.Message, reference) {
			return
		}
	}
	t.Errorf("Check diagnostics = %+v; want a non-warning C07 at %q naming %q", diagnostics, path, reference)
}

func Test_PRJ_102_CheckRejectsInvalidDecisionMarkersAndReferences(t *testing.T) {
	for _, tc := range []struct{ name, marker, reference string }{
		{"unclosed_marker", "@spec(ALP-001", "ALP-001"},
		{"empty_reference", "@spec()", "@spec"},
		{"trailing_comma", "@spec(ALP-001,)", "ALP-001"},
		{"invalid_reference_syntax", "@spec(ALP-001/alias)", "ALP-001/alias"},
		{"unknown_reference", "@spec(ALP-001,ALP-999)", "ALP-999"},
		{"foreign_reference", "@spec(BET-001)", "BET-001"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := changeTargetFixture(t)
			put(t, root, decisionSpecPath, alphaSpecHeader+"### ALP-001\n"+changeTargetBody+
				"\n## Decisions\n\n- existing-choice: "+tc.marker+" Use the named route.\n")
			requireDecisionC07(t, root, decisionSpecPath, tc.reference)

			pendingRoot := changeTargetFixture(t)
			const file = "0001-invalid-decision.md"
			pendingDecisionChange(t, pendingRoot, file, "", "", "- "+tc.marker+" Use the named route.\n")
			requireDecisionC07(t, pendingRoot, "changes/"+file, tc.reference)
		})
	}
}

func Test_PRJ_102_CheckResolvesDecisionLinksThroughTheDeclaringChange(t *testing.T) {
	t.Run("visible_requirements", func(t *testing.T) {
		root := changeTargetFixture(t)
		put(t, root, decisionSpecPath, alphaSpecHeader+"### ALP-001\n"+changeTargetBody+
			"\n## Decisions\n\n[0001-legacy-choice] @spec(ALP-001) Preserve the primary name.\n")
		pendingDecisionChange(t, root, "0002-earlier.md", "### ALP-002\nAlpha MUST store fallback routes.\n", "", "")
		pendingDecisionChange(t, root, "0003-declaring.md", "### new:route\nAlpha MUST resolve a route alias.\n", "",
			"@spec(ALP-001,ALP-002,new:route) Use the original name for display.\n")
		for _, d := range project.Check(root) {
			if !d.Warning {
				t.Errorf("Check rejected projected decision links: %+v", d)
			}
		}
	})
	t.Run("handle_from_earlier_change", func(t *testing.T) {
		root := changeTargetFixture(t)
		pendingDecisionChange(t, root, "0001-earlier.md", "### new:route\nAlpha MUST resolve a route alias.\n", "", "")
		const file = "0002-other.md"
		pendingDecisionChange(t, root, file, "", "", "@spec(new:route) Reuse a route alias.\n")
		requireDecisionC07(t, root, "changes/"+file, "new:route")
	})
	t.Run("requirement_from_later_change", func(t *testing.T) {
		root := changeTargetFixture(t)
		const file = "0001-first.md"
		pendingDecisionChange(t, root, file, "", "", "@spec(ALP-002) Reuse the later destination.\n")
		pendingDecisionChange(t, root, "0002-later.md", "### ALP-002\nAlpha MUST store a later destination.\n", "", "")
		requireDecisionC07(t, root, "changes/"+file, "ALP-002")
	})
	t.Run("requirement_removed_in_the_same_change", func(t *testing.T) {
		root := changeTargetFixture(t)
		const file = "0001-retire.md"
		pendingDecisionChange(t, root, file, "", "### ALP-001\n", "@spec(ALP-001) Retain the old destination.\n")
		if err := project.Stamp(root, "retire"); err != nil {
			t.Fatal(err)
		}
		requireDecisionC07(t, root, "changes/"+file, "ALP-001")
	})
}

func Test_PRJ_102_CheckAllowsHistoricalDecisionLinksAfterRequirementRemoval(t *testing.T) {
	root := decisionIndexFixture(t)
	requireNamedWarnings(t, specLimitWarnings(t, root, "C19"), "alpha")
}
