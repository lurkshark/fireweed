package evals_test

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lurkshark/fireweed/packages/contracts"
	"github.com/lurkshark/fireweed/packages/runner"
	"github.com/lurkshark/fireweed/packages/workflow"
)

func Test_RUN_106_HostSoftResetsSuccessfulAndFailedWorkerCommits(t *testing.T) {
	for _, scenario := range []struct {
		phase   string
		outcome runner.OutcomeKind
	}{
		{"evals", runner.OutcomeSuccess},
		{"evals", runner.OutcomeExitFailure},
		{"impl", runner.OutcomeSuccess},
		{"impl", runner.OutcomeExitFailure},
	} {
		t.Run(scenario.phase+"/"+string(scenario.outcome), func(t *testing.T) {
			f, held := settlementFixture(t, 2, "2m")
			work, content := hostWork, hostEval
			newFile := "packages/alpha/evals/staged.go"
			wantCalls := []string(nil)
			if scenario.phase == "impl" {
				held = settlementImpl(t, f)
				work, content = disputedValue, "package internal\nfunc Value() string { return \"new\" }\n"
				newFile = "packages/alpha/internal/staged.go"
				wantCalls = append(wantCalls, "evals")
			}
			delivery := requireHost(t, hostRequest(f.root))
			nextWrite(t, f.root, work, content)
			nextCommit(t, f.root, "intermediate hosted worker commit")
			workerHead := nextGit(t, f.root, "rev-parse", "HEAD")
			nextWrite(t, f.root, newFile, "// staged worker edit\n")
			nextGit(t, f.root, "add", "--", newFile)
			nextWrite(t, f.root, work, content+"// unstaged worker edit\n")
			index := nextGit(t, f.root, "ls-files", "--stage")
			reply := submitHost(t, hostCompletion(delivery, "worker-with-commit", scenario.outcome))
			assertRecoveryWarnings(t, reply.Result.Diagnostics, scenario.phase)
			if nextRead(t, f.root, work) != content+"// unstaged worker edit\n" ||
				nextRead(t, f.root, newFile) != "// staged worker edit\n" {
				t.Error("completion lost the staged or unstaged worker edit")
			}
			if scenario.outcome == runner.OutcomeSuccess {
				if reply.Error != "" || reply.Result.Outcome == nil || reply.Result.Outcome.Kind != runner.OutcomeSuccess {
					t.Fatalf("completion with worker commit failed: %+v", reply)
				}
				wantCalls = append(wantCalls, scenario.phase)
				if strings.TrimSpace(nextRead(t, f.logDir, "verify-head")) != held.Head ||
					!slices.Contains(strings.Fields(nextRead(t, f.logDir, "verify-staged")), work) ||
					!slices.Contains(strings.Fields(nextRead(t, f.logDir, "verify-staged")), newFile) ||
					!slices.Contains(strings.Fields(nextRead(t, f.logDir, "verify-unstaged")), work) {
					t.Error("verification did not see the phase base and both index and worktree edits")
				}
				if refs := strings.Fields(nextGit(t, f.root, "rev-list", held.Head+"..HEAD")); len(refs) != 1 || refs[0] == workerHead {
					t.Errorf("completion left worker commits in the phase history: %v", refs)
				}
			} else {
				assertSettledOutcome(t, delivery, reply, runner.OutcomeExitFailure, runner.ActionStop, held.ClaimOID)
				usageHeld(t, f.root, "next", held.Phase, held.Run, held.Head, held.ClaimOID)
				if nextGit(t, f.root, "ls-files", "--stage") != index {
					t.Error("completion changed the index on worker failure")
				}
			}
			settleCalls(t, f, wantCalls...)
			assertHostPromptClosed(t, f, delivery)
			f.noAgent(t)
		})
	}
}

func Test_RUN_106_HostRefusesAnUnrelatedHeadWithoutChangingWorkerWork(t *testing.T) {
	f, held := settlementFixture(t, 2, "2m")
	delivery := requireHost(t, hostRequest(f.root))
	unrelated := nextGit(t, f.root, "commit-tree", "HEAD^{tree}", "-m", "unrelated root")
	nextGit(t, f.root, "reset", "--soft", unrelated)
	nextWrite(t, f.root, hostWork, hostEval)
	nextGit(t, f.root, "add", "--", hostWork)
	reply := submitHost(t, hostCompletion(delivery, "wrong-head", runner.OutcomeSuccess))
	if reply.Error == "" || reply.Result.Outcome != nil || nextGit(t, f.root, "rev-parse", "HEAD") != unrelated ||
		nextGit(t, f.root, "diff", "--cached", "--name-only") != hostWork {
		t.Errorf("unrelated HEAD was accepted or changed: %+v", reply)
	}
	if reservation := hostReservation(t, f.root, delivery.Envelope.InvocationID); reservation.Status != workflow.InvocationPending ||
		reservation.ClaimOID != held.ClaimOID {
		t.Error("unrelated HEAD consumed the original reservation")
	}
	settleCalls(t, f)
	f.noAgent(t)
}

func assertHostQueueRefusal(t *testing.T, f nextFixture, id string) {
	t.Helper()
	next, nextErr := f.run(false)
	run, runErr := runner.Run(context.Background(), runner.RunRequest{Root: f.root, Timeout: 5 * time.Second})
	for _, err := range []error{nextErr, runErr} {
		code, _, _ := contracts.ErrorCode(err)
		if code != "P01" || !strings.Contains(err.Error(), id) {
			t.Errorf("queue did not refuse hosted invocation %q with P01: %v", id, err)
		}
	}
	if len(next.Steps) != 0 || len(run.Applied) != 0 || run.Stopped != nil && len(run.Stopped.Steps) != 0 {
		t.Error("queue execution launched a worker or applied work")
	}
	f.noAgent(t)
}

func Test_RUN_033_RUN_107_RUN_108_HostReportsWaitingAndRecoversInterruptedPublishedPhase(t *testing.T) {
	f, _ := settlementFixture(t, 2, "2m")
	held := settlementImpl(t, f)
	delivery := requireHost(t, hostRequest(f.root))
	lookup := hostLookup(delivery)
	waiting := settlementInProcess(t, settlementCall{Invocation: lookup})
	if waiting.Error != "" || waiting.Result.Status != workflow.InvocationPending || waiting.Result.NextAction != runner.ActionWait ||
		waiting.Result.Outcome != nil || waiting.Result.AttemptsRemaining != 1 {
		t.Errorf("waiting status = %+v", waiting)
	}
	assertHostQueueRefusal(t, f, lookup.InvocationID)
	nextWrite(t, f.root, disputedValue, "package internal\nfunc Value() string { return \"new\" }\n")
	// Simulate index contention using Git's standard index lock. The verified
	// phase can publish, but syncing the real index is temporarily unavailable.
	lock := strings.TrimSpace(nextGit(t, f.root, "rev-parse", "--git-path", "index.lock"))
	if !filepath.IsAbs(lock) {
		lock = filepath.Join(f.root, lock)
	}
	nextWrite(t, filepath.Dir(lock), filepath.Base(lock), "")
	t.Cleanup(func() { _ = os.Remove(lock) })
	req := hostCompletion(delivery, "published-without-reply", runner.OutcomeSuccess)
	// Use workflow to leave the same public invocation in need of settlement.
	// The recovery path must work even when another controller published it.
	_, firstErr := finishHostFixture(f.root, req.Session, hostReservation(t, f.root, lookup.InvocationID))
	if err := os.Remove(lock); err != nil {
		t.Fatal(err)
	}
	published := nextGit(t, f.root, "rev-parse", "HEAD")
	if published == held.Head || firstErr == nil {
		t.Fatalf("fixture did not interrupt index settlement after publication: %v", firstErr)
	}
	interrupted := settlementInProcess(t, settlementCall{Invocation: lookup})
	if interrupted.Error != "" || interrupted.Result.Status != workflow.InvocationInterrupted ||
		interrupted.Result.NextAction != runner.ActionCancel || interrupted.Result.AttemptsRemaining != 1 {
		t.Errorf("interrupted status = %+v", interrupted)
	}
	assertHostQueueRefusal(t, f, lookup.InvocationID)
	assertHostPromptClosed(t, f, delivery)
	for _, late := range []runner.CompleteHostRequest{req, hostCompletion(delivery, "late-worker", runner.OutcomeExitFailure)} {
		if reply := submitHost(t, late); reply.Error == "" || nextGit(t, f.root, "rev-parse", "HEAD") != published {
			t.Errorf("submission against interrupted settlement was accepted or reset its phase commit: %+v", reply)
		}
	}
	resolved := settlementInProcess(t, settlementCall{Invocation: lookup, Cancel: true})
	if resolved.Error != "" || resolved.Result.AttemptsRemaining != 1 ||
		nextGit(t, f.root, "rev-parse", "HEAD") != published ||
		nextGit(t, f.root, "--no-optional-locks", "status", "--porcelain", "-uall") != "" {
		t.Fatalf("cancellation did not recover the published application: %+v", resolved)
	}
	assertSettledOutcome(t, delivery, resolved, runner.OutcomeSuccess, runner.ActionApplied, "")
	assertHostVerification(t, f, *resolved.Result.Outcome)
	if record := hostReservation(t, f.root, lookup.InvocationID); record.Status != workflow.InvocationConsumed ||
		record.Outcome == nil || record.Outcome.State.Head != published {
		t.Error("cancellation did not resolve the interrupted workflow invocation")
	}
	settleCalls(t, f, "evals", "impl")
}

func Test_RUN_104_HostConcurrentCompletionAndLostReplyVerifyOnce(t *testing.T) {
	if os.Getenv(settlementChild) == "1" {
		runHostSettlementProcess(t)
		return
	}
	f, held := settlementFixture(t, 2, "2m")
	delivery := requireHost(t, hostRequest(f.root))
	nextWrite(t, f.root, hostWork, hostEval)
	nextWrite(t, f.logDir, "pause-verification", "")
	req := hostCompletion(delivery, "single-completion-session", runner.OutcomeSuccess)
	child := settlementCommand(t, settlementCall{Completion: &req, PauseReply: f.logDir})
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	finished := make(chan error, 1)
	go func() { finished <- child.Wait() }()
	t.Cleanup(func() { _ = child.Process.Kill() })
	waitForSettlementMarker(t, f, finished, "verification-ready")
	other := submitHost(t, req)
	if other.Error == "" {
		t.Errorf("second completion returned before the first verification settled: %+v", other)
	}
	if err := os.Remove(filepath.Join(f.logDir, "pause-verification")); err != nil {
		t.Fatal(err)
	}
	waitForSettlementMarker(t, f, finished, "reply-ready")
	if err := child.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	<-finished
	published := nextGit(t, f.root, "rev-parse", "HEAD")
	state, err := workflow.Current(f.root, nextChange)
	if err != nil || published == held.Head || state.Phase != "audit" {
		t.Fatalf("fixture lost a reply before publication: phase=%q error=%v", state.Phase, err)
	}
	replay := submitHost(t, req)
	status := settlementInProcess(t, settlementCall{Invocation: hostLookup(delivery)})
	if replay.Error != "" || status.Error != "" || !reflect.DeepEqual(replay.Result, status.Result) ||
		nextGit(t, f.root, "rev-parse", "HEAD") != published {
		t.Fatalf("lost reply was not recovered from the already checked delivery: replay=%+v status=%+v", replay, status)
	}
	assertSettledOutcome(t, delivery, replay, runner.OutcomeSuccess, runner.ActionAdvance, state.ClaimOID)
	settleCalls(t, f, "evals")
	f.noAgent(t)
}

func waitForSettlementMarker(t *testing.T, f nextFixture, finished <-chan error, name string) {
	t.Helper()
	deadline := time.NewTimer(8 * time.Second)
	defer deadline.Stop()
	poll := time.NewTicker(10 * time.Millisecond)
	defer poll.Stop()
	for {
		if _, err := os.Stat(filepath.Join(f.logDir, name)); err == nil {
			return
		} else if !os.IsNotExist(err) {
			t.Fatal(err)
		}
		select {
		case err := <-finished:
			t.Fatalf("coordinator ended before %s: %v", name, err)
		case <-deadline.C:
			t.Fatalf("coordinator did not reach %s", name)
		case <-poll.C:
		}
	}
}

func Test_RUN_107_HostRequiresStoppedDeliveryReportAcrossClaimChanges(t *testing.T) {
	for _, end := range []string{"cancel", "timeout", "release", "abandon"} {
		t.Run(end, func(t *testing.T) {
			timeout := "2m"
			if end == "timeout" {
				timeout = "2s"
			}
			f, started := settlementFixture(t, 2, timeout)
			original := nextGit(t, f.root, "show", started.Head+":"+nextChange)
			var checks []string
			if end == "release" || end == "abandon" {
				settlementImpl(t, f)
				checks = append(checks, "evals")
				if dirty := nextGit(t, f.root, "--no-optional-locks", "status", "--porcelain", "-uall"); dirty != "" {
					t.Fatalf("fixture needs a clean checkout for %s: %s", end, dirty)
				}
			}
			req := hostRequest(f.root)
			first := requireHost(t, req)
			id := first.Envelope.InvocationID
			switch end {
			case "cancel":
				cancelled := settlementInProcess(t, settlementCall{Invocation: hostLookup(first), Cancel: true})
				if cancelled.Error != "" || cancelled.Result.Status != workflow.InvocationCancelled || !cancelled.Result.NeedsStopReport {
					t.Fatalf("cancel did not require host stop confirmation: %+v", cancelled)
				}
				assertHostPromptPathClosed(t, first)
			case "timeout":
				timer := time.NewTimer(time.Until(first.Envelope.Deadline) + 20*time.Millisecond)
				<-timer.C
			case "release":
				if err := workflow.Release(f.root, nextChange); err != nil {
					t.Fatal(err)
				}
			case "abandon":
				if _, err := workflow.Abandon(f.root, nextChange); err != nil {
					t.Fatal(err)
				}
				nextWrite(t, f.root, nextChange, original+"\n")
				nextCommit(t, f.root, "approve replacement change in the same checkout")
			}
			if end == "release" || end == "abandon" {
				if _, err := workflow.Start(f.root, nextChange); err != nil {
					t.Fatal(err)
				}
			}
			assertHostPromptClosed(t, f, first)
			for _, ack := range []string{"", "other-delivery"} {
				req.StoppedInvocationID = ack
				err := refusedHost(t, f, req, "P01", "stop")
				if err == nil || !strings.Contains(err.Error(), id) {
					t.Errorf("replacement refusal does not identify old delivery %s: %v", id, err)
				}
			}
			head := nextGit(t, f.root, "rev-parse", "HEAD")
			late := submitHost(t, hostCompletion(first, "late-success", runner.OutcomeSuccess))
			if late.Error == "" || nextGit(t, f.root, "rev-parse", "HEAD") != head {
				t.Errorf("invalidated delivery accepted late success or moved HEAD: %+v", late)
			}
			req.StoppedInvocationID = id
			second := settlementDispatch(t, req)
			if second.Envelope.InvocationID == id {
				t.Error("stopped delivery was reused")
			}
			settleCalls(t, f, checks...)
			f.noAgent(t)
		})
	}
}

func Test_RUN_108_HostReportsDifferentStopsAndKeepsWorkAndAttempts(t *testing.T) {
	for _, kind := range []runner.OutcomeKind{runner.OutcomeExitFailure, runner.OutcomeCanceled, runner.OutcomeTimeout, runner.OutcomeUsageLimit} {
		t.Run(string(kind), func(t *testing.T) {
			f, held := settlementFixture(t, 2, "2m")
			req := hostRequest(f.root)
			first := requireHost(t, req)
			record := hostReservation(t, f.root, first.Envelope.InvocationID)
			checked, err := finishHostFixture(f.root, "spent-verification", record)
			if err == nil || checked.Disposition != workflow.InvocationVerificationFailed || record.AttemptsRemaining != 1 {
				t.Fatalf("fixture did not spend one verification attempt: disposition=%q error=%v", checked.Disposition, err)
			}
			second := settlementDispatch(t, req)
			nextWrite(t, f.root, hostWork, hostEval)
			nextGit(t, f.root, "add", "--", hostWork)
			reply := submitHost(t, hostCompletion(second, "stopped-worker", kind))
			outcome := assertSettledOutcome(t, second, reply, kind, runner.ActionStop, held.ClaimOID)
			remaining := 0
			if kind == runner.OutcomeUsageLimit {
				remaining = 1
			}
			if outcome.Verification != nil || reply.Result.AttemptsRemaining != remaining {
				t.Errorf("%s outcome measured verification or reported %d attempts remaining, want %d",
					kind, reply.Result.AttemptsRemaining, remaining)
			}
			status := settlementInProcess(t, settlementCall{Invocation: hostLookup(second)})
			if status.Error != "" || !reflect.DeepEqual(reply.Result, status.Result) {
				t.Errorf("restarted coordinator lost the distinct %s result: %+v", kind, status)
			}
			usageHeld(t, f.root, "next", held.Phase, held.Run, held.Head, held.ClaimOID)
			if nextGit(t, f.root, "diff", "--cached", "--name-only") != hostWork || nextRead(t, f.root, hostWork) != hostEval {
				t.Error("terminal host report lost staged work")
			}
			assertHostPromptClosed(t, f, second)
			if kind == runner.OutcomeUsageLimit {
				third := settlementDispatch(t, req)
				if third.Envelope.InvocationID == second.Envelope.InvocationID ||
					hostReservation(t, f.root, third.Envelope.InvocationID).AttemptsRemaining != 0 {
					t.Error("usage stop did not reopen exactly its own reservation")
				}
			}
			settleCalls(t, f, "evals")
			f.noAgent(t)
		})
	}
}

func Test_RUN_033_RUN_108_NextResumesOwnedStateAfterHostCancellation(t *testing.T) {
	f, _ := settlementFixture(t, 3, "2m")
	held, err := workflow.Current(f.root, nextChange)
	if err != nil {
		t.Fatal(err)
	}
	req := hostRequest(f.root)
	first := requireHost(t, req)
	record := hostReservation(t, f.root, first.Envelope.InvocationID)
	failed, err := finishHostFixture(f.root, "spent-check", record)
	if err == nil || failed.Disposition != workflow.InvocationVerificationFailed || record.AttemptsRemaining != 2 {
		t.Fatalf("fixture did not charge a failed check: disposition=%q error=%v", failed.Disposition, err)
	}
	second := settlementDispatch(t, req)
	nextWrite(t, f.root, hostWork, hostEval)
	nextGit(t, f.root, "add", "--", hostWork)
	cancelled := settlementInProcess(t, settlementCall{Invocation: hostLookup(second), Cancel: true})
	if cancelled.Error != "" || cancelled.Result.Status != workflow.InvocationCancelled ||
		cancelled.Result.AttemptsRemaining != 1 || !cancelled.Result.NeedsStopReport {
		t.Errorf("owner cancellation reset spent attempts or treated remote termination as verified: %+v", cancelled)
	}
	assertHostPromptClosed(t, f, second)
	if late := submitHost(t, hostCompletion(second, "late-cancelled-worker", runner.OutcomeSuccess)); late.Error == "" {
		t.Error("owner cancellation accepted late host success")
	}
	// A fresh Start cannot accept this dirty checkout, and live configuration
	// cannot resolve an agent. The approved configuration still can.
	nextWrite(t, f.root, "fireweed.yaml", "agent: [\n")
	resumed, err := f.run(false)
	if err == nil || len(resumed.Steps) != 1 || resumed.Steps[0].Agent.ExitCode != 9 ||
		resumed.State.Run != held.Run || resumed.State.Phase != held.Phase || resumed.State.ClaimOID != held.ClaimOID ||
		!slices.Equal(resumed.State.Change.Added, held.Change.Added) || !reflect.DeepEqual(resumed.State.Snapshot, held.Snapshot) {
		t.Errorf("Next did not resume the original approved step after cancellation: phase=%q steps=%d error=%v",
			resumed.State.Phase, len(resumed.Steps), err)
	}
	if nextGit(t, f.root, "rev-parse", "HEAD") != held.Head ||
		nextGit(t, f.root, "diff", "--cached", "--name-only") != hostWork || nextRead(t, f.root, hostWork) != hostEval {
		t.Error("owned resume changed the phase base or staged worker edit")
	}
	settleCalls(t, f, "evals")
}
