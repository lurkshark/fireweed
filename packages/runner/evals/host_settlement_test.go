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

	"github.com/lurkshark/fireweed/packages/contracts"
	"github.com/lurkshark/fireweed/packages/project"
	"github.com/lurkshark/fireweed/packages/runner"
	"github.com/lurkshark/fireweed/packages/workflow"
)

const (
	settleCase       = "ALP-002_host_value"
	settleClass      = "host.settlement"
	settleFailure    = "The hosted value assertion saw the old implementation."
	settleHookOutput = "HOST_SETTLEMENT_HOOK_OUTPUT"
)

func settlementFixture(t *testing.T, attempts int, timeout string) (nextFixture, workflow.State) {
	t.Helper()
	f := newNextFixture(t, true, true, "exit")
	config := strings.Replace(nextRead(t, f.root, "fireweed.yaml"), "timeout: 50ms", "timeout: "+timeout, 1)
	nextWrite(t, f.root, "fireweed.yaml", config+fmt.Sprintf("attempts: %d\nbudgets:\n  cases_per_spec: 1\n", attempts))
	nextWrite(t, f.root, ".fireweed/eval.sh", `#!/bin/sh
set -eu
phase=$(sed -n 's/^phase: //p' changes/0001-next.md)
printf '%s\n' "$phase" >> "$3/verify-calls"
git rev-parse HEAD > "$3/verify-head"
git diff --cached --name-only > "$3/verify-staged"
git diff --name-only > "$3/verify-unstaged"
if [ -f "$3/pause-verification" ]; then
  touch "$3/verification-ready"
  for i in 1 2 3 4 5 6 7 8 9 10; do
    [ ! -f "$3/pause-verification" ] && break
    sleep 1
  done
fi
failure=''
code=0
if [ -f "$3/fail-baseline" ]; then baseline='<failure message="baseline regression"/>'; code=1; else baseline=''; fi
case "$phase" in
  evals) if grep -q HOST_EVAL_WORK packages/alpha/evals/next_test.go 2>/dev/null; then code=1; failure='<failure message="`+settleFailure+`"/>'; fi ;;
  impl) if ! grep -q 'return "new"' packages/alpha/internal/value.go; then code=1; failure='<failure message="`+settleFailure+`"/>'; fi ;;
  *) exit 20 ;;
esac
printf '<testsuite><testcase name="ALP-001" classname="baseline">%s</testcase><testcase name="`+settleCase+`" classname="`+settleClass+`">%s</testcase><testcase name="ALP-002_second">%s</testcase></testsuite>' "$baseline" "$failure" "$failure" > "$2"
printf '%s\n' '`+settleHookOutput+`' >&2
exit "$code"
`)
	return f, hostStart(t, f, hostPolicy)
}

func settlementImpl(t *testing.T, f nextFixture) workflow.State {
	t.Helper()
	nextWrite(t, f.root, hostWork, hostEval)
	done, err := workflow.Done(context.Background(), workflow.Request{Root: f.root, Change: nextChange})
	if err != nil || done.State.Phase != "audit" {
		t.Fatalf("prepare implementation fixture: phase=%q error=%v", done.State.Phase, err)
	}
	state := hostAudit(t, f.root, "No findings\nChecked IDs: ALP-002")
	if state.Phase != "impl" {
		t.Fatalf("prepare implementation fixture: phase=%q", state.Phase)
	}
	return state
}

type settlementCall struct {
	Completion *runner.CompleteHostRequest
	Command    *runner.CommandAuditRequest
	Invocation *runner.HostInvocationRequest
	Request    *runner.HostRequest
	Cancel     bool
	PauseReply string
}

type settlementReply struct {
	Result               runner.HostSettlement
	Delivery             runner.HostResult
	Code, Subject, Error string
}

const settlementChild = "FIREWEED_EVAL_HOST_SETTLEMENT"

func runHostSettlementProcess(t *testing.T) {
	t.Helper()
	var call settlementCall
	if err := json.NewDecoder(os.Stdin).Decode(&call); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	var reply settlementReply
	var err error
	switch {
	case call.Completion != nil:
		reply.Result, err = runner.CompleteHost(ctx, *call.Completion)
	case call.Command != nil:
		reply.Result, err = runner.RunCommandAudit(ctx, *call.Command)
	case call.Request != nil:
		reply.Delivery, err = runner.RequestHost(ctx, *call.Request)
	case call.Cancel:
		reply.Result, err = runner.CancelHost(ctx, *call.Invocation)
	default:
		reply.Result, err = runner.HostStatus(ctx, *call.Invocation)
	}
	if err != nil {
		reply.Error = err.Error()
		reply.Code, reply.Subject, _ = contracts.ErrorCode(err)
	}
	if call.PauseReply != "" {
		nextWrite(t, call.PauseReply, "reply-ready", "")
		<-ctx.Done()
	}
	if err := json.NewEncoder(os.Stdout).Encode(reply); err != nil {
		t.Fatal(err)
	}
	os.Exit(0)
}

func settlementCommand(t *testing.T, call settlementCall) *exec.Cmd {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	input, err := json.Marshal(call)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)
	cmd := exec.CommandContext(ctx, exe, "-test.run=^Test_RUN_104_HostConcurrentCompletionAndLostReplyVerifyOnce$")
	cmd.Env = append(os.Environ(), settlementChild+"=1")
	cmd.Stdin = bytes.NewReader(input)
	return cmd
}

func settlementInProcess(t *testing.T, call settlementCall) settlementReply {
	t.Helper()
	output, err := settlementCommand(t, call).Output()
	if err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			t.Logf("coordinator stderr: %s", exit.Stderr)
		}
		t.Fatalf("coordinator process: %v: %s", err, output)
	}
	var reply settlementReply
	if err := json.Unmarshal(output, &reply); err != nil {
		t.Fatalf("coordinator reply: %v: %s", err, output)
	}
	return reply
}

func hostCompletion(delivery runner.HostResult, session string, kind runner.OutcomeKind) runner.CompleteHostRequest {
	e := delivery.Envelope
	return runner.CompleteHostRequest{Root: e.Workspace, InvocationID: e.InvocationID, Bin: "/fixture/host-bin",
		Role: e.Role, Model: e.RequiredModel, Effort: e.RequiredEffort, Session: session, Outcome: kind}
}

func hostLookup(delivery runner.HostResult) *runner.HostInvocationRequest {
	return &runner.HostInvocationRequest{Root: delivery.Envelope.Workspace, InvocationID: delivery.Envelope.InvocationID}
}

func submitHost(t *testing.T, req runner.CompleteHostRequest) settlementReply {
	t.Helper()
	return settlementInProcess(t, settlementCall{Completion: &req})
}

func settlementDispatch(t *testing.T, req runner.HostRequest) runner.HostResult {
	t.Helper()
	reply := settlementInProcess(t, settlementCall{Request: &req})
	if reply.Error != "" || reply.Delivery.Envelope.InvocationID == "" {
		t.Fatalf("host dispatch failed: %s", reply.Error)
	}
	return reply.Delivery
}

func assertSettledOutcome(t *testing.T, delivery runner.HostResult, reply settlementReply, kind runner.OutcomeKind, action runner.OutcomeAction, claim string) runner.PhaseOutcome {
	t.Helper()
	e, result := delivery.Envelope, reply.Result
	o := result.Outcome
	if result.InvocationID != e.InvocationID || result.Status != workflow.InvocationConsumed ||
		o == nil || o.Change != e.Change || o.Phase != e.Phase || o.Run != e.Run ||
		o.Alias != e.Alias || o.Attempt != e.Attempt || o.Kind != kind || o.Action != action ||
		result.NextAction != action || o.ClaimOID != claim ||
		o.ContextMode != e.ContextMode || o.PromptBytes != e.PromptBytes {
		t.Fatalf("host settlement = %+v, outcome=%+v, want %s/%s for %s with claim %q (error %q)",
			result, o, kind, action, e.InvocationID, claim, reply.Error)
	}
	assertSafeOutcome(t, *o, "SYSTEM_CONTEXT_MARKER", settleHookOutput, e.Workspace)
	assertHostPromptPathClosed(t, delivery)
	return *o
}

func assertHostVerification(t *testing.T, f nextFixture, o runner.PhaseOutcome) {
	t.Helper()
	v := o.Verification
	if v == nil || v.Change != o.Change || v.Run != o.Run || v.Phase != o.Phase || v.Attempt != o.Attempt {
		t.Fatalf("missing or misidentified verification record: %+v", v)
	}
	if v.ReportPath == "" || !filepath.IsLocal(v.ReportPath) {
		t.Fatalf("verification report path = %q", v.ReportPath)
	}
	snapshot := readBudgetSnapshot(t, f.root, v.ReportPath)
	if !reflect.DeepEqual(v.BudgetObservations, snapshot.BudgetObservations) || !slices.Equal(v.Diagnostics, snapshot.Diagnostics) ||
		!slices.ContainsFunc(v.BudgetObservations, func(b workflow.BudgetObservation) bool {
			return b.Code == "B02" && b.SpecID == "ALP-002" && b.Observed != nil && *b.Observed == 2 && b.Limit == 1 && b.Exceeded
		}) {
		t.Errorf("verification measurements differ from the fixture report: %+v", v)
	}
}

func settleCalls(t *testing.T, f nextFixture, want ...string) {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(f.logDir, "verify-calls"))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if calls := strings.Fields(string(content)); !slices.Equal(calls, want) {
		t.Errorf("verification calls = %v, want %v", calls, want)
	}
}

func assertHostPromptClosed(t *testing.T, f nextFixture, first runner.HostResult) {
	t.Helper()
	req := hostRequest(f.root)
	req.InvocationID = first.Envelope.InvocationID
	refusedHost(t, f, req, "")
	assertHostPromptPathClosed(t, first)
}

func assertHostPromptPathClosed(t *testing.T, first runner.HostResult) {
	t.Helper()
	if _, err := os.ReadFile(first.PayloadPath); err == nil {
		t.Error("previous payload path still exposes the prompt")
	}
}

func Test_RUN_104_HostValidatesReportsAndReplaysOneCheckedResult(t *testing.T) {
	f, held := settlementFixture(t, 2, "2m")
	first := requireHost(t, hostRequest(f.root))
	req := hostCompletion(first, "fresh-host-one", runner.OutcomeSuccess)
	nextWrite(t, f.root, hostWork, hostEval)
	nextCommit(t, f.root, "host commits the fixture eval")
	workerHead := nextGit(t, f.root, "rev-parse", "HEAD")
	other := filepath.Join(t.TempDir(), "other checkout")
	nextGit(t, f.root, "worktree", "add", "--detach", other, held.Head)
	for _, scenario := range []struct {
		name string
		edit func(*runner.CompleteHostRequest)
	}{
		{"missing session", func(r *runner.CompleteHostRequest) { r.Session = "" }},
		{"wrong role", func(r *runner.CompleteHostRequest) { r.Role = "audit" }},
		{"changed model", func(r *runner.CompleteHostRequest) { r.Model = "other-model" }},
		{"changed effort", func(r *runner.CompleteHostRequest) { r.Effort = "low" }},
		{"unknown ID", func(r *runner.CompleteHostRequest) { r.InvocationID = "unknown-id" }},
		{"wrong worktree", func(r *runner.CompleteHostRequest) { r.Root = other }},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			bad := req
			scenario.edit(&bad)
			reply := submitHost(t, bad)
			if reply.Error == "" || reply.Result.Outcome != nil {
				t.Errorf("invalid submission was accepted: %+v", reply)
			}
			if nextGit(t, f.root, "rev-parse", "HEAD") != workerHead || nextGit(t, other, "rev-parse", "HEAD") != held.Head {
				t.Error("invalid submission moved a checkout HEAD")
			}
			settleCalls(t, f)
		})
	}

	reply := submitHost(t, req)
	current, err := workflow.Current(f.root, nextChange)
	if reply.Error != "" || err != nil || current.Phase != "audit" || current.Run != held.Run || current.Head == held.Head {
		t.Fatalf("accepted completion: phase=%q current error=%v host error=%q", current.Phase, err, reply.Error)
	}
	outcome := assertSettledOutcome(t, first, reply, runner.OutcomeSuccess, runner.ActionAdvance, current.ClaimOID)
	assertHostVerification(t, f, outcome)
	assertRecoveryWarnings(t, reply.Result.Diagnostics, "evals")
	if reply.Result.AttemptsRemaining != 1 {
		t.Errorf("remaining attempts = %d, want 1", reply.Result.AttemptsRemaining)
	}
	for _, diagnostic := range outcome.Verification.Diagnostics {
		if !slices.Contains(reply.Result.Diagnostics, diagnostic) {
			t.Errorf("settlement lost verification diagnostic %+v", diagnostic)
		}
	}
	record := hostReservation(t, f.root, first.Envelope.InvocationID)
	if record.Outcome == nil || record.Outcome.Disposition != workflow.InvocationAdvanced || record.Host == nil || record.Host.Session != req.Session {
		t.Errorf("workflow did not record the checked host settlement: status=%q", record.Status)
	}
	if repeat := submitHost(t, req); repeat.Error != "" || !reflect.DeepEqual(reply.Result, repeat.Result) {
		t.Errorf("redelivery changed the settled result: %+v", repeat)
	}
	bad := req
	bad.Session = "late-different-session"
	if repeat := submitHost(t, bad); repeat.Error == "" {
		t.Error("accepted a different completion after settlement")
	}
	if nextGit(t, f.root, "rev-parse", "HEAD") != current.Head ||
		nextGit(t, f.root, "rev-list", "--count", held.Head+"..HEAD") != "1" ||
		nextRead(t, f.root, hostWork) != hostEval {
		t.Error("settlement failed to preserve worker bytes in exactly one phase commit")
	}
	settleCalls(t, f, "evals")
	assertHostPromptClosed(t, f, first)
	f.noAgent(t)
}

func Test_RUN_104_RUN_105_HostVerificationRetryUsesOriginalContext(t *testing.T) {
	f, held := settlementFixture(t, 2, "2m")
	req := hostRequest(f.root)
	first := settlementDispatch(t, req)
	original := hostPayload(t, first)
	nextWrite(t, f.root, hostWork, hostEval)
	nextWrite(t, f.logDir, "fail-baseline", "")
	failed := submitHost(t, hostCompletion(first, "first-check", runner.OutcomeSuccess))
	if failed.Code != "E01" || failed.Subject != "ALP-001" || failed.Result.AttemptsRemaining != 1 {
		t.Fatalf("host success overrode baseline failure or lost the allowance: %+v", failed)
	}
	outcome := assertSettledOutcome(t, first, failed, runner.OutcomeVerificationFailure, runner.ActionRetry, held.ClaimOID)
	assertHostVerification(t, f, outcome)
	assertHostPromptClosed(t, f, first)
	usageHeld(t, f.root, "next", held.Phase, held.Run, held.Head, held.ClaimOID)

	retry := settlementDispatch(t, req)
	if retry.Envelope.InvocationID == first.Envelope.InvocationID || retry.Envelope.Attempt != first.Envelope.Attempt+1 {
		t.Fatalf("verification retry reused the delivery or attempt: %+v", retry.Envelope)
	}
	evidence, ok := bytes.CutPrefix(hostPayload(t, retry), original)
	if !ok {
		t.Error("retry did not retain the original sequence context")
	}
	for _, detail := range []string{"alpha", settleClass, settleCase, settleFailure, settleHookOutput} {
		if !bytes.Contains(evidence, []byte(detail)) {
			t.Errorf("retry omitted latest failure detail %q", detail)
		}
	}
	if nextRead(t, f.root, hostWork) != hostEval {
		t.Error("retry did not retain the worker edit")
	}
	reused := submitHost(t, hostCompletion(retry, "first-check", runner.OutcomeSuccess))
	if reused.Error == "" || reused.Result.Outcome != nil {
		t.Errorf("different delivery accepted a used session: %+v", reused)
	}
	settleCalls(t, f, "evals")
	if err := os.Remove(filepath.Join(f.logDir, "fail-baseline")); err != nil {
		t.Fatal(err)
	}
	passed := submitHost(t, hostCompletion(retry, "second-check", runner.OutcomeSuccess))
	audit, err := workflow.Current(f.root, nextChange)
	if passed.Error != "" || passed.Result.AttemptsRemaining != 0 || err != nil || audit.Phase != "audit" {
		t.Fatalf("correction did not advance with no remaining eval attempts: %+v, phase=%q error=%v", passed, audit.Phase, err)
	}
	assertSettledOutcome(t, retry, passed, runner.OutcomeSuccess, runner.ActionAdvance, audit.ClaimOID)
	settleCalls(t, f, "evals", "evals")
	f.noAgent(t)
}

func Test_RUN_105_HostExhaustionAfterAuditReturnBlocksAndRecoverReopensDispatch(t *testing.T) {
	f, held := settlementFixture(t, 1, "2m")
	req := hostRequest(f.root)
	first := settlementDispatch(t, req)
	nextWrite(t, f.root, hostWork, hostEval)
	finished, err := finishHostFixture(f.root, "first-audit-evals", hostReservation(t, f.root, first.Envelope.InvocationID))
	if err != nil || finished.State.Phase != "audit" {
		t.Fatalf("fixture did not spend its one evals attempt: phase=%q error=%v", finished.State.Phase, err)
	}
	const finding = `- ALP-002: "Alpha MUST return the new value." — The eval needs another value assertion.`
	returned := hostAudit(t, f.root, finding)
	if returned.Phase != "evals" {
		t.Fatalf("audit fixture phase = %q", returned.Phase)
	}
	block := settlementInProcess(t, settlementCall{Request: &req})
	if block.Delivery.Envelope.InvocationID != "" || block.Delivery.PayloadPath != "" ||
		!strings.Contains(block.Error, "refs/fireweed/attempts/next/1") || !strings.Contains(strings.ToLower(block.Error), "evals") {
		t.Fatalf("return after spending the allowance did not save and block before dispatch: %+v", block)
	}
	ref := assertSavedBlock(t, f.root, "next", nextChange, returned.Head, fmt.Errorf("%s", block.Error))
	if ref != "" {
		saved := nextGit(t, f.root, "show", ref+":"+nextChange)
		if !strings.Contains(saved, finding) || !strings.Contains(saved, held.Run) || !strings.Contains(saved, "### ALP-002") {
			t.Error("saved exhausted attempt lost the audit finding or held identity")
		}
	}
	recovered, err := workflow.Recover(context.Background(), workflow.RecoverRequest{
		Root: f.root, Change: nextChange, Attempt: 1, Reason: "Correct the retained assertion",
	})
	if err != nil || recovered.Run != held.Run || recovered.Phase != "evals" {
		t.Fatalf("recover exhausted attempt: phase=%q run=%q error=%v", recovered.Phase, recovered.Run, err)
	}
	newDelivery := settlementDispatch(t, req)
	if newDelivery.Envelope.Run != held.Run || newDelivery.Envelope.InvocationID == first.Envelope.InvocationID ||
		!bytes.Contains(hostPayload(t, newDelivery), []byte(finding)) {
		t.Error("recovery did not open a fresh request with the retained finding")
	}
	settleCalls(t, f, "evals")
	f.noAgent(t)
}

func Test_RUN_114_RUN_115_HostFinalVerificationFailureSavesTheAttempt(t *testing.T) {
	f, _ := settlementFixture(t, 1, "2m")
	held := settlementImpl(t, f)
	req := hostRequest(f.root)
	delivery := requireHost(t, req)
	const candidate = "package internal\nfunc Value() string { return \"wrong\" }\n"
	nextWrite(t, f.root, disputedValue, candidate)
	completion := hostCompletion(delivery, "final-implementation-attempt", runner.OutcomeSuccess)
	failed := submitHost(t, completion)
	assertHostExhaustion(t, failed, delivery.Envelope.InvocationID, "E01", "ALP-002", settleCase, true)
	if failed.Result.Outcome != nil {
		assertHostVerification(t, f, *failed.Result.Outcome)
	}
	assertHostPromptPathClosed(t, delivery)
	// Exercise status and replay on a blocked change even when the baseline
	// still needs a separate request to publish the block.
	if nextGit(t, f.root, "rev-parse", "HEAD") == held.Head {
		t.Error("CompleteHost returned before publishing the block")
		blocked := settlementInProcess(t, settlementCall{Request: &req})
		if blocked.Delivery.Envelope.InvocationID != "" || blocked.Delivery.PayloadPath != "" {
			t.Fatal("exhaustion dispatched another worker")
		}
	}
	assertBlockCommit(t, f.root, "next", nextChange, held.Head)
	if nextGit(t, f.root, "show", finalHostAttempt+":"+disputedValue) != strings.TrimSpace(candidate) {
		t.Error("saved attempt lost the failed worker's implementation")
	}
	assertHostExhaustionReplay(t, f, hostLookup(delivery), &completion, "E01", "ALP-002", settleCase)

	recovered, err := workflow.Recover(context.Background(), workflow.RecoverRequest{
		Root: f.root, Change: nextChange, Attempt: 1, Reason: "Correct the failed implementation",
	})
	if err != nil || recovered.Run != held.Run || recovered.Phase != "impl" || nextRead(t, f.root, disputedValue) != candidate {
		t.Fatalf("recover failed worker attempt: phase=%q run=%q error=%v", recovered.Phase, recovered.Run, err)
	}
	if fresh := settlementDispatch(t, req); fresh.Envelope.InvocationID == delivery.Envelope.InvocationID ||
		fresh.Envelope.Run != held.Run || fresh.Envelope.Phase != "impl" {
		t.Errorf("recovery did not dispatch a fresh worker in the same run and phase: %+v", fresh.Envelope)
	}
	settleCalls(t, f, "evals", "impl")
	f.noAgent(t)
}

func Test_RUN_114_HostRequestFinishesAnInterruptedFinalBlock(t *testing.T) {
	f, held := settlementFixture(t, 1, "2m")
	request := hostRequest(f.root)
	delivery := settlementDispatch(t, request)
	completion := hostCompletion(delivery, "interrupted-final-evals", runner.OutcomeSuccess)
	// A passing new eval supplies no fail-first evidence. Keep permitted work
	// in the checkout so we can check what the restarted coordinator saves.
	const candidate = "package evals\n// Incomplete assertion\n"
	nextWrite(t, f.root, hostWork, candidate)
	interruptFinalHostBlock(t, f, held, settlementCall{Completion: &completion})
	if record := hostReservation(t, f.root, delivery.Envelope.InvocationID); record.Status != workflow.InvocationConsumed ||
		record.Outcome == nil || record.Outcome.Disposition != workflow.InvocationVerificationFailed {
		t.Fatalf("fixture did not interrupt after recording verification failure: status=%q outcome=%+v", record.Status, record.Outcome)
	}
	settleCalls(t, f, "evals")

	resumed := settlementInProcess(t, settlementCall{Request: &request})
	if resumed.Delivery.Envelope.InvocationID != "" || resumed.Delivery.PayloadPath != "" ||
		resumed.Code != "P2-01" || resumed.Subject != "ALP-002" || !strings.Contains(resumed.Error, "no fail-first case for ALP-002") {
		t.Fatalf("request did not finish the interrupted block with the original cause and no dispatch: %+v", resumed)
	}
	assertSavedBlock(t, f.root, "next", nextChange, held.Head, fmt.Errorf("%s", resumed.Error))
	if nextGit(t, f.root, "show", finalHostAttempt+":"+hostWork) != strings.TrimSpace(candidate) {
		t.Error("resumed block lost the failed worker's eval work")
	}
	settleCalls(t, f, "evals")
	f.noAgent(t)
}

const finalHostAttempt = "refs/fireweed/attempts/next/1"

func interruptFinalHostBlock(t *testing.T, f nextFixture, held workflow.State, call settlementCall) {
	t.Helper()
	// Git's ref lock prevents publication of the saved attempt and block.
	// The subprocess can finish verification before it loses its reply.
	lock := nextGit(t, f.root, "rev-parse", "--git-path", finalHostAttempt+".lock")
	if !filepath.IsAbs(lock) {
		lock = filepath.Join(f.root, lock)
	}
	nextWrite(t, filepath.Dir(lock), filepath.Base(lock), "")
	t.Cleanup(func() { _ = os.Remove(lock) })
	call.PauseReply = f.logDir
	child := settlementCommand(t, call)
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	finished := make(chan error, 1)
	go func() { finished <- child.Wait() }()
	t.Cleanup(func() { _ = child.Process.Kill() })
	waitForSettlementMarker(t, f, finished, "reply-ready")
	if err := child.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	<-finished
	if err := os.Remove(lock); err != nil {
		t.Fatal(err)
	}
	current, err := workflow.Current(f.root, nextChange)
	if err != nil || current.Phase != held.Phase || current.Run != held.Run || current.Head != held.Head ||
		current.ClaimOID != held.ClaimOID || !slices.Equal(current.Change.Added, held.Change.Added) {
		t.Fatalf("interrupted block changed held state: phase=%q run=%q HEAD=%q claim=%q error=%v",
			current.Phase, current.Run, current.Head, current.ClaimOID, err)
	}
	if refs := nextGit(t, f.root, "for-each-ref", "--format=%(refname)", "refs/fireweed/attempts/next/"); refs != "" {
		t.Fatalf("interrupted fixture already published attempt refs %q", refs)
	}
}

func assertHostExhaustion(t *testing.T, reply settlementReply, id, code, subject, cause string, requireError bool) {
	t.Helper()
	result, outcome := reply.Result, reply.Result.Outcome
	if id == "" || result.InvocationID != id || result.Status != workflow.InvocationConsumed || result.AttemptsRemaining != 0 ||
		result.NextAction != runner.ActionBlocked || outcome == nil || outcome.Action != runner.ActionBlocked ||
		outcome.Kind != runner.OutcomeVerificationFailure || outcome.ClaimOID != "" || outcome.SavedRef != finalHostAttempt {
		t.Errorf("exhausted settlement = %+v, outcome=%+v, want blocked verification failure with saved ref %s and released claim", result, outcome, finalHostAttempt)
	}
	if requireError || reply.Error != "" {
		if reply.Code != code || reply.Subject != subject || !strings.Contains(reply.Error, cause) {
			t.Errorf("block lost the original %s failure for %s containing %q: %+v", code, subject, cause, reply)
		}
	} else if !slices.ContainsFunc(result.Diagnostics, func(d project.Diagnostic) bool {
		return d.Code == code && d.Path == subject && strings.Contains(d.Message, cause) && !d.Warning
	}) {
		t.Errorf("status lost the original %s failure for %s containing %q: %+v", code, subject, cause, result.Diagnostics)
	}
}

func assertHostExhaustionReplay(t *testing.T, f nextFixture, lookup *runner.HostInvocationRequest, completion *runner.CompleteHostRequest, code, subject, cause string) {
	t.Helper()
	head := nextGit(t, f.root, "rev-parse", "HEAD")
	refs := nextGit(t, f.root, "for-each-ref", "--format=%(refname) %(objectname)", "refs/fireweed/attempts/next/")
	if lines := strings.Fields(refs); len(lines) != 2 || lines[0] != finalHostAttempt {
		t.Errorf("saved attempt refs = %q, want exactly %s", refs, finalHostAttempt)
	}
	status := settlementInProcess(t, settlementCall{Invocation: lookup})
	assertHostExhaustion(t, status, lookup.InvocationID, code, subject, cause, false)
	if completion != nil {
		assertHostExhaustion(t, submitHost(t, *completion), lookup.InvocationID, code, subject, cause, true)
	}
	if nextGit(t, f.root, "rev-parse", "HEAD") != head ||
		nextGit(t, f.root, "for-each-ref", "--format=%(refname) %(objectname)", "refs/fireweed/attempts/next/") != refs {
		t.Error("status or exact redelivery moved HEAD or changed the saved attempts")
	}
}

func Test_RUN_104_HostSuccessHonorsOwnerBlockAndChallenge(t *testing.T) {
	for _, phase := range []string{"evals", "impl"} {
		t.Run(phase, func(t *testing.T) {
			f, _ := settlementFixture(t, 2, "2m")
			if phase == "impl" {
				settlementImpl(t, f)
			}
			delivery := requireHost(t, hostRequest(f.root))
			doc, err := contracts.ParseDocument(nextRead(t, f.root, nextChange))
			if err != nil {
				t.Fatal(err)
			}
			if phase == "evals" {
				doc.Frontmatter["blocked"] = "Owner requested review of the test obligation"
				doc.Body = contracts.ReplaceSection(doc.Body, "Questions", "\nShould this assertion apply to subsequent calls?\n")
			} else {
				evidence, err := json.Marshal(workflow.Challenge{
					ID: "ALP-002", Path: hostWork, Assertion: "Value equality", Expected: "new",
					Observed: "old", Reproduction: "Run the frozen value assertion.",
				})
				if err != nil {
					t.Fatal(err)
				}
				doc.Body = contracts.ReplaceSection(doc.Body, "Notes", "\n```fireweed-challenge\n"+string(evidence)+"\n```\n")
			}
			source, err := contracts.RenderDocument(doc)
			if err != nil {
				t.Fatal(err)
			}
			nextWrite(t, f.root, nextChange, source)
			reply := submitHost(t, hostCompletion(delivery, "session-owner-review", runner.OutcomeSuccess))
			o := reply.Result.Outcome
			if reply.Code != "P06" || o == nil || o.ClaimOID != "" || o.Action != runner.ActionBlocked ||
				reply.Result.NextAction != runner.ActionBlocked || o.Verification != nil {
				t.Fatalf("host success overrode a %s block: %+v outcome=%+v", phase, reply, o)
			}
			ref := o.SavedRef
			if ref == "" || nextGit(t, f.root, "cat-file", "-t", ref) != "commit" {
				t.Errorf("block outcome did not identify a retained commit: %q", ref)
			}
			if phase == "impl" {
				challenge, err := workflow.SavedChallenge(f.root, nextChange)
				block, parseErr := contracts.ParseDocument(nextRead(t, f.root, nextChange))
				pending, _ := block.Frontmatter["pending_challenge"].(map[string]any)
				if err != nil || parseErr != nil || challenge.AttemptRef != ref || pending["worker"] != delivery.Envelope.Alias {
					t.Errorf("challenge did not retain implementation worker alias and attempt: %+v worker=%v errors=%v/%v", challenge, pending["worker"], err, parseErr)
				}
				settleCalls(t, f, "evals")
			} else {
				settleCalls(t, f)
			}
			assertHostPromptClosed(t, f, delivery)
			f.noAgent(t)
		})
	}
}
