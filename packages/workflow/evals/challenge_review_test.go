package evals_test

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/lurkshark/fireweed/packages/checks"
	"github.com/lurkshark/fireweed/packages/contracts"
	"github.com/lurkshark/fireweed/packages/workflow"
)

const (
	challengeWorker   = "impl-agent"
	challengeReviewer = "review-agent"
	challengeAuditor  = "audit-agent"
	workerScript      = ".fireweed/impl-agent.sh"
	reviewerScript    = ".fireweed/review-agent.sh"
	auditorScript     = ".fireweed/audit-agent.sh"
	reviewRationale   = "The saved assertion includes one frame beyond the end."
	secondObligation  = "Alpha MUST create the new output."
	reviewAuditPass   = "Checked IDs: ALP-001, ALP-003\nNo findings\n"
	openFinding       = `- ALP-001: "` + newClause + `" — The expected value is not asserted.`
	closedFinding     = `- ALP-003: "` + secondObligation + `" — The new output is not asserted.`
)

type reviewedFixture struct {
	root, base, originalAudit, attemptOID string
	originalReport                        checks.Report
}

func challengeFixtureForReview(t *testing.T, auditScript, reviewScript string, rounds, priorReturns int) reviewedFixture {
	t.Helper()
	var auditorCommand, auditAgent string
	if auditScript != "" {
		auditorCommand = fmt.Sprintf(`    %s: [sh, %s, "{prompt_file}"]`, challengeAuditor, auditScript)
		auditAgent = "  agent: " + challengeAuditor
	}
	config := fmt.Sprintf(`agent:
  default: %s
  commands:
    %s: [sh, %s, "{prompt_file}"]
%s
    %s: [sh, %s, "{prompt_file}"]
audit:
  max_rounds: %d
%s
challenge:
  reviewer: %s
`, challengeWorker, challengeWorker, workerScript, auditorCommand, challengeReviewer, reviewScript, rounds, auditAgent, challengeReviewer)
	root := blockFixture(t, config, "", "### new:output\n"+secondObligation+"\n", "", "")
	write(t, root, challengeReady, "0\n")
	write(t, root, challengeRetired, "baseline implementation file\n")
	write(t, root, ".fireweed/eval.sh", `#!/bin/sh
if [ "$1" = beta ]; then
  printf '<testsuite><testcase name="BET-001"/></testsuite>' > "$2"
  exit 0
fi
eval=packages/alpha/evals/frozen.sh
head -n 1 "$eval"
code=0
printf '<testsuite>' > "$2"
for id in ALP-001 ALP-002 ALP-003; do
  outcome=''
  sh "$eval" "$id"
  case $? in
    0) ;;
    77) outcome='<skipped/>' ;;
    *) outcome='<failure/>'; code=1 ;;
  esac
  printf '<testcase name="%s">%s</testcase>' "$id" "$outcome" >> "$2"
done
printf '</testsuite>' >> "$2"
exit "$code"
`)
	write(t, root, ".fireweed/boundaries.sh", `#!/bin/sh
if [ -f packages/alpha/internal/forbidden ]; then
  printf 'alpha: forbidden dependency after replay\n'
  exit 1
fi
`)
	commit(t, root, "approve the review fixture")
	f := reviewedFixture{root: root, base: head(t, root)}
	start(t, root)
	write(t, root, challengeEval, reviewEval("original fail-first", "48001", "exit 0", "test -f "+challengeAdded))
	for round := 0; ; round++ {
		evals, err := done(root)
		if err != nil || evals.State.Phase != "audit" {
			t.Fatalf("original evals Done = phase %q, error %v", evals.State.Phase, err)
		}
		if round == priorReturns {
			f.originalReport = evals.Reports["alpha"]
			break
		}
		completeAuditPhase(t, root, openFinding+"\n", "evals")
	}
	completeAuditPhase(t, root, reviewAuditPass, "impl")
	f.originalAudit = head(t, root)
	write(t, root, challengeReady, "48000\n")
	git(t, root, "add", "--", challengeReady)
	write(t, root, challengeAdded, "saved output\n")
	if err := os.Remove(filepath.Join(root, challengeRetired)); err != nil {
		t.Fatal(err)
	}
	putChallengeNotes(t, root, challengeNotes(t, challengeEvidence()))
	result, err := doneAs(root, challengeWorker)
	assertErrorCode(t, "save the challenge", err, "P06")
	if result.PendingChallenge == nil || result.PendingChallenge.AttemptOID == "" {
		t.Fatalf("fixture did not save the original implementation: %+v, %v", result.PendingChallenge, err)
	}
	f.attemptOID = result.PendingChallenge.AttemptOID
	f.assertReport(t, f.originalReport, "original fail-first", "fail", "pass", "fail")
	return f
}

func newReviewedFixture(t *testing.T) reviewedFixture {
	t.Helper()
	return challengeFixtureForReview(t, auditorScript, reviewerScript, 2, 0)
}

func reviewEval(label, want, retained, third string) string {
	return fmt.Sprintf(`# %s
case "$1" in
  ALP-001) test "$(cat %s)" = %s ;;
  ALP-002) %s ;;
  ALP-003) %s ;;
esac
`, label, challengeReady, want, retained, third)
}

func correctedReviewEval() string {
	return reviewEval("correction fail-first", "48000", "exit 0", "test -f "+challengeAdded)
}

func doneAs(root, alias string) (workflow.Result, error) {
	req := request(root)
	req.AgentAlias = alias
	if alias != "" {
		req.Agent = "sh"
	}
	return workflow.Done(context.Background(), req)
}

func (f reviewedFixture) decision(disposition string) workflow.ReviewRequest {
	return workflow.ReviewRequest{
		Root: f.root, Change: "manual", Reviewer: challengeReviewer,
		AttemptOID: f.attemptOID, Disposition: disposition, Rationale: reviewRationale,
	}
}

func (f reviewedFixture) review(t *testing.T, disposition, phase string) workflow.State {
	t.Helper()
	state, err := workflow.Review(context.Background(), f.decision(disposition))
	if err != nil || state.Phase != phase || state.ClaimOID == "" {
		t.Fatalf("Review(%s) = phase %q, claim %q, error %v; want held %s",
			disposition, state.Phase, state.ClaimOID, err, phase)
	}
	held, err := workflow.Current(f.root, "manual")
	if err != nil || held.ClaimOID != state.ClaimOID || held.Phase != phase || held.PhaseBase != head(t, f.root) {
		t.Fatalf("Current after review = phase %q, claim %q, base %q, error %v",
			held.Phase, held.ClaimOID, held.PhaseBase, err)
	}
	return state
}

func (f reviewedFixture) assertReport(t *testing.T, report checks.Report, label string, results ...string) {
	t.Helper()
	if !strings.Contains(report.Stdout, label) || len(report.Cases) != len(results) {
		t.Fatalf("report for %s = %+v; want %d cases", label, report, len(results))
	}
	for i, c := range report.Cases {
		id := fmt.Sprintf("ALP-%03d", i+1)
		if c.Result != results[i] || !slices.Equal(c.IDs, []string{id}) {
			t.Errorf("report for %s has %+v; want %s %s", label, c, id, results[i])
		}
	}
}

func (f reviewedFixture) assertRecord(t *testing.T, disposition string) {
	t.Helper()
	text := git(t, f.root, "show", "HEAD:"+pendingCommitChange)
	for _, want := range []string{challengeReviewer, disposition, f.attemptOID, reviewRationale} {
		if !strings.Contains(text, want) {
			t.Errorf("committed review is missing %q", want)
		}
	}
	if got := git(t, f.root, "rev-parse", challengeAttempt); got != f.attemptOID {
		t.Errorf("original saved attempt %s changed to %s", f.attemptOID, got)
	}
}

func refuseReview(t *testing.T, req workflow.ReviewRequest, why string) {
	t.Helper()
	before := recoveryRepoState(t, req.Root)
	if _, err := workflow.Review(context.Background(), req); err == nil {
		t.Errorf("Review accepted %s", why)
	}
	if after := recoveryRepoState(t, req.Root); !slices.Equal(before, after) {
		t.Errorf("Review of %s changed HEAD, refs, index, or working files", why)
	}
}

func Test_FLOW_162_ReviewChecksAdmissionAndRecordsDecision(t *testing.T) {
	f := newReviewedFixture(t)
	req := f.decision("implementation")
	for _, fault := range []struct {
		name string
		edit func(*workflow.ReviewRequest)
	}{
		{"wrong reviewer", func(req *workflow.ReviewRequest) { req.Reviewer = challengeAuditor }},
		{"no reviewer", func(req *workflow.ReviewRequest) { req.Reviewer = "" }},
		{"the implementation worker", func(req *workflow.ReviewRequest) { req.Reviewer = challengeWorker }},
		{"stale OID", func(req *workflow.ReviewRequest) { req.AttemptOID = f.originalAudit }},
		{"blank rationale", func(req *workflow.ReviewRequest) { req.Rationale = " \t\n" }},
		{"unknown disposition", func(req *workflow.ReviewRequest) { req.Disposition = "ignore" }},
	} {
		bad := req
		fault.edit(&bad)
		refuseReview(t, bad, fault.name)
	}
	write(t, f.root, "scratch.txt", "operator work\n")
	refuseReview(t, req, "dirty checkout")
	if err := os.Remove(filepath.Join(f.root, "scratch.txt")); err != nil {
		t.Fatal(err)
	}

	linked := filepath.Join(t.TempDir(), "linked")
	git(t, f.root, "worktree", "add", "-b", "review-fixture-claim", linked, f.originalAudit)
	start(t, linked)
	refuseReview(t, req, "claim in another worktree")
	if err := workflow.Release(linked, "manual"); err != nil {
		t.Fatal(err)
	}

	eligibilityChange(t, f.root, 0, "earlier", "alpha", "", "")
	commit(t, f.root, "queue earlier eligible work")
	refuseReview(t, req, "change that is not the eligible queue head")
	git(t, f.root, "revert", "--no-edit", "HEAD")

	config := readFile(t, f.root, "fireweed.yaml")
	write(t, f.root, "fireweed.yaml", strings.Replace(config, reviewerScript, ".fireweed/replacement-reviewer.sh", 1))
	commit(t, f.root, "replace the reviewer command after saving the challenge")
	refuseReview(t, req, "reviewer command changed from the saved attempt's approval")
	git(t, f.root, "revert", "--no-edit", "HEAD")

	f.review(t, "implementation", "impl")
	f.assertRecord(t, "implementation")
}

func Test_FLOW_162_ReviewRefusesAliasOfWorkerCommand(t *testing.T) {
	f := challengeFixtureForReview(t, auditorScript, workerScript, 2, 0)
	refuseReview(t, f.decision("implementation"), "configured reviewer using the same command as the worker")
}

func Test_FLOW_163_ReviewDispositions(t *testing.T) {
	t.Run("implementation", func(t *testing.T) {
		f := newReviewedFixture(t)
		frozen := readFile(t, f.root, challengeEval)
		f.review(t, "implementation", "impl")
		f.assertRestoredWork(t)
		if got := readFile(t, f.root, challengeEval); got != frozen {
			t.Errorf("implementation verdict changed frozen eval to %q", got)
		}
		before := head(t, f.root)
		_, err := done(f.root)
		assertErrorCode(t, "Done with the original implementation defect", err, "E01")
		if head(t, f.root) != before {
			t.Error("failing original implementation advanced")
		}
	})
	t.Run("spec", func(t *testing.T) {
		f := newReviewedFixture(t)
		_, err := workflow.Review(context.Background(), f.decision("spec"))
		assertErrorCode(t, "spec-conflict Review", err, "P06")
		f.assertRecord(t, "spec")
		committed := recoveryDoc(t, git(t, f.root, "show", "HEAD:"+pendingCommitChange))
		if questions := recoverySection(committed, "Questions"); !strings.Contains(questions, reviewRationale) {
			t.Errorf("spec-conflict Questions = %q; want the rationale", questions)
		}
		entry := statusEntry(t, status(t, f.root), "0001-manual")
		if entry.Blocked == "" || entry.PendingChallenge != nil {
			t.Errorf("spec conflict must stay blocked with a resolved review: %+v", entry)
		}
		f.assertBaseline(t)
		refuseReview(t, f.decision("spec"), "duplicate decision on a clean checkout")
	})
	t.Run("eval", func(t *testing.T) {
		f := newReviewedFixture(t)
		frozen := readFile(t, f.root, challengeEval)
		f.review(t, "eval", "evals")
		f.assertBaseline(t)
		if got := readFile(t, f.root, challengeEval); got != frozen {
			t.Errorf("opening correction changed the disputed eval to %q", got)
		}
	})
}

func (f reviewedFixture) assertBaseline(t *testing.T) {
	t.Helper()
	if got := readFile(t, f.root, challengeReady); got != "0\n" {
		t.Errorf("correction implementation baseline = %q; want 0", got)
	}
	if got := readFile(t, f.root, challengeRetired); got != "baseline implementation file\n" {
		t.Errorf("correction lost baseline file: %q", got)
	}
	if _, err := os.Stat(filepath.Join(f.root, challengeAdded)); !os.IsNotExist(err) {
		t.Errorf("saved implementation is present on the baseline: %v", err)
	}
}

func (f reviewedFixture) assertRestoredWork(t *testing.T) {
	t.Helper()
	if got := readFile(t, f.root, challengeReady); got != "48000\n" {
		t.Errorf("restored implementation = %q; want 48000", got)
	}
	if got := readFile(t, f.root, challengeAdded); got != "saved output\n" {
		t.Errorf("restored addition = %q; want saved output", got)
	}
	if _, err := os.Stat(filepath.Join(f.root, challengeRetired)); !os.IsNotExist(err) {
		t.Errorf("saved deletion was not restored: %v", err)
	}
}

func Test_FLOW_164_ReviewRequiresIndependentAuditAndRemainingReturn(t *testing.T) {
	for _, tc := range []struct {
		name, command string
		count, used   int
		disable       bool
	}{
		{"no independent auditor", "", 2, 0, false},
		{"auditor shares worker command", workerScript, 2, 0, false},
		{"exhausted allowance", auditorScript, 1, 1, false},
		{"disabled audit", auditorScript, 2, 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := challengeFixtureForReview(t, tc.command, reviewerScript, tc.count, tc.used)
			if tc.disable {
				config := readFile(t, f.root, "fireweed.yaml")
				write(t, f.root, "fireweed.yaml", strings.Replace(config, "audit:\n", "audit:\n  enabled: false\n", 1))
				commit(t, f.root, "disable audit after the original passing audit")
			}
			refuseReview(t, f.decision("eval"), tc.name)
			entry := statusEntry(t, status(t, f.root), "0001-manual")
			assertChallengeIdentity(t, entry.PendingChallenge, challengeAttempt, f.attemptOID)
			if entry.AuditRounds != tc.used {
				t.Errorf("refused review changed rounds to %d; want %d", entry.AuditRounds, tc.used)
			}
		})
	}
}

func Test_FLOW_164_CorrectionRetainsOriginalAuditAndReportsAcrossReacquisition(t *testing.T) {
	f := challengeFixtureForReview(t, auditorScript, reviewerScript, 2, 1)
	held := f.review(t, "eval", "evals")
	if held.Change.Document.Frontmatter["audit_rounds"] != 2 {
		t.Errorf("opening correction did not consume one audit return: %+v", held.Change.Document.Frontmatter)
	}
	f.assertRecord(t, "eval")
	if err := workflow.Release(f.root, "manual"); err != nil {
		t.Fatal(err)
	}
	if reacquired := start(t, f.root); reacquired.Run != held.Run || reacquired.Phase != "evals" {
		t.Errorf("reacquired correction state = %s/%s; want %s/evals", reacquired.Run, reacquired.Phase, held.Run)
	}
	result := f.correct(t)
	f.assertReport(t, result.Reports["alpha"], "correction fail-first", "fail", "pass", "fail")
	run := filepath.Join(f.root, ".fireweed", "runs", held.Run)
	for _, want := range []checks.Report{f.originalReport, result.Reports["alpha"]} {
		found := false
		err := filepath.WalkDir(run, func(path string, entry fs.DirEntry, err error) error {
			if err == nil && !entry.IsDir() && entry.Name() == "alpha.json" {
				found = found || reflect.DeepEqual(readRetainedReport(t, path), want)
			}
			return err
		})
		if err != nil || !found {
			t.Errorf("retained run evidence missing report with stdout %q: %v", want.Stdout, err)
		}
	}
	original := recoveryDoc(t, git(t, f.root, "show", f.originalAudit+":"+pendingCommitChange))
	preserved := git(t, f.root, "show", "HEAD:"+pendingCommitChange)
	for _, part := range []string{"Audit", "Provenance"} {
		for _, line := range strings.Split(recoverySection(original, part), "\n") {
			if !strings.Contains(preserved, line) {
				t.Errorf("correction lost original %s line %q", part, line)
			}
		}
	}
	f.assertRecord(t, "eval")
}

func (f reviewedFixture) correct(t *testing.T) workflow.Result {
	t.Helper()
	write(t, f.root, challengeEval, correctedReviewEval())
	result, err := doneAs(f.root, challengeWorker)
	if err != nil || result.State.Phase != "audit" {
		t.Fatalf("corrected evals Done = phase %q, error %v; want audit", result.State.Phase, err)
	}
	if got := git(t, f.root, "show", "HEAD:"+challengeEval); got != strings.TrimSpace(correctedReviewEval()) {
		t.Errorf("correction was not committed before audit: %q", got)
	}
	return result
}

func Test_FLOW_165_CorrectionScopeAndEvidence(t *testing.T) {
	f := newReviewedFixture(t)
	held := f.review(t, "eval", "evals")
	document := readFile(t, f.root, pendingCommitChange)
	for _, tc := range []struct {
		name, path, contents, code, subject string
	}{
		{"different eval", "packages/alpha/evals/other.sh", "exit 0\n", "Z01", "packages/alpha/evals/other.sh"},
		{"baseline implementation", challengeReady, "48000\n", "Z01", challengeReady},
		{"interface", "packages/alpha/api.go", "package alpha // change\n", "Z01", "packages/alpha/api.go"},
		{"lost coverage", challengeEval, reviewEval("suppressed", "48000", "exit 77", "test -f "+challengeAdded), "C10", "ALP-002"},
		{"passing coverage now failing", challengeEval, reviewEval("regression", "48000", "exit 1", "test -f "+challengeAdded), "", ""},
		{"missing disputed fail-first", challengeEval, reviewEval("no first failure", "0", "exit 0", "test -f "+challengeAdded), "P2-01", "ALP-001"},
		{"missing other fail-first", challengeEval, reviewEval("no third failure", "48000", "exit 0", "exit 0"), "P2-01", "ALP-003"},
		{"edited obligations", pendingCommitChange, strings.Replace(document, newClause, "Alpha MUST return a different value.", 1), "P03", ""},
		{"edited review record", pendingCommitChange, strings.Replace(document, reviewRationale, "Worker changed the review.", 1), "P03", ""},
		{"invented challenge state", pendingCommitChange, strings.Replace(document, "phase: evals", "phase: evals\npending_challenge: {}", 1), "P03", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.path == pendingCommitChange && tc.contents == document {
				t.Fatal("fixture did not edit the change")
			}
			original, readErr := os.ReadFile(filepath.Join(f.root, tc.path))
			write(t, f.root, tc.path, tc.contents)
			defer func() {
				if os.IsNotExist(readErr) {
					if err := os.Remove(filepath.Join(f.root, tc.path)); err != nil {
						t.Error(err)
					}
				} else if readErr != nil {
					t.Error(readErr)
				} else {
					write(t, f.root, tc.path, string(original))
				}
			}()
			for _, op := range []struct {
				name string
				run  func(string) (workflow.Result, error)
			}{{"Verify", func(root string) (workflow.Result, error) { return verify(root, false) }}, {"Done", done}} {
				result, err := op.run(f.root)
				if err == nil {
					t.Fatalf("%s accepted %s", op.name, tc.name)
				}
				if tc.code != "" {
					assertErrorCode(t, op.name, err, tc.code)
				}
				if _, subject, _ := contracts.ErrorCode(err); tc.subject != "" && subject != tc.subject {
					t.Errorf("%s error subject = %q; want %s", op.name, subject, tc.subject)
				}
				if tc.code == "Z01" && len(result.Reports) != 0 {
					t.Errorf("%s ran evals before rejecting forbidden edits", op.name)
				}
				if head(t, f.root) != held.Head {
					t.Fatalf("%s committed despite %s", op.name, tc.name)
				}
			}
		})
	}
	putChallengeNotes(t, f.root, "\nCorrected the inclusive end-frame assertion.\n")
	f.correct(t)
	f.assertBaseline(t)
}

func Test_FLOW_035_CorrectionAuditDiscardsClosedIDFindings(t *testing.T) {
	f := newReviewedFixture(t)
	f.review(t, "eval", "evals")
	f.correct(t)
	assertAuditScope(t, f.root, []string{"ALP-001", "ALP-003"}, []string{"ALP-001"})
	audit(t, f.root, closedFinding+"\n")
	before := recoveryRepoState(t, f.root)
	_, err := doneAs(f.root, challengeAuditor)
	assertErrorCode(t, "correction audit with closed-ID findings only", err, "P09")
	if !slices.Equal(before, recoveryRepoState(t, f.root)) {
		t.Error("discarded findings advanced or rewrote the audit")
	}
	audit(t, f.root, closedFinding+"\n"+openFinding+"\n")
	result, err := doneAs(f.root, challengeAuditor)
	if err != nil || result.State.Phase != "evals" {
		t.Fatalf("correction audit with open finding = phase %q, error %v", result.State.Phase, err)
	}
	record := recoverySection(result.State.Change.Document, "Audit")
	if !strings.Contains(record, openFinding) || strings.Contains(record, closedFinding) {
		t.Errorf("correction audit retained the wrong findings: %q", record)
	}
	if rounds := result.State.Change.Document.Frontmatter["audit_rounds"]; rounds != 2 {
		t.Errorf("audit return count = %v; want 2", rounds)
	}
	f.correct(t)
	assertAuditScope(t, f.root, []string{"ALP-001", "ALP-003"}, []string{"ALP-001"})
}

func Test_FLOW_166_ReplayRequiresFreshIndependentCompleteAudit(t *testing.T) {
	f := newReviewedFixture(t)
	f.review(t, "eval", "evals")
	f.correct(t)
	assertAuditScope(t, f.root, []string{"ALP-001", "ALP-003"}, []string{"ALP-001"})
	f.assertReplayUnavailable(t)
	before := recoveryRepoState(t, f.root)
	if _, err := doneAs(f.root, challengeAuditor); err == nil {
		t.Fatal("the prior pass authorized replay without a fresh audit submission")
	}
	if !slices.Equal(before, recoveryRepoState(t, f.root)) {
		t.Fatal("audit without a fresh submission changed the repository")
	}
	audit(t, f.root, reviewAuditPass)
	labelOnly := request(f.root)
	labelOnly.Agent = challengeAuditor
	before = recoveryRepoState(t, f.root)
	if _, err := workflow.Done(context.Background(), labelOnly); err == nil ||
		!slices.Equal(before, recoveryRepoState(t, f.root)) {
		t.Fatal("a provenance label alone authorized the correction audit")
	}
	for _, tc := range []struct{ name, agent, submission string }{
		{"manual pass", "", reviewAuditPass},
		{"implementation worker pass", challengeWorker, reviewAuditPass},
		{"reviewer pass", challengeReviewer, reviewAuditPass},
		{"partial audit by the independent auditor", challengeAuditor, "Checked IDs: ALP-001\nNo findings\n"},
	} {
		audit(t, f.root, tc.submission)
		before := recoveryRepoState(t, f.root)
		if _, err := doneAs(f.root, tc.agent); err == nil {
			t.Errorf("Done accepted %s", tc.name)
		}
		if !slices.Equal(before, recoveryRepoState(t, f.root)) {
			t.Fatalf("%s changed the held audit", tc.name)
		}
		f.assertReplayUnavailable(t)
	}
	f.passCorrectionAudit(t)
}

func Test_FLOW_166_DisablingAuditAfterCorrectionPreventsReplay(t *testing.T) {
	f := newReviewedFixture(t)
	f.review(t, "eval", "evals")
	f.correct(t)
	if err := workflow.Release(f.root, "manual"); err != nil {
		t.Fatal(err)
	}
	config := readFile(t, f.root, "fireweed.yaml")
	write(t, f.root, "fireweed.yaml", strings.Replace(config, "audit:\n", "audit:\n  enabled: false\n", 1))
	commit(t, f.root, "disable audit after opening and correcting the reviewed eval")
	held := start(t, f.root)
	settings, _ := held.Snapshot.Config["audit"].(map[string]any)
	if held.Phase != "audit" || settings["enabled"] != false {
		t.Fatalf("fixture requires held correction audit with audit disabled: phase %q, audit settings %v", held.Phase, settings)
	}
	audit(t, f.root, reviewAuditPass)
	if result, err := doneAs(f.root, challengeAuditor); err == nil {
		t.Errorf("Done accepted a correction audit with auditing disabled and returned phase %q", result.State.Phase)
	}
	f.assertReplayUnavailable(t)
	f.assertBaseline(t)
}

func (f reviewedFixture) assertReplayUnavailable(t *testing.T) {
	t.Helper()
	before := recoveryRepoState(t, f.root)
	if pending, err := workflow.PendingReplay(f.root, "manual"); err != nil || pending != nil {
		t.Errorf("PendingReplay before a valid correction audit = %+v, %v; want none", pending, err)
	}
	if _, err := workflow.ResumeReplay(context.Background(), f.root, "manual"); err == nil {
		t.Error("ResumeReplay authorized replay without a fresh audit")
	}
	if !slices.Equal(before, recoveryRepoState(t, f.root)) {
		t.Fatal("replay before a valid audit changed repository state")
	}
}

func (f reviewedFixture) passCorrectionAudit(t *testing.T) {
	t.Helper()
	audit(t, f.root, reviewAuditPass)
	result, err := doneAs(f.root, challengeAuditor)
	if err != nil {
		t.Fatalf("independent correction audit: %v", err)
	}
	if rounds := result.State.Change.Document.Frontmatter["audit_rounds"]; rounds != 1 {
		t.Errorf("passing audit changed rounds to %v; want 1", rounds)
	}
	f.assertPendingReplay(t)
	f.assertBaseline(t)
}

func (f reviewedFixture) assertPendingReplay(t *testing.T) {
	t.Helper()
	pending, err := workflow.PendingReplay(f.root, "manual")
	if err != nil {
		t.Fatalf("PendingReplay: %v", err)
	}
	assertChallengeIdentity(t, pending, challengeAttempt, f.attemptOID)
	entry := statusEntry(t, status(t, f.root), "0001-manual")
	assertChallengeIdentity(t, entry.PendingReplay, challengeAttempt, f.attemptOID)
}

func Test_FLOW_166_CorrectionAuditRetainsBlockingRules(t *testing.T) {
	for _, tc := range []struct {
		name string
		max  int
		line string
	}{
		{"untestable clause", 2, strings.Replace(openFinding, "- ", "- [untestable] ", 1)},
		{"round allowance used by review", 1, openFinding},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := challengeFixtureForReview(t, auditorScript, reviewerScript, tc.max, 0)
			f.review(t, "eval", "evals")
			f.correct(t)
			audit(t, f.root, tc.line+"\n")
			blocked, err := doneAs(f.root, challengeAuditor)
			assertErrorCode(t, "blocked correction audit", err, "P06")
			doc := blocked.State.Change.Document
			if !strings.Contains(recoverySection(doc, "Questions"), tc.line) ||
				doc.Frontmatter["audit_rounds"] != 1 || blocked.State.ClaimOID != "" {
				t.Errorf("correction audit lost its blocking Questions or round count: %+v", blocked.State)
			}
			f.assertReplayUnavailable(t)
		})
	}
}

func Test_FLOW_167_ReplayRetainsAttemptOnConflictAndRequiresFullVerification(t *testing.T) {
	f := newReviewedFixture(t)
	f.review(t, "eval", "evals")
	putChallengeNotes(t, f.root, "\nReviewed eval correction.\n")
	f.correct(t)
	beforeAudit := recoverySection(recoveryDoc(t, git(t, f.root, "show", "HEAD:"+pendingCommitChange)), "Provenance")
	f.passCorrectionAudit(t)
	auditedProvenance := recoverySection(recoveryDoc(t, git(t, f.root, "show", "HEAD:"+pendingCommitChange)), "Provenance")
	if entry, ok := strings.CutPrefix(auditedProvenance, beforeAudit+"\n"); !ok || !strings.HasPrefix(entry, "- audit ") {
		t.Fatalf("fixture correction audit did not append fresh provenance: %q", auditedProvenance)
	}

	before := recoveryRepoState(t, f.root)
	if _, err := done(f.root); err == nil || !slices.Equal(before, recoveryRepoState(t, f.root)) {
		t.Fatal("ordinary Done advanced pending replay")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := workflow.ResumeReplay(ctx, f.root, "manual"); err == nil {
		t.Error("cancelled replay reported success")
	}
	if !slices.Equal(before, recoveryRepoState(t, f.root)) {
		t.Fatal("pre-cancelled replay changed the repository")
	}
	f.assertPendingReplay(t)

	write(t, f.root, challengeAdded, "independent addition at the same path\n")
	commit(t, f.root, "add a conflicting implementation file")
	conflictHead := head(t, f.root)
	attempts := attemptRefs(t, f.root)
	if _, err := workflow.ResumeReplay(context.Background(), f.root, "manual"); err == nil {
		t.Fatal("replay overwrote an incompatible implementation change")
	}
	if head(t, f.root) != conflictHead || attemptRefs(t, f.root) != attempts ||
		readFile(t, f.root, challengeAdded) != "independent addition at the same path\n" ||
		readFile(t, f.root, challengeReady) != "0\n" ||
		readFile(t, f.root, challengeRetired) != "baseline implementation file\n" ||
		git(t, f.root, "--no-optional-locks", "status", "--porcelain") != "" {
		t.Fatal("conflicting replay moved HEAD, changed the saved attempt, or partially applied the patch")
	}
	f.assertPendingReplay(t)
	git(t, f.root, "revert", "--no-edit", "HEAD")
	write(t, f.root, "unrelated.txt", "retained independent work\n")
	commit(t, f.root, "add compatible independent work")

	// Interrupt claim publication with an ordinary Git ref transaction.
	replayBase := head(t, f.root)
	const claim = "refs/fireweed/claims/manual"
	claimOID := git(t, f.root, "for-each-ref", "--format=%(objectname)", claim)
	if claimOID == "" {
		claimOID = strings.Repeat("0", len(replayBase))
	}
	if err := withGitRefLocked(t, f.root, claim, claimOID, func() error {
		_, err := workflow.ResumeReplay(context.Background(), f.root, "manual")
		return err
	}); err == nil {
		t.Fatal("ResumeReplay succeeded while its claim ref was locked")
	}
	if got := attemptRefs(t, f.root); got != attempts {
		t.Fatalf("interrupted replay changed saved attempts: %q; want %q", got, attempts)
	}
	if got := git(t, f.root, "log", "--format=%H", replayBase+"..HEAD", "--",
		challengeReady, challengeRetired, challengeAdded, archivedCommitChange); got != "" {
		t.Fatalf("interrupted replay committed application work: %s", got)
	}
	f.assertPendingReplay(t)

	replayed, err := workflow.ResumeReplay(context.Background(), f.root, "manual")
	if err != nil || replayed.Phase != "impl" || replayed.ClaimOID == "" {
		t.Fatalf("retry replay = phase %q, claim %q, error %v", replayed.Phase, replayed.ClaimOID, err)
	}
	f.assertRestoredWork(t)
	f.assertRecord(t, "eval")
	working := recoveryDoc(t, readFile(t, f.root, pendingCommitChange))
	if got := recoverySection(working, "Provenance"); got != auditedProvenance {
		t.Errorf("working Provenance after replay = %q; want the complete audited record %q", got, auditedProvenance)
	}
	if got := readFile(t, f.root, "unrelated.txt"); got != "retained independent work\n" {
		t.Errorf("replay changed independent work: %q", got)
	}
	if got := readFile(t, f.root, challengeEval); got != correctedReviewEval() {
		t.Errorf("replay overwrote corrected eval: %q", got)
	}
	if committed := git(t, f.root, "show", "HEAD:"+challengeReady); committed != "0" {
		t.Errorf("replay committed saved implementation before verification: %q", committed)
	}

	write(t, f.root, "packages/alpha/internal/forbidden", "fail boundaries\n")
	if _, err := verify(f.root, true); err != nil {
		t.Fatalf("quick Verify of the combined tree: %v", err)
	}
	base := head(t, f.root)
	result, err := doneAs(f.root, challengeWorker)
	assertErrorCode(t, "full Done after replay", err, "X01")
	if head(t, f.root) != base || len(result.Reports["beta"].Cases) == 0 {
		t.Fatal("failed full verification advanced the change or skipped dependent evals")
	}
	if err := os.Remove(filepath.Join(f.root, "packages/alpha/internal/forbidden")); err != nil {
		t.Fatal(err)
	}
	result, err = doneAs(f.root, challengeWorker)
	if err != nil || result.State.Phase != "applied" {
		t.Fatalf("replayed impl Done = phase %q, error %v", result.State.Phase, err)
	}
	f.assertReport(t, result.Reports["alpha"], "correction fail-first", "pass", "pass", "pass")
	if got := git(t, f.root, "diff-tree", "--no-commit-id", "--name-only", "-r", "HEAD", "--", challengeEval); got != "" {
		t.Errorf("application commit includes corrected eval: %q", got)
	}
	if archive := readFile(t, f.root, archivedCommitChange); !strings.Contains(archive, reviewRationale) ||
		!strings.Contains(archive, f.attemptOID) || strings.Contains(archive, challengeEvidence()["reproduction"]) {
		t.Error("archive lost review history or imported saved challenge evidence")
	}
	history, err := checks.History(f.root, f.base+"..HEAD")
	if err != nil || len(history.Diagnostics) != 0 || len(history.Squashed) != 0 {
		t.Errorf("History of replay and application, including frozen-eval H02 checks = %+v, %v", history, err)
	}
}
