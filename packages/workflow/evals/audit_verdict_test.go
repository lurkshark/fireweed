package evals_test

import (
	"errors"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/lurkshark/fireweed/packages/assets"
	"github.com/lurkshark/fireweed/packages/contracts"
	"github.com/lurkshark/fireweed/packages/workflow"
)

func assertAuditScope(t *testing.T, root string, required, findings []string) {
	t.Helper()
	gotRequired, gotFindings, err := workflow.AuditScope(root, "manual")
	if err != nil || !sameAuditIDs(gotRequired, required) || !sameAuditIDs(gotFindings, findings) {
		t.Errorf("AuditScope = required %v, findings %v, error %v; want required %v and findings %v",
			gotRequired, gotFindings, err, required, findings)
	}
}

func sameAuditIDs(got, want []string) bool {
	return slices.Equal(slices.Sorted(slices.Values(got)), slices.Sorted(slices.Values(want)))
}

func Test_FLOW_148_AuditScopeUsesApprovedChangeAndProjectedEnforcement(t *testing.T) {
	const frontmatter = "fixes: [ALP-002]\nalready_satisfied: [new:added]\n"
	const added = "### new:added\nAlpha MUST expose a third value.\n\n" +
		"### new:review [review]\nAlpha MUST record a review judgment.\n\n" +
		"### new:quarantine [quarantine: intermittent fixture]\nAlpha MUST expose a fifth value.\n"
	root := blockFixture(t, "", frontmatter, added, "", "")
	hook := readFile(t, root, ".fireweed/eval.sh")
	hook = strings.Replace(hook, `name="ALP-001"`, `name="ALP-001 ALP-002 ALP-003"`, 1)
	write(t, root, ".fireweed/eval.sh", hook)
	commit(t, root, "report coverage and fail-first for approved changes")
	toAudit(t, root)

	full := []string{"ALP-001", "ALP-002", "ALP-003"}
	assertAuditScope(t, root, full, full)

	// A live change edit can still parse while disagreeing with the held approval.
	path := "packages/alpha/SPEC.md"
	spec := readFile(t, root, path)
	write(t, root, path, strings.Replace(spec, "### ALP-002\n", "### ALP-002 [review]\n", 1))
	pending := readFile(t, root, pendingCommitChange)
	edited := strings.Replace(pending, "- ALP-002\n", "- ALP-003\n", 1)
	if edited == pending {
		t.Fatal("fixture did not change the active fixes list")
	}
	write(t, root, pendingCommitChange, edited)
	assertAuditScope(t, root, full, full)
}

func Test_FLOW_148_AuditScopeIncludesEvalFix(t *testing.T) {
	root := evalFixFixture(t, "\n")
	abandonGitIdentity(t, root)
	correctEvalFix(t, root)
	commit(t, root, "prepare corrected eval fixture")
	toAudit(t, root)
	ids := []string{"ALP-001"}
	assertAuditScope(t, root, ids, ids)
}

func rejectedAudit(t *testing.T, root, submission string, check func(string, error)) {
	t.Helper()
	before, err := workflow.Current(root, "manual")
	if err != nil || before.Phase != "audit" {
		t.Fatalf("fixture Current = phase %q, error %v; want held audit", before.Phase, err)
	}
	audit(t, root, submission)
	pending := readFile(t, root, pendingCommitChange)
	for _, op := range []struct {
		name string
		run  func(string) (workflow.Result, error)
	}{
		{"Verify", func(root string) (workflow.Result, error) { return verify(root, false) }},
		{"Done", done},
	} {
		_, err := op.run(root)
		assertErrorCode(t, op.name, err, "P09")
		if check != nil {
			check(op.name, err)
		}
		current, err := workflow.Current(root, "manual")
		if err != nil || current.ClaimOID != before.ClaimOID || current.Phase != before.Phase ||
			current.PhaseBase != before.PhaseBase || head(t, root) != before.Head ||
			current.Change.Document.Frontmatter["audit_rounds"] != before.Change.Document.Frontmatter["audit_rounds"] ||
			readFile(t, root, pendingCommitChange) != pending {
			t.Fatalf("%s changed the claim, HEAD, phase, round count or submission (Current error %v)", op.name, err)
		}
	}
}

func completeAuditPhase(t *testing.T, root, submission, next string) {
	t.Helper()
	audit(t, root, submission)
	if result, err := done(root); err != nil || result.State.Phase != next {
		t.Fatalf("Done with audit %q = phase %q, error %v; want %s", submission, result.State.Phase, err, next)
	}
}

func Test_FLOW_149_MissingAuditExplanationPreservesCauseAndHeldAudit(t *testing.T) {
	const clause = `Alpha MUST return the "revised" value.`
	const finding = `- ALP-001: "` + clause + `"`
	const untestable = `- [untestable] ALP-001: "` + clause + `"`
	const complete = `- ALP-001: "Alpha MUST return" — No assertion checks the returned value.`
	root := blockFixture(t, "", "", "", "### ALP-001\n"+clause+"\n", "")
	toAudit(t, root)
	completeAuditPhase(t, root, finding+" — No assertion checks the revised value.\n", "evals")
	if result, err := done(root); err != nil || result.State.Phase != "audit" ||
		result.State.Change.Document.Frontmatter["audit_rounds"] != 1 {
		t.Fatalf("fixture did not reach re-audit with one round: phase %q, error %v", result.State.Phase, err)
	}

	identity := contracts.AuditFindingIdentity{ID: "ALP-001", Quote: clause}
	for _, tc := range []struct {
		name, body string
		want       []contracts.AuditFindingIdentity
	}{
		{"missing separator", finding + "\n", []contracts.AuditFindingIdentity{identity}},
		{"blank explanation after a complete finding", complete + "\n" + untestable + " — \t\n",
			[]contracts.AuditFindingIdentity{
				{ID: "ALP-001", Quote: "Alpha MUST return"},
				{ID: "ALP-001", Quote: clause, Untestable: true},
			}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rejectedAudit(t, root, tc.body, func(op string, err error) {
				var missing *contracts.MissingAuditExplanationError
				if !errors.As(err, &missing) || !slices.Equal(missing.Findings, tc.want) {
					t.Errorf("%s error %v has missing-explanation cause %#v; want identities %+v", op, err, missing, tc.want)
				}
				if err == nil {
					return
				}
				message := strings.ToLower(err.Error())
				if !strings.Contains(err.Error(), identity.ID) || !strings.Contains(message, "explanation") ||
					!strings.Contains(message, "missing") {
					t.Errorf("%s error does not identify the ID and missing explanation: %v", op, err)
				}
				if !hasAuditRepairExample(err.Error(), identity.ID, identity.Quote) {
					t.Errorf("%s error has no valid finding example with the original quote: %v", op, err)
				}
			})
		})
	}
}

func hasAuditRepairExample(message, id, quote string) bool {
	for _, line := range strings.Split(message, "\n") {
		for _, bullet := range []string{"- ", "- [untestable] "} {
			prefix := bullet + id + ": "
			_, example, found := strings.Cut(line, prefix)
			if !found {
				continue
			}
			parsed, err := contracts.ParseAudit(prefix + strings.TrimRight(example, "`"))
			if err == nil && len(parsed.Findings) == 1 && parsed.Findings[0].Quote == quote {
				return true
			}
		}
	}
	return false
}

func Test_FLOW_150_RejectInvalidAuditVerdictsAndArchiveCompletePass(t *testing.T) {
	const finding = `- ALP-001: "` + newClause + `" — No assertion checks the revised value.`
	for _, tc := range []struct{ name, body string }{
		{"mixed pass and finding", "Checked IDs: ALP-001\nNo findings\n" + finding + "\n"},
		{"mixed pass and discarded finding", "No findings; checked ALP-001\n" +
			`- ALP-999: "Unknown MUST work." — Unknown ID.` + "\n"},
		{"malformed checked ID", "No findings\nChecked IDs: ALP-001, ALP_002\n"},
		{"unknown checked ID", "No findings\nChecked IDs: ALP-001, ALP-999\n"},
		{"only discarded findings", "- ALP-999: \"" + newClause + "\" — Unknown ID.\n" +
			`- ALP-001: "Alpha MUST do something else." — Inexact quote.` + "\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := blockFixture(t, "", "", "", "", "")
			toAudit(t, root)
			rejectedAudit(t, root, tc.body, nil)
		})
	}

	root := blockFixture(t, "", "", "", "", "")
	toAudit(t, root)
	completeAuditPhase(t, root, "\n  No findings  \n Checked IDs:   ALP-001  \n", "impl")
	write(t, root, "packages/alpha/internal/ready", "ready\n")
	if result, err := done(root); err != nil || result.State.Phase != "applied" {
		t.Fatalf("impl Done = phase %q, error %v; want applied", result.State.Phase, err)
	}
	body, _ := contracts.Section(git(t, root, "show", "HEAD:"+archivedCommitChange), "Audit")
	if got := strings.TrimSpace(body); got != "No findings; checked ALP-001" {
		t.Errorf("archived Audit = %q; want a normalized one-line pass", got)
	}
}

const auditExampleFirst = "The audit playbook MUST restrict findings to exact spec clauses without assertions."
const auditExampleSecond = "The audit playbook MUST restrict re-audits to IDs with prior findings."
const auditExampleUntestable = "The author playbook MUST require a user-visible or design basis for Motivation."

// Match the IDs and exact projected clauses used in the embedded examples.
func auditExampleFixture(t *testing.T, untestable bool) string {
	t.Helper()
	firstID, clause, front := "AST-009", auditExampleFirst, "fixes: [ALP-002]\n"
	if untestable {
		firstID, clause, front = "AST-011", auditExampleUntestable, ""
	}
	root := blockFixture(t, "", front, "", "### ALP-001\n"+clause+"\n", "")
	ids := strings.NewReplacer("ALP-001", firstID, "ALP-002", "AST-010", "id_prefix: ALP", "id_prefix: AST")
	oldBase := contracts.SpecHash(contracts.Item{ID: "ALP-001", Body: oldClause})
	newBase := contracts.SpecHash(contracts.Item{ID: firstID, Body: oldClause})
	for _, path := range []string{"packages/alpha/SPEC.md", pendingCommitChange, ".fireweed/eval.sh"} {
		body := ids.Replace(readFile(t, root, path))
		body = strings.Replace(body, "Alpha MUST retain the second behavior.", auditExampleSecond, 1)
		if path == pendingCommitChange {
			body = strings.Replace(body, oldBase, newBase, 1)
		}
		if path == ".fireweed/eval.sh" && !untestable {
			body = strings.Replace(body, `name="AST-009"`, `name="AST-009 AST-010"`, 1)
		}
		write(t, root, path, body)
	}
	commit(t, root, "approve fixture matching the embedded audit clauses")
	toAudit(t, root)
	return root
}

func Test_FLOW_148_FLOW_150_EmbeddedAuditExamplesThroughLifecycle(t *testing.T) {
	book, err := assets.Playbook("audit")
	if err != nil {
		t.Fatal(err)
	}
	explain, err := assets.Explain("P09")
	if err != nil {
		t.Fatal(err)
	}
	fences := regexp.MustCompile("(?ms)^([^\n]+)\n\n(?:~~~|```)markdown[ \t]*\n(.*?)^(?:~~~|```)[ \t]*$")
	full := []string{"AST-009", "AST-010"}
	var priorFinding string
	for _, match := range fences.FindAllStringSubmatch(book, -1) {
		body, ok := contracts.Section(match[2], "Audit")
		if !ok {
			continue
		}
		parsed, err := contracts.ParseAudit(body)
		if err != nil {
			t.Fatalf("parse example %q: %v", match[1], err)
		}
		if len(parsed.Findings) == 1 && !parsed.Findings[0].Untestable {
			priorFinding = body
		}
	}
	if priorFinding == "" {
		t.Fatal("audit playbook lacks the single finding needed to set up re-audit")
	}
	for _, match := range fences.FindAllStringSubmatch(book+"\n"+explain, -1) {
		t.Run(match[1], func(t *testing.T) {
			body, ok := contracts.Section(match[2], "Audit")
			if !ok {
				body = match[2] // The P09 repair example contains the finding line alone.
			}
			parsed, err := contracts.ParseAudit(body)
			if err != nil {
				t.Fatalf("parse example: %v", err)
			}
			untestable := slices.ContainsFunc(parsed.Findings, func(f contracts.AuditFinding) bool { return f.Untestable })
			root := auditExampleFixture(t, untestable)
			if parsed.Pass && strings.Contains(strings.ToLower(match[1]), "re-audit") {
				completeAuditPhase(t, root, priorFinding, "evals")
				if result, err := done(root); err != nil || result.State.Phase != "audit" {
					t.Fatalf("revised evals Done = phase %q, error %v; want audit", result.State.Phase, err)
				}
				audit(t, root, "- AST-010: \""+auditExampleSecond+"\" — Unapproved scope.\n")
				assertAuditScope(t, root, full, []string{"AST-009"})
				rejectedAudit(t, root, "No findings\nChecked IDs: AST-009\n", nil)
				rejectedAudit(t, root, "- AST-010: \""+auditExampleSecond+"\" — No assertion checks this clause.\n", nil)
			}
			audit(t, root, body)
			if _, err := verify(root, false); err != nil {
				t.Fatalf("Verify rejected embedded example: %v", err)
			}
			if untestable {
				_, err := done(root)
				assertErrorCode(t, "untestable example Done", err, "P06")
				change := git(t, root, "show", "HEAD:"+pendingCommitChange)
				questions, _ := contracts.Section(change, "Questions")
				if !strings.Contains(questions, parsed.Findings[0].OriginalLine) {
					t.Errorf("blocking Questions lost the example finding: %q", questions)
				}
				return
			}
			next := "evals"
			if parsed.Pass {
				next = "impl"
			}
			completeAuditPhase(t, root, body, next)
			if !parsed.Pass {
				recorded, _ := contracts.Section(git(t, root, "show", "HEAD:"+pendingCommitChange), "Audit")
				if strings.TrimSpace(recorded) != strings.TrimSpace(body) {
					t.Errorf("recorded Audit = %q; want retained example %q", recorded, body)
				}
			}
		})
	}
}
