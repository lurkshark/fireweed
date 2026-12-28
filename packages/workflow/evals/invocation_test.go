package evals_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/lurkshark/fireweed/packages/contracts"
	"github.com/lurkshark/fireweed/packages/workflow"
)

const invocationWorker = "fixture-worker"
const invocationAuditor = "fixture-auditor"
const invocationPrompt = "fixture-prompt-identity"
const invocationEval = "packages/alpha/evals/invocation.txt"
const invocationPlaybook = ".fireweed/playbooks/impl.md"
const invocationCoordinatorEnv = "FIREWEED_EVAL_INVOCATION_COORDINATOR"

type invocationFixture struct {
	main string
	held workflow.State
	req  workflow.ReserveInvocationRequest
}

func newInvocationFixture(t *testing.T, limit int, timeout time.Duration, recorded bool) invocationFixture {
	t.Helper()
	main := blockFixture(t, `agent:
  default: fixture-worker
  commands:
    fixture-worker: [sh, worker.sh, "{prompt_file}"]
    fixture-auditor: [sh, auditor.sh, "{prompt_file}"]
    review-agent: [sh, reviewer.sh, "{prompt_file}"]
audit:
  agent: fixture-auditor
challenge:
  reviewer: review-agent
`+"attempts: "+strconv.Itoa(limit)+"\ntimeout: "+timeout.String()+"\n", "", "", "", "")
	write(t, main, invocationPlaybook, "# Approved fixture implementation playbook\n")
	write(t, main, challengeEval, frozenAssertion)
	hook := readFile(t, main, ".fireweed/eval.sh")
	write(t, main, ".fireweed/eval.sh", strings.Replace(hook, "[ -f packages/alpha/internal/ready ]", "sh "+challengeEval, 1))
	commit(t, main, "approve invocation inputs")

	owner := filepath.Join(t.TempDir(), "owner worktree")
	git(t, main, "worktree", "add", "-b", "owner", owner, "HEAD")
	owner, err := filepath.EvalSymlinks(owner)
	if err != nil {
		t.Fatal(err)
	}
	var held workflow.State
	if recorded {
		toAudit(t, owner)
		completeAuditPhase(t, owner, openFinding+"\n", "evals")
		held, err = workflow.Current(owner, pendingCommitChange)
		if err != nil {
			t.Fatal(err)
		}
	} else {
		held = start(t, owner)
	}
	return invocationFixture{main: main, held: held, req: workflow.ReserveInvocationRequest{
		Root: owner, Change: held.Change.Path, ClaimOID: held.ClaimOID,
		Role: "worker", AgentAlias: invocationWorker, PromptID: invocationPrompt,
		AttemptLimit: limit, Timeout: timeout,
	}}
}

func reserveInvocation(t *testing.T, req workflow.ReserveInvocationRequest) workflow.InvocationRecord {
	t.Helper()
	record, err := workflow.ReserveInvocation(req)
	if err != nil {
		t.Fatalf("ReserveInvocation: %v", err)
	}
	if record.ID == "" {
		t.Fatal("ReserveInvocation returned an empty ID")
	}
	return record
}

func lookupInvocation(t *testing.T, root, id string, want workflow.InvocationStatus) workflow.InvocationRecord {
	t.Helper()
	record, found, err := workflow.Invocation(root, id)
	if err != nil || !found || record.ID == "" || id != "" && record.ID != id || record.Status != want {
		t.Fatalf("Invocation(%q) = %+v, found %t, error %v; want %s", id, record, found, err, want)
	}
	return record
}

func cancelInvocation(t *testing.T, root, id string) {
	t.Helper()
	if err := workflow.CancelInvocation(root, id); err != nil {
		t.Fatalf("CancelInvocation(%q): %v", id, err)
	}
}

func sameInvocation(t *testing.T, got, want workflow.InvocationRecord) {
	t.Helper()
	got.Remaining = want.Remaining
	if !got.Deadline.Equal(want.Deadline) {
		t.Errorf("invocation deadline changed from %v to %v", want.Deadline, got.Deadline)
	}
	got.Deadline = want.Deadline
	if got != want {
		t.Errorf("invocation = %+v, want %+v", got, want)
	}
}

type invocationProcessRequest struct {
	Reservation workflow.ReserveInvocationRequest
	ID          string
	Lookup      bool
}

type invocationProcessResult struct {
	Record workflow.InvocationRecord
	Found  bool
	Error  string
}

// The test binary is the coordinator in a separate OS process. Only fixture
// request fields cross stdin, and no process-local lifecycle state is shared.
func runInvocationCoordinator(t *testing.T) {
	t.Helper()
	var request invocationProcessRequest
	if err := json.NewDecoder(os.Stdin).Decode(&request); err != nil {
		t.Fatal(err)
	}
	var result invocationProcessResult
	var err error
	if request.Lookup {
		result.Record, result.Found, err = workflow.Invocation(request.Reservation.Root, request.ID)
	} else {
		result.Record, err = workflow.ReserveInvocation(request.Reservation)
	}
	if err != nil {
		result.Error = err.Error()
	}
	if err := json.NewEncoder(os.Stdout).Encode(result); err != nil {
		t.Fatal(err)
	}
}

func invocationCoordinator(t *testing.T, req invocationProcessRequest) *exec.Cmd {
	t.Helper()
	bin, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	cmd := exec.CommandContext(ctx, bin, "-test.run=^Test_FLOW_175_ConcurrentCoordinatorsRecoverOneReservation$")
	cmd.Env = append(os.Environ(), invocationCoordinatorEnv+"=1")
	cmd.Stdin = bytes.NewReader(data)
	return cmd
}

func readInvocationProcess(t *testing.T, out []byte, err error) invocationProcessResult {
	t.Helper()
	if err != nil {
		t.Fatalf("coordinator process: %v, stdout %s", err, out)
	}
	var result invocationProcessResult
	if err := json.NewDecoder(bytes.NewReader(out)).Decode(&result); err != nil {
		t.Fatalf("decode coordinator result from %q: %v", out, err)
	}
	return result
}

func raceInvocationCoordinators(t *testing.T, first, second workflow.ReserveInvocationRequest) (invocationProcessResult, invocationProcessResult) {
	t.Helper()
	type response struct {
		out []byte
		err error
	}
	startRace := make(chan struct{})
	responses := make(chan response, 2)
	for _, req := range []workflow.ReserveInvocationRequest{first, second} {
		cmd := invocationCoordinator(t, invocationProcessRequest{Reservation: req})
		go func() {
			<-startRace
			out, err := cmd.Output()
			responses <- response{out, err}
		}()
	}
	close(startRace)
	a := <-responses
	b := <-responses
	return readInvocationProcess(t, a.out, a.err), readInvocationProcess(t, b.out, b.err)
}

func Test_FLOW_175_ConcurrentCoordinatorsRecoverOneReservation(t *testing.T) {
	if os.Getenv(invocationCoordinatorEnv) == "1" {
		runInvocationCoordinator(t)
		return
	}
	f := newInvocationFixture(t, 3, 2*time.Minute, false)
	before := time.Now()
	a, b := raceInvocationCoordinators(t, f.req, f.req)
	if a.Error != "" || b.Error != "" {
		t.Fatalf("identical concurrent requests returned errors %q and %q", a.Error, b.Error)
	}
	got := a.Record
	sameInvocation(t, b.Record, got)
	if got.ID == "" || got.ID == f.held.ClaimOID || got.ID == f.held.Run || got.ID == strconv.Itoa(got.Attempt) ||
		got.Worktree != f.req.Root || got.ClaimOID != f.held.ClaimOID || got.Run != f.held.Run ||
		got.Change != f.held.Change.Path || got.Phase != f.held.Phase || got.PhaseBase != f.held.PhaseBase ||
		got.InputID == "" || got.Role != f.req.Role || got.AgentAlias != f.req.AgentAlias || got.PromptID != f.req.PromptID ||
		got.Attempt != 1 || got.AttemptsRemaining != 2 || got.Status != workflow.InvocationPending ||
		got.Deadline.Before(before.Add(f.req.Timeout)) || got.Deadline.After(time.Now().Add(f.req.Timeout)) {
		t.Fatalf("reservation = %+v, want the first attempt bound to the linked claim and approved dispatch", got)
	}

	write(t, f.req.Root, invocationEval, "permitted eval edit\n")
	sameInvocation(t, reserveInvocation(t, f.req), got)
	changedPolicy := f.req
	changedPolicy.AttemptLimit, changedPolicy.Timeout = 8, time.Hour
	if changed, err := workflow.ReserveInvocation(changedPolicy); err == nil {
		sameInvocation(t, changed, got)
	}
	foreign := f.req
	foreign.Root = f.main
	_, err := workflow.ReserveInvocation(foreign)
	assertErrorCode(t, "foreign reservation", err, "P02")
	sameInvocation(t, lookupInvocation(t, f.req.Root, "", workflow.InvocationPending), got)
}

func Test_FLOW_175_CompetingPromptsCannotReserveSeparateAttempts(t *testing.T) {
	f := newInvocationFixture(t, 3, time.Minute, false)
	competing := f.req
	competing.PromptID = "competing-prompt"
	a, b := raceInvocationCoordinators(t, f.req, competing)
	if a.Error != "" && b.Error != "" {
		t.Fatalf("neither coordinator reserved an attempt: %q and %q", a.Error, b.Error)
	}
	got := lookupInvocation(t, f.req.Root, "", workflow.InvocationPending)
	if got.Attempt != 1 || got.AttemptsRemaining != 2 ||
		got.PromptID != f.req.PromptID && got.PromptID != competing.PromptID {
		t.Errorf("outstanding record did not reserve one attempt for one of the prompts: %+v", got)
	}
	for _, result := range []invocationProcessResult{a, b} {
		if result.Error == "" {
			sameInvocation(t, result.Record, got)
		} else if result.Record.ID != "" {
			t.Errorf("refused reservation returned an invocation ID: %+v", result)
		}
	}
}

func Test_FLOW_175_ReservationProtectsApprovedPhaseInputs(t *testing.T) {
	f := newInvocationFixture(t, 2, time.Minute, false)
	if result, err := done(f.req.Root); err != nil || result.State.Phase != "audit" {
		t.Fatalf("evals Done = %q, %v", result.State.Phase, err)
	}
	completeAuditPhase(t, f.req.Root, reviewAuditPassForInvocation, "impl")
	held, err := workflow.Current(f.req.Root, f.req.Change)
	if err != nil {
		t.Fatal(err)
	}
	f.req.ClaimOID = held.ClaimOID
	first := reserveInvocation(t, f.req)
	write(t, f.req.Root, challengeReady, "48001\n")
	sameInvocation(t, reserveInvocation(t, f.req), first)

	for _, edit := range []struct{ path, contents string }{
		{"fireweed.yaml", "modules: [\n"},
		{invocationPlaybook, "# Substituted playbook\n"},
		{pendingCommitChange, strings.Replace(readFile(t, f.req.Root, pendingCommitChange), newClause, "Alpha MUST return a substituted value.", 1)},
		{challengeEval, "exit 0\n"},
	} {
		t.Run(edit.path, func(t *testing.T) {
			before := readFile(t, f.req.Root, edit.path)
			if before == edit.contents {
				t.Fatal("fixture did not change the approved input")
			}
			write(t, f.req.Root, edit.path, edit.contents)
			changed, err := workflow.ReserveInvocation(f.req)
			if err == nil || changed.ID != "" {
				t.Errorf("reservation with edited %s = %+v, %v; want refusal", edit.path, changed, err)
			}
			if readFile(t, f.req.Root, edit.path) != edit.contents {
				t.Errorf("reservation rewrote %s", edit.path)
			}
			write(t, f.req.Root, edit.path, before)
			sameInvocation(t, reserveInvocation(t, f.req), first)
		})
	}
}

const reviewAuditPassForInvocation = "Checked IDs: ALP-001\nNo findings\n"

type invocationFileStamp struct {
	mode     fs.FileMode
	size     int64
	modified time.Time
}

func invocationFiles(t *testing.T, roots ...string) map[string]invocationFileStamp {
	t.Helper()
	files := make(map[string]invocationFileStamp)
	for _, root := range roots {
		err := filepath.WalkDir(root, func(file string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			info, err := entry.Info()
			if err != nil {
				return err
			}
			files[file] = invocationFileStamp{info.Mode(), info.Size(), info.ModTime()}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return files
}

func invocationDone(root, id string) (workflow.Result, error) {
	req := request(root)
	req.AgentAlias = invocationWorker
	req.InvocationID = id
	return workflow.Done(context.Background(), req)
}

func Test_FLOW_176_RestartLookupIsReadOnlyAndWorktreePrivate(t *testing.T) {
	f := newInvocationFixture(t, 2, 2*time.Minute, false)
	first := reserveInvocation(t, f.req)
	write(t, f.req.Root, invocationEval, "draft after dispatch\n")
	refs := releaseRefs(t, f.req.Root)
	files := invocationFiles(t, f.main, f.req.Root)

	lookup := invocationProcessRequest{Reservation: workflow.ReserveInvocationRequest{Root: f.req.Root}, Lookup: true}
	for _, id := range []string{"", first.ID} {
		lookup.ID = id
		before := time.Now()
		out, err := invocationCoordinator(t, lookup).Output()
		recovered := readInvocationProcess(t, out, err)
		after := time.Now()
		if recovered.Error != "" || !recovered.Found {
			t.Fatalf("fresh coordinator lookup = %+v", recovered)
		}
		sameInvocation(t, recovered.Record, first)
		if got := recovered.Record.Remaining; got <= 0 || got < first.Deadline.Sub(after) || got > first.Deadline.Sub(before) {
			t.Errorf("remaining deadline = %v, want time to the original deadline %v", got, first.Deadline)
		}
	}

	if record, found, err := workflow.Invocation(f.req.Root, "never-issued"); err != nil || found || record.ID != "" {
		t.Errorf("unknown lookup = %+v, %t, %v", record, found, err)
	}
	record, found, err := workflow.Invocation(f.main, first.ID)
	assertErrorCode(t, "foreign invocation lookup", err, "P02")
	if found || record != (workflow.InvocationRecord{}) || err != nil &&
		(strings.Contains(err.Error(), first.PromptID) || strings.Contains(err.Error(), first.InputID)) {
		t.Errorf("foreign lookup exposed invocation data: %+v, %t, %v", record, found, err)
	}
	if !reflect.DeepEqual(invocationFiles(t, f.main, f.req.Root), files) || releaseRefs(t, f.req.Root) != refs {
		t.Error("Invocation changed files or refs")
	}

	completed, err := invocationDone(f.req.Root, first.ID)
	if err != nil || completed.State.Phase != "audit" {
		t.Fatalf("Done bound to reservation = %q, %v", completed.State.Phase, err)
	}
	out, err := invocationCoordinator(t, lookup).Output()
	settled := readInvocationProcess(t, out, err)
	used := settled.Record
	if settled.Error != "" || !settled.Found || used.ID != first.ID || used.Status != workflow.InvocationConsumed ||
		used.Run != first.Run || used.ClaimOID != first.ClaimOID || used.Attempt != first.Attempt {
		t.Errorf("consumed record lost its reservation identity: %+v", used)
	}
	prompt, err := workflow.Context(f.req.Root, f.req.Change, true)
	if err != nil || strings.Contains(prompt, first.ID) || strings.Contains(prompt, first.PromptID) {
		t.Errorf("audit context exposed invocation state or could not be read: %v", err)
	}
	if got := git(t, f.req.Root, "diff-tree", "--no-commit-id", "--name-only", "-r", "HEAD"); got != f.req.Change+"\n"+invocationEval {
		t.Errorf("phase commit tracked unexpected files: %q", got)
	}
	if change := readFile(t, f.req.Root, f.req.Change); strings.Contains(change, first.ID) || strings.Contains(change, first.PromptID) {
		t.Error("phase commit recorded invocation state in the change")
	}

	f.req.ClaimOID, f.req.Role, f.req.AgentAlias = completed.State.ClaimOID, "audit", invocationAuditor
	f.req.PromptID = "independent-audit-prompt"
	audit := reserveInvocation(t, f.req)
	if audit.ID == first.ID || audit.InputID == "" || audit.InputID == first.InputID ||
		audit.Role != "audit" || audit.AgentAlias != invocationAuditor ||
		audit.ClaimOID != completed.State.ClaimOID || audit.PhaseBase != completed.State.PhaseBase || audit.Phase != "audit" {
		t.Errorf("audit reservation has the wrong phase identity: %+v", audit)
	}
}

func assertInvocationCannotComplete(t *testing.T, root, id string) {
	t.Helper()
	before := recoveryRepoState(t, root)
	result, err := invocationDone(root, id)
	if err == nil || len(result.Reports) != 0 {
		t.Errorf("invalid invocation completed or ran evals: phase %q, reports %v, error %v", result.State.Phase, result.Reports, err)
	}
	if !slices.Equal(recoveryRepoState(t, root), before) {
		t.Error("invalid completion changed HEAD, claims, index or working files")
	}
}

func Test_FLOW_177_CancelAndExpireOnlyTheMatchingInvocation(t *testing.T) {
	for _, expiry := range []bool{false, true} {
		name, timeout, terminal := "cancel", time.Minute, workflow.InvocationCancelled
		if expiry {
			name, timeout, terminal = "expire", time.Nanosecond, workflow.InvocationExpired
		}
		t.Run(name, func(t *testing.T) {
			f := newInvocationFixture(t, 2, timeout, false)
			first := reserveInvocation(t, f.req)
			write(t, f.req.Root, invocationEval, "unfinished eval edit\n")
			before := recoveryRepoState(t, f.req.Root)
			if !expiry {
				assertErrorCode(t, "foreign cancellation", workflow.CancelInvocation(f.main, first.ID), "P02")
				_ = workflow.CancelInvocation(f.req.Root, "never-issued")
				lookupInvocation(t, f.req.Root, first.ID, workflow.InvocationPending)
				cancelInvocation(t, f.req.Root, first.ID)
			}
			out, err := invocationCoordinator(t, invocationProcessRequest{
				Reservation: workflow.ReserveInvocationRequest{Root: f.req.Root}, ID: first.ID, Lookup: true,
			}).Output()
			checked := readInvocationProcess(t, out, err)
			got := checked.Record
			if checked.Error != "" || !checked.Found || got.ID != first.ID || got.Status != terminal ||
				got.Attempt != first.Attempt || got.AttemptsRemaining != first.AttemptsRemaining ||
				!got.Deadline.Equal(first.Deadline) || got.Remaining != 0 {
				t.Errorf("terminal invocation changed deadline or spent allowance: %+v", got)
			}
			after := recoveryRepoState(t, f.req.Root)
			// The controller may update its local invocation record.
			if !slices.Equal(before[:1], after[:1]) || !slices.Equal(before[2:], after[2:]) ||
				readFile(t, f.req.Root, invocationEval) != "unfinished eval edit\n" {
				t.Error("invalidation changed HEAD, index or working edits")
			}
			current, err := workflow.Current(f.req.Root, f.req.Change)
			if err != nil || current.ClaimOID != f.held.ClaimOID {
				t.Fatalf("claim after invalidation = %q, %v", current.ClaimOID, err)
			}
			assertInvocationCannotComplete(t, f.req.Root, first.ID)
			next := reserveInvocation(t, f.req)
			if next.ID == first.ID || next.Run != first.Run || next.ClaimOID != first.ClaimOID ||
				next.Attempt != first.Attempt+1 || next.AttemptsRemaining != 0 {
				t.Errorf("reissued reservation reused identity or spent allowance: first %+v, next %+v", first, next)
			}
			_ = workflow.CancelInvocation(f.req.Root, first.ID)
			if !expiry {
				sameInvocation(t, lookupInvocation(t, f.req.Root, next.ID, workflow.InvocationPending), next)
			} else {
				lookupInvocation(t, f.req.Root, next.ID, workflow.InvocationExpired)
			}
		})
	}
}

func Test_FLOW_177_ReleaseAndAbandonInvalidateEvenAtTheSamePhaseBase(t *testing.T) {
	for _, abandon := range []bool{false, true} {
		name := "release and reclaim the same base"
		if abandon {
			name = "abandon and restore the same run"
		}
		t.Run(name, func(t *testing.T) {
			f := newInvocationFixture(t, 3, time.Minute, true)
			root := f.req.Root
			first := reserveInvocation(t, f.req)
			if abandon {
				oid, err := workflow.Abandon(root, f.req.Change)
				if err != nil || oid == "" {
					t.Fatalf("Abandon = %q, %v", oid, err)
				}
				lookupInvocation(t, root, first.ID, workflow.InvocationCancelled)
				git(t, root, "revert", "--no-edit", oid)
			} else {
				before := recoveryRepoState(t, root)
				if err := workflow.Release(root, f.req.Change); err != nil {
					t.Fatal(err)
				}
				after := recoveryRepoState(t, root)
				if before[0] != after[0] || !slices.Equal(before[2:], after[2:]) {
					t.Error("Release changed HEAD, files or index")
				}
				lookupInvocation(t, root, first.ID, workflow.InvocationCancelled)
			}
			held := start(t, root)
			if held.Run != first.Run || held.Phase != first.Phase || !abandon && held.PhaseBase != first.PhaseBase {
				t.Fatalf("reacquired fixture has run/phase/base %q/%q/%q, previous record %+v", held.Run, held.Phase, held.PhaseBase, first)
			}
			assertInvocationCannotComplete(t, root, first.ID)
			if stale, err := workflow.ReserveInvocation(f.req); err == nil || stale.ID != "" {
				t.Errorf("stale coordinator reserved against the new claim: %+v, %v", stale, err)
			}
			f.req.ClaimOID = held.ClaimOID
			next := reserveInvocation(t, f.req)
			if next.ID == first.ID || next.ClaimOID != held.ClaimOID || next.ClaimOID == first.ClaimOID ||
				next.Attempt != first.Attempt+1 || next.AttemptsRemaining != first.AttemptsRemaining-1 {
				t.Errorf("reacquired run lost exact claim binding or spent allowance: old %+v, new %+v", first, next)
			}
		})
	}
}

func Test_FLOW_178_OnlyClearingRecordedBlockOpensAnotherAllowance(t *testing.T) {
	for _, clearing := range []string{"recover", "remove reason", "review"} {
		t.Run(clearing, func(t *testing.T) {
			f := newInvocationFixture(t, 1, time.Minute, true)
			root := f.req.Root
			if clearing == "review" {
				if result, err := done(root); err != nil || result.State.Phase != "audit" {
					t.Fatalf("revised evals Done = %q, %v", result.State.Phase, err)
				}
				completeAuditPhase(t, root, reviewAuditPassForInvocation, "impl")
				var err error
				f.held, err = workflow.Current(root, f.req.Change)
				if err != nil {
					t.Fatal(err)
				}
				f.req.ClaimOID = f.held.ClaimOID
			}
			first := reserveInvocation(t, f.req)
			if first.AttemptsRemaining != 0 {
				t.Fatalf("one-attempt allowance has %d attempts left", first.AttemptsRemaining)
			}
			if clearing == "review" {
				write(t, root, challengeReady, "48000\n")
				putChallengeNotes(t, root, challengeNotes(t, challengeEvidence()))
				result, err := invocationDone(root, first.ID)
				assertErrorCode(t, "delegated challenge", err, "P06")
				if result.PendingChallenge == nil {
					t.Fatal("Done did not save the submitted challenge")
				}
				var reviewErr error
				f.held, reviewErr = workflow.Review(context.Background(), workflow.ReviewRequest{
					Root: root, Change: f.req.Change, Reviewer: challengeReviewer,
					AttemptOID: result.PendingChallenge.AttemptOID, Disposition: "implementation", Rationale: reviewRationale,
				})
				if reviewErr != nil {
					t.Fatalf("Review: %v", reviewErr)
				}
			} else {
				cancelInvocation(t, root, first.ID)
				retry := f.req
				retry.PromptID = "replacement-prompt-at-limit"
				if overLimit, err := workflow.ReserveInvocation(retry); err == nil || overLimit.ID != "" {
					t.Errorf("exhausted allowance accepted another invocation: %+v, %v", overLimit, err)
				}
				write(t, root, invocationEval, "recoverable eval edit\n")
				block(t, root, "invocation allowance exhausted")
				if clearing == "recover" {
					var err error
					f.held, err = workflow.Recover(context.Background(), recoverRequest(root))
					if err != nil {
						t.Fatalf("Recover: %v", err)
					}
					if got := readFile(t, root, invocationEval); got != "recoverable eval edit\n" {
						t.Errorf("Recover restored %q", got)
					}
				} else {
					editRecoveryChange(t, root, func(doc *contracts.Document) { delete(doc.Frontmatter, "blocked") })
					commit(t, root, "owner removes the recorded reason")
					f.held = start(t, root)
				}
			}
			if f.held.Run != first.Run || f.held.Phase != first.Phase || f.held.Change.Document.Frontmatter["audit_rounds"] != 1 {
				t.Fatalf("clearing block changed run, phase or audit rounds: %q, %q, %v", f.held.Run,
					f.held.Phase, f.held.Change.Document.Frontmatter["audit_rounds"])
			}
			f.req.ClaimOID = f.held.ClaimOID
			next := reserveInvocation(t, f.req)
			if next.ID == first.ID || next.AttemptsRemaining != 0 {
				t.Errorf("reopened allowance did not issue exactly one fresh attempt: old %+v, new %+v", first, next)
			}
			if err := workflow.Release(root, f.req.Change); err != nil {
				t.Fatal(err)
			}

			// Claim the same committed base in a fresh linked checkout. The
			// previous checkout can retain its recovered edits and prompt is absent.
			other := filepath.Join(t.TempDir(), "new coordinator checkout")
			git(t, f.main, "worktree", "add", "-b", "second-owner", other, f.held.PhaseBase)
			held := start(t, other)
			if held.Run != first.Run || held.Phase != first.Phase || held.PhaseBase != f.held.PhaseBase {
				t.Fatalf("fresh checkout did not recover the same run and base: %s/%s/%s", held.Run, held.Phase, held.PhaseBase)
			}
			f.req.Root, f.req.ClaimOID, f.req.PromptID = other, held.ClaimOID, "new-prompt-identity"
			out, err := invocationCoordinator(t, invocationProcessRequest{Reservation: f.req}).Output()
			restarted := readInvocationProcess(t, out, err)
			if restarted.Error == "" || restarted.Record.ID != "" {
				t.Errorf("restarted coordinator reset the exhausted allowance: %+v", restarted)
			}
		})
	}
}
