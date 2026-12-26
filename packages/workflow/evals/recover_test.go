package evals_test

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/lurkshark/fireweed/packages/checks"
	"github.com/lurkshark/fireweed/packages/contracts"
	"github.com/lurkshark/fireweed/packages/workflow"
)

const recoveryReason = "Resume with the approved fixture evidence."
const recoveryEval = "packages/alpha/evals/current_test.go"

func recoverRequest(root string) workflow.RecoverRequest {
	return workflow.RecoverRequest{Root: root, Change: "manual", Attempt: 1, Reason: recoveryReason}
}

func attemptRefs(t *testing.T, root string) string {
	t.Helper()
	return git(t, root, "for-each-ref", "--format=%(refname) %(objectname)", "refs/fireweed/attempts")
}

func recoveryRepoState(t *testing.T, root string) []string {
	t.Helper()
	return []string{
		head(t, root), releaseRefs(t, root), git(t, root, "ls-files", "--stage"),
		git(t, root, "--no-optional-locks", "status", "--porcelain=v1", "--untracked-files=all"),
		git(t, root, "diff", "--binary"), readFile(t, root, pendingCommitChange),
	}
}

func refuseRecovery(t *testing.T, req workflow.RecoverRequest, code string) error {
	t.Helper()
	before := recoveryRepoState(t, req.Root)
	_, err := workflow.Recover(context.Background(), req)
	assertErrorCode(t, "Recover", err, code)
	if after := recoveryRepoState(t, req.Root); !slices.Equal(before, after) {
		t.Errorf("refused Recover changed the repository\nbefore: %q\nafter: %q", before, after)
	}
	return err
}

func recoveryDoc(t *testing.T, text string) contracts.Document {
	t.Helper()
	doc, err := contracts.ParseDocument(text)
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func recoverySection(doc contracts.Document, name string) string {
	content, _ := contracts.Section(doc.Body, name)
	return strings.TrimSpace(content)
}

func editRecoveryChange(t *testing.T, root string, edit func(*contracts.Document)) {
	t.Helper()
	doc := recoveryDoc(t, readFile(t, root, pendingCommitChange))
	edit(&doc)
	rendered, err := contracts.RenderDocument(doc)
	if err != nil {
		t.Fatal(err)
	}
	write(t, root, pendingCommitChange, rendered)
}

func Test_FLOW_151_StatusReportsSavedAttemptCompatibilityInNumericOrder(t *testing.T) {
	root, started, saved := savedEvalsAttempt(t)
	git(t, root, "update-ref", "refs/fireweed/attempts/manual/10", saved.AttemptOID)
	git(t, root, "update-ref", "refs/fireweed/attempts/manual/2", started.PhaseBase)
	write(t, root, "independent.txt", "later independent commit\n")
	commit(t, root, "later independent work")

	before := recoveryRepoState(t, root)
	entry := statusEntry(t, status(t, root), "0001-manual")
	var numbers []int
	for _, attempt := range entry.SavedAttempts {
		numbers = append(numbers, attempt.Number)
		wantCompatible := attempt.Number == 1 || attempt.Number == 10
		if attempt.Compatible != wantCompatible || (!wantCompatible && strings.TrimSpace(attempt.Reason) == "") {
			t.Errorf("attempt %d = %+v; want compatible %t and a reason for refusal", attempt.Number, attempt, wantCompatible)
		}
	}
	if !slices.Equal(numbers, []int{1, 2, 10}) {
		t.Errorf("saved attempts = %v; want [1 2 10]", numbers)
	}
	if entry.Blocked != "eval attempts exhausted" || entry.PendingRecovery != 0 {
		t.Errorf("Status lost original block or reported a pending recovery: %+v", entry)
	}
	if after := recoveryRepoState(t, root); !slices.Equal(before, after) {
		t.Error("Status changed the blocked repository")
	}

	// A verdict can block audit without saving worker work.
	empty := blockFixture(t, "", "", "", "", "")
	toAudit(t, empty)
	audit(t, empty, "- [untestable] ALP-001: \""+newClause+"\" — cannot observe the result\n")
	_, err := done(empty)
	assertErrorCode(t, "fixture audit Done", err, "P06")
	entry = statusEntry(t, status(t, empty), "0001-manual")
	if entry.Blocked == "" || len(entry.SavedAttempts) != 0 || entry.PendingRecovery != 0 {
		t.Errorf("audit block without attempt = %+v", entry)
	}
}

func Test_FLOW_152_RecoverAdmission(t *testing.T) {
	for _, kind := range []string{"nonpositive attempt", "blank rationale", "unblocked", "archived", "staged", "untracked", "earlier eligible", "earlier blocked"} {
		t.Run(kind, func(t *testing.T) {
			root, _, _ := savedEvalsAttempt(t)
			req := recoverRequest(root)
			switch kind {
			case "nonpositive attempt":
				req.Attempt = 0
			case "blank rationale":
				req.Reason = " \t\n"
			case "unblocked":
				editRecoveryChange(t, root, func(doc *contracts.Document) { delete(doc.Frontmatter, "blocked") })
				commit(t, root, "author removes block")
			case "archived":
				archivedImpl(t, root, "0002-applied", "alpha", "2026-06-01T12:00:00Z")
				commit(t, root, "archive another change")
				req.Change = "changes/archive/0002-applied.md"
			case "staged":
				write(t, root, recoveryEval, "operator's staged edit\n")
				git(t, root, "add", "--", recoveryEval)
			case "untracked":
				write(t, root, "packages/alpha/evals/new_test.go", "operator's untracked edit\n")
			case "earlier eligible", "earlier blocked":
				extra := ""
				if kind == "earlier blocked" {
					extra = "blocked: earlier alpha work is blocked\n"
				}
				eligibilityChange(t, root, 0, "first", "alpha", extra, "")
				commit(t, root, "approved earlier change")
			}
			refuseRecovery(t, req, "P01")
			if kind == "untracked" && readFile(t, root, "packages/alpha/evals/new_test.go") != "operator's untracked edit\n" {
				t.Error("Recover replaced the untracked edit")
			}
		})
	}
}

func Test_FLOW_152_RecoverPreservesForeignClaim(t *testing.T) {
	root, started, _ := savedEvalsAttempt(t)
	linked := filepath.Join(t.TempDir(), "linked")
	git(t, root, "worktree", "add", "-b", "owner", linked, started.PhaseBase)
	owner := start(t, linked)
	beforeOwner := recoveryRepoState(t, linked)
	refuseRecovery(t, recoverRequest(root), "P02")
	current, err := workflow.Current(linked, "manual")
	if err != nil || current.ClaimOID != owner.ClaimOID || !slices.Equal(recoveryRepoState(t, linked), beforeOwner) {
		t.Errorf("Recover disturbed the linked owner: claim %q, error %v", current.ClaimOID, err)
	}
}

func Test_FLOW_152_RecoverRefusesWorktreeAlreadyHoldingIndependentChange(t *testing.T) {
	root, _, _ := savedEvalsAttempt(t)
	write(t, root, "packages/delta/SPEC.md", "---\nname: delta\nid_prefix: DEL\ndepends_on: []\n---\n# Delta\n\n## Specs\n")
	eligibilityChange(t, root, 2, "independent", "delta", "phase: impl\nrun: independent-fixture\n", "")
	commit(t, root, "approve independently claimable work")
	owner, err := workflow.Start(root, "independent")
	if err != nil || owner.ClaimOID == "" {
		t.Fatalf("fixture did not acquire the independent claim: %q, %v", owner.ClaimOID, err)
	}
	refuseRecovery(t, recoverRequest(root), "P02")
}

func Test_FLOW_152_RecoverPreservesUnapprovedLimit(t *testing.T) {
	root := blockFixture(t, "authoring:\n  max_unapproved: 1\n", "", "", "", "")
	git(t, root, "checkout", "-b", "feature")
	start(t, root)
	block(t, root, "blocked by fixture")
	archivedImpl(t, root, "0002-prior", "beta", "2026-06-01T12:00:00Z")
	commit(t, root, "applied change absent from shared base")
	refuseRecovery(t, recoverRequest(root), "P07")
}

func Test_FLOW_151_FLOW_153_RejectIncompatibleRecoveryBeforeMutation(t *testing.T) {
	for _, tc := range []struct{ kind, code string }{
		{"missing attempt", "P01"}, {"different run", "P01"}, {"different phase", "P01"},
		{"changed approved clause", "P03"}, {"stale spec base", "P05"},
		{"changed audit input", "P01"}, {"conflicting patch", "P01"},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			var root string
			if tc.kind == "changed audit input" {
				root = blockFixture(t, "", "", "", "", "")
				write(t, root, recoveryEval, "eval reviewed in the saved attempt\n")
				commit(t, root, "prepare reviewed eval")
				toAudit(t, root)
				audit(t, root, "Checked IDs: ALP-001\nNo findings\n")
				block(t, root, "save audit before evals change")
			} else {
				root, _, _ = savedEvalsAttempt(t)
			}
			req := recoverRequest(root)
			switch tc.kind {
			case "missing attempt":
				req.Attempt = 2
			case "different run":
				editRecoveryChange(t, root, func(doc *contracts.Document) { doc.Frontmatter["run"] = "another-run" })
			case "different phase":
				editRecoveryChange(t, root, func(doc *contracts.Document) { doc.Frontmatter["phase"] = "impl" })
			case "changed approved clause":
				editRecoveryChange(t, root, func(doc *contracts.Document) {
					doc.Body = strings.Replace(doc.Body, newClause, "Alpha MUST return a newly approved value.", 1)
				})
			case "stale spec base":
				const spec = "packages/alpha/SPEC.md"
				write(t, root, spec, strings.Replace(readFile(t, root, spec), oldClause, "Alpha MUST return a different baseline value.", 1))
			case "changed audit input", "conflicting patch":
				write(t, root, recoveryEval, "later committed edit to the same eval\n")
			}
			if tc.kind != "missing attempt" {
				commit(t, root, tc.kind)
			}
			err := refuseRecovery(t, req, tc.code)
			if tc.kind == "stale spec base" {
				var found bool
				for cause := errors.Unwrap(err); cause != nil; cause = errors.Unwrap(cause) {
					if code, _, _ := contracts.ErrorCode(cause); code == "C08" {
						found = true
						break
					}
				}
				if !found {
					t.Errorf("stale recovery error = %v; want preserved C08 cause", err)
				}
			}
			entry := statusEntry(t, status(t, root), "0001-manual")
			if len(entry.SavedAttempts) != 1 || entry.SavedAttempts[0].Number != 1 {
				t.Errorf("Status omitted the existing attempt: %+v", entry)
			} else if tc.kind != "missing attempt" && (entry.SavedAttempts[0].Compatible || strings.TrimSpace(entry.SavedAttempts[0].Reason) == "") {
				t.Errorf("Status did not explain the incompatible attempt: %+v", entry.SavedAttempts[0])
			}
		})
	}
}

func assertRecoveryCommit(t *testing.T, root, parent string, state workflow.State, saved workflow.BlockResult, req workflow.RecoverRequest) contracts.Document {
	t.Helper()
	oid := head(t, root)
	if state.Head != oid || state.PhaseBase != oid || state.ClaimOID == "" || git(t, root, "rev-parse", "HEAD^") != parent {
		t.Errorf("recovered state = HEAD %s, base %s, claim %s; want a held phase at the sole new commit %s", state.Head, state.PhaseBase, state.ClaimOID, oid)
	}
	if got := git(t, root, "diff-tree", "--no-commit-id", "--name-only", "-r", oid); got != pendingCommitChange {
		t.Errorf("recovery commit changed %q; want only %s", got, pendingCommitChange)
	}
	if got, want := git(t, root, "write-tree"), git(t, root, "rev-parse", "HEAD^{tree}"); got != want {
		t.Errorf("index tree = %s; want recovery tree %s", got, want)
	}
	blocked := recoveryDoc(t, git(t, root, "show", parent+":"+pendingCommitChange))
	recovered := recoveryDoc(t, git(t, root, "show", oid+":"+pendingCommitChange))
	originalReason, _ := blocked.Frontmatter["blocked"].(string)
	delete(blocked.Frontmatter, "blocked")
	if !reflect.DeepEqual(recovered.Frontmatter, blocked.Frontmatter) {
		t.Errorf("recovery changed frontmatter beyond removal of the block: got %v, want %v", recovered.Frontmatter, blocked.Frontmatter)
	}
	for _, name := range []string{"Motivation", "Interface", "Added", "Modified", "Removed", "Decisions", "Removed decisions", "Notes", "Audit", "Questions", "Provenance"} {
		if got, want := recoverySection(recovered, name), recoverySection(blocked, name); got != want {
			t.Errorf("committed %s = %q; want %q", name, got, want)
		}
	}
	body := recoverySection(recovered, "Recovery")
	for _, want := range []string{originalReason, saved.AttemptOID, req.Reason, state.Phase} {
		if want == "" || !strings.Contains(body, want) {
			t.Errorf("Recovery record %q lacks %q", body, want)
		}
	}
	if number := strconv.Itoa(req.Attempt); !regexp.MustCompile(`\b` + number + `\b`).MatchString(body) {
		t.Errorf("Recovery record %q lacks attempt number %s", body, number)
	}
	return recovered
}

func Test_FLOW_153_FLOW_154_FLOW_155_RecoverRestoresSelectedWorkOverIndependentCommit(t *testing.T) {
	root, started, first := savedEvalsAttempt(t)
	// Produce a second attempt with the same obligations and different work.
	editRecoveryChange(t, root, func(doc *contracts.Document) { delete(doc.Frontmatter, "blocked") })
	commit(t, root, "author reopens unchanged evals")
	start(t, root)
	write(t, root, recoveryEval, "second attempt edit\n")
	declareWorkerBlock(t, root)
	_, err := done(root)
	assertErrorCode(t, "fixture worker Done", err, "P06")
	write(t, root, "packages/beta/internal/independent.txt", "later independent work\n")
	commit(t, root, "later change in beta")
	parent := head(t, root)
	refs := attemptRefs(t, root)
	if !strings.Contains(refs, "refs/fireweed/attempts/manual/2 ") {
		t.Fatalf("fixture did not save a second attempt: %s", refs)
	}

	before := recoveryRepoState(t, root)
	assertEligible(t, root)
	_, err = workflow.Start(root, "manual")
	assertErrorCode(t, "ordinary Start", err, "P01")
	_, err = workflow.StartFromAttempt(root, "manual", 1)
	assertErrorCode(t, "ordinary StartFromAttempt", err, "P01")
	if after := recoveryRepoState(t, root); !slices.Equal(before, after) {
		t.Fatal("eligibility or ordinary acquisition changed the blocked repository")
	}

	req := recoverRequest(root)
	state, err := workflow.Recover(context.Background(), req)
	if err != nil {
		t.Fatalf("Recover attempt 1: %v", err)
	}
	committed := assertRecoveryCommit(t, root, parent, state, first, req)
	if state.Phase != started.Phase || state.Run != started.Run || len(state.Change.Added) != 1 || state.Change.Added[0].ID != started.Change.Added[0].ID {
		t.Errorf("Recover changed run, phase or IDs: run %q, phase %q, Added %v", state.Run, state.Phase, state.Change.Added)
	}
	for file, want := range map[string]string{
		recoveryEval:                             "saved modified eval\n",
		"packages/alpha/evals/new_test.go":       "saved new eval\n",
		"packages/beta/internal/independent.txt": "later independent work\n",
	} {
		if got := readFile(t, root, file); got != want {
			t.Errorf("%s = %q; want %q", file, got, want)
		}
	}
	if _, err := os.Lstat(filepath.Join(root, "packages/alpha/evals/retired_test.go")); !os.IsNotExist(err) {
		t.Errorf("saved deletion was not restored: %v", err)
	}
	live := recoveryDoc(t, readFile(t, root, pendingCommitChange))
	if !reflect.DeepEqual(live.Frontmatter, committed.Frontmatter) {
		t.Errorf("working frontmatter differs from approved recovery state: %v", live.Frontmatter)
	}
	for _, name := range []string{"Motivation", "Interface", "Added", "Modified", "Removed", "Removed decisions", "Audit", "Provenance", "Recovery"} {
		if got, want := recoverySection(live, name), recoverySection(committed, name); got != want {
			t.Errorf("working %s = %q; want approved %q", name, got, want)
		}
	}
	for name, want := range map[string]string{"Decisions": "Saved worker decision.", "Questions": "Saved worker question."} {
		if got := recoverySection(live, name); got != want {
			t.Errorf("working %s = %q; want %q", name, got, want)
		}
	}
	firstRecord := recoverySection(committed, "Recovery")
	if got := recoverySection(committed, "Questions"); got != strings.TrimSpace(workerBlockQuestions) {
		t.Errorf("recovery lost the committed blocking Questions: %q", got)
	}
	for _, question := range strings.Split(strings.TrimSpace(workerBlockQuestions), "\n") {
		if !strings.Contains(firstRecord, strings.TrimPrefix(question, "- ")) {
			t.Errorf("recovery record omitted the committed question %q: %s", question, firstRecord)
		}
	}
	if got := attemptRefs(t, root); got != refs {
		t.Errorf("Recover changed saved refs: %q -> %q", refs, got)
	}

	third := block(t, root, "blocked again during resumed evals")
	refs = attemptRefs(t, root)
	req.Attempt, req.Reason = 3, "Continue the latest saved eval edits."
	parent = head(t, root)
	state, err = workflow.Recover(context.Background(), req)
	if err != nil {
		t.Fatalf("Recover after a second block: %v", err)
	}
	committed = assertRecoveryCommit(t, root, parent, state, third, req)
	live = recoveryDoc(t, readFile(t, root, pendingCommitChange))
	for _, doc := range []contracts.Document{committed, live} {
		if record := recoverySection(doc, "Recovery"); !strings.Contains(record, firstRecord) || !strings.Contains(record, req.Reason) {
			t.Errorf("repeated recovery lost history: %q", record)
		}
	}
	if got := attemptRefs(t, root); got != refs {
		t.Errorf("second Recover changed saved refs: %q -> %q", refs, got)
	}
}

func Test_FLOW_154_FLOW_155_RecoveredAuditContinuesThroughNormalLifecycle(t *testing.T) {
	root := blockFixture(t, "", "", "", "", "")
	toAudit(t, root)
	const finding = "- ALP-001: \"" + newClause + "\" — missing an assertion on the fixture value"
	completeAuditPhase(t, root, finding+"\n", "evals")
	write(t, root, "packages/alpha/evals/revised_test.go", "evals corrected after audit\n")
	if result, err := done(root); err != nil || result.State.Phase != "audit" {
		t.Fatalf("revised evals Done = %q, %v", result.State.Phase, err)
	}
	approved, err := workflow.Current(root, "manual")
	if err != nil {
		t.Fatal(err)
	}
	audit(t, root, "Checked IDs: ALP-001\nNo findings\n")
	saved := block(t, root, "audit submission was interrupted")
	parent := head(t, root)
	commits, err := workflow.Commits(root, "manual")
	if err != nil {
		t.Fatal(err)
	}
	req := recoverRequest(root)
	state, err := workflow.Recover(context.Background(), req)
	if err != nil {
		t.Fatalf("Recover audit: %v", err)
	}
	recovered := assertRecoveryCommit(t, root, parent, state, saved, req)
	if state.Run != approved.Run || state.Phase != "audit" || recovered.Frontmatter["audit_rounds"] != 1 ||
		recoverySection(recovered, "Audit") != finding {
		t.Errorf("recovery moved or rewrote the approved audit: run %q, phase %q, document %+v", state.Run, state.Phase, recovered)
	}
	assertCommits(t, root, "manual", commits)
	current, err := workflow.Current(root, pendingCommitChange)
	if err != nil || current.ClaimOID != state.ClaimOID || current.PhaseBase != state.Head || current.Run != state.Run || current.Phase != "audit" {
		t.Errorf("Current did not find the recovered audit: claim %q, base %q, phase %q, error %v", current.ClaimOID, current.PhaseBase, current.Phase, err)
	}
	prompt, err := workflow.Context(root, "manual", false)
	if err != nil || !strings.Contains(prompt, "No findings") || !strings.Contains(prompt, recoveryReason) {
		t.Errorf("Context lost recovered submission or record: %v", err)
	}
	checked, err := verify(root, false)
	if err != nil || checked.State.Phase != "audit" || head(t, root) != state.Head {
		t.Errorf("Verify audit = phase %q, error %v; want held audit at recovery commit", checked.State.Phase, err)
	}
	result, err := done(root)
	if err != nil || result.State.Phase != "impl" {
		t.Fatalf("Done recovered audit = phase %q, error %v; want impl", result.State.Phase, err)
	}
	auditDone := head(t, root)
	write(t, root, "packages/alpha/internal/ready", "ready\n")
	result, err = done(root)
	if err != nil || result.State.Phase != "applied" {
		t.Fatalf("Done impl = phase %q, error %v; want applied", result.State.Phase, err)
	}
	final := head(t, root)
	assertCommits(t, root, "manual", append([]string{final, auditDone}, commits...))
	if count := status(t, root).PhaseCommits["0001-manual"]; count != len(commits)+2 {
		t.Errorf("Status phase count = %d; want %d without the recovery commit", count, len(commits)+2)
	}
	archived := recoveryDoc(t, git(t, root, "show", final+":"+archivedCommitChange))
	if recoverySection(archived, "Recovery") != recoverySection(recovered, "Recovery") ||
		!strings.Contains(recoverySection(archived, "Audit"), "No findings; checked ALP-001") {
		t.Errorf("archive lost the recovery record or completed audit: %s", archived.Body)
	}
	history, err := checks.History(root, parent+".."+final)
	if err != nil || len(history.Diagnostics) != 0 || len(history.Squashed) != 0 ||
		!slices.Equal(history.Commits, []string{state.Head, auditDone, final}) {
		t.Errorf("History rejected the recovery and ordinary phase commits: %+v, %v", history, err)
	}
}

func Test_FLOW_156_InterruptedRecoveryCanBeRetriedWithoutLosingWork(t *testing.T) {
	t.Run("cancelled context", func(t *testing.T) {
		retryRecovery(t, func(req workflow.RecoverRequest) error {
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			_, err := workflow.Recover(ctx, req)
			return err
		})
	})
	t.Run("branch held by a Git transaction", func(t *testing.T) {
		retryRecovery(t, func(req workflow.RecoverRequest) error {
			return withGitRefLocked(t, req.Root, localMain, head(t, req.Root), func() error {
				_, err := workflow.Recover(context.Background(), req)
				return err
			})
		})
	})
}

func withGitRefLocked(t *testing.T, root, ref, oid string, run func() error) error {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "update-ref", "--stdin")
	cmd.Dir = root
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		in.Close()
		if err := cmd.Wait(); err != nil {
			t.Errorf("fixture ref transaction failed: %v: %s", err, &stderr)
		}
	}()
	if _, err := fmt.Fprintf(in, "start\nverify %s %s\nprepare\n", ref, oid); err != nil {
		t.Fatal(err)
	}
	reader := bufio.NewReader(out)
	for _, want := range []string{"start: ok\n", "prepare: ok\n"} {
		if got, err := reader.ReadString('\n'); err != nil || got != want {
			t.Fatalf("fixture ref transaction = %q, %v; want %q", got, err, want)
		}
	}
	operationErr := run()
	if _, err := fmt.Fprintln(in, "abort"); err != nil {
		t.Fatal(err)
	}
	if got, err := reader.ReadString('\n'); err != nil || got != "abort: ok\n" {
		t.Fatalf("abort fixture ref transaction = %q, %v", got, err)
	}
	return operationErr
}

func retryRecovery(t *testing.T, interrupt func(workflow.RecoverRequest) error) {
	t.Helper()
	root, _, saved := savedEvalsAttempt(t)
	req := recoverRequest(root)
	parent := head(t, root)
	before := recoveryRepoState(t, root)
	refs := attemptRefs(t, root)
	if err := interrupt(req); err == nil {
		t.Error("interrupted Recover returned success")
	}
	if got := attemptRefs(t, root); got != refs {
		t.Errorf("interrupted Recover changed saved attempts: %q -> %q", refs, got)
	}
	entry := statusEntry(t, status(t, root), "0001-manual")
	if !slices.Equal(before, recoveryRepoState(t, root)) {
		if entry.PendingRecovery != req.Attempt {
			t.Fatalf("interrupted Recover changed state without identifying a resumable attempt: %+v", entry)
		}
	} else if entry.Blocked != "eval attempts exhausted" || len(entry.SavedAttempts) != 1 ||
		entry.SavedAttempts[0].Number != req.Attempt || !entry.SavedAttempts[0].Compatible {
		t.Errorf("Status lost the original recoverable block: %+v", entry)
	}

	prior := readFile(t, root, recoveryEval)
	write(t, root, recoveryEval, "intervening operator edit\n")
	refuseRecovery(t, req, "P01")
	if got := readFile(t, root, recoveryEval); got != "intervening operator edit\n" {
		t.Errorf("retry overwrote intervening edit: %q", got)
	}
	write(t, root, recoveryEval, prior)
	state, err := workflow.Recover(context.Background(), req)
	if err != nil {
		t.Fatalf("retry interrupted Recover: %v", err)
	}
	recovered := assertRecoveryCommit(t, root, parent, state, saved, req)
	if got := strings.Count(recoverySection(recovered, "Recovery"), req.Reason); got != 1 {
		t.Errorf("retry recorded rationale %d times; want one record", got)
	}
	if got := readFile(t, root, recoveryEval); got != "saved modified eval\n" {
		t.Errorf("retry restored %q; want saved edit", got)
	}
	if got := attemptRefs(t, root); got != refs {
		t.Errorf("retry changed saved refs: %q -> %q", refs, got)
	}
	if entry := statusEntry(t, status(t, root), "0001-manual"); entry.PendingRecovery != 0 || entry.Blocked != "" {
		t.Errorf("Status still reports interruption after successful retry: %+v", entry)
	}
}
