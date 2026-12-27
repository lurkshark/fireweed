package evals_test

import (
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lurkshark/fireweed/packages/project"
	"github.com/lurkshark/fireweed/packages/workflow"
)

const (
	decisionsSpecPath = "packages/alpha/SPEC.md"
	sharedOrigin      = "measure-latency"
	retiredOrigin     = "sample-on-entry"
	retirementSlug    = "retire-entry-sampling"
	sharedTiming      = "Start the timer before either route lookup."
	entrySampling     = "Sample the timer at entry."
	legacyTiming      = "Keep the legacy timestamp precision."
	legacyExport      = "Preserve the original timestamp spelling.\nUse the same spelling in exports."
)

const attributedSampling = retiredOrigin + ": @spec(ALP-001) " + entrySampling

func decisionsCLIFixture(t *testing.T) string {
	t.Helper()
	root := authoringFixture(t)
	appPut(t, root, decisionsSpecPath, authoringSpec+`
### ALP-002
Alpha MUST also report fallback timing.

## Decisions

- measure-latency: @spec(ALP-001, ALP-002) `+sharedTiming+"\n- "+attributedSampling+"\n"+
		"\n[0000-legacy-timing] "+legacyTiming+"\n\n"+legacyExport+"\n")
	appHistoryArchive(t, root, "changes/archive/0001-"+sharedOrigin+".md", "alpha",
		"Use the same starting point for both timers.\n\n", "", "",
		"@spec(ALP-001,ALP-002) "+sharedTiming+"\n\n", "",
		"- evals 2026-12-01T10:00:00Z agent=timing-evals tests=2\n- impl 2026-12-02T10:00:00Z agent=timing-impl\n")
	appHistoryArchive(t, root, "changes/archive/0002-"+retiredOrigin+".md", "alpha",
		"Capture the initial timer reading.\n\n", "", "",
		"- @spec(ALP-001) "+entrySampling+"\n\n", "", "- impl 2026-12-03T10:00:00Z agent=entry-impl\n")
	appPut(t, root, "packages/beta/SPEC.md", "---\nname: beta\nid_prefix: BET\n---\n\n## Specs\n\n### BET-001\nBeta MUST report its state.\n")
	return root
}

func retireCLIDecision(t *testing.T, root string) {
	t.Helper()
	appPut(t, root, ".gitignore", ".fireweed/runs/\n")
	appPut(t, root, "fireweed.yaml", appFixtureConfig+`verify_dependents: none
hooks:
  eval: [sh, .fireweed/eval.sh, "{module}", "{report}"]
  boundaries: [sh, -c, "exit 0"]
`)
	appPut(t, root, ".fireweed/eval.sh", `test "$1" = alpha || exit 2
printf '<testsuite><testcase name="ALP-001"/><testcase name="ALP-002"/></testsuite>' > "$2"
`)
	listChange(t, root, "0003-"+retirementSlug+".md", "alpha", "")
	change := "changes/0003-" + retirementSlug + ".md"
	appPut(t, root, change, readInitFile(t, root, change)+"\n## Removed decisions\n\n> \""+attributedSampling+"\"\n")
	cliGit(t, root, "init", "-q", "-b", "main")
	cliGit(t, root, "config", "user.name", "Decisions CLI Fixture")
	cliGit(t, root, "config", "user.email", "decisions-cli@example.invalid")
	cliCommit(t, root, "approve decision retirement")
	start, err := workflow.Start(root, retirementSlug)
	if err != nil || start.Phase != "impl" {
		t.Fatalf("start decision-only retirement: phase=%q, %v", start.Phase, err)
	}
	result, err := workflow.Done(context.Background(), workflow.Request{Root: root, Change: retirementSlug, Timeout: 5 * time.Second})
	if err != nil || result.State.Phase != "applied" {
		t.Fatalf("apply decision retirement: phase=%q, %v", result.State.Phase, err)
	}
	if strings.Contains(readInitFile(t, root, decisionsSpecPath), entrySampling) {
		t.Fatal("fixture retirement left the choice in the current SPEC.md")
	}
	entries, err := project.Decisions(root, "alpha", "", retiredOrigin)
	if err != nil || len(entries) != 1 || entries[0].Retained || entries[0].RemovedBy != retirementSlug ||
		entries[0].RemovedPath != "changes/archive/0003-"+retirementSlug+".md" {
		t.Fatalf("fixture did not record the retiring change on the superseded choice: %+v, %v", entries, err)
	}
}

func decisionsCLIProjection(t *testing.T, output string, want []project.DecisionEntry) {
	t.Helper()
	env := decodeEnvelope(t, output)
	var diagnostics []json.RawMessage
	if err := json.Unmarshal(env["diagnostics"], &diagnostics); err != nil || diagnostics == nil || len(diagnostics) != 0 {
		t.Errorf("success diagnostics=%s; want an empty array: %v", env["diagnostics"], err)
	}
	var rows []map[string]json.RawMessage
	if err := json.Unmarshal(env["data"], &rows); err != nil || rows == nil || len(rows) != len(want) {
		t.Fatalf("data=%s; want %d decision rows in an array: %v", env["data"], len(want), err)
	}
	for i, row := range rows {
		// Accept the public field names and the CLI's usual snake case.
		fields := make(map[string]json.RawMessage, len(row))
		for key, value := range row {
			fields[strings.ToLower(strings.ReplaceAll(key, "_", ""))] = value
		}
		for key, value := range map[string]string{
			"text": want[i].Text, "scope": string(want[i].Scope), "origin": want[i].Origin, "path": want[i].Path,
			"provenance": want[i].Provenance, "removedby": want[i].RemovedBy, "removedpath": want[i].RemovedPath,
		} {
			if value != "" || len(fields[key]) != 0 {
				statusEqualField(t, fields, key, value)
			}
		}
		var ids []string
		if raw := fields["ids"]; len(raw) != 0 {
			if err := json.Unmarshal(raw, &ids); err != nil {
				t.Errorf("decision %d IDs=%s: %v", i, raw, err)
			}
		}
		if !slices.Equal(ids, want[i].IDs) {
			t.Errorf("decision %d linked IDs=%v; want %v", i, ids, want[i].IDs)
		}
		statusEqualField(t, fields, "retained", want[i].Retained)
	}
}

func decisionsCLISuccess(t *testing.T, dir string, args []string, want []project.DecisionEntry) string {
	t.Helper()
	status, plain, stderr := runSavedAttemptApp(t, dir, args...)
	if status != 0 || stderr != "" {
		t.Errorf("%v: exit=%d stdout=%q stderr=%q, want exit 0 and empty stderr", args, status, plain, stderr)
	}
	status, out, stderr := runSavedAttemptApp(t, dir, append(slices.Clone(args), "--json")...)
	if status != 0 || stderr != "" {
		t.Fatalf("%v --json: exit=%d stdout=%q stderr=%q, want exit 0 and empty stderr", args, status, out, stderr)
	}
	decisionsCLIProjection(t, out, want)
	return plain
}

func decisionsCLIText(t *testing.T, plain string, want []project.DecisionEntry) {
	t.Helper()
	for _, choice := range []string{sharedTiming, entrySampling, legacyTiming, legacyExport} {
		firstLine, _, _ := strings.Cut(choice, "\n")
		count := 0
		for _, entry := range want {
			if strings.TrimSpace(entry.Text) == choice {
				count++
			}
		}
		if got := strings.Count(plain, firstLine); got != count {
			t.Errorf("text %q occurs %d times; want %d in %q", firstLine, got, count, plain)
		}
	}
	for _, entry := range want {
		fields := []string{entry.Text, entry.Origin, entry.RemovedBy}
		for _, line := range strings.Split(strings.TrimSpace(entry.Provenance), "\n") {
			fields = append(fields, strings.TrimPrefix(line, "- "))
		}
		fields = append(fields, entry.IDs...)
		for _, field := range fields {
			for _, line := range strings.Split(strings.TrimSpace(field), "\n") {
				if line != "" && !strings.Contains(plain, line) {
					t.Errorf("plain decisions omitted %q: %q", line, plain)
				}
			}
		}
		state := `active|retained|current`
		switch {
		case !entry.Retained:
			state = `superseded|retired|removed`
		case entry.Scope == project.DecisionUnscoped:
			state = `unscoped`
		}
		if !regexp.MustCompile(`(?i)\b(?:` + state + `)\b`).MatchString(plain) {
			t.Errorf("plain decisions lack state %q for %q: %q", state, entry.Text, plain)
		}
	}
}

func Test_APP_190_DecisionsSharedLinksOriginAndRetirement(t *testing.T) {
	root := decisionsCLIFixture(t)
	dir := appNestedDir(t, root)
	query := func(t *testing.T, id, origin string, count int) {
		t.Helper()
		want, err := project.Decisions(root, "alpha", id, origin)
		if err != nil || len(want) != count {
			t.Fatalf("project fixture for ID %q and origin %q: got %+v, %v, want %d choices", id, origin, want, err, count)
		}
		args := []string{"decisions", "alpha"}
		if id != "" {
			args = append(args, "--id", id)
		}
		if origin != "" {
			args = append(args, "--origin", origin)
		}
		decisionsCLIText(t, decisionsCLISuccess(t, dir, args, want), want)
	}
	for _, tc := range []struct {
		name, id, origin string
		count            int
	}{
		{"module", "", "", 4},
		{"primary ID", "ALP-001", "", 4},
		{"fallback ID", "ALP-002", "", 3},
		{"maintenance origin", "", sharedOrigin, 1},
		{"retained origin", "", retiredOrigin, 1},
	} {
		t.Run(tc.name, func(t *testing.T) { query(t, tc.id, tc.origin, tc.count) })
	}

	retireCLIDecision(t, root)
	t.Run("superseded origin", func(t *testing.T) { query(t, "", retiredOrigin, 1) })
	t.Run("history and active", func(t *testing.T) { query(t, "ALP-001", "", 4) })
	t.Run("active shared choice", func(t *testing.T) { query(t, "", sharedOrigin, 1) })
}

func Test_APP_191_DecisionsUsageAndLookupFailures(t *testing.T) {
	dir := appNestedDir(t, decisionsCLIFixture(t))
	for _, tc := range []struct {
		name, code, subject string
		args                []string
	}{
		{"combined", "U01", "--origin", []string{"alpha", "--id", "ALP-001", "--origin", sharedOrigin}},
		{"missing ID", "U01", "--id", []string{"alpha", "--id"}},
		{"missing origin", "U01", "--origin", []string{"alpha", "--origin"}},
		{"empty ID", "U01", "--id", []string{"alpha", "--id", ""}},
		{"empty origin", "U01", "--origin", []string{"alpha", "--origin", ""}},
		{"repeated ID", "U01", "--id", []string{"alpha", "--id", "ALP-001", "--id", "ALP-002"}},
		{"repeated origin", "U01", "--origin", []string{"alpha", "--origin", sharedOrigin, "--origin", sharedOrigin}},
		{"unknown module", "U02", "missing-module", []string{"missing-module"}},
		{"unknown ID", "U02", "ALP-999", []string{"alpha", "--id", "ALP-999"}},
		{"unknown origin", "U02", "missing-origin", []string{"alpha", "--origin", "missing-origin"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := append([]string{"decisions"}, tc.args...)
			for _, jsonMode := range []bool{false, true} {
				call := args
				if jsonMode {
					call = append(slices.Clone(args), "--json")
				}
				status, out, stderr := runSavedAttemptApp(t, dir, call...)
				assertAppHistoryFailure(t, status, 2, out, stderr, jsonMode, tc.code, tc.subject)
			}
		})
	}
}

func Test_APP_191_DecisionsValidEmptySelection(t *testing.T) {
	root := decisionsCLIFixture(t)
	want, err := project.Decisions(root, "beta", "BET-001", "")
	if err != nil || len(want) != 0 {
		t.Fatalf("fixture must have a known ID with no choices: got %+v, %v", want, err)
	}
	plain := decisionsCLISuccess(t, appNestedDir(t, root), []string{"decisions", "beta", "--id", "BET-001"}, want)
	if strings.TrimSpace(plain) != "" && !regexp.MustCompile(`(?i)\b(no|none|empty|0)\b`).MatchString(plain) {
		t.Errorf("plain empty selection did not report the absence of matches: %q", plain)
	}
	decisionsCLIText(t, plain, want)
}
