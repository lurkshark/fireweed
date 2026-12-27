package evals_test

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lurkshark/fireweed/packages/contracts"
	"github.com/lurkshark/fireweed/packages/project"
)

const conditionalCaseFields = `  - id: new:lookup
    classname: ""
    name: TestLookup
    requires: glossary
    reason: Lookup requires the glossary command.
`

const conditionalLookup = "### new:lookup\nLookup MUST resolve a term.\n"
const conditionalGlossary = "0004-glossary.md"

func conditionalFixture(t *testing.T) string {
	t.Helper()
	root := fixture(t)
	put(t, root, "packages/alpha/SPEC.md", alphaSpecHeader+
		"### ALP-001\nAlpha MUST store terms.\n\n### ALP-002\nAlpha MUST list terms.\n")
	put(t, root, "packages/beta/SPEC.md", strings.Replace(betaSpecHeader, "[alpha]", "[]", 1)+
		"### BET-001\nBeta MUST open the glossary.\n")
	return root
}

func conditionalChange(t *testing.T, root, filename, module, front, added, modified, removed string) {
	t.Helper()
	put(t, root, "changes/"+filename, "---\nmodule: "+module+"\n"+front+"---\n\n"+
		"## Motivation\n\nVerify user-facing glossary behavior.\n\n"+
		"## Added\n\n"+added+"\n## Modified\n\n"+modified+"\n## Removed\n\n"+removed+"\n## Decisions\n")
}

func conditionalRecord(id, classname, name, requires, reason string) string {
	return fmt.Sprintf("  - {id: %q, classname: %q, name: %q, requires: %q, reason: %q}\n", id, classname, name, requires, reason)
}

func requireValidConditionalProject(t *testing.T, root string) {
	t.Helper()
	for _, d := range project.Check(root) {
		if !d.Warning {
			t.Errorf("Check rejected a valid conditional case fixture: %#v", d)
		}
	}
}

func requireConditionalC07(t *testing.T, root, declaringSlug string, fields ...string) {
	t.Helper()
	diagnostics := project.Check(root)
	for _, d := range diagnostics {
		if d.Warning || d.Code != "C07" || !strings.Contains(d.Path+" "+d.Message, declaringSlug) {
			continue
		}
		if !slices.ContainsFunc(fields, func(field string) bool { return !strings.Contains(d.Message, field) }) {
			return
		}
	}
	t.Errorf("Check diagnostics = %#v, want a non-warning C07 for %q naming %q", diagnostics, declaringSlug, fields)
}

func Test_PRJ_093_CheckAcceptsEnforcedChangeTargets(t *testing.T) {
	root := conditionalFixture(t)
	conditionalChange(t, root, "0001-lookup.md", "alpha", "fixes: [ALP-002]\nconditional_cases:\n"+
		conditionalCaseFields+
		conditionalRecord("ALP-001", "qa.Glossary", "TestLookup", "glossary", "The new command exposes storage.")+
		conditionalRecord("ALP-002", "qa.Glossary", "TestList", "glossary", "The new command exposes listing."),
		conditionalLookup, "### ALP-001\nAlpha MUST store normalized terms.\n", "")
	// The same JUnit identity is allowed in a different module.
	conditionalChange(t, root, "0002-beta-fix.md", "beta", "fixes: [BET-001]\nconditional_cases:\n"+
		conditionalRecord("BET-001", "qa.Glossary", "TestList", "glossary", "Beta needs the glossary data."), "", "", "")
	conditionalChange(t, root, conditionalGlossary, "beta", "", "", "", "")
	if err := project.Stamp(root, "lookup"); err != nil {
		t.Fatal(err)
	}
	requireValidConditionalProject(t, root)
}

func Test_PRJ_093_CheckRejectsMalformedConditionalRecords(t *testing.T) {
	for _, tc := range []struct{ name, declarations, field string }{
		{"mapping_instead_of_list", "conditional_cases: {}\n", "conditional_cases"},
		{"scalar_list_member", "conditional_cases: [lookup]\n", "conditional_cases"},
		{"missing_classname", strings.Replace(conditionalCaseFields, "    classname: \"\"\n", "", 1), "classname"},
		{"nonstring_classname", strings.Replace(conditionalCaseFields, `classname: ""`, "classname: false", 1), "classname"},
		{"missing_name", strings.Replace(conditionalCaseFields, "    name: TestLookup\n", "", 1), "name"},
		{"missing_requires", strings.Replace(conditionalCaseFields, "    requires: glossary\n", "", 1), "requires"},
		{"missing_reason", strings.Replace(conditionalCaseFields, "    reason: Lookup requires the glossary command.\n", "", 1), "reason"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := conditionalFixture(t)
			front := tc.declarations
			if !strings.HasPrefix(front, "conditional_cases:") {
				front = "conditional_cases:\n" + front
			}
			conditionalChange(t, root, "0001-lookup.md", "alpha", front, conditionalLookup, "", "")
			conditionalChange(t, root, conditionalGlossary, "beta", "", "", "", "")
			requireConditionalC07(t, root, "lookup", tc.field)
		})
	}
}

func Test_PRJ_093_CheckRejectsCasesOutsideEnforcedChangeTargets(t *testing.T) {
	for _, tc := range []struct{ name, id, added, front string }{
		{"current_but_not_targeted", "ALP-001", conditionalLookup, ""},
		{"another_changes_handle", "new:other", conditionalLookup, ""},
		{"review_addition", "new:lookup", strings.Replace(conditionalLookup, "new:lookup", "new:lookup [review]", 1), ""},
		{"quarantined_fix", "ALP-002", conditionalLookup, "fixes: [ALP-002]\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := conditionalFixture(t)
			if tc.name == "quarantined_fix" {
				put(t, root, "packages/alpha/SPEC.md", alphaSpecHeader+"### ALP-002 [quarantine: flaky fixture]\nAlpha MUST list terms.\n")
			}
			conditionalChange(t, root, "0001-other.md", "alpha", "", "### new:other\nAlpha MUST sort terms.\n", "", "")
			conditionalChange(t, root, "0002-lookup.md", "alpha", tc.front+"conditional_cases:\n"+
				conditionalRecord(tc.id, "qa.Glossary", "TestLookup", "glossary", "The command supplies glossary data."), tc.added, "", "")
			conditionalChange(t, root, conditionalGlossary, "beta", "", "", "", "")
			requireConditionalC07(t, root, "lookup", "id", tc.id)
		})
	}
}

func Test_PRJ_093_CheckRejectsDuplicateModuleAndCaseIdentity(t *testing.T) {
	root := conditionalFixture(t)
	conditionalChange(t, root, "0001-lookup-obligation.md", "alpha", "conditional_cases:\n"+conditionalCaseFields, conditionalLookup, "", "")
	conditionalChange(t, root, "0002-list-terms.md", "alpha", "fixes: [ALP-002]\nconditional_cases:\n"+
		conditionalRecord("ALP-002", "", "TestLookup", "glossary", "This is a different spec with the same testcase."), "", "", "")
	conditionalChange(t, root, conditionalGlossary, "beta", "", "", "", "")
	diagnostics := project.Check(root)
	for _, d := range diagnostics {
		subject := d.Path + " " + d.Message
		if !d.Warning && d.Code == "C07" && (strings.Contains(subject, "lookup-obligation") || strings.Contains(subject, "list-terms")) &&
			(strings.Contains(d.Message, "conditional_cases") || strings.Contains(d.Message, "name")) {
			return
		}
	}
	t.Errorf("Check diagnostics = %#v, want a non-warning C07 naming a declaring change and the duplicate conditional case field", diagnostics)
}

func Test_PRJ_094_CheckAllowsForwardSharedPrerequisitesWithoutAddingDependencies(t *testing.T) {
	root := conditionalFixture(t)
	conditionalChange(t, root, "0001-lookup.md", "alpha", "conditional_cases:\n"+conditionalCaseFields, conditionalLookup, "", "")
	conditionalChange(t, root, "0002-list-terms.md", "alpha", "fixes: [ALP-002]\nconditional_cases:\n"+
		conditionalRecord("ALP-002", "", "TestList", "glossary", "Listing also needs the glossary."), "", "", "")
	conditionalChange(t, root, conditionalGlossary, "beta", "", "", "", "")
	requireValidConditionalProject(t, root)

	changes, err := project.Queue(root)
	if err != nil {
		t.Fatal(err)
	}
	var slugs []string
	for _, change := range changes {
		slugs = append(slugs, change.Slug)
		if change.Document.Frontmatter["blocked"] != nil {
			t.Errorf("Queue marked %q blocked for a conditional prerequisite", change.Slug)
		}
	}
	if want := []string{"lookup", "list-terms", "glossary"}; !slices.Equal(slugs, want) {
		t.Errorf("Queue slugs = %v, want %v", slugs, want)
	}
	projected, err := project.Project(root, "lookup")
	if err != nil {
		t.Fatal(err)
	}
	for _, module := range projected.Modules {
		if len(module.DependsOn) != 0 {
			t.Errorf("projected %s dependencies = %v, want no module dependencies", module.Name, module.DependsOn)
		}
	}
	findItem(t, specItems(t, moduleByName(t, projected, "alpha")), "new:lookup")
}

func Test_PRJ_094_CheckRejectsMissingPrerequisiteAfterAbandonment(t *testing.T) {
	root := conditionalFixture(t)
	revisionGit(t, root, "init", "-q")
	conditionalChange(t, root, "archive/0001-list-terms.md", "alpha", "phase: applied\nfixes: [ALP-002]\nconditional_cases:\n"+
		conditionalRecord("ALP-002", "qa.Glossary", "TestSpareCommand", "glossary", "Listing needs the glossary command."), "", "", "")
	conditionalChange(t, root, "0003-spare-command.md", "beta", "", "", "", "")
	conditionalChange(t, root, conditionalGlossary, "beta", "", "", "", "")
	revisionCommit(t, root, "record the declaring change and its pending prerequisite")
	requireValidConditionalProject(t, root)
	if err := os.Remove(filepath.Join(root, "changes", conditionalGlossary)); err != nil {
		t.Fatal(err)
	}
	revisionCommit(t, root, "abandon: 0004-glossary")
	requireConditionalC07(t, root, "list-terms", "glossary")
}

func Test_PRJ_094_CheckRejectsUnknownPrerequisiteInPendingDeclaration(t *testing.T) {
	root := conditionalFixture(t)
	conditionalChange(t, root, "0001-lookup.md", "alpha", "conditional_cases:\n"+
		conditionalRecord("new:lookup", "qa.Glossary", "TestLookup", "missing-glossary", "Lookup needs the glossary."), conditionalLookup, "", "")
	requireConditionalC07(t, root, "lookup", "missing-glossary")
}

func Test_PRJ_094_CheckRejectsConditionalCycles(t *testing.T) {
	t.Run("self_reference", func(t *testing.T) {
		root := conditionalFixture(t)
		conditionalChange(t, root, "0001-lookup.md", "alpha", "conditional_cases:\n"+
			strings.Replace(conditionalCaseFields, "requires: glossary", "requires: lookup", 1), conditionalLookup, "", "")
		requireConditionalC07(t, root, "lookup")
	})
	t.Run("pending_and_archived", func(t *testing.T) {
		root := conditionalFixture(t)
		conditionalChange(t, root, "archive/0001-list-terms.md", "alpha", "phase: applied\nfixes: [ALP-002]\nconditional_cases:\n"+
			conditionalRecord("ALP-002", "qa.Glossary", "TestList", "glossary", "Listing needs the glossary command."), "", "", "")
		conditionalChange(t, root, conditionalGlossary, "beta", "fixes: [BET-001]\nconditional_cases:\n"+
			conditionalRecord("BET-001", "qa.Glossary", "TestOpen", "list-terms", "The command needs the term list."), "", "", "")
		diagnostics := project.Check(root)
		var subjects strings.Builder
		for _, d := range diagnostics {
			if !d.Warning && d.Code == "C07" {
				fmt.Fprintln(&subjects, d.Path, d.Message)
			}
		}
		if named := subjects.String(); !strings.Contains(named, "list-terms") || !strings.Contains(named, "glossary") {
			t.Errorf("Check diagnostics = %#v, want non-warning C07 identifying the cycle through list-terms and glossary", diagnostics)
		}
	})
}

func requireConditionalCases(t *testing.T, root, through string, implementation bool, want ...project.ConditionalCase) {
	t.Helper()
	got, err := project.ConditionalCases(root, through, implementation)
	if err != nil {
		t.Errorf("ConditionalCases(%q, implementation=%t): %v", through, implementation, err)
		return
	}
	if len(got) != len(want) {
		t.Errorf("ConditionalCases(%q, implementation=%t) = %#v, want %#v", through, implementation, got, want)
		return
	}
	for _, obligation := range want {
		if !slices.Contains(got, obligation) {
			t.Errorf("ConditionalCases(%q, implementation=%t) = %#v, missing %#v", through, implementation, got, obligation)
		}
	}
}

func Test_PRJ_095_ConditionalCasesUseTheSelectedProjectionAndAssignedID(t *testing.T) {
	for _, format := range []string{"block", "flow"} {
		t.Run(format, func(t *testing.T) {
			root := conditionalFixture(t)
			lookup := project.ConditionalCase{
				Change: "lookup", Module: "alpha", ID: "new:lookup",
				Classname: "qa.Pronunciation/Exact", Name: " TestLookup/first term ",
				Requires: "glossary", Reason: "Pronunciation needs the glossary command.",
			}
			writeLookup := func(runtime string) {
				record := conditionalRecord(lookup.ID, lookup.Classname, lookup.Name, lookup.Requires, lookup.Reason)
				if format == "block" {
					record = fmt.Sprintf("  - reason: %q\n    requires: %q\n    name: %q\n    classname: %q\n    id: %q\n",
						lookup.Reason, lookup.Requires, lookup.Name, lookup.Classname, lookup.ID)
				}
				conditionalChange(t, root, "0001-lookup.md", "alpha", runtime+"conditional_cases:\n"+record,
					strings.Replace(conditionalLookup, "new:lookup", lookup.ID, 1), "", "")
			}
			writeLookup("")
			listing := project.ConditionalCase{
				Change: "list-terms", Module: "alpha", ID: "ALP-002", Classname: "", Name: "TestList",
				Requires: "glossary", Reason: "Listing also needs the glossary command.",
			}
			conditionalChange(t, root, "0002-list-terms.md", "alpha", "fixes: [ALP-002]\nconditional_cases:\n"+
				conditionalRecord(listing.ID, listing.Classname, listing.Name, listing.Requires, listing.Reason), "", "", "")
			conditionalChange(t, root, conditionalGlossary, "beta", "phase: impl\nrun: fixture-glossary\n", "", "", "")
			// This declaration targets an already existing spec, but belongs to a later projection.
			future := project.ConditionalCase{
				Change: "future", Module: "alpha", ID: "ALP-001", Classname: "qa.Glossary", Name: "TestStore",
				Requires: "glossary", Reason: "Storage uses glossary terms.",
			}
			conditionalChange(t, root, "0005-future.md", "alpha", "fixes: [ALP-001]\nconditional_cases:\n"+
				conditionalRecord(future.ID, future.Classname, future.Name, future.Requires, future.Reason), "", "", "")
			requireConditionalCases(t, root, "", false)
			requireConditionalCases(t, root, "lookup", false, lookup)

			// Model the assigned document that Start leaves behind, including the rewritten frontmatter ID.
			lookup.ID = "ALP-003"
			writeLookup("phase: evals\nrun: fixture-lookup\n")
			requireValidConditionalProject(t, root)
			projected, err := project.Project(root, "lookup")
			if err != nil {
				t.Fatal(err)
			}
			findItem(t, specItems(t, moduleByName(t, projected, "alpha")), lookup.ID)
			requireConditionalCases(t, root, "lookup", false, lookup)
			requireConditionalCases(t, root, "glossary", false, lookup, listing)
			requireConditionalCases(t, root, "future", true, lookup, listing, future)

			// An earlier worker skipped this exact case. Implementation selection makes it due anyway.
			put(t, root, ".fireweed/runs/fixture-lookup/evals/alpha.json", `{"Cases":[{"Classname":"qa.Pronunciation/Exact","Name":" TestLookup/first term ","IDs":["ALP-003"],"Result":"skip"}]}`)
			lookup.Due = true
			listing.Due = true
			requireConditionalCases(t, root, "glossary", true, lookup, listing)
		})
	}
}

func archiveConditionalChange(t *testing.T, root, filename string) {
	t.Helper()
	queuedPath := "changes/" + filename
	doc, err := contracts.ParseDocument(string(staleRead(t, root, queuedPath)))
	if err != nil {
		t.Fatal(err)
	}
	doc.Frontmatter["phase"] = "applied"
	text, err := contracts.RenderDocument(doc)
	if err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(root, "changes/archive")
	if err := os.MkdirAll(archive, 0755); err != nil {
		t.Fatal(err)
	}
	put(t, root, queuedPath, text)
	if err := os.Rename(filepath.Join(root, queuedPath), filepath.Join(archive, filename)); err != nil {
		t.Fatal(err)
	}
}

func Test_PRJ_095_ConditionalCasesFollowArchiveMovesAndRetireRemovedSpecs(t *testing.T) {
	root := conditionalFixture(t)
	lookup := project.ConditionalCase{
		Change: "lookup", Module: "alpha", ID: "ALP-003", Classname: "qa.Glossary", Name: "TestLookup",
		Requires: "glossary", Reason: "Lookup uses the glossary command.",
	}
	listing := project.ConditionalCase{
		Change: "lookup", Module: "alpha", ID: "ALP-002", Classname: "qa.Glossary", Name: "TestList",
		Requires: "glossary", Reason: "Listing uses the glossary command.",
	}
	const lookupItem = "### ALP-003\nLookup MUST resolve a term.\n"
	const lookupFile = "0001-lookup.md"
	const lookupArchive = "changes/archive/" + lookupFile
	alpha := string(staleRead(t, root, "packages/alpha/SPEC.md"))
	conditionalChange(t, root, lookupFile, "alpha", "phase: impl\nfixes: [ALP-002]\nconditional_cases:\n"+
		conditionalRecord(lookup.ID, lookup.Classname, lookup.Name, lookup.Requires, lookup.Reason)+
		conditionalRecord(listing.ID, listing.Classname, listing.Name, listing.Requires, listing.Reason), lookupItem, "", "")
	conditionalChange(t, root, conditionalGlossary, "beta", "phase: impl\n", "", "", "")
	requireConditionalCases(t, root, "lookup", true, lookup, listing)
	put(t, root, "packages/alpha/SPEC.md", alpha+"\n"+lookupItem)
	archiveConditionalChange(t, root, lookupFile)
	archiveBefore := staleRead(t, root, lookupArchive)
	requireConditionalCases(t, root, "", false, lookup, listing)

	archiveConditionalChange(t, root, conditionalGlossary)
	lookup.Due = true
	listing.Due = true
	requireConditionalCases(t, root, "", false, lookup, listing)

	const retireFile = "0005-retire-lookup.md"
	conditionalChange(t, root, retireFile, "alpha", "", "", "", "### ALP-003\n")
	if err := project.Stamp(root, "retire-lookup"); err != nil {
		t.Fatal(err)
	}
	requireValidConditionalProject(t, root)
	requireConditionalCases(t, root, "", false, lookup, listing)
	requireConditionalCases(t, root, "retire-lookup", false, listing)

	// Record the applied removal. The original declaration is still historical evidence.
	archiveConditionalChange(t, root, retireFile)
	put(t, root, "packages/alpha/SPEC.md", alpha)
	requireValidConditionalProject(t, root)
	requireConditionalCases(t, root, "", false, listing)
	if got := staleRead(t, root, lookupArchive); !bytes.Equal(got, archiveBefore) {
		t.Error("conditional case lookup changed the original archive record")
	}
	history, err := project.SpecHistory(root, "alpha", lookup.ID)
	if err != nil || len(history) != 1 || history[0].Path != lookupArchive {
		t.Errorf("SpecHistory for removed %s = %#v, %v, want the original declaration archive %s", lookup.ID, history, err, lookupArchive)
	}
}
