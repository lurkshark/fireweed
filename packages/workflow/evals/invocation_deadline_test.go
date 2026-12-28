package evals_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/lurkshark/fireweed/packages/workflow"
)

func finishWithPausedEval(t *testing.T, f finishFixture, req workflow.FinishInvocationRequest, paused func(context.CancelFunc)) (workflow.FinishInvocationResult, error) {
	t.Helper()
	write(t, f.control, "pause-alpha", "")
	ctx, cancel := context.WithCancel(context.Background())
	finished := make(chan struct{})
	var result workflow.FinishInvocationResult
	var finishErr error
	go func() {
		defer close(finished)
		result, finishErr = workflow.FinishInvocation(ctx, req)
	}()
	defer func() {
		cancel()
		write(t, f.control, "resume", "")
		<-finished
	}()

	limit := time.NewTimer(10 * time.Second)
	defer limit.Stop()
	poll := time.NewTicker(10 * time.Millisecond)
	defer poll.Stop()
	for {
		if _, err := os.Stat(filepath.Join(f.control, "inputs-read")); err == nil {
			break
		} else if !os.IsNotExist(err) {
			t.Fatal(err)
		}
		select {
		case <-finished:
			t.Fatalf("FinishInvocation returned before the hook paused: %q, %v", result.Disposition, finishErr)
		case <-limit.C:
			t.Fatal("timed out waiting for the eval hook to pause")
		case <-poll.C:
		}
	}
	paused(cancel)
	select {
	case <-finished:
		return result, finishErr
	case <-limit.C:
		t.Fatal("timed out waiting for FinishInvocation to return")
		return workflow.FinishInvocationResult{}, nil
	}
}

func Test_FLOW_185_AdmittedDeliveryVerifiesAndAdvancesPastDeadline(t *testing.T) {
	f := newFinishFixture(t, "evals")
	pending := readFile(t, f.root, pendingCommitChange)
	reservation := f.reservation()
	reservation.Timeout = 4 * time.Second
	record := reserveInvocation(t, reservation)
	req := finishRequest(record)

	// Leave less than the full hook allowance on the submission clock.
	time.Sleep(time.Until(record.Deadline.Add(-2 * time.Second)))
	result, err := finishWithPausedEval(t, f, req, func(_ context.CancelFunc) {
		if !time.Now().Before(record.Deadline) {
			t.Fatal("fixture did not reach verification before the submission deadline")
		}
		time.Sleep(time.Until(record.Deadline.Add(150 * time.Millisecond)))
		running, found, err := workflow.Invocation(f.root, record.ID)
		if err != nil || !found || running.Status != workflow.InvocationCompleting || running.Outcome != nil {
			t.Errorf("Invocation after the submission deadline = status %q, outcome present %t, found %t, error %v; want completing",
				running.Status, running.Outcome != nil, found, err)
		}
		competing := reservation
		competing.PromptID += "-replacement"
		if got, err := workflow.ReserveInvocation(competing); err == nil || got.ID != "" {
			t.Errorf("reservation during verification past the deadline = ID %q, error %v; want refusal", got.ID, err)
		}
		write(t, f.control, "resume", "")
	})
	if err != nil || result.Disposition != workflow.InvocationAdvanced || result.Failure != nil {
		t.Fatalf("admitted delivery after deadline = disposition %q, failure %+v, error %v; want advance",
			result.Disposition, result.Failure, err)
	}
	assertVerifiedCommit(t, f.root, f.held, result.Result, pending, "audit", "tests=2 failing=1 passing=1")
	assertDoneEvidence(t, f.root, f.held, result.Result, "expected=ready actual=baseline", "fail")
	saved := lookupInvocation(t, f.root, record.ID, workflow.InvocationConsumed)
	if saved.Outcome == nil || saved.AttemptsRemaining != record.AttemptsRemaining {
		t.Fatalf("settled invocation = outcome present %t, remaining attempts %d; want a recorded outcome and %d remaining",
			saved.Outcome != nil, saved.AttemptsRemaining, record.AttemptsRemaining)
	}
	assertSameFinish(t, *saved.Outcome, result)
	replayed := startFinishProcess(t, finishProcessRequest{Finish: req}).receive(t)
	if replayed.Error != "" {
		t.Fatalf("exact redelivery past the deadline: %s", replayed.Error)
	}
	assertSameFinish(t, replayed.Result, result)
	assertCommits(t, f.root, f.held.Change.Path, []string{result.State.Head})
	assertDoneHooks(t, f.control, "alpha")
}

func Test_FLOW_185_AdmittedDeliveryKeepsVerificationLimits(t *testing.T) {
	for _, tc := range []struct {
		name    string
		timeout time.Duration
		paused  func(context.CancelFunc)
		cause   error
	}{
		{"reserved hook timeout", 2 * time.Second, func(context.CancelFunc) {}, context.DeadlineExceeded},
		{"caller cancellation", 30 * time.Second, func(cancel context.CancelFunc) { cancel() }, context.Canceled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFinishFixture(t, "evals")
			pending := readFile(t, f.root, pendingCommitChange)
			reservation := f.reservation()
			reservation.Timeout = tc.timeout
			record := reserveInvocation(t, reservation)
			result, err := finishWithPausedEval(t, f, finishRequest(record), tc.paused)
			if !errors.Is(err, tc.cause) {
				t.Fatalf("paused hook returned %v, want cause %v", err, tc.cause)
			}
			if tc.cause == context.DeadlineExceeded {
				assertErrorCode(t, "hook exceeding the reserved timeout", err, "C11")
				if result.Disposition != workflow.InvocationVerificationFailed || !workflow.IsVerificationFailure(err) {
					t.Errorf("hook timeout = disposition %q, error %v; want a verification failure", result.Disposition, err)
				}
			}
			assertDoneStillHeld(t, f.root, f.held, pending)
			assertDoneHooks(t, f.control, "alpha")
		})
	}
}
