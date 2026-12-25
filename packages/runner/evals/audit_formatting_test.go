package evals_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/lurkshark/fireweed/packages/assets"
	"github.com/lurkshark/fireweed/packages/contracts"
	"github.com/lurkshark/fireweed/packages/gitstore"
	"github.com/lurkshark/fireweed/packages/runner"
	"github.com/lurkshark/fireweed/packages/workflow"
)

const (
	auditFormattingOverride = "# Project audit override Ω\n\nReview the projected clauses.  Keep the supplied order.\n"
	auditPrimaryFinding     = `- ALP-002: "Alpha MUST return the new value."`
	auditValueFinding       = `- ALP-002: "` + auditReturnClause + `"`
	auditOtherFinding       = `- ALP-003: "Alpha MUST stop returning the old value."`
	auditExplanation        = " — No assertion checks this behavior."
	auditCompletePass       = "No findings\nChecked IDs: ALP-002, ALP-003"
)

func auditFormattingFixture(t *testing.T, override bool, submissions ...string) nextFixture {
	t.Helper()
	f := auditReturnFixture(t, "normal", true)
	change := nextRead(t, f.root, nextChange)
	nextWrite(t, f.root, nextChange, strings.Replace(change, "## Modified", `### new:other

Alpha MUST stop returning the old value.

## Modified`, 1))
	// Give the second ID its own assertion and corresponding fixture report.
	worker := nextRead(t, f.logDir, "worker.sh")
	nextWrite(t, f.logDir, "worker.sh", strings.Replace(worker, "if [ \"$phase\" = evals ] && grep", `if [ "$phase" = evals ]; then
  cat >> packages/alpha/evals/next_test.go <<'GO'
func Test_ALP_003_OldValue(t *testing.T) {
    if alpha.Value() == "old" { t.Fatal("ALP-003: still returns old") }
}
GO
fi
if [ "$phase" = evals ] && grep`, 1))
	hook := nextRead(t, f.root, ".fireweed/eval.sh")
	hook = strings.Replace(hook, "</testsuite>", `<testcase name="ALP-003" classname="fixture">%s</testcase></testsuite>`, 1)
	nextWrite(t, f.root, ".fireweed/eval.sh", strings.Replace(hook, `"$case_name" "$result"`, `"$case_name" "$result" "$result"`, 1))
	if override {
		nextWrite(t, f.root, ".fireweed/playbooks/audit.md", auditFormattingOverride)
	}
	nextAttempts(t, f, 2)

	for i, submission := range submissions {
		nextWrite(t, f.logDir, fmt.Sprintf("submission-%d", i+1), submission)
	}
	nextWrite(t, f.logDir, "auditor.sh", `#!/bin/bash
set -e
count=0
if [ -f "$1/audit-count" ]; then count=$(cat "$1/audit-count"); fi
count=$((count + 1))
printf '%s' "$count" > "$1/audit-count"
printf 'audit|%s|%s\n' "$PWD" "$FIREWEED_BIN" >> "$1/invocations"
printf '%s' "$PWD" > "$1/audit.cwd"
printf '%s' "$2" > "$1/prompt-$count"
find . -path './.git' -prune -o ! -type d -print > "$1/files-$count"
held=changes/0001-next.md
cp "$held" "$1/input-$count"
submission=$(cat "$1/submission-$count")
`+replaceFixtureAudit+`cp "$held" "$1/candidate-$count"
printf auditor
`)
	return f
}

func auditFormattingDocument(t *testing.T, source string) (contracts.Document, string) {
	t.Helper()
	doc, err := contracts.ParseDocument(source)
	if err != nil {
		t.Fatal(err)
	}
	audit, _ := contracts.Section(doc.Body, "Audit")
	return doc, strings.TrimSpace(audit)
}

func assertAuditFormattingWorkspaces(t *testing.T, f nextFixture) {
	t.Helper()
	wantFiles := []string{"./changes/0001-next.md", "./packages/alpha/SPEC.md",
		"./packages/alpha/evals/existing_test.go", "./packages/alpha/evals/next_test.go"}
	seen := map[string]bool{}
	for _, line := range nextInvocations(t, f) {
		if !strings.HasPrefix(line, "audit|") {
			continue
		}
		cwd := strings.Split(line, "|")[1]
		if seen[cwd] || cwd == f.root || !filepath.IsAbs(cwd) {
			t.Errorf("audit did not use a fresh restricted workspace: %q", cwd)
		}
		seen[cwd] = true
		if _, err := os.Stat(cwd); !os.IsNotExist(err) {
			t.Errorf("audit workspace %q remains: %v", cwd, err)
		}
		files := strings.Fields(nextRead(t, f.logDir, fmt.Sprintf("files-%d", len(seen))))
		slices.Sort(files)
		if !slices.Equal(files, wantFiles) {
			t.Errorf("audit workspace files = %q, want %q", files, wantFiles)
		}
		prompt := nextRead(t, f.logDir, fmt.Sprintf("prompt-%d", len(seen)))
		for _, marker := range []string{"FULL_INTERNAL_SECRET", "SYSTEM_CONTEXT_MARKER", "func Value() string { return internal.Value() }"} {
			if strings.Contains(prompt, marker) {
				t.Errorf("audit prompt leaked held checkout content %q", marker)
			}
		}
	}
}

var auditFormattingIDs = regexp.MustCompile(`\bALP-[0-9]+\b`)

// Accept labeled lists inline or on subsequent list lines without fixing prompt
// headings, list markers, or punctuation.
func auditPromptIDs(prompt string, label func(string) bool) []string {
	lines := strings.Split(prompt, "\n")
	for i, line := range lines {
		if !label(strings.ToLower(line)) {
			continue
		}
		ids := auditFormattingIDs.FindAllString(line, -1)
		for _, next := range lines[i+1:] {
			list := strings.Trim(strings.TrimSpace(next), " `*-[],")
			if list == "" {
				if len(ids) == 0 {
					continue
				}
				break
			}
			if rest := auditFormattingIDs.ReplaceAllString(list, ""); strings.Trim(rest, " `*-[],\t") != "" {
				break
			}
			ids = append(ids, auditFormattingIDs.FindAllString(list, -1)...)
		}
		if len(ids) != 0 {
			slices.Sort(ids)
			return ids
		}
	}
	return nil
}

func assertAuditFormattingScope(t *testing.T, prompt, book string, open ...string) {
	t.Helper()
	if !strings.Contains(prompt, book) {
		t.Error("prompt does not contain the selected playbook verbatim")
	}
	// Scope is specific to this invocation, beyond the playbook's generic guidance.
	prompt = strings.Replace(prompt, book, "", 1)
	required := auditPromptIDs(prompt, func(line string) bool {
		return strings.Contains(line, "required") && (strings.Contains(line, "pass") || strings.Contains(line, "checked"))
	})
	if !slices.Equal(required, []string{"ALP-002", "ALP-003"}) {
		t.Errorf("labeled required pass IDs = %v, want ALP-002 and ALP-003", required)
	}
	reconsider := auditPromptIDs(prompt, func(line string) bool {
		return strings.Contains(line, "reconsider") || strings.Contains(line, "open for") ||
			strings.Contains(line, "eligible for findings") || strings.Contains(line, "allowed findings") ||
			strings.Contains(line, "ids to recheck") || strings.Contains(line, "finding scope")
	})
	if !slices.Equal(reconsider, open) {
		t.Errorf("labeled IDs open for reconsideration = %v, want %v", reconsider, open)
	}
}

func Test_RUN_082_RUN_083_RUN_084_AuditRepairThenScopedReaudit(t *testing.T) {
	finding := auditValueFinding + auditExplanation
	f := auditFormattingFixture(t, true, auditValueFinding, finding,
		"No findings\nChecked IDs: ALP-002", auditCompletePass)
	r, err := f.run(false)
	assertAuditReturnSteps(t, f, r, []string{"evals", "audit", "audit", "evals", "audit", "audit", "impl"})
	assertAuditFormattingWorkspaces(t, f)
	if r.State.Phase != "applied" || err != nil {
		t.Errorf("matching repair and complete pass ended in %q: %v", r.State.Phase, err)
	}
	for _, attempt := range []int{1, 2} {
		assertAuditFormattingScope(t, nextRead(t, f.logDir, fmt.Sprintf("prompt-%d", attempt)),
			auditFormattingOverride, "ALP-002", "ALP-003")
	}
	if len(r.Steps) != 7 {
		return
	}
	for _, attempt := range []int{3, 4} {
		prompt := nextRead(t, f.logDir, fmt.Sprintf("prompt-%d", attempt))
		assertAuditFormattingScope(t, prompt, auditFormattingOverride, "ALP-002")
		if !strings.Contains(prompt, finding) {
			t.Errorf("re-audit call %d lost the retained finding after returning to evals", attempt-2)
		}
	}
	archive, audit := auditFormattingDocument(t, nextRead(t, f.root, "changes/archive/0001-next.md"))
	pass, parseErr := contracts.ParseAudit(audit)
	if parseErr != nil || !pass.Pass || !slices.Equal(pass.CheckedIDs, []string{"ALP-002", "ALP-003"}) {
		t.Errorf("archived verdict = %q, want a complete pass: %v", audit, parseErr)
	}
	if archive.Frontmatter["audit_rounds"] != 1 {
		t.Errorf("archived audit_rounds = %v, want one findings round", archive.Frontmatter["audit_rounds"])
	}
}

var auditExplanationOnly = regexp.MustCompile(`(?i)\bonly\b[^.]{0,70}\bexplanations?\b|\bexplanations?\b[^.]{0,70}\bonly\b|\bmake no other (?:edits|changes)\b`)

func Test_RUN_083_AuditRepairPromptAndExhaustion(t *testing.T) {
	// First accept a finding so a reset of the existing round is observable.
	finding := auditValueFinding + auditExplanation
	missing := auditPrimaryFinding + " —\n" + auditValueFinding
	f := auditFormattingFixture(t, false, finding, missing, missing)
	base := nextGit(t, f.root, "rev-parse", "HEAD")
	r, err := f.run(false)
	assertAuditReturnSteps(t, f, r, []string{"evals", "audit", "evals", "audit", "audit"})
	assertAuditFormattingWorkspaces(t, f)
	var cause *contracts.MissingAuditExplanationError
	if !errors.As(err, &cause) {
		t.Errorf("exhaustion lost the missing-explanation cause: %v", err)
	}
	assertAuditFormattingBlock(t, f, r, err, base, 3, 1, 2)

	prompt := nextRead(t, f.logDir, "prompt-3")
	book, err := assets.Playbook("audit")
	if err != nil {
		t.Fatal(err)
	}
	assertAuditFormattingScope(t, prompt, book, "ALP-002")
	repair := strings.Replace(prompt, book, "", 1)
	repair = strings.Replace(repair, nextRead(t, f.logDir, "input-3"), "", 1)
	directive := strings.Join(strings.Fields(repair), " ")
	if !auditExplanationOnly.MatchString(directive) {
		t.Error("retry prompt did not explicitly limit edits to explanations")
	}
	for _, identity := range []contracts.AuditFindingIdentity{
		{ID: "ALP-002", Quote: "Alpha MUST return the new value."},
		{ID: "ALP-002", Quote: auditReturnClause},
	} {
		if !strings.Contains(repair, identity.ID+`: "`+identity.Quote+`"`) {
			t.Errorf("retry prompt omitted original finding identity %#v", identity)
		}
	}
	if !auditPromptHasExample(repair, contracts.AuditFindingIdentity{
		ID: "ALP-002", Quote: "Alpha MUST return the new value.",
	}) {
		t.Error("retry prompt omitted a parseable repair example for the missing explanation")
	}
	if len(r.Steps) == 5 {
		for i, step := range r.Steps[3:] {
			assertLogFile(t, step.Agent.LogPath, f.root, r.State.Run, "audit", i+1, "auditor")
		}
	}
}

func auditPromptHasExample(prompt string, identity contracts.AuditFindingIdentity) bool {
	for _, line := range strings.Split(prompt, "\n") {
		verdict, err := contracts.ParseAudit(line)
		for _, finding := range verdict.Findings {
			if err == nil && finding.ID == identity.ID && finding.Quote == identity.Quote &&
				finding.Untestable == identity.Untestable && finding.Explanation != "" {
				return true
			}
		}
	}
	return false
}

func Test_RUN_048_RUN_084_AuditRepairRejectsChangedFindingIdentities(t *testing.T) {
	missing := auditValueFinding + "\n" + auditOtherFinding + auditExplanation
	for _, tc := range []struct{ name, replacement string }{
		{"pass", auditCompletePass},
		{"ID", strings.Replace(auditValueFinding, "ALP-002", "ALP-003", 1) + auditExplanation + "\n" + auditOtherFinding + auditExplanation},
		{"quote", auditPrimaryFinding + auditExplanation + "\n" + auditOtherFinding + auditExplanation},
		{"order", auditOtherFinding + auditExplanation + "\n" + auditValueFinding + auditExplanation},
		{"untestable flag", strings.Replace(auditValueFinding, "- ", "- [untestable] ", 1) + auditExplanation + "\n" + auditOtherFinding + auditExplanation},
		{"dropped finding", auditValueFinding + auditExplanation},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := auditFormattingFixture(t, false, missing, tc.replacement, auditCompletePass)
			base := nextGit(t, f.root, "rev-parse", "HEAD")
			r, err := f.run(false)
			assertAuditReturnSteps(t, f, r, []string{"evals", "audit", "audit"})
			assertAuditFormattingBlock(t, f, r, err, base, 1, 0, 1)
		})
	}
}

func assertAuditFormattingBlock(t *testing.T, f nextFixture, r runner.NextResult, err error, base string, phaseCommits, rounds, first int) {
	t.Helper()
	if code, subject, _ := contracts.ErrorCode(err); code != "P09" || subject != nextChange {
		t.Errorf("exhaustion returned %q for %q, want P09 for %s: %v", code, subject, nextChange, err)
	}
	if r.State.Phase != "audit" || r.State.ClaimOID != "" || r.State.Run == "" {
		t.Errorf("exhaustion returned phase=%q claim=%q run=%q, want a blocked audit with its run", r.State.Phase, r.State.ClaimOID, r.State.Run)
	}
	ref := assertSavedAttempt(t, f.root, "next", err)
	if ref == "" {
		return
	}
	phaseHead := nextGit(t, f.root, "rev-parse", ref+"^")
	if commits := nextGit(t, f.root, "rev-list", "--count", base+".."+phaseHead); commits != fmt.Sprint(phaseCommits) {
		t.Errorf("phase commits before block = %s, want %d", commits, phaseCommits)
	}
	assertSavedBlock(t, f.root, "next", nextChange, phaseHead, err)
	saved, readErr := gitstore.ReadAt(f.root, ref, nextChange)
	if readErr != nil {
		t.Fatal(readErr)
	}
	input := nextRead(t, f.logDir, fmt.Sprintf("input-%d", first))
	candidate := nextRead(t, f.logDir, fmt.Sprintf("candidate-%d", first))
	approved, _ := auditFormattingDocument(t, input)
	submitted, wantAudit := auditFormattingDocument(t, candidate)
	merged, mergeErr := workflow.ApplyAuditEdit(approved.Body, submitted.Body)
	if mergeErr != nil {
		t.Fatalf("invalid fixture Audit edit: %v", mergeErr)
	}
	want := strings.TrimSuffix(input, approved.Body) + merged
	if string(saved) != want {
		_, gotAudit := auditFormattingDocument(t, string(saved))
		t.Errorf("saved change differs from the original permitted import\ngot Audit:  %q\nwant Audit: %q", gotAudit, wantAudit)
	}
	if retry := nextRead(t, f.logDir, fmt.Sprintf("input-%d", first+1)); retry != want {
		t.Error("retry did not receive the original permitted Audit edit and unchanged change contents")
	}
	doc, _ := auditFormattingDocument(t, string(saved))
	gotRounds, _ := doc.Frontmatter["audit_rounds"].(int)
	if gotRounds != rounds || doc.Frontmatter["phase"] != "audit" || doc.Frontmatter["run"] != r.State.Run {
		t.Errorf("saved audit identity = %v, want run %q and %d completed rounds", doc.Frontmatter, r.State.Run, rounds)
	}
}

func Test_RUN_084_MatchingUntestableRepairReachesDone(t *testing.T) {
	missing := strings.Replace(auditValueFinding, "- ", "- [untestable] ", 1)
	corrected := missing + " — The current interface cannot observe subsequent calls."
	f := auditFormattingFixture(t, false, missing, corrected)
	r, err := f.run(false)
	assertAuditReturnSteps(t, f, r, []string{"evals", "audit", "audit"})
	if code, _, _ := contracts.ErrorCode(err); code != "P06" || r.State.Phase != "audit" || r.State.ClaimOID != "" {
		t.Errorf("matching untestable repair returned phase=%q claim=%q error=%v, want Done's untestable block", r.State.Phase, r.State.ClaimOID, err)
	}
	doc, audit := auditFormattingDocument(t, nextRead(t, f.root, nextChange))
	questions, _ := contracts.Section(doc.Body, "Questions")
	if audit != corrected || strings.TrimSpace(questions) != corrected {
		t.Errorf("Done did not retain the corrected untestable finding in Audit and Questions: %q, %q", audit, questions)
	}
}
