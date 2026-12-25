package evals_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/lurkshark/fireweed/packages/contracts"
	"github.com/lurkshark/fireweed/packages/workflow"
)

const challengeEval = "packages/alpha/evals/frozen.sh"
const challengeReady = "packages/alpha/internal/ready"
const challengeRetired = "packages/alpha/internal/retired.txt"
const challengeAdded = "packages/alpha/internal/new.txt"
const challengeAttempt = "refs/fireweed/attempts/manual/1"
const frozenAssertion = `test "$(cat packages/alpha/internal/ready 2>/dev/null)" = 48001` + "\n"

func challengeEvidence() map[string]string {
	return map[string]string{
		"id": "ALP-001", "path": challengeEval, "assertion": "the last frame is included",
		"expected": "48001 frames per frozen assertion", "observed": "48000 frames at fixture EOF",
		"reproduction": "Run sh packages/alpha/evals/frozen.sh and inspect the returned frame count.",
	}
}

func challengeNotes(t *testing.T, fields map[string]string) string {
	t.Helper()
	data, err := json.MarshalIndent(fields, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	return "\nImplementation investigation.\n\n```fireweed-challenge\n" + string(data) + "\n```\n"
}

func putChallengeNotes(t *testing.T, root, notes string) {
	t.Helper()
	editRecoveryChange(t, root, func(doc *contracts.Document) {
		doc.Body = contracts.ReplaceSection(doc.Body, "Notes", notes)
	})
}

func holdChallengeImpl(t *testing.T, kind string) (string, workflow.State) {
	t.Helper()
	config := ""
	if kind == "unaudited" {
		config = "audit:\n  enabled: false\n"
	}
	added := ""
	if kind == "spec" {
		added = "### new:review [review]\nAlpha MUST record a review judgment.\n"
	}
	root := blockFixture(t, config, "", added, "", "")
	if kind == "fix" {
		editRecoveryChange(t, root, func(doc *contracts.Document) {
			delete(doc.Frontmatter, "bases")
			doc.Frontmatter["fixes"] = []string{"ALP-001"}
			doc.Body = contracts.ReplaceSection(doc.Body, "Modified", "\n\n")
		})
	}
	write(t, root, challengeRetired, "baseline implementation file\n")
	write(t, root, challengeReady, "0\n")
	hook := readFile(t, root, ".fireweed/eval.sh")
	hook = strings.Replace(hook, `[ -f packages/alpha/internal/ready ]`, "sh "+challengeEval, 1)
	write(t, root, ".fireweed/eval.sh", hook)
	write(t, root, "packages/beta/evals/foreign.sh", "exit 0\n")
	commit(t, root, "approve the challenge fixture")
	start(t, root)
	write(t, root, challengeEval, frozenAssertion)
	putChallengeNotes(t, root, "\nCommitted baseline notes.\n")
	if kind == "unaudited" {
		result, err := done(root)
		if err != nil || result.State.Phase != "impl" {
			t.Fatalf("unaudited fixture evals Done = %q, %v", result.State.Phase, err)
		}
		return root, result.State
	}
	result, err := done(root)
	if err != nil || result.State.Phase != "audit" {
		t.Fatalf("fixture evals Done = %q, %v", result.State.Phase, err)
	}
	completeAuditPhase(t, root, "Checked IDs: ALP-001\nNo findings\n", "impl")
	held, err := workflow.Current(root, "manual")
	if err != nil || held.Head != held.PhaseBase || held.ClaimOID == "" {
		t.Fatalf("fixture did not hold the committed implementation phase: %v", err)
	}
	return root, held
}

func Test_FLOW_159_RejectsInvalidChallengeWithoutChangingHeldImpl(t *testing.T) {
	type invalidChallenge struct {
		name, field, value string
		missing            bool
	}
	var invalid []invalidChallenge
	for _, field := range []string{"id", "path", "assertion", "expected", "observed", "reproduction"} {
		invalid = append(invalid, invalidChallenge{name: "missing " + field, field: field, missing: true})
	}
	invalid = append(invalid,
		invalidChallenge{name: "current but unchanged ID", field: "id", value: "ALP-002"},
		invalidChallenge{name: "change ID with review tag", field: "id", value: "ALP-003"},
	)
	for _, tc := range invalid {
		t.Run(tc.name, func(t *testing.T) {
			root, held := holdChallengeImpl(t, "spec")
			// An unrecognized challenge would otherwise advance this passing implementation.
			write(t, root, challengeReady, "48001\n")
			fields := challengeEvidence()
			if tc.missing {
				delete(fields, tc.field)
			} else {
				fields[tc.field] = tc.value
			}
			putChallengeNotes(t, root, challengeNotes(t, fields))
			assertChallengeRefused(t, root, held, "P01")
		})
	}
	t.Run("outside the target eval zone", func(t *testing.T) {
		root, held := holdChallengeImpl(t, "spec")
		write(t, root, challengeReady, "48001\n")
		for _, file := range []string{"packages/beta/evals/foreign.sh", challengeReady} {
			t.Logf("disputed path %s", file)
			fields := challengeEvidence()
			fields["path"] = file
			putChallengeNotes(t, root, challengeNotes(t, fields))
			assertChallengeRefused(t, root, held, "P01")
		}
	})
	t.Run("non-string expected value", func(t *testing.T) {
		root, held := holdChallengeImpl(t, "spec")
		write(t, root, challengeReady, "48001\n")
		fields := challengeEvidence()
		notes := strings.Replace(challengeNotes(t, fields), `"`+fields["expected"]+`"`, "48001", 1)
		putChallengeNotes(t, root, notes)
		assertChallengeRefused(t, root, held, "P01")
	})
}

func assertChallengeRefused(t *testing.T, root string, held workflow.State, code string) {
	t.Helper()
	before := recoveryRepoState(t, root)
	result, err := done(root)
	assertErrorCode(t, "Done with a refused challenge", err, code)
	if result.PendingChallenge != nil {
		t.Errorf("refused Done returned a pending challenge: %+v", result.PendingChallenge)
	}
	if head(t, root) != held.Head {
		t.Fatal("refused Done moved HEAD")
	}
	if after := recoveryRepoState(t, root); !slices.Equal(before, after) {
		t.Error("refused Done changed the claim, attempts, index or working files")
	}
}

func Test_FLOW_159_ChallengeRetainsApprovalAndZoneChecks(t *testing.T) {
	t.Run("frozen eval edit", func(t *testing.T) {
		root, held := holdChallengeImpl(t, "spec")
		putChallengeNotes(t, root, challengeNotes(t, challengeEvidence()))
		write(t, root, challengeEval, "exit 0\n")
		assertChallengeRefused(t, root, held, "Z01")
	})
	t.Run("edited committed audit", func(t *testing.T) {
		root, held := holdChallengeImpl(t, "spec")
		putChallengeNotes(t, root, challengeNotes(t, challengeEvidence()))
		audit(t, root, "No findings; checked ALP-002\n")
		assertChallengeRefused(t, root, held, "P03")
	})
	t.Run("invented approval in Notes", func(t *testing.T) {
		root, held := holdChallengeImpl(t, "unaudited")
		putChallengeNotes(t, root, "\nNo findings; checked ALP-001\n"+challengeNotes(t, challengeEvidence()))
		before := recoveryRepoState(t, root)
		result, err := done(root)
		if code, _, _ := contracts.ErrorCode(err); err == nil || code == "P06" || result.PendingChallenge != nil {
			t.Errorf("unaudited Done accepted an invented approval in Notes: pending %+v, error %v", result.PendingChallenge, err)
		}
		if head(t, root) != held.Head {
			t.Fatal("unaudited fixture moved HEAD")
		}
		if after := recoveryRepoState(t, root); !slices.Equal(before, after) {
			t.Error("unaudited challenge changed the claim, attempts, index or working files")
		}
	})
}

func saveChallengeFixture(t *testing.T, root string) workflow.Result {
	t.Helper()
	write(t, root, challengeReady, "48000\n")
	git(t, root, "add", "--", challengeReady)
	write(t, root, challengeAdded, "new implementation evidence\n")
	if err := os.Remove(filepath.Join(root, challengeRetired)); err != nil {
		t.Fatal(err)
	}
	putChallengeNotes(t, root, challengeNotes(t, challengeEvidence()))
	result, err := done(root)
	assertErrorCode(t, "Done with a valid challenge", err, "P06")
	if result.PendingChallenge == nil {
		t.Fatalf("Done returned no pending challenge (error %v)", err)
	}
	return result
}

func assertChallengeIdentity(t *testing.T, pending *workflow.Challenge, ref, oid string) {
	t.Helper()
	if pending == nil || pending.ID != "ALP-001" || pending.Path != challengeEval ||
		pending.AttemptRef != ref || pending.AttemptOID != oid || oid == "" {
		t.Errorf("pending challenge = %+v; want ALP-001 at %s, saved as %s (%s)", pending, challengeEval, ref, oid)
	}
}

func Test_FLOW_160_SavesFullImplementationAndCommitsOnlyReviewBlock(t *testing.T) {
	for _, kind := range []string{"spec", "fix"} {
		t.Run(kind, func(t *testing.T) {
			root, held := holdChallengeImpl(t, kind)
			checked, err := verify(root, false)
			if code, _, _ := contracts.ErrorCode(err); code != "E01" || len(checked.Reports["alpha"].Cases) == 0 {
				t.Fatalf("fixture needs a genuine frozen eval failure before submission, got %v", err)
			}
			result := saveChallengeFixture(t, root)
			oid := git(t, root, "rev-parse", "--verify", challengeAttempt)
			assertChallengeIdentity(t, result.PendingChallenge, challengeAttempt, oid)
			if parent := git(t, root, "rev-parse", oid+"^"); parent != held.PhaseBase {
				t.Errorf("saved attempt parent = %s; want %s", parent, held.PhaseBase)
			}
			for file, want := range map[string]string{
				challengeReady: "48000", challengeAdded: "new implementation evidence",
				challengeEval: strings.TrimSpace(frozenAssertion),
			} {
				if got := git(t, root, "show", oid+":"+file); got != want {
					t.Errorf("saved %s = %q; want %q", file, got, want)
				}
			}
			if git(t, root, "ls-tree", "--name-only", oid, "--", challengeRetired) != "" {
				t.Error("saved implementation retained the deleted file")
			}
			savedChange := recoveryDoc(t, git(t, root, "show", oid+":"+pendingCommitChange))
			if got, want := recoverySection(savedChange, "Notes"), strings.TrimSpace(challengeNotes(t, challengeEvidence())); got != want {
				t.Errorf("saved Notes = %q; want %q", got, want)
			}

			if result.State.Run != held.Run || result.State.Phase != "impl" {
				t.Errorf("blocked state run/phase = %q/%q; want %q/impl", result.State.Run, result.State.Phase, held.Run)
			}
			reason, _ := result.State.Change.Document.Frontmatter["blocked"].(string)
			if strings.TrimSpace(reason) == "" {
				t.Error("Done returned an empty review block reason")
			}
			assertBlockReleased(t, root, workflow.BlockResult{State: result.State}, reason, "")
			if git(t, root, "rev-parse", "HEAD^") != held.PhaseBase ||
				git(t, root, "diff-tree", "--no-commit-id", "--name-only", "-r", "HEAD") != pendingCommitChange {
				t.Error("review block was not a change-only commit on the implementation phase base")
			}
			for file, want := range map[string]string{
				challengeReady: "0\n", challengeRetired: "baseline implementation file\n", challengeEval: frozenAssertion,
			} {
				if got := readFile(t, root, file); got != want {
					t.Errorf("restored %s = %q; want %q", file, got, want)
				}
			}
			if _, err := os.Lstat(filepath.Join(root, challengeAdded)); !os.IsNotExist(err) {
				t.Errorf("checkout retained the new implementation file: %v", err)
			}
			committedText := git(t, root, "show", "HEAD:"+pendingCommitChange)
			baseText := git(t, root, "show", held.PhaseBase+":"+pendingCommitChange)
			commitMessage := git(t, root, "show", "-s", "--no-notes", "--format=%B", "HEAD")
			record := committedText + "\n" + commitMessage
			evidence := challengeEvidence()
			// The approved obligations and audit already name the disputed ID.
			for _, value := range []string{evidence["id"], evidence["path"], challengeAttempt, oid} {
				if strings.Count(record, value) <= strings.Count(baseText, value) {
					t.Errorf("review-block commit did not record %q", value)
				}
			}
			committed := recoveryDoc(t, committedText)
			for _, name := range []string{"Motivation", "Interface", "Added", "Modified", "Removed", "Audit", "Provenance", "Notes"} {
				if got, want := recoverySection(committed, name), recoverySection(held.Change.Document, name); got != want {
					t.Errorf("committed %s = %q; want %q", name, got, want)
				}
			}
			for _, field := range []string{"module", "run", "phase", "fixes", "bases", "audit_rounds"} {
				if got, want := committed.Frontmatter[field], held.Change.Document.Frontmatter[field]; !reflect.DeepEqual(got, want) {
					t.Errorf("committed %s = %v; want %v", field, got, want)
				}
			}
			for _, field := range []string{"expected", "observed", "reproduction"} {
				if strings.Contains(committedText, evidence[field]) {
					t.Errorf("block commit leaked the saved %s evidence", field)
				}
			}
		})
	}
}

func Test_FLOW_161_PendingReviewLookupAndRecoveryRefusals(t *testing.T) {
	root, _ := holdChallengeImpl(t, "spec")
	result := saveChallengeFixture(t, root)
	oid := git(t, root, "rev-parse", "--verify", challengeAttempt)
	before := recoveryRepoState(t, root)
	entry := statusEntry(t, status(t, root), "0001-manual")
	assertChallengeIdentity(t, entry.PendingChallenge, challengeAttempt, oid)
	if entry.Blocked == "" || entry.PendingRecovery != 0 || len(entry.SavedAttempts) != 1 ||
		entry.SavedAttempts[0].Number != 1 || entry.SavedAttempts[0].Compatible || entry.SavedAttempts[0].Reason == "" {
		t.Errorf("Status did not distinguish pending review from ordinary recovery: %+v", entry)
	}
	saved, err := workflow.SavedChallenge(root, pendingCommitChange)
	if err != nil {
		t.Errorf("SavedChallenge: %v", err)
	}
	assertChallengeIdentity(t, &saved, result.PendingChallenge.AttemptRef, result.PendingChallenge.AttemptOID)
	fields := challengeEvidence()
	if saved.Assertion != fields["assertion"] || saved.Expected != fields["expected"] ||
		saved.Observed != fields["observed"] || saved.Reproduction != fields["reproduction"] {
		t.Errorf("lookup lost saved assertion or reproduction evidence: %+v", saved)
	}
	refuseRecovery(t, recoverRequest(root), "P06")
	_, err = workflow.StartFromAttempt(root, "manual", 1)
	assertErrorCode(t, "StartFromAttempt during review", err, "P06")
	_, err = done(root)
	assertErrorCode(t, "Done during review", err, "P06")
	if after := recoveryRepoState(t, root); !slices.Equal(before, after) {
		t.Fatal("review lookups or refused operations changed the repository")
	}

	// A different commit with the same tree still does not match the saved OID.
	other := git(t, root, "commit-tree", oid+"^{tree}", "-p", oid+"^", "-m", "substitute saved evidence")
	git(t, root, "update-ref", challengeAttempt, other, oid)
	_, mismatched := workflow.SavedChallenge(root, "manual")
	assertErrorCode(t, "SavedChallenge with mismatched attempt", mismatched, "P01")
	git(t, root, "update-ref", "-d", challengeAttempt, other)
	_, missing := workflow.SavedChallenge(root, "manual")
	assertErrorCode(t, "SavedChallenge with missing attempt", missing, "P01")
	if missing != nil && mismatched != nil && missing.Error() == mismatched.Error() {
		t.Errorf("missing and mismatched evidence returned the same error: %v", missing)
	}
	entry = statusEntry(t, status(t, root), "0001-manual")
	assertChallengeIdentity(t, entry.PendingChallenge, challengeAttempt, oid)
	refuseRecovery(t, recoverRequest(root), "P06")
}

func Test_FLOW_161_OrdinaryBlockedAttemptHasNoSavedChallenge(t *testing.T) {
	root, _, _ := savedEvalsAttempt(t)
	_, err := workflow.SavedChallenge(root, "manual")
	assertErrorCode(t, "SavedChallenge for an ordinary block", err, "P01")
	entry := statusEntry(t, status(t, root), "0001-manual")
	if entry.PendingChallenge != nil || len(entry.SavedAttempts) != 1 || !entry.SavedAttempts[0].Compatible {
		t.Errorf("ordinary block lost its recoverable attempt or gained a pending challenge: %+v", entry)
	}
}

func Test_FLOW_161_RestoredNotesDoNotResubmitReviewedChallenge(t *testing.T) {
	root, held := holdChallengeImpl(t, "spec")
	baseDocument := readFile(t, root, pendingCommitChange)
	saveChallengeFixture(t, root)
	// Stand in for review clearing the pending state. Review itself is outside
	// this workflow interface. Restore the saved work via the ordinary API.
	write(t, root, pendingCommitChange, baseDocument)
	commit(t, root, "fixture clears pending review before replay")
	resumed, err := workflow.StartFromAttempt(root, "manual", 1)
	if err != nil || resumed.Phase != "impl" || resumed.Run != held.Run {
		t.Fatalf("StartFromAttempt after clearing review = %s/%s, %v", resumed.Phase, resumed.Run, err)
	}
	if readFile(t, root, challengeAdded) != "new implementation evidence\n" {
		t.Fatal("replay did not restore the saved implementation")
	}
	if notes := recoverySection(resumed.Change.Document, "Notes"); !strings.Contains(notes, "Implementation investigation.") {
		t.Errorf("replay lost ordinary worker Notes: %q", notes)
	}
	write(t, root, challengeReady, "48001\n")
	refs := attemptRefs(t, root)
	result, err := done(root)
	if err != nil || result.PendingChallenge != nil || result.State.Phase != "applied" || attemptRefs(t, root) != refs {
		t.Errorf("Done resubmitted restored challenge: phase %q, pending %+v, error %v", result.State.Phase, result.PendingChallenge, err)
	}
}
