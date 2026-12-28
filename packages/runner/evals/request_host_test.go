package evals_test

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/lurkshark/fireweed/packages/assets"
	"github.com/lurkshark/fireweed/packages/contracts"
	"github.com/lurkshark/fireweed/packages/project"
	"github.com/lurkshark/fireweed/packages/runner"
	"github.com/lurkshark/fireweed/packages/workflow"
)

const (
	hostPolicy = "  host:\n    worker: {model: fixture-model, effort: high}\n"
	hostWork   = "packages/alpha/evals/next_test.go"
	hostEval   = "package evals\n// HOST_EVAL_WORK\n"
	hostDetail = "HOST_ASSERTION_DETAIL_界"
)

func hostRequest(root string) runner.HostRequest {
	return runner.HostRequest{Root: root, Change: nextChange, Capabilities: runner.HostCapabilities{
		FreshHistory: true, Cancellation: true, Models: []string{"fixture-model"}, Efforts: []string{"high"},
	}}
}

func hostStart(t *testing.T, f nextFixture, agentSettings string) workflow.State {
	t.Helper()
	automaticContextSettings(t, f, agentSettings)
	config := nextRead(t, f.root, "fireweed.yaml")
	nextWrite(t, f.root, "fireweed.yaml", strings.Replace(config, "timeout: 50ms", "timeout: 2m", 1))
	nextCommit(t, f.root, "approve host fixture policy")
	state, err := workflow.Start(f.root, nextChange)
	if err != nil {
		t.Fatal(err)
	}
	return state
}

func requestHost(t *testing.T, req runner.HostRequest) (runner.HostResult, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return runner.RequestHost(ctx, req)
}

func requireHost(t *testing.T, req runner.HostRequest) runner.HostResult {
	t.Helper()
	result, err := requestHost(t, req)
	if err != nil {
		t.Fatalf("request hosted worker: %v", err)
	}
	return result
}

func refusedHost(t *testing.T, f nextFixture, req runner.HostRequest, code string, remedy ...string) error {
	t.Helper()
	before := nextGit(t, f.root, "for-each-ref", "--format=%(refname) %(objectname)", "refs/fireweed")
	result, err := requestHost(t, req)
	if result.PayloadPath != "" || result.Envelope.InvocationID != "" {
		t.Error("refusal returned a deliverable payload or invocation")
	}
	if got, _, _ := contracts.ErrorCode(err); err == nil || code != "" && got != code {
		t.Errorf("request refusal code=%q error=%v, want failure with code %q when specified", got, err, code)
	}
	if err != nil && len(remedy) > 0 && !slices.ContainsFunc(remedy, func(option string) bool {
		return strings.Contains(strings.ToLower(err.Error()), option)
	}) {
		t.Errorf("refusal gives no supported path or remedy among %q: %v", remedy, err)
	}
	if after := nextGit(t, f.root, "for-each-ref", "--format=%(refname) %(objectname)", "refs/fireweed"); after != before {
		t.Error("refusal changed lifecycle refs or reserved an invocation")
	}
	return err
}

func Test_RUN_100_HostRequiresBaseApprovalEvenAfterStart(t *testing.T) {
	f := newNextFixture(t, true, false, "exit")
	held := hostStart(t, f, hostPolicy)
	if !slices.ContainsFunc(held.Diagnostics, func(diagnostic project.Diagnostic) bool {
		return diagnostic.Code == "P04" && diagnostic.Warning
	}) {
		t.Fatal("fixture Start did not warn about the unapproved feature-branch change")
	}
	req := hostRequest(f.root)
	err := refusedHost(t, f, req, "P01")
	if !runner.IsApprovalRequired(err) {
		t.Errorf("unmerged refusal is not classified as approval required: %v", err)
	}
	usageHeld(t, f.root, "next", held.Phase, held.Run, held.Head, held.ClaimOID)
	f.noAgent(t)

	// Only the shared base now contains the change. The checkout and claim stay put.
	nextGit(t, f.root, "update-ref", "refs/remotes/origin/main", held.Head)
	got := requireHost(t, req)
	if !got.Envelope.Checked.ApprovedChange || got.Envelope.Run != held.Run || got.Envelope.Attempt != 1 {
		t.Errorf("shared-base approval produced the wrong delivery: %+v", got.Envelope)
	}
	f.noAgent(t)
}

func Test_RUN_100_HostDirectsChallengesCorrectionsAndReplayToSupportedPaths(t *testing.T) {
	f := newConfiguredChallengeFixture(t, true, "independent", "2", func(f nextFixture) {
		automaticContextSettings(t, f, hostPolicy)
	})
	calls := nextRead(t, f.logDir, "invocations")
	req := hostRequest(f.root)
	refusedHost(t, f.nextFixture, req, "P01", "review")
	f.decide(t, "eval")
	refusedHost(t, f.nextFixture, req, "P01", "next", "command", "manual")
	nextWrite(t, f.root, disputedEval, challengeEvalSource("new"))
	done, err := workflow.Done(context.Background(), workflow.Request{Root: f.root, Change: nextChange})
	if err != nil || done.State.Phase != "audit" {
		t.Fatalf("prepare correction audit: phase=%q error=%v", done.State.Phase, err)
	}
	refusedHost(t, f.nextFixture, req, "P01", "next", "command", "manual")
	hostAudit(t, f.root, "No findings\nChecked IDs: ALP-002")
	f.assertPendingReplay(t)
	refusedHost(t, f.nextFixture, req, "P01", "next", "replay")
	if got := nextRead(t, f.logDir, "invocations"); got != calls {
		t.Error("host refusals launched an agent")
	}
}

func Test_RUN_101_HostCanChooseSettingsWhenApprovalLeavesThemOpen(t *testing.T) {
	f := newNextFixture(t, true, true, "exit")
	hostStart(t, f, "  host:\n    worker: {}\n")
	req := hostRequest(f.root)
	req.Capabilities.Models, req.Capabilities.Efforts = nil, nil
	req.Capabilities.WorkspaceConfined = true
	envelope := requireHost(t, req).Envelope
	if envelope.RequiredModel != "" || envelope.RequiredEffort != "" || !envelope.Declared.WorkspaceConfined {
		t.Errorf("omitted settings or reported confinement were not preserved: %+v", envelope)
	}
	f.noAgent(t)
}

func Test_RUN_101_HostRefusesMissingCapabilitiesOrUnsupportedPolicy(t *testing.T) {
	for _, tc := range []struct {
		name, settings, config, setting string
		change                          func(*runner.HostCapabilities)
	}{
		{name: "disabled", setting: "delegat"},
		{name: "fresh history", settings: hostPolicy, setting: "fresh", change: func(c *runner.HostCapabilities) { c.FreshHistory = false }},
		{name: "cancellation", settings: hostPolicy, setting: "cancel", change: func(c *runner.HostCapabilities) { c.Cancellation = false }},
		{name: "model", settings: hostPolicy, setting: "model", change: func(c *runner.HostCapabilities) { c.Models = []string{"other-model"} }},
		{name: "effort", settings: hostPolicy, setting: "effort", change: func(c *runner.HostCapabilities) { c.Efforts = []string{"medium"} }},
		{name: "wrapper", settings: hostPolicy + "  wrap: [sh]\n", setting: "wrap"},
		{name: "environment", settings: hostPolicy, config: "build:\n  env: {HOST_BUILD: null}\n", setting: "env"},
		{name: "cache", settings: hostPolicy, config: "build:\n  cache: {key: worker, variable: HOST_BUILD_CACHE}\n", setting: "cache"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newNextFixture(t, true, true, "exit")
			if tc.config != "" {
				nextWrite(t, f.root, "fireweed.yaml", nextRead(t, f.root, "fireweed.yaml")+tc.config)
			}
			held := hostStart(t, f, tc.settings)
			req := hostRequest(f.root)
			if tc.change != nil {
				tc.change(&req.Capabilities)
			}

			// A live, permissive setting cannot supply the approved effort.
			if tc.name == "effort" {
				config := nextRead(t, f.root, "fireweed.yaml")
				nextWrite(t, f.root, "fireweed.yaml", strings.Replace(config, "effort: high", "effort: medium", 1))
			}
			err := refusedHost(t, f, req, "", "use ", "choose ", "configure ", "enable ", "remove ", "select ", "switch ", "set ", "try ", "run ")
			if err != nil {
				_, subject, _ := contracts.ErrorCode(err)
				if !strings.Contains(strings.ToLower(subject+" "+err.Error()), tc.setting) || runner.IsApprovalRequired(err) {
					t.Errorf("refusal did not identify the applicable policy %q: %v", tc.setting, err)
				}
			}
			if tc.name == "effort" && err != nil && !strings.Contains(err.Error(), "high") {
				t.Errorf("effort refusal did not name the approved setting: %v", err)
			}
			usageHeld(t, f.root, "next", held.Phase, held.Run, held.Head, held.ClaimOID)
			f.noAgent(t)
		})
	}
}

func hostPayload(t *testing.T, result runner.HostResult) []byte {
	t.Helper()
	if !filepath.IsAbs(result.PayloadPath) {
		t.Fatalf("payload reference is not an absolute local path: %q", result.PayloadPath)
	}
	info, err := os.Lstat(result.PayloadPath)
	if err != nil {
		t.Fatal(err)
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		t.Errorf("payload permissions = %s, want a private regular file", info.Mode())
	}
	data, err := os.ReadFile(result.PayloadPath)
	if err != nil {
		t.Fatal(err)
	}
	if !utf8.Valid(data) || len(data) != result.Envelope.PromptBytes {
		t.Errorf("payload is invalid UTF-8 or has %d bytes and envelope reports %d", len(data), result.Envelope.PromptBytes)
	}
	return data
}

func hostReservation(t *testing.T, root, id string) workflow.InvocationRecord {
	t.Helper()
	record, found, err := workflow.Invocation(root, id)
	if err != nil || !found {
		t.Fatalf("look up invocation %q: found=%t error=%v", id, found, err)
	}
	return record
}

func Test_RUN_101_RUN_102_HostDeliversFullPayloadToFreshUnconfinedWorker(t *testing.T) {
	f := newNextFixture(t, true, true, "exit")
	bulk := largeAgentPrompt()
	nextWrite(t, f.root, "SYSTEM.md", bulk)
	held := hostStart(t, f, hostPolicy)
	req := hostRequest(f.root)
	got := requireHost(t, req)
	if hasHostPromptMarker(os.Args) {
		t.Error("RequestHost exposed prompt bytes in the coordinator arguments")
	}
	if hasHostPromptMarker(os.Environ()) {
		t.Error("RequestHost exposed prompt bytes in the coordinator environment")
	}
	envelope := got.Envelope
	record := hostReservation(t, f.root, envelope.InvocationID)
	if envelope.InvocationID == "" || envelope.InvocationID == held.Run || envelope.InvocationID == held.ClaimOID ||
		envelope.Run != held.Run || envelope.Change != nextChange || envelope.Phase != "evals" || envelope.Role != "worker" ||
		envelope.Attempt != 1 || envelope.Workspace != f.root || envelope.Alias != "fixture-worker" ||
		envelope.RequiredModel != "fixture-model" || envelope.RequiredEffort != "high" || envelope.ContextMode != "full" ||
		!envelope.Deadline.Equal(record.Deadline) || !envelope.Deadline.After(time.Now()) ||
		record.Status != workflow.InvocationPending || record.ClaimOID != held.ClaimOID ||
		record.AgentAlias != envelope.Alias || record.Attempt != envelope.Attempt || record.PromptID == "" {
		t.Errorf("incomplete envelope or workflow binding: %+v, invocation status=%q", envelope, record.Status)
	}
	if !reflect.DeepEqual(envelope.Declared, req.Capabilities) || !envelope.Checked.ApprovedChange || !envelope.Checked.ProtectedInputs {
		t.Errorf("unconfined host declaration and Fireweed checks = %+v, %+v", envelope.Declared, envelope.Checked)
	}
	for _, operation := range []string{"status", "complete", "cancel"} {
		if !slices.Contains(envelope.PermittedOperations, operation) {
			t.Errorf("coordinator envelope omits operation %q", operation)
		}
	}

	prompt := hostPayload(t, got)
	book, err := assets.Playbook("evals")
	if err != nil {
		t.Fatal(err)
	}
	assertHostContext(t, string(prompt), bulk, book, "FULL_INTERNAL_SECRET", "evals/**", "internal/**")
	control, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{streamPromptMarker, held.ClaimOID, record.PromptID, f.logDir} {
		if strings.Contains(string(control), secret) || strings.Contains(string(prompt), secret) && secret != streamPromptMarker {
			t.Error("worker and coordinator delivery exposed data outside their respective inputs")
		}
	}
	if strings.Contains(string(prompt), envelope.InvocationID) || strings.Contains(string(prompt), got.PayloadPath) {
		t.Error("role prompt contains a delivery control identifier or payload location")
	}

	// Start a clean fake session with just the role bytes and the held workspace.
	file, err := os.Open(got.PayloadPath)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	process := hostProcess(t, f.root, "worker")
	process.Stdin = file
	digest, err := process.CombinedOutput()
	if err != nil {
		t.Fatalf("fresh fake worker rejected the delivery: %v: %s", err, digest)
	}
	if string(digest) != fmt.Sprintf("%x", sha256.Sum256(prompt)) {
		t.Error("fresh fake worker did not read the exact payload through EOF")
	}
	f.noAgent(t)
}

func hasHostPromptMarker(values []string) bool {
	return slices.ContainsFunc(values, func(value string) bool {
		return strings.Contains(value, streamPromptMarker)
	})
}

func assertHostContext(t *testing.T, prompt string, want ...string) {
	t.Helper()
	for _, content := range append(want, "One new value is needed.", "Alpha MUST return its value.",
		"Alpha MUST return the new value.", "func Value() string { return internal.Value() }") {
		if !strings.Contains(prompt, content) {
			t.Errorf("payload omitted required context (%d bytes, starts with %.90q)", len(content), content)
		}
	}
}

func Test_RUN_102_HostBudgetRefusesBeforeReserving(t *testing.T) {
	f := newNextFixture(t, true, true, "exit")
	nextWrite(t, f.root, "SYSTEM.md", largeAgentPrompt())
	held := hostStart(t, f, hostPolicy+"  context: compact\n  max_prompt_bytes: 1000\n")
	err := refusedHost(t, f, hostRequest(f.root), "P01", "increase", "raise", "remove", "reduce")
	if err != nil {
		numbers := strings.FieldsFunc(err.Error(), func(r rune) bool { return r < '0' || r > '9' })
		if !strings.Contains(err.Error(), "agent.max_prompt_bytes") || !strings.Contains(err.Error(), held.Phase) ||
			!slices.Contains(numbers, "1000") || !slices.ContainsFunc(numbers, func(number string) bool {
			size, _ := strconv.Atoi(number)
			return size >= len(largeAgentPrompt())
		}) || strings.Contains(err.Error(), streamPromptMarker) {
			t.Error("budget refusal lacks phase, full measurement, or limit, or exposes the prompt")
		}
	}
	usageHeld(t, f.root, "next", held.Phase, held.Run, held.Head, held.ClaimOID)
	f.noAgent(t)
}

func hostAudit(t *testing.T, root, audit string) workflow.State {
	t.Helper()
	change, err := contracts.ParseDocument(nextRead(t, root, nextChange))
	if err != nil {
		t.Fatal(err)
	}
	change.Body = contracts.ReplaceSection(change.Body, "Audit", "\n"+audit+"\n")
	data, err := contracts.RenderDocument(change)
	if err != nil {
		t.Fatal(err)
	}
	nextWrite(t, root, nextChange, data)
	done, err := workflow.Done(context.Background(), workflow.Request{Root: root, Change: nextChange, AgentAlias: "fixture-auditor"})
	if err != nil {
		t.Fatalf("advance fixture audit: %v", err)
	}
	return done.State
}

func finishHostFixture(root, session string, record workflow.InvocationRecord) (workflow.FinishInvocationResult, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return workflow.FinishInvocation(ctx, workflow.FinishInvocationRequest{
		Root: root, ID: record.ID, ClaimOID: record.ClaimOID, Role: record.Role, AgentAlias: record.AgentAlias,
		PromptID: record.PromptID, Host: workflow.InvocationHostReport{Succeeded: true, Session: session, Model: "fixture-model"},
	})
}

func Test_RUN_102_HostCompactContextRetainsAuditFindingsAndRetryEvidence(t *testing.T) {
	f := newNextFixture(t, true, true, "exit")
	nextWrite(t, f.root, ".fireweed/eval.sh", `#!/bin/sh
test -f packages/alpha/evals/next_test.go || exit 19
printf '%s' '<testsuite><testcase name="ALP-001"/><testcase name="ALP-002_value" classname="host.fixture"><failure message="`+hostDetail+`"/></testcase></testsuite>' > "$2"
printf 'HOST_HOOK_OUTPUT\n' >&2
exit 1
`)
	hostStart(t, f, hostPolicy+"  context: compact\n")
	nextWrite(t, f.root, hostWork, hostEval)
	done, err := workflow.Done(context.Background(), workflow.Request{Root: f.root, Change: nextChange})
	if err != nil || done.State.Phase != "audit" {
		t.Fatalf("prepare fixture audit: phase=%q error=%v", done.State.Phase, err)
	}
	const finding = `- ALP-002: "Alpha MUST return the new value." — The eval needs to check a subsequent call.`
	if state := hostAudit(t, f.root, finding); state.Phase != "evals" {
		t.Fatalf("fixture finding advanced to %q, want evals", state.Phase)
	}
	req := hostRequest(f.root)
	returned := requireHost(t, req)
	returnedPrompt := string(hostPayload(t, returned))
	assertHostContext(t, returnedPrompt, finding, hostWork, "evals/**")
	if returned.Envelope.Phase != "evals" || returned.Envelope.ContextMode != "compact" || strings.Contains(returnedPrompt, "HOST_EVAL_WORK") {
		t.Error("audit return did not deliver compact evals context")
	}
	nextWrite(t, f.root, hostWork, hostEval+"// Subsequent calls covered.\n")
	settled, err := finishHostFixture(f.root, "fake-evals-session", hostReservation(t, f.root, returned.Envelope.InvocationID))
	if err != nil || settled.State.Phase != "audit" {
		t.Fatalf("complete fixture evals: phase=%q error=%v", settled.State.Phase, err)
	}
	hostAudit(t, f.root, "No findings\nChecked IDs: ALP-002")

	first := requireHost(t, req)
	prompt := string(hostPayload(t, first))
	if first.Envelope.Phase != "impl" || first.Envelope.ContextMode != "compact" {
		t.Errorf("implementation delivery = %+v", first.Envelope)
	}
	assertHostContext(t, prompt, "No findings", "internal/**", hostWork, "packages/alpha/internal/value.go")
	if strings.Contains(prompt, "FULL_INTERNAL_SECRET") || strings.Contains(prompt, "HOST_EVAL_WORK") {
		t.Error("compact implementation context inlined source or eval bodies")
	}
	record := hostReservation(t, f.root, first.Envelope.InvocationID)
	const work = "packages/alpha/internal/host-retry.txt"
	nextWrite(t, f.root, work, "retained candidate\n")
	settled, err = finishHostFixture(f.root, "fake-first-impl-session", record)
	if code, _, _ := contracts.ErrorCode(err); code != "E01" || settled.Disposition != workflow.InvocationVerificationFailed {
		t.Fatalf("fixture did not retain a verification failure: disposition=%q error=%v", settled.Disposition, err)
	}
	req.InvocationID = record.ID
	refusedHost(t, f, req, "")
	req.InvocationID, req.RetryOf = "", record.ID
	retry := requireHost(t, req)
	retryPrompt := string(hostPayload(t, retry))
	if retry.Envelope.InvocationID == record.ID || retry.Envelope.Attempt != record.Attempt+1 || !strings.HasPrefix(retryPrompt, prompt) {
		t.Error("verification retry did not keep the original context and reserve the next attempt")
	}
	for _, evidence := range []string{"HOST_HOOK_OUTPUT", "host.fixture", "ALP-002_value", hostDetail} {
		if !strings.Contains(retryPrompt, evidence) {
			t.Errorf("retry payload lacks recorded evidence %q", evidence)
		}
	}
	if got := nextRead(t, f.root, work); got != "retained candidate\n" {
		t.Errorf("host retry changed worker edit: %q", got)
	}
	f.noAgent(t)
}

func Test_RUN_103_HostRecoversOriginalBytesAndRejectsDamageAndCancellation(t *testing.T) {
	f := newNextFixture(t, true, true, "exit")
	const book = ".fireweed/playbooks/evals.md"
	nextWrite(t, f.root, book, "# Approved fixture playbook\n\nWrite fixture evals.\n")
	held := hostStart(t, f, hostPolicy)
	req := hostRequest(f.root)
	first := requireHost(t, req)
	original := hostPayload(t, first)
	id := first.Envelope.InvocationID
	nextWrite(t, f.root, hostWork, hostEval)
	nextGit(t, f.root, "add", "--", hostWork)

	// Open the repo in a new process with no explicit delivery ID. The active
	// reservation and exact payload must survive the coordinator process.
	process := hostProcess(t, f.root, "recover")
	output, err := process.Output()
	if err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			t.Fatalf("reconnect: %v: %s", err, exit.Stderr)
		}
		t.Fatal(err)
	}
	var second runner.HostResult
	if err := json.Unmarshal(output, &second); err != nil {
		t.Fatalf("decode recovered host result: %v", err)
	}
	if !reflect.DeepEqual(first, second) || string(hostPayload(t, second)) != string(original) {
		t.Error("restart changed the envelope, deadline, reference or prompt bytes")
	}
	f.noAgent(t)

	req.InvocationID = id
	for _, name := range []string{"fireweed.yaml", book} {
		t.Run(name, func(t *testing.T) {
			approved := nextRead(t, f.root, name)
			nextWrite(t, f.root, name, approved+"\n# modified protected input\n")
			refusedHost(t, f, req, "")
			nextWrite(t, f.root, name, approved)
		})
	}
	// Corrupt one byte without changing the payload length or UTF-8 validity.
	damaged := slices.Clone(original)
	damaged[0] = '!'
	if damaged[0] == original[0] {
		damaged[0] = '?'
	}
	if err := os.WriteFile(first.PayloadPath, damaged, 0600); err != nil {
		t.Fatal(err)
	}
	refusedHost(t, f, req, "")
	if data, err := os.ReadFile(first.PayloadPath); err == nil && string(data) == string(original) {
		t.Error("damaged payload was silently regenerated")
	}
	if err := os.WriteFile(first.PayloadPath, original, 0600); err != nil {
		t.Fatal(err)
	}
	if got := requireHost(t, req); !reflect.DeepEqual(got, first) {
		t.Error("restoring original inputs changed the request or deadline")
	}
	if err := workflow.CancelInvocation(f.root, id); err != nil {
		t.Fatal(err)
	}
	refusedHost(t, f, req, "")
	record := hostReservation(t, f.root, id)
	if record.Status != workflow.InvocationCancelled || !record.Deadline.Equal(first.Envelope.Deadline) {
		t.Errorf("cancelled handoff status=%q deadline=%v, want the original deadline and a cancelled record", record.Status, record.Deadline)
	}
	if nextRead(t, f.root, hostWork) != hostEval || nextGit(t, f.root, "diff", "--cached", "--name-only") != hostWork {
		t.Error("recovery or cancellation changed staged worker output")
	}
	usageHeld(t, f.root, "next", held.Phase, held.Run, held.Head, held.ClaimOID)
	f.noAgent(t)
}

func Test_RUN_103_QueueExecutionStopsOverLiveHostHandoff(t *testing.T) {
	f := newNextFixture(t, true, true, "exit")
	held := hostStart(t, f, hostPolicy)
	record, err := workflow.ReserveInvocation(workflow.ReserveInvocationRequest{
		Root: f.root, Change: nextChange, ClaimOID: held.ClaimOID, Role: "worker", AgentAlias: "fixture-worker",
		PromptID: "coordinator-prepared", AttemptLimit: 2, Timeout: 2 * time.Minute,
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	next, nextErr := runner.Next(ctx, runner.NextRequest{Root: f.root, Timeout: time.Second})
	run, runErr := runner.Run(ctx, runner.RunRequest{Root: f.root, Timeout: time.Second})
	if nextErr == nil || runErr == nil {
		t.Errorf("Next and Run should refuse the live handoff, got Next=%v and Run=%v", nextErr, runErr)
	}
	if len(next.Steps) != 0 || len(run.Applied) != 0 || run.Stopped != nil && len(run.Stopped.Steps) != 0 {
		t.Error("unselected queue execution invoked a worker or applied work")
	}
	usageHeld(t, f.root, "next", held.Phase, held.Run, held.Head, held.ClaimOID)
	if current := hostReservation(t, f.root, record.ID); current.Status != workflow.InvocationPending || !current.Deadline.Equal(record.Deadline) {
		t.Error("queue execution disturbed the live host handoff")
	}
	f.noAgent(t)
}

const hostFixtureProcess = "FIREWEED_HOST_FIXTURE_PROCESS"

func hostProcess(t *testing.T, root, mode string) *exec.Cmd {
	t.Helper()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)
	cmd := exec.CommandContext(ctx, executable)
	cmd.Dir = root
	cmd.Env = []string{hostFixtureProcess + "=" + mode, "PATH=" + os.Getenv("PATH")}
	return cmd
}

func TestMain(m *testing.M) {
	switch os.Getenv(hostFixtureProcess) {
	case "worker":
		if hasHostPromptMarker(os.Args) {
			fmt.Fprintln(os.Stderr, "fake worker received prompt bytes in arguments")
			os.Exit(1)
		}
		if hasHostPromptMarker(os.Environ()) {
			fmt.Fprintln(os.Stderr, "fake worker received prompt bytes in environment")
			os.Exit(1)
		}
		hash := sha256.New()
		if n, err := io.Copy(hash, os.Stdin); err != nil || n < 2*1024*1024 {
			fmt.Fprintf(os.Stderr, "fake worker received %d bytes: %v\n", n, err)
			os.Exit(1)
		}
		fmt.Printf("%x", hash.Sum(nil))
	case "recover":
		root, err := os.Getwd()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		result, err := runner.RequestHost(ctx, hostRequest(root))
		cancel()
		if err == nil {
			err = json.NewEncoder(os.Stdout).Encode(result)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	default:
		os.Exit(m.Run())
	}
	os.Exit(0)
}
