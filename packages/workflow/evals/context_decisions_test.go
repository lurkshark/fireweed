package evals_test

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/lurkshark/fireweed/packages/assets"
	"github.com/lurkshark/fireweed/packages/contracts"
	"github.com/lurkshark/fireweed/packages/workflow"
)

const (
	contextSpecPath      = "packages/alpha/SPEC.md"
	contextEvalPath      = "packages/alpha/evals/context-data.txt"
	contextEvalContents  = "Retained eval payload: café.\n"
	contextSharedChoice  = "Normalize the route name before either lookup."
	contextRevisedChoice = "Prefer the most recently verified route."
	contextRemovedChoice = "Retain the original display name for the secondary route."
	contextFixChoice     = "Reuse the current route when refreshing its cache."
	contextEvalFixChoice = "Record the first lookup result in the trace."
	contextRetiredChoice = "Prefer the first configured route."
	contextLegacyChoice  = "Use insertion order for legacy ALP-003 rows."
	contextPlainChoice   = "Keep the operator's original spelling."
	contextBatchChoice   = "Store route batch "
	contextBatchCount    = 96
)

var contextScopedChoices = []string{
	contextSharedChoice, contextRevisedChoice, contextRemovedChoice, contextFixChoice, contextEvalFixChoice,
}

func contextChange(t *testing.T, root, file, fields, added, modified, removed, decisions, retired string) {
	t.Helper()
	write(t, root, file, fmt.Sprintf(`---
module: alpha
%s---

## Motivation

Operators need consistent route lookup behavior.

## Interface

## Added

%s
## Modified

%s
## Removed

%s
## Decisions

%s
## Removed decisions

%s
`, fields, added, modified, removed, decisions, retired))
}

func contextDecisionFixture(t *testing.T) string {
	t.Helper()
	root := blockFixture(t, "verify_dependents: none\n", "", "", "", "")
	var batches strings.Builder
	for i := 1; i <= contextBatchCount; i++ {
		fmt.Fprintf(&batches, "- @spec(ALP-003) %s%03d with its source name, original destination, transport mode, retry limit, and accepted aliases.\n", contextBatchChoice, i)
	}
	spec := strings.Replace(readFile(t, root, contextSpecPath), "### ALP-002\n", "### ALP-002 [review]\n", 1)
	spec = strings.Replace(spec, "## Decisions", `### ALP-003 [quarantine: trace format under review]
Alpha MUST retain the complete batch record.

### ALP-004
Alpha MUST refresh the route cache after a lookup.

### ALP-005
Alpha MUST report the lookup result in the trace.

## Decisions`, 1)
	legacy := fmt.Sprintf("\n[0000-legacy-routes] %s\n\n%s\n\n[0000-legacy-routes] @spec(ALP-002) %s\n\n",
		contextLegacyChoice, contextPlainChoice, contextRemovedChoice)
	write(t, root, contextSpecPath, contracts.ReplaceSection(spec, "Decisions", legacy+batches.String()))
	write(t, root, contextEvalPath, contextEvalContents)
	write(t, root, ".fireweed/eval.sh", `#!/bin/sh
printf '%s\n' '<testsuite><testcase name="ALP-001"/><testcase name="ALP-004"/><testcase name="ALP-005"/></testsuite>' > "$2"
`)

	git(t, root, "rm", "--", pendingCommitChange)
	for _, change := range []struct{ file, slug, decisions, retired string }{
		{"changes/0001-seed-routing.md", "seed-routing",
			fmt.Sprintf("- @spec(ALP-001, ALP-002) %s\n- @spec(ALP-001) %s\n",
				contextSharedChoice, contextRetiredChoice), ""},
		{"changes/0002-refine-routing.md", "refine-routing",
			fmt.Sprintf("@spec(ALP-001) %s\n\n@spec(ALP-004) %s\n\n@spec(ALP-005) %s\n",
				contextRevisedChoice, contextFixChoice, contextEvalFixChoice),
			`> "seed-routing: @spec(ALP-001) ` + contextRetiredChoice + "\"\n"},
	} {
		contextChange(t, root, change.file, "", "", "", "", change.decisions, change.retired)
		commit(t, root, "approve "+change.slug)
		state, err := workflow.Start(root, change.slug)
		if err != nil || state.Phase != "impl" {
			t.Fatalf("fixture Start(%s) = %q, %v, want held impl", change.slug, state.Phase, err)
		}
		req := request(root)
		req.Change = change.slug
		result, err := workflow.Done(context.Background(), req)
		if err != nil || result.State.Phase != "applied" {
			t.Fatalf("fixture Done(%s) = %q, %v, want applied", change.slug, result.State.Phase, err)
		}
	}
	archive := readFile(t, root, "changes/archive/0002-refine-routing.md")
	retired, _ := contracts.Section(archive, "Removed decisions")
	if !strings.Contains(retired, contextRetiredChoice) || strings.Contains(readFile(t, root, contextSpecPath), contextRetiredChoice) {
		t.Fatal("fixture did not retire the original linked choice")
	}
	return root
}

func assertContextDecisions(t *testing.T, prompt string, selected []string, includeBatches bool) {
	t.Helper()
	for _, choice := range append(slices.Clone(contextScopedChoices), contextLegacyChoice, contextPlainChoice, contextRetiredChoice) {
		want := 0
		if slices.Contains(selected, choice) || choice == contextLegacyChoice || choice == contextPlainChoice {
			want = 1
		}
		if got := strings.Count(prompt, choice); got != want {
			t.Errorf("Context includes %q %d times, want %d", choice, got, want)
		}
	}
	wantBatches := 0
	if includeBatches {
		wantBatches = contextBatchCount
	}
	if got := strings.Count(prompt, contextBatchChoice); got != wantBatches {
		t.Errorf("Context includes %d batch choices, want %d", got, wantBatches)
	}
}

func Test_FLOW_005_ContextRetainsProjectedSpecsAndSelectsDecisionAndFileDetail(t *testing.T) {
	root := contextDecisionFixture(t)
	base := contracts.SpecHash(contracts.Item{ID: "ALP-001", Body: oldClause})
	contextChange(t, root, pendingCommitChange, "bases:\n  ALP-001: "+base+"\n",
		"", "### ALP-001\n"+newClause+"\n", "", "", "")
	commit(t, root, "approve revised route lookup")
	held := start(t, root)
	var wantSpecs string
	for _, m := range held.Snapshot.Modules {
		if m.Name == "alpha" {
			wantSpecs, _ = contracts.Section(m.Document.Body, "Specs")
		}
	}
	if wantSpecs == "" {
		t.Fatal("fixture projected Specs are missing")
	}
	for _, full := range []bool{false, true} {
		t.Run(fmt.Sprintf("full=%t", full), func(t *testing.T) {
			prompt, err := workflow.Context(root, "manual", full)
			if err != nil {
				t.Fatal(err)
			}
			book, err := assets.Playbook(held.Phase)
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range []string{readFile(t, root, pendingCommitChange), "package alpha\n", "# Fixture system", book} {
				if !strings.Contains(prompt, want) {
					t.Errorf("Context omits required content %q", want)
				}
			}
			gotSpecs, _ := contracts.Section(prompt, "Specs")
			if strings.TrimSpace(gotSpecs) != strings.TrimSpace(wantSpecs) {
				t.Errorf("Context changed the projected Specs or tags: %q, want %q", gotSpecs, wantSpecs)
			}
			if full {
				assertContextDecisions(t, prompt, contextScopedChoices, true)
				if !strings.Contains(prompt, contextEvalContents) {
					t.Error("full Context omits the relevant eval file contents")
				}
			} else {
				assertContextDecisions(t, prompt, []string{contextSharedChoice, contextRevisedChoice}, false)
				if !strings.Contains(prompt, contextSpecPath) {
					t.Errorf("compact Context omits the complete retained Decisions path %q", contextSpecPath)
				}
				inventory := regexp.MustCompile(fmt.Sprintf(`%s[^\n]*\b%d\b`, regexp.QuoteMeta(contextEvalPath), len(contextEvalContents)))
				if !inventory.MatchString(prompt) || strings.Contains(prompt, contextEvalContents) {
					t.Errorf("compact Context must list %s and its %d-byte size without the contents", contextEvalPath, len(contextEvalContents))
				}
			}
		})
	}
}

func Test_FLOW_172_CompactContextUsesHeldChangeIDsAndRetainsAllForRegeneration(t *testing.T) {
	modifiedBase := contracts.SpecHash(contracts.Item{ID: "ALP-001", Body: oldClause})
	removedBase := contracts.SpecHash(contracts.Item{
		ID: "ALP-002", Tag: "review", Body: "Alpha MUST retain the second behavior.",
	})
	const added = "### new:alternate [review]\nAlpha MUST describe the alternate route.\n"
	for _, tc := range []struct {
		name, fields, added, modified, removed string
		selected                               []string
		all                                    bool
	}{
		{
			name:     "modified and removed with a shared decision plus a fix",
			fields:   "fixes: [ALP-004]\nbases:\n  ALP-001: " + modifiedBase + "\n  ALP-002: " + removedBase + "\n",
			modified: "### ALP-001\n" + newClause + "\n",
			removed:  "### ALP-002\n",
			selected: []string{contextSharedChoice, contextRevisedChoice, contextRemovedChoice, contextFixChoice},
		},
		{name: "added only", added: added},
		{
			// Use a recorded assignment so the fixture can retain a choice for
			// that ID. A fresh handle receives an ID unused by the module.
			name:     "assigned addition alongside a fix",
			fields:   "phase: evals\nrun: fixture-assigned-route\nfixes: [ALP-004]\n",
			added:    "### ALP-005 [review]\nAlpha MUST describe the alternate route in the trace.\n",
			selected: []string{contextEvalFixChoice, contextFixChoice},
		},
		{name: "eval fix only", fields: "eval_fix: [ALP-005]\n", selected: []string{contextEvalFixChoice}},
		{name: "no affected IDs", all: true},
		{name: "regeneration with an affected ID", fields: "regenerate: true\nfixes: [ALP-001]\n", all: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := contextDecisionFixture(t)
			contextChange(t, root, pendingCommitChange, tc.fields, tc.added, tc.modified, tc.removed, "", "")
			commit(t, root, "approve held context change")
			start(t, root)
			prompt, err := workflow.Context(root, "manual", false)
			if err != nil {
				t.Fatal(err)
			}
			selected := tc.selected
			if tc.all {
				selected = contextScopedChoices
			}
			assertContextDecisions(t, prompt, selected, tc.all)
		})
	}
}
