package evals_test

import (
	"context"
	"errors"
	"os/exec"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/lurkshark/fireweed/packages/runner"
	"github.com/lurkshark/fireweed/packages/workflow"
)

func assertExecutionQueue(t *testing.T, got runner.QueueSummary, pending workflow.QueueCounts, applied int) {
	t.Helper()
	want := runner.QueueSummary{Pending: pending, Available: true, Applied: applied}
	if got != want {
		t.Errorf("queue summary = %+v, want %+v", got, want)
	}
}

func Test_RUN_087_RUN_088_RunDistinguishesMaxFromCompletion(t *testing.T) {
	f := newRunFixture(t, 2, false, false)
	timeFastHook(t, f)
	for _, want := range []struct {
		stop    runner.RunStop
		applied string
		pending int
	}{
		{runner.RunMaxReached, "alpha", 1},
		{runner.RunCompleted, "beta", 0},
	} {
		result, err := runner.Run(context.Background(), f.request(1, false))
		if err != nil || result.Stop != want.stop || result.Stopped != nil ||
			result.Empty != (want.pending == 0) || result.Limited != (want.pending != 0) {
			t.Errorf("Run returned stop=%q empty=%t limited=%t stopped=%t error=%v, want %q", result.Stop, result.Empty, result.Limited, result.Stopped != nil, err, want.stop)
		}
		assertRunApplied(t, f, result.Applied, want.applied)
		assertExecutionQueue(t, result.Queue, workflow.QueueCounts{Eligible: want.pending, Total: want.pending}, 1)
		applied := result.Applied[0]
		assertExecutionQueue(t, applied.Queue, result.Queue.Pending, 1)
		if len(result.Outcomes) != 3 || !reflect.DeepEqual(result.Outcomes, applied.Outcomes) {
			t.Error("Run did not retain exactly this invocation's applied outcomes")
		}
	}
	empty, err := runner.Next(context.Background(), runner.NextRequest{Root: f.root})
	if err != nil || !empty.Empty || len(empty.Outcomes) != 0 {
		t.Errorf("Next over the drained queue returned empty=%t outcomes=%d error=%v", empty.Empty, len(empty.Outcomes), err)
	}
	assertExecutionQueue(t, empty.Queue, workflow.QueueCounts{}, 0)
}

func Test_RUN_085_RUN_086_RUN_087_RUN_088_RunRetainsBlockedOutcomesBeforeIndependentProgress(t *testing.T) {
	f := runBlockedDependencyFixture(t)
	timeFastHook(t, f)
	result, err := runner.Run(context.Background(), f.request(0, false))
	assertRunBlockedAlpha(t, f, err)
	assertRunApplied(t, f, result.Applied, "gamma")
	assertRunBetaWaiting(t, f)
	if result.Stop != runner.RunExhausted || result.Empty || result.Limited {
		t.Errorf("Run returned stop=%q empty=%t limited=%t, want exhaustion with blockers", result.Stop, result.Empty, result.Limited)
	}
	pending := workflow.QueueCounts{Blocked: 1, Waiting: 1, Total: 2}
	assertExecutionQueue(t, result.Queue, pending, 1)
	if len(result.Outcomes) != 5 {
		t.Fatalf("Run reported %d outcomes, want two blocked attempts followed by three applied phases", len(result.Outcomes))
	}
	first, block := result.Outcomes[0], result.Outcomes[1]
	if first.Change != "changes/0001-alpha.md" || first.Phase != "evals" || first.Run == "" || first.Alias != "fixture-worker" ||
		first.Attempt != 1 || first.Kind != runner.OutcomeVerificationFailure || first.Action != runner.ActionRetry ||
		first.ClaimOID == "" || first.SavedRef != "" {
		t.Errorf("first verification outcome = %+v", first)
	}
	ref := "refs/fireweed/attempts/alpha/1"
	if block.Change != first.Change || block.Phase != first.Phase || block.Run != first.Run || block.Alias != first.Alias ||
		block.Attempt != 2 || block.Kind != runner.OutcomeVerificationFailure || block.Action != runner.ActionBlocked ||
		block.ClaimOID != "" || block.SavedRef != ref || block.ExitCode == nil || *block.ExitCode != 0 {
		t.Errorf("blocked verification outcome = %+v, want released claim and saved ref %s", block, ref)
	}
	if !reflect.DeepEqual(result.Outcomes[2:], result.Applied[0].Outcomes) {
		t.Error("independent outcomes differ from the applied change's outcomes")
	}

	empty, err := runner.Next(context.Background(), runner.NextRequest{Root: f.root})
	if err != nil || !empty.Empty || len(empty.Outcomes) != 0 {
		t.Errorf("Next over a queue with no eligible work returned empty=%t outcomes=%d error=%v", empty.Empty, len(empty.Outcomes), err)
	}
	assertExecutionQueue(t, empty.Queue, pending, 0)

	exhausted, err := runner.Run(context.Background(), f.request(0, false))
	if exhausted.Stop != runner.RunExhausted || exhausted.Empty || len(exhausted.Outcomes) != 0 {
		t.Errorf("Run over preexisting blockers returned stop=%q empty=%t outcomes=%d error=%v", exhausted.Stop, exhausted.Empty, len(exhausted.Outcomes), err)
	}
	assertExecutionQueue(t, exhausted.Queue, pending, 0)
}

func assertStoppedOutcome(t *testing.T, result runner.RunResult, prior int, held workflow.State, kind runner.OutcomeKind) {
	t.Helper()
	if result.Stopped == nil {
		t.Fatal("Run lost the stopped Next result")
	}
	stopped := *result.Stopped
	if stopped.State.Run != held.Run || stopped.State.Phase != held.Phase || stopped.State.ClaimOID != held.ClaimOID ||
		stopped.State.Change.Path != held.Change.Path || len(stopped.Steps) != 1 || len(stopped.Outcomes) != 1 {
		t.Fatalf("stopped Next returned run=%q phase=%q claim=%q change=%q steps=%d outcomes=%d",
			stopped.State.Run, stopped.State.Phase, stopped.State.ClaimOID, stopped.State.Change.Path, len(stopped.Steps), len(stopped.Outcomes))
	}
	if len(result.Outcomes) != prior+1 {
		t.Fatalf("Run reported %d outcomes, want %d", len(result.Outcomes), prior+1)
	}
	if prior != 0 && !reflect.DeepEqual(result.Outcomes[:prior], result.Applied[0].Outcomes) {
		t.Error("Run lost or reordered outcomes applied before the stop")
	}
	outcome := result.Outcomes[prior]
	if outcome.Change != held.Change.Path || outcome.Run != held.Run || outcome.Phase != held.Phase ||
		outcome.Kind != kind || outcome.Action != runner.ActionStop || outcome.ClaimOID != held.ClaimOID ||
		!reflect.DeepEqual(result.Outcomes[prior:], stopped.Outcomes) {
		t.Errorf("terminal outcome = %+v, want %s for the held change", outcome, kind)
	}
}

func Test_RUN_087_RUN_088_RunRetainsTimeInterruptedStep(t *testing.T) {
	f := newRunFixture(t, 1, false, false)
	timeFastHook(t, f)
	timeAgentAfterWork(t, f, "exec sleep 10\n")
	held, err := workflow.Start(f.root, "alpha")
	if err != nil {
		t.Fatal(err)
	}
	req := f.request(0, false)
	req.For = 3 * time.Second
	result, err := runner.Run(context.Background(), req)
	if !runner.IsTimeStop(err) || result.Stop != runner.RunTimeStop || len(result.Applied) != 0 ||
		!strings.Contains(err.Error(), req.For.String()) {
		t.Errorf("Run time stop = %q with %d applied, error=%v", result.Stop, len(result.Applied), err)
	}
	usageHeld(t, f.root, "alpha", held.Phase, held.Run, held.Head, held.ClaimOID)
	assertExecutionQueue(t, result.Queue, workflow.QueueCounts{Active: 1, Total: 1}, 0)
	assertStoppedOutcome(t, result, 0, held, runner.OutcomeTimeout)
}

func Test_RUN_087_RUN_088_RunPreservesHeldExitOrUsageStopWhenQueueInspectionFails(t *testing.T) {
	for _, tc := range []struct {
		name, stderr, extra string
		stop                runner.RunStop
		kind                runner.OutcomeKind
	}{
		{"held failure with queue counts", "worker failure", "", runner.RunHeldFailure, runner.OutcomeExitFailure},
		{"held failure without queue counts", "worker failure", "printf broken > changes/0004-invalid.md\n", runner.RunHeldFailure, runner.OutcomeExitFailure},
		{"usage stop without queue counts", "RATE LIMIT", "printf broken > changes/0004-invalid.md\n", runner.RunUsageStop, runner.OutcomeUsageLimit},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newRunFixture(t, 3, false, false)
			timeFastHook(t, f)
			usagePolicy(t, f.root, "limit_wait: 5ms\nlimit_budget: 0s\n")
			timeAgentAfterWork(t, f, `if [ "$module/$phase" = beta/evals ]; then
  `+tc.extra+`  printf '%s' `+shellQuote(tc.stderr)+` >&2
  exit 17
fi
`)
			result, err := runner.Run(context.Background(), f.request(0, false))
			if result.Stop != tc.stop || result.Empty || result.Limited {
				t.Errorf("Run returned stop=%q empty=%t limited=%t, want %q", result.Stop, result.Empty, result.Limited, tc.stop)
			}
			if tc.stop == runner.RunUsageStop {
				if !runner.IsUsageStop(err) || !strings.Contains(err.Error(), "5ms") {
					t.Errorf("Run lost its clean usage-stop cause: %v", err)
				}
			} else {
				var exit *exec.ExitError
				if !errors.As(err, &exit) || exit.ExitCode() != 17 {
					t.Errorf("Run lost the original exit 17: %v", err)
				}
			}
			assertRunApplied(t, f, result.Applied, "alpha")
			held := usageHeld(t, f.root, "beta", "evals", "", nextGit(t, f.root, "rev-parse", "HEAD"), "")
			counts, queueErr := workflow.QueueSummary(f.root)
			if tc.extra == "" {
				want := workflow.QueueCounts{Eligible: 1, Active: 1, Total: 2}
				if queueErr != nil || counts != want {
					t.Fatalf("fixture queue counts = %+v, error=%v, want %+v", counts, queueErr, want)
				}
				assertExecutionQueue(t, result.Queue, want, 1)
			} else {
				if queueErr == nil {
					t.Fatal("fixture did not make queue inspection fail")
				}
				if result.Queue.Available || result.Queue.Applied != 1 {
					t.Errorf("Run queue summary = %+v, want unavailable pending counts and one applied", result.Queue)
				}
				if result.Stopped != nil && (result.Stopped.Queue.Available || result.Stopped.Queue.Applied != 0) {
					t.Errorf("stopped Next queue summary = %+v, want unavailable pending counts and zero applied", result.Stopped.Queue)
				}
			}
			assertStoppedOutcome(t, result, 3, held, tc.kind)
			last := result.Outcomes[3]
			if last.ExitCode == nil || *last.ExitCode != 17 || result.Stopped.Steps[0].Agent.Stderr != tc.stderr {
				t.Error("stopped result did not preserve exit status and separate captured stderr")
			}
			assertSafeOutcome(t, last, tc.stderr)
		})
	}
}
