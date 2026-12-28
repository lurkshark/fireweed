package evals_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lurkshark/fireweed/packages/assets"
	"github.com/lurkshark/fireweed/packages/contracts"
	"github.com/lurkshark/fireweed/packages/workflow"
)

const finishPlaybook = "# Approved implementation playbook\n\nUse the fixture's frozen eval.\n"
const finishAgents = `agent:
  default: fixture-worker
  commands:
    fixture-worker: [sh, worker.sh, "{prompt_file}"]
    fixture-auditor: [sh, auditor.sh, "{prompt_file}"]
audit:
  agent: fixture-auditor
`

type finishFixture struct {
	root, control string
	held          workflow.State
}

func newFinishFixture(t *testing.T, phase string) finishFixture {
	t.Helper()
	root, control := countingWorkFixture(t, finishAgents+"attempts: 3\ntimeout: 2m\n")
	write(t, root, invocationPlaybook, finishPlaybook)
	editRecoveryChange(t, root, func(doc *contracts.Document) {
		prior := fmt.Sprintf("\n- evals 2026-01-01T00:00:00Z agent=manual fireweed=%s playbook=%064x tests=2 failing=1 passing=1 \t\n",
			assets.Version(), 1)
		prior += fmt.Sprintf("\n \t\n- audit 2026-01-02T00:00:00Z agent=prior-agent  fireweed=%s playbook=%064x tests=0 failing=0 passing=0\n\n",
			assets.Version(), 2)
		doc.Body = contracts.ReplaceSection(doc.Body, "Provenance", prior)
	})
	commit(t, root, "approve dispatch configuration and legacy provenance")
	held := start(t, root)
	if phase != "evals" {
		result, err := done(root)
		if err != nil || result.State.Phase != "audit" {
			t.Fatalf("prepare audit: phase %q, error %v", result.State.Phase, err)
		}
		held = result.State
	}
	if phase == "impl" {
		completeAuditPhase(t, root, reviewAuditPassForInvocation, "impl")
		var err error
		held, err = workflow.Current(root, "")
		if err != nil {
			t.Fatal(err)
		}
	}
	write(t, control, "calls", "")
	return finishFixture{root, control, held}
}

func (f finishFixture) reservation() workflow.ReserveInvocationRequest {
	req := workflow.ReserveInvocationRequest{
		Root: f.root, Change: f.held.Change.Path, ClaimOID: f.held.ClaimOID,
		Role: "worker", AgentAlias: invocationWorker, PromptID: invocationPrompt,
		AttemptLimit: 3, Timeout: 2 * time.Minute,
	}
	if f.held.Phase == "audit" {
		req.Role, req.AgentAlias = "audit", invocationAuditor
	}
	return req
}

func finishRequest(record workflow.InvocationRecord) workflow.FinishInvocationRequest {
	return workflow.FinishInvocationRequest{
		Root: record.Worktree, ID: record.ID, ClaimOID: record.ClaimOID, Role: record.Role,
		AgentAlias: record.AgentAlias, PromptID: record.PromptID, Bin: request(record.Worktree).Bin,
		Host: workflow.InvocationHostReport{Succeeded: true, Session: "reported-session-123",
			Model: "reported-model-only", Termination: "reported-complete"},
	}
}

func finish(req workflow.FinishInvocationRequest) (workflow.FinishInvocationResult, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return workflow.FinishInvocation(ctx, req)
}

func (f finishFixture) refuse(t *testing.T, req workflow.FinishInvocationRequest, code string) workflow.FinishInvocationResult {
	t.Helper()
	before := recoveryRepoState(t, f.root)
	result, err := finish(req)
	assertErrorCode(t, "refused FinishInvocation", err, code)
	if !slices.Equal(recoveryRepoState(t, f.root), before) || len(result.Reports) != 0 {
		t.Error("refused submission changed the repository or returned reports")
	}
	assertDoneHooks(t, f.control)
	return result
}

func Test_FLOW_179_FinishRechecksReservationAndProtectedInputsBeforeVerification(t *testing.T) {
	f := newFinishFixture(t, "impl")
	foreign := filepath.Join(t.TempDir(), "linked")
	git(t, f.root, "worktree", "add", "-b", "foreign", foreign, f.held.PhaseBase)
	record := reserveInvocation(t, f.reservation())
	req := finishRequest(record)
	write(t, f.root, doneActual, "ready\n")
	pending := readFile(t, f.root, pendingCommitChange)
	for _, mismatch := range []struct {
		name, code string
		edit       func(*workflow.FinishInvocationRequest)
	}{
		{"foreign checkout", "P02", func(r *workflow.FinishInvocationRequest) { r.Root = foreign }},
		{"wrong claim", "P02", func(r *workflow.FinishInvocationRequest) { r.ClaimOID = f.held.Head }},
		{"unknown ID", "P01", func(r *workflow.FinishInvocationRequest) { r.ID = "unknown-delivery" }},
		{"wrong role", "P01", func(r *workflow.FinishInvocationRequest) { r.Role = "audit" }},
		{"wrong alias", "P01", func(r *workflow.FinishInvocationRequest) { r.AgentAlias = invocationAuditor }},
		{"wrong prompt", "P01", func(r *workflow.FinishInvocationRequest) { r.PromptID += "-different" }},
		{"worker submitting Audit", "P01", func(r *workflow.FinishInvocationRequest) { r.AuditBody = auditNoFindings }},
	} {
		t.Run(mismatch.name, func(t *testing.T) {
			bad := req
			mismatch.edit(&bad)
			f.refuse(t, bad, mismatch.code)
		})
	}

	for _, edit := range []struct{ path, text, code string }{
		{doneExpected, "substituted frozen eval\n", "Z01"},
		{invocationPlaybook, "# Substituted implementation playbook\n", "P03"},
		{pendingCommitChange, strings.Replace(pending, newClause, "Alpha MUST use another value.", 1), "P03"},
	} {
		t.Logf("check admission with an edit to %s", edit.path)
		old := readFile(t, f.root, edit.path)
		write(t, f.root, edit.path, edit.text)
		f.refuse(t, req, edit.code)
		write(t, f.root, edit.path, old)
	}
	lookupInvocation(t, f.root, record.ID, workflow.InvocationPending)

	git(t, f.root, "commit", "--allow-empty", "-m", "advance HEAD independently of the held phase")
	f.refuse(t, req, "P05")
}

func Test_FLOW_179_ReservationExcludesUnrelatedDoneAndBlock(t *testing.T) {
	for _, op := range []struct {
		name string
		call func(finishFixture) error
	}{
		{"Done", func(f finishFixture) error {
			_, err := done(f.root)
			return err
		}},
		{"Block", func(f finishFixture) error {
			_, err := workflow.Block(workflow.BlockRequest{Root: f.root, Change: f.held.Change.Path, Reason: "unrelated block"})
			return err
		}},
	} {
		t.Run(op.name, func(t *testing.T) {
			f := newFinishFixture(t, "evals")
			record := reserveInvocation(t, f.reservation())
			write(t, f.root, doneExpected, "permitted eval edit\n")
			before := recoveryRepoState(t, f.root)
			if err := op.call(f); err == nil {
				t.Errorf("%s bypassed the outstanding reservation", op.name)
			}
			if !slices.Equal(before, recoveryRepoState(t, f.root)) {
				t.Errorf("%s changed the repository with a reservation outstanding", op.name)
			}
			assertDoneHooks(t, f.control)
			lookupInvocation(t, f.root, record.ID, workflow.InvocationPending)
		})
	}
}

func Test_FLOW_179_FLOW_185_FinishRefusesExpiredCancelledAndReleasedDelivery(t *testing.T) {
	for _, how := range []string{"expiry", "cancel", "release"} {
		t.Run(how, func(t *testing.T) {
			f := newFinishFixture(t, "evals")
			r := f.reservation()
			if how == "expiry" {
				r.Timeout = time.Nanosecond
			}
			record := reserveInvocation(t, r)
			switch how {
			case "expiry":
				lookupInvocation(t, f.root, record.ID, workflow.InvocationExpired)
			case "cancel":
				cancelInvocation(t, f.root, record.ID)
			case "release":
				if err := workflow.Release(f.root, f.held.Change.Path); err != nil {
					t.Fatal(err)
				}
			}
			write(t, f.root, doneExpected, "revised fixture eval\n")
			result := f.refuse(t, finishRequest(record), "P01")
			if result.RecoveryAction == "" {
				t.Error("late delivery did not identify a recovery action")
			}
		})
	}
}

func Test_FLOW_180_FinishVerificationFailureAndHostFailure(t *testing.T) {
	t.Run("host failure with passing checkout", func(t *testing.T) {
		f := newFinishFixture(t, "impl")
		record := reserveInvocation(t, f.reservation())
		req := finishRequest(record)
		req.Host.Succeeded, req.Host.Termination = false, "reported-worker-error"
		write(t, f.root, doneActual, "ready\n")
		pending := readFile(t, f.root, pendingCommitChange)
		result, _ := finish(req)
		if result.Disposition != workflow.InvocationHostFailed || len(result.Reports) != 0 {
			t.Errorf("host failure disposition = %q with reports %v", result.Disposition, result.Reports)
		}
		assertDoneStillHeld(t, f.root, f.held, pending)
		assertDoneHooks(t, f.control)
		saved := lookupInvocation(t, f.root, record.ID, workflow.InvocationConsumed)
		if saved.Host == nil || *saved.Host != req.Host || saved.Outcome == nil ||
			saved.Outcome.Disposition != workflow.InvocationHostFailed || saved.Outcome.State.Head != f.held.Head {
			t.Errorf("host failure recorded as a transition or lost the host report: %+v", saved)
		}
	})

	t.Run("verification failure followed by correction", func(t *testing.T) {
		f := newFinishFixture(t, "impl")
		record := reserveInvocation(t, f.reservation())
		req := finishRequest(record)
		write(t, f.root, doneActual, "wrong\n")
		pending := readFile(t, f.root, pendingCommitChange)
		result, err := finish(req)
		assertErrorCode(t, "failed FinishInvocation", err, "E01")
		if result.Disposition != workflow.InvocationVerificationFailed || result.RecoveryAction == "" {
			t.Errorf("failed verification disposition/action = %q/%q", result.Disposition, result.RecoveryAction)
		}
		assertDoneStillHeld(t, f.root, f.held, pending)
		assertDoneHooks(t, f.control, "alpha", "beta", "boundaries")
		assertDoneEvidence(t, f.root, f.held, result.Result, "expected=ready actual=wrong", "fail")
		if got := readFile(t, f.root, doneActual); got != "wrong\n" {
			t.Errorf("verification failure lost worker edit: %q", got)
		}

		// The new edit would pass. Redelivery still returns the original failure.
		write(t, f.root, doneActual, "ready\n")
		duplicate, dupErr := finish(req)
		assertErrorCode(t, "failed delivery replay", dupErr, "E01")
		assertSameFinish(t, duplicate, result)
		saved := lookupFinishedInProcess(t, req)
		if saved.Outcome == nil || saved.Outcome.Failure == nil || saved.Outcome.Failure.Code != "E01" {
			t.Fatalf("fresh lookup lost the recorded verification diagnostic: %+v", saved.Outcome)
		}
		assertSameFinish(t, *saved.Outcome, result)
		assertDoneStillHeld(t, f.root, f.held, pending)
		assertDoneHooks(t, f.control, "alpha", "beta", "boundaries")

		retry := f.reservation()
		retry.PromptID += "-corrected"
		next := reserveInvocation(t, retry)
		if next.ID == record.ID || next.AttemptsRemaining != record.AttemptsRemaining-1 {
			t.Fatalf("one failed verification did not consume exactly one attempt: before %+v, next %+v", record, next)
		}
		write(t, f.control, "calls", "")
		corrected, err := finish(finishRequest(next))
		if err != nil || corrected.Disposition != workflow.InvocationAdvanced {
			t.Fatalf("corrected delivery disposition %q, error %v", corrected.Disposition, err)
		}
		assertVerifiedCommit(t, f.root, f.held, corrected.Result, pending, "applied", "tests=3 failing=0 passing=3")
		assertDoneHooks(t, f.control, "alpha", "beta", "boundaries")
	})
}

func Test_FLOW_184_UsageStopRestoresOnlyItsReservationAcrossRestart(t *testing.T) {
	f := newFinishFixture(t, "evals")
	reservation := f.reservation()
	pending := readFile(t, f.root, pendingCommitChange)

	first := reserveInvocation(t, reservation)
	hostFailure := finishRequest(first)
	hostFailure.Host.Succeeded, hostFailure.Host.Termination = false, "reported-worker-error"
	if result, _ := finish(hostFailure); result.Disposition != workflow.InvocationHostFailed {
		t.Fatalf("ordinary host failure disposition = %q", result.Disposition)
	}
	assertDoneHooks(t, f.control)
	if saved := lookupInvocation(t, f.root, first.ID, workflow.InvocationConsumed); saved.AttemptsRemaining != 2 {
		t.Fatalf("ordinary host failure left %d attempts, want 2", saved.AttemptsRemaining)
	}

	second := reserveInvocation(t, reservation)
	write(t, f.root, doneExpected, "baseline\n")
	failed, err := finish(finishRequest(second))
	assertErrorCode(t, "verification without fail-first evidence", err, "P2-01")
	if failed.Disposition != workflow.InvocationVerificationFailed {
		t.Fatalf("verification failure disposition = %q", failed.Disposition)
	}
	assertDoneHooks(t, f.control, "alpha")
	if saved := lookupInvocation(t, f.root, second.ID, workflow.InvocationConsumed); saved.AttemptsRemaining != 1 {
		t.Fatalf("verification failure left %d attempts, want 1", saved.AttemptsRemaining)
	}

	last := reserveInvocation(t, reservation)
	if last.AttemptsRemaining != 0 {
		t.Fatalf("last reservation left %d attempts, want 0", last.AttemptsRemaining)
	}
	write(t, f.control, "calls", "")
	write(t, f.root, doneExpected, "revised\n")
	usageStop := finishRequest(last)
	usageStop.Host.Succeeded, usageStop.Host.Termination = false, "usage_limit"
	settled := startFinishProcess(t, finishProcessRequest{Finish: usageStop}).receive(t)
	if settled.Result.Disposition != workflow.InvocationHostFailed || len(settled.Result.Reports) != 0 {
		t.Fatalf("usage stop = disposition %q, reports %v, error %q", settled.Result.Disposition, settled.Result.Reports, settled.Error)
	}

	duplicate := startFinishProcess(t, finishProcessRequest{Finish: usageStop}).receive(t)
	if duplicate.Error != settled.Error {
		t.Errorf("duplicate usage stop error = %q, want %q", duplicate.Error, settled.Error)
	}
	assertSameFinish(t, duplicate.Result, settled.Result)
	saved := lookupFinishedInProcess(t, usageStop)
	if saved.Status != workflow.InvocationConsumed || saved.Host == nil || *saved.Host != usageStop.Host || saved.Outcome == nil {
		t.Fatalf("settled usage stop lost its host report or outcome: %+v", saved)
	}
	assertSameFinish(t, *saved.Outcome, settled.Result)
	if saved.AttemptsRemaining != 1 {
		t.Errorf("usage stop left %d attempts after duplicate delivery and restart, want 1", saved.AttemptsRemaining)
	}
	assertDoneStillHeld(t, f.root, f.held, pending)
	assertDoneHooks(t, f.control)
	if got := readFile(t, f.root, doneExpected); got != "revised\n" {
		t.Fatalf("usage stop changed the worker's eval to %q", got)
	}

	out, processErr := invocationCoordinator(t, invocationProcessRequest{Reservation: reservation}).Output()
	restarted := readInvocationProcess(t, out, processErr)
	retry := restarted.Record
	if restarted.Error != "" || retry.ID == "" || retry.ID == last.ID || retry.ID == first.ID || retry.ID == second.ID || retry.AttemptsRemaining != 0 {
		t.Fatalf("restarted reservation = ID %q, remaining %d, error %q; want a fresh ID using the sole restored attempt",
			retry.ID, retry.AttemptsRemaining, restarted.Error)
	}
	result, err := finish(finishRequest(retry))
	if err != nil || result.Disposition != workflow.InvocationAdvanced || result.State.Phase != "audit" {
		t.Fatalf("retry = disposition %q, phase %q, error %v", result.Disposition, result.State.Phase, err)
	}
	assertDoneHooks(t, f.control, "alpha")
	assertVerifiedCommit(t, f.root, f.held, result.Result, pending, "audit", "tests=2 failing=1 passing=1")
}

func Test_FLOW_180_FinishImportsOnlyAuthorizedAuditAndRetainsBlockingQuestions(t *testing.T) {
	for _, verdict := range []struct {
		name, audit, next string
		disposition       workflow.InvocationDisposition
	}{
		{"pass", reviewAuditPassForInvocation, "impl", workflow.InvocationAdvanced},
		{"block", strings.Replace(openFinding, "- ", "- [untestable] ", 1) + "\n", "audit", workflow.InvocationBlocked},
	} {
		t.Run(verdict.name, func(t *testing.T) {
			f := newFinishFixture(t, "audit")
			record := reserveInvocation(t, f.reservation())
			req := finishRequest(record)
			initial := readFile(t, f.root, pendingCommitChange)
			doc := recoveryDoc(t, initial)
			req.AuditBody = contracts.ReplaceSection(doc.Body, "Audit", "\n"+verdict.audit)
			edited := req
			edited.AuditBody = strings.Replace(req.AuditBody, "Users need a revised alpha value.", "Unapproved motivation.", 1)
			f.refuse(t, edited, "P03")
			wrongRole := req
			wrongRole.Role = "worker"
			f.refuse(t, wrongRole, "P01")
			result, err := finish(req)
			if verdict.disposition == workflow.InvocationBlocked {
				assertErrorCode(t, "blocking audit delivery", err, "P06")
			} else if err != nil {
				t.Fatalf("valid audit delivery: %v", err)
			}
			if result.Disposition != verdict.disposition {
				t.Errorf("audit disposition = %q, want %q", result.Disposition, verdict.disposition)
			}
			assertVerifiedCommit(t, f.root, f.held, result.Result, initial, verdict.next, "tests=0 failing=0 passing=0")
			committed := recoveryDoc(t, git(t, f.root, "show", "HEAD:"+pendingCommitChange))
			wantAudit := "No findings; checked ALP-001"
			if verdict.disposition == workflow.InvocationBlocked {
				wantAudit = strings.TrimSpace(verdict.audit)
				if questions := recoverySection(committed, "Questions"); !strings.Contains(questions, wantAudit) || result.State.ClaimOID != "" {
					t.Errorf("audit block lost Questions or retained the old claim: %q, %q", questions, result.State.ClaimOID)
				}
			}
			if got := recoverySection(committed, "Audit"); got != wantAudit {
				t.Errorf("committed Audit = %q, want %q", got, wantAudit)
			}
			assertDoneHooks(t, f.control)
		})
	}

	t.Run("incomplete audit", func(t *testing.T) {
		f := newFinishFixture(t, "audit")
		req := finishRequest(reserveInvocation(t, f.reservation()))
		doc := recoveryDoc(t, readFile(t, f.root, pendingCommitChange))
		req.AuditBody = contracts.ReplaceSection(doc.Body, "Audit", "\nChecked IDs: ALP-002\nNo findings\n")
		result, err := finish(req)
		assertErrorCode(t, "incomplete audit delivery", err, "P09")
		if len(result.Reports) != 0 || head(t, f.root) != f.held.Head {
			t.Error("incomplete audit ran evaluations or advanced")
		}
		assertDoneHooks(t, f.control)
	})
}

func Test_FLOW_180_FinishPreservesReviewBlocks(t *testing.T) {
	f := newFinishFixture(t, "impl")
	req := finishRequest(reserveInvocation(t, f.reservation()))
	evidence := challengeEvidence()
	evidence["path"] = doneExpected
	write(t, f.root, doneActual, "wrong\n")
	putChallengeNotes(t, f.root, challengeNotes(t, evidence))
	result, err := finish(req)
	assertErrorCode(t, "delegated challenge", err, "P06")
	if result.Disposition != workflow.InvocationBlocked || result.PendingChallenge == nil ||
		result.State.ClaimOID != "" || git(t, f.root, "rev-parse", "HEAD^") != f.held.PhaseBase {
		t.Fatalf("challenge completion = disposition %q, challenge %+v, claim %q, error %v",
			result.Disposition, result.PendingChallenge, result.State.ClaimOID, err)
	}
	saved, err := workflow.SavedChallenge(f.root, f.held.Change.Path)
	if err != nil || saved.Path != doneExpected || saved.Reproduction != evidence["reproduction"] ||
		saved.AttemptOID != result.PendingChallenge.AttemptOID {
		t.Fatalf("saved review evidence = %+v, error %v", saved, err)
	}
	if got := git(t, f.root, "show", saved.AttemptOID+":"+doneActual); got != "wrong" {
		t.Errorf("saved review attempt lost implementation edit: %q", got)
	}
	assertDoneHooks(t, f.control)
}

func Test_FLOW_180_FinishRefusesConcurrentPermittedEdit(t *testing.T) {
	f := newFinishFixture(t, "impl")
	req := finishRequest(reserveInvocation(t, f.reservation()))
	write(t, f.root, doneActual, "ready\n")
	pending := readFile(t, f.root, pendingCommitChange)
	write(t, f.control, "pause-alpha", "")
	defer write(t, f.control, "resume", "")
	child := startFinishProcess(t, finishProcessRequest{Finish: req})
	child.waitFor(t, f.control, "inputs-read")
	write(t, f.root, doneActual, "new edit during verification\n")
	write(t, f.control, "resume", "")

	rejected := child.receive(t)
	if rejected.Code != "P03" || (rejected.Subject != doneActual && !strings.Contains(rejected.Error, doneActual)) {
		t.Errorf("concurrent edit diagnostic = %s %q %q", rejected.Code, rejected.Subject, rejected.Error)
	}
	assertDoneStillHeld(t, f.root, f.held, pending)
	assertDoneHooks(t, f.control, "alpha", "beta", "boundaries")
	assertDoneEvidence(t, f.root, f.held, rejected.Result.Result, "expected=ready actual=ready", "pass")
	if got := readFile(t, f.root, doneActual); got != "new edit during verification\n" {
		t.Errorf("concurrent production edit was overwritten: %q", got)
	}
}

func assertSameFinish(t *testing.T, got, want workflow.FinishInvocationResult) {
	t.Helper()
	if got.Disposition != want.Disposition || got.RecoveryAction != want.RecoveryAction ||
		got.State.Head != want.State.Head || got.State.PhaseBase != want.State.PhaseBase ||
		got.State.Phase != want.State.Phase || got.State.ClaimOID != want.State.ClaimOID ||
		got.State.Change.Path != want.State.Change.Path || got.State.Change.Document.Body != want.State.Change.Document.Body ||
		!reflect.DeepEqual(got.Reports, want.Reports) || !reflect.DeepEqual(got.Costs, want.Costs) ||
		!reflect.DeepEqual(got.BudgetObservations, want.BudgetObservations) ||
		!reflect.DeepEqual(got.Diagnostics, want.Diagnostics) || !reflect.DeepEqual(got.Failure, want.Failure) {
		t.Errorf("recovered outcome differs from the returned outcome: phase/head/claim %s/%s/%s vs %s/%s/%s, disposition %q vs %q",
			got.State.Phase, got.State.Head, got.State.ClaimOID, want.State.Phase, want.State.Head, want.State.ClaimOID,
			got.Disposition, want.Disposition)
	}
}

type finishProcessRequest struct {
	Finish     workflow.FinishInvocationRequest
	Lookup     bool
	Cancel     bool
	PauseReply string
}

type finishProcessResult struct {
	Result  workflow.FinishInvocationResult
	Record  workflow.InvocationRecord
	Found   bool
	Error   string
	Code    string
	Subject string
}

const finishProcessEnv = "FIREWEED_EVAL_FINISH_PROCESS"

func runFinishProcess(t *testing.T) {
	var req finishProcessRequest
	if err := json.NewDecoder(os.Stdin).Decode(&req); err != nil {
		t.Fatal(err)
	}
	var response finishProcessResult
	var err error
	switch {
	case req.Lookup:
		response.Record, response.Found, err = workflow.Invocation(req.Finish.Root, req.Finish.ID)
	case req.Cancel:
		err = workflow.CancelInvocation(req.Finish.Root, req.Finish.ID)
	default:
		response.Result, err = finish(req.Finish)
	}
	if err != nil {
		response.Error = err.Error()
		response.Code, response.Subject, _ = contracts.ErrorCode(err)
	}
	if req.PauseReply != "" {
		write(t, req.PauseReply, "reply-ready", "")
		// The parent intentionally kills this process before accepting a reply.
		time.Sleep(30 * time.Second)
	}
	if err := json.NewEncoder(os.Stdout).Encode(response); err != nil {
		t.Fatal(err)
	}
}

type finishProcess struct {
	cmd    *exec.Cmd
	stdout bytes.Buffer
	stderr bytes.Buffer
	done   chan struct{}
	err    error
}

func startFinishProcess(t *testing.T, req finishProcessRequest) *finishProcess {
	t.Helper()
	data, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	bin, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	cmd := exec.CommandContext(ctx, bin, "-test.run=^Test_FLOW_181_ConcurrentDeliveryRecoversOneTransition$")
	cmd.Env = append(os.Environ(), finishProcessEnv+"=1")
	cmd.Stdin = bytes.NewReader(data)
	p := &finishProcess{cmd: cmd, done: make(chan struct{})}
	cmd.Stdout, cmd.Stderr = &p.stdout, &p.stderr
	if err := cmd.Start(); err != nil {
		cancel()
		t.Fatal(err)
	}
	go func() {
		p.err = cmd.Wait()
		close(p.done)
	}()
	t.Cleanup(func() {
		cancel()
		<-p.done
	})
	return p
}

func (p *finishProcess) receive(t *testing.T) finishProcessResult {
	t.Helper()
	<-p.done
	if p.err != nil {
		t.Fatalf("completion process: %v, output %s%s", p.err, p.stdout.String(), p.stderr.String())
	}
	var response finishProcessResult
	if err := json.NewDecoder(&p.stdout).Decode(&response); err != nil {
		t.Fatalf("decode completion response: %v, output %s", err, p.stdout.String())
	}
	return response
}

func (p *finishProcess) waitFor(t *testing.T, dir, path string) {
	t.Helper()
	p.await(t, path, func() bool {
		_, err := os.Stat(filepath.Join(dir, path))
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		return err == nil
	})
}

func (p *finishProcess) await(t *testing.T, description string, reached func() bool) {
	t.Helper()
	timeout := time.NewTimer(10 * time.Second)
	defer timeout.Stop()
	poll := time.NewTicker(10 * time.Millisecond)
	defer poll.Stop()
	for !reached() {
		select {
		case <-p.done:
			response := p.receive(t)
			t.Fatalf("completion returned before %s: %q %s", description, response.Result.Disposition, response.Error)
		case <-timeout.C:
			t.Fatalf("timed out waiting for %s", description)
		case <-poll.C:
		}
	}
}

func (p *finishProcess) kill(t *testing.T) {
	t.Helper()
	if err := p.cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	<-p.done
	if p.err == nil || p.stdout.Len() != 0 {
		t.Fatalf("completion process delivered a response before being killed: %v, %s", p.err, p.stdout.String())
	}
}

func lookupFinishedInProcess(t *testing.T, req workflow.FinishInvocationRequest) workflow.InvocationRecord {
	t.Helper()
	response := startFinishProcess(t, finishProcessRequest{Finish: req, Lookup: true}).receive(t)
	if response.Error != "" || !response.Found || response.Record.ID != req.ID {
		t.Fatalf("fresh Invocation lookup failed: found=%t, ID %q, error %s", response.Found, response.Record.ID, response.Error)
	}
	return response.Record
}

func Test_FLOW_181_ConcurrentDeliveryRecoversOneTransition(t *testing.T) {
	if os.Getenv(finishProcessEnv) == "1" {
		runFinishProcess(t)
		return
	}
	f := newFinishFixture(t, "impl")
	record := reserveInvocation(t, f.reservation())
	req := finishRequest(record)
	write(t, f.root, doneActual, "ready\n")
	pending := readFile(t, f.root, pendingCommitChange)
	write(t, f.control, "pause-alpha", "")
	defer write(t, f.control, "resume", "")

	first := startFinishProcess(t, finishProcessRequest{Finish: req})
	first.waitFor(t, f.control, "inputs-read")
	running := lookupFinishedInProcess(t, req)
	if running.Status != workflow.InvocationCompleting || running.Outcome != nil {
		t.Errorf("in-flight invocation = %s, outcome present %t", running.Status, running.Outcome != nil)
	}
	cancel := startFinishProcess(t, finishProcessRequest{Finish: req, Cancel: true}).receive(t)
	if cancel.Error == "" {
		t.Error("CancelInvocation accepted while verification was still running")
	}
	second := startFinishProcess(t, finishProcessRequest{Finish: req})
	write(t, f.control, "resume", "")
	advanced := first.receive(t)
	if advanced.Error != "" || advanced.Result.Disposition != workflow.InvocationAdvanced || advanced.Result.State.ClaimOID != "" {
		t.Fatalf("first delivery = %q, claim %q, error %s", advanced.Result.Disposition, advanced.Result.State.ClaimOID, advanced.Error)
	}
	duplicate := second.receive(t)
	if duplicate.Error == "" {
		assertSameFinish(t, duplicate.Result, advanced.Result)
	}
	assertDoneHooks(t, f.control, "alpha", "beta", "boundaries")
	assertVerifiedCommit(t, f.root, f.held, advanced.Result.Result, pending, "applied", "tests=3 failing=0 passing=3")

	saved := lookupFinishedInProcess(t, req)
	if saved.Status != workflow.InvocationConsumed || saved.Outcome == nil || saved.Host == nil ||
		*saved.Host != req.Host || saved.AttemptsRemaining != record.AttemptsRemaining {
		t.Fatalf("saved delivery status %s, outcome present %t, host %+v, attempts remaining %d",
			saved.Status, saved.Outcome != nil, saved.Host, saved.AttemptsRemaining)
	}
	assertSameFinish(t, *saved.Outcome, advanced.Result)
	again := startFinishProcess(t, finishProcessRequest{Finish: req}).receive(t)
	if again.Error != "" {
		t.Fatalf("identical redelivery after release: %s", again.Error)
	}
	assertSameFinish(t, again.Result, advanced.Result)

	other := req
	other.Host.Session += "-different"
	conflict, err := finish(other)
	assertErrorCode(t, "conflicting redelivery", err, "P01")
	if conflict.RecoveryAction != workflow.InvocationInspect {
		t.Errorf("conflicting redelivery action = %q, want inspect_invocation", conflict.RecoveryAction)
	}
	assertDoneHooks(t, f.control, "alpha", "beta", "boundaries")
	assertCommits(t, f.root, archivedCommitChange, []string{
		advanced.Result.State.Head, f.held.PhaseBase, git(t, f.root, "rev-parse", f.held.PhaseBase+"^"),
	})
}

func Test_FLOW_051_DelegatedProvenanceRecordsAliasAndDeliverySeparately(t *testing.T) {
	f := newFinishFixture(t, "impl")
	pending := readFile(t, f.root, pendingCommitChange)
	initial, _ := contracts.Section(pending, "Provenance")
	req := finishRequest(reserveInvocation(t, f.reservation()))
	write(t, f.root, doneActual, "ready\n")
	result, err := finish(req)
	if err != nil {
		t.Fatalf("delegated implementation: %v", err)
	}
	assertVerifiedCommit(t, f.root, f.held, result.Result, pending, "applied", "tests=3 failing=0 passing=3")
	committed, _ := contracts.Section(git(t, f.root, "show", "HEAD:"+archivedCommitChange), "Provenance")
	lines := func(body string) []string {
		return slices.DeleteFunc(strings.Split(body, "\n"), func(line string) bool { return strings.TrimSpace(line) == "" })
	}
	before, after := lines(initial), lines(committed)
	if len(after) != len(before)+1 || !slices.Equal(after[:len(after)-1], before) {
		t.Fatalf("provenance changed earlier nonblank lines: %q -> %q", before, after)
	}
	line := after[len(after)-1]
	fields := strings.Fields(line)
	if len(fields) < 3 {
		t.Fatalf("new provenance line has no phase and date: %q", line)
	}
	if _, err := time.Parse(time.RFC3339Nano, fields[2]); err != nil {
		t.Errorf("provenance date %q: %v", fields[2], err)
	}
	for _, want := range []string{"agent=" + invocationWorker, "host", "fireweed=" + assets.Version()} {
		if !strings.Contains(line, want) {
			t.Errorf("provenance line %q lacks %q", line, want)
		}
	}
	for _, reported := range []string{req.Host.Session, req.Host.Model, req.Host.Termination} {
		if strings.Contains(line, reported) {
			t.Errorf("verification provenance includes host-reported fact %q", reported)
		}
	}
	assertPlaybookHash(t, line, finishPlaybook)
	saved := lookupFinishedInProcess(t, req)
	if saved.Host == nil || *saved.Host != req.Host || saved.Outcome == nil || saved.Outcome.State.Head != result.State.Head {
		t.Errorf("lookup did not expose the separate verified phase and host metadata: %+v", saved)
	}
}

func Test_FLOW_181_FLOW_182_CancelInterruptedVerificationRetainsEvidenceAndAllowance(t *testing.T) {
	f := newFinishFixture(t, "impl")
	reservation := f.reservation()
	record := reserveInvocation(t, reservation)
	req := finishRequest(record)
	write(t, f.root, doneActual, "ready\n")
	pending := readFile(t, f.root, pendingCommitChange)
	write(t, f.control, "pause-boundaries", "")
	defer write(t, f.control, "resume", "")
	child := startFinishProcess(t, finishProcessRequest{Finish: req})
	child.waitFor(t, f.control, "inputs-read")
	child.kill(t)
	assertDoneHooks(t, f.control, "alpha", "beta", "boundaries")
	dir := filepath.Join(".fireweed", "runs", f.held.Run, "impl")
	alpha, beta := readFile(t, f.root, filepath.Join(dir, "alpha.json")), readFile(t, f.root, filepath.Join(dir, "beta.json"))

	saved := lookupFinishedInProcess(t, req)
	if saved.Status != workflow.InvocationInterrupted || saved.Outcome != nil ||
		saved.RecoveryAction != workflow.InvocationCancel || saved.AttemptsRemaining < record.AttemptsRemaining {
		t.Errorf("interrupted lookup = status %s, outcome present %t, action %q, remaining %d",
			saved.Status, saved.Outcome != nil, saved.RecoveryAction, saved.AttemptsRemaining)
	}
	again, err := finish(req)
	assertErrorCode(t, "redelivery after interruption", err, "P01")
	if again.RecoveryAction != workflow.InvocationCancel {
		t.Errorf("interrupted redelivery action = %q, want cancel_invocation", again.RecoveryAction)
	}
	reservation.PromptID += "-different"
	if second, err := workflow.ReserveInvocation(reservation); err == nil || second.ID != "" {
		t.Errorf("reservation while completion is unsettled = %q, %v", second.ID, err)
	}
	assertDoneHooks(t, f.control, "alpha", "beta", "boundaries")
	assertDoneStillHeld(t, f.root, f.held, pending)

	cancel := startFinishProcess(t, finishProcessRequest{Finish: req, Cancel: true}).receive(t)
	if cancel.Error != "" {
		t.Fatalf("cancel interrupted completion: %s", cancel.Error)
	}
	lookupInvocation(t, f.root, record.ID, workflow.InvocationCancelled)
	assertDoneStillHeld(t, f.root, f.held, pending)
	if readFile(t, f.root, doneActual) != "ready\n" || readFile(t, f.root, filepath.Join(dir, "alpha.json")) != alpha ||
		readFile(t, f.root, filepath.Join(dir, "beta.json")) != beta {
		t.Error("cancellation discarded worker work or retained verification evidence")
	}

	write(t, f.control, "resume", "")
	write(t, f.control, "calls", "")
	f.refuse(t, req, "P01")
	next := reserveInvocation(t, reservation)
	if next.ID == record.ID || next.AttemptsRemaining != record.AttemptsRemaining {
		t.Fatalf("retry after an unrecorded verification outcome reused an ID or consumed allowance: old %+v, new %+v", record, next)
	}
	result, err := finish(finishRequest(next))
	if err != nil || result.Disposition != workflow.InvocationAdvanced || result.State.Phase != "applied" {
		t.Fatalf("fresh attempt = disposition %q, phase %q, error %v", result.Disposition, result.State.Phase, err)
	}
	assertDoneHooks(t, f.control, "alpha", "beta", "boundaries")
}

func Test_FLOW_181_FLOW_182_CancelRecoversCommittedResultAfterLostResponse(t *testing.T) {
	for _, phase := range []string{"evals", "impl"} {
		t.Run(phase, func(t *testing.T) {
			f := newFinishFixture(t, phase)
			record := reserveInvocation(t, f.reservation())
			req := finishRequest(record)
			next, counts := "audit", "tests=2 failing=1 passing=1"
			hooks := []string{"alpha"}
			if phase == "impl" {
				write(t, f.root, doneActual, "ready\n")
				next, counts, hooks = "applied", "tests=3 failing=0 passing=3", []string{"alpha", "beta", "boundaries"}
			}
			pending := readFile(t, f.root, pendingCommitChange)
			child := startFinishProcess(t, finishProcessRequest{Finish: req, PauseReply: f.control})
			if phase == "impl" {
				child.waitFor(t, f.control, "reply-ready")
				if claim := git(t, f.root, "for-each-ref", "--format=%(objectname)", "refs/fireweed/claims/manual"); claim != "" {
					t.Fatalf("implementation reply was ready before releasing the claim: %s", claim)
				}
			} else {
				child.await(t, "phase commit published", func() bool {
					if head(t, f.root) != f.held.Head {
						return true
					}
					if _, err := os.Stat(filepath.Join(f.control, "reply-ready")); err == nil {
						t.Fatal("FinishInvocation returned without publishing the expected phase")
					}
					return false
				})
			}
			child.kill(t)
			committed := head(t, f.root)
			if committed == f.held.Head {
				t.Fatal("lost-response fixture did not commit the phase")
			}
			cancel := startFinishProcess(t, finishProcessRequest{Finish: req, Cancel: true}).receive(t)
			if cancel.Error != "" {
				t.Fatalf("resolve delivery after commit %s: %s", committed, cancel.Error)
			}
			saved := lookupFinishedInProcess(t, req)
			if saved.Status != workflow.InvocationConsumed || saved.Outcome == nil ||
				saved.Outcome.Disposition != workflow.InvocationAdvanced || saved.Outcome.State.Head != committed ||
				saved.Outcome.State.PhaseBase != committed ||
				saved.AttemptsRemaining != record.AttemptsRemaining {
				t.Fatalf("lost reply resolved as status %s, outcome %+v, attempts remaining %d",
					saved.Status, saved.Outcome, saved.AttemptsRemaining)
			}
			assertVerifiedCommit(t, f.root, f.held, saved.Outcome.Result, pending, next, counts)
			assertDoneHooks(t, f.control, hooks...)
			if phase == "impl" {
				if claim := git(t, f.root, "for-each-ref", "--format=%(objectname)", "refs/fireweed/claims/manual"); claim != "" {
					t.Errorf("recovery left the applied phase's claim held: %s", claim)
				}
			} else if current, err := workflow.Current(f.root, f.held.Change.Path); err != nil ||
				current.ClaimOID != saved.Outcome.State.ClaimOID || current.ClaimOID == "" || current.Phase != "audit" {
				t.Errorf("recovery did not preserve the next held phase: claim %q, phase %q, error %v", current.ClaimOID, current.Phase, err)
			}
			replayed := startFinishProcess(t, finishProcessRequest{Finish: req}).receive(t)
			if replayed.Error != "" {
				t.Fatalf("replay after resolution: %s", replayed.Error)
			}
			assertSameFinish(t, replayed.Result, *saved.Outcome)
			assertDoneHooks(t, f.control, hooks...)
		})
	}
}
