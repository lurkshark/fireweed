package evals_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/lurkshark/fireweed/packages/project"
	"github.com/lurkshark/fireweed/packages/runner"
	"github.com/lurkshark/fireweed/packages/workflow"
)

const (
	outcomePromptSecret = "fixture private prompt Ω"
	outcomeArgSecret    = "fixture private command argument"
	outcomeBinSecret    = "fixture private environment value"
	outcomeStdoutSecret = "fixture private stdout"
	outcomeStderrSecret = "fixture private stderr"
)

func assertSafeOutcome(t *testing.T, outcome runner.PhaseOutcome, secrets ...string) {
	t.Helper()
	data, err := json.Marshal(outcome)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range secrets {
		if strings.Contains(string(data), secret) {
			t.Errorf("serialized outcome exposed %q", secret)
		}
	}
}

func assertOutcomeLog(t *testing.T, root string, outcome runner.PhaseOutcome, agent runner.AgentResult) {
	t.Helper()
	want := fmt.Sprintf(".fireweed/runs/%s/%s-%d.log", outcome.Run, outcome.Phase, outcome.Attempt)
	if outcome.LogPath != want || filepath.IsAbs(outcome.LogPath) {
		t.Errorf("outcome log = %q, want repository-relative %q", outcome.LogPath, want)
	}
	if agent.LogPath != filepath.Join(root, filepath.FromSlash(want)) {
		t.Errorf("captured log = %q, want absolute path to %q", agent.LogPath, want)
	}
	data := nextRead(t, root, want)
	for _, stream := range []string{agent.Stdout, agent.Stderr} {
		if !strings.Contains(data, stream) {
			t.Error("invocation log lost captured output")
		}
	}
}

func Test_RUN_085_RUN_086_NextDistinguishesInvocationFailures(t *testing.T) {
	for _, tc := range []struct {
		name    string
		command string
		kind    runner.OutcomeKind
		noLog   bool
	}{
		{"missing launcher before log creation", "", runner.OutcomeLaunchFailure, true},
		{"Node-style process failure with log", "node", runner.OutcomeExitFailure, false},
		{"Node-style process failure without log", "node", runner.OutcomeExitFailure, true},
		{"agent timeout", "sleep", runner.OutcomeTimeout, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newNextFixture(t, true, true, "normal")
			nextWrite(t, f.root, "SYSTEM.md", outcomePromptSecret+"\n")
			executable := filepath.Join(f.logDir, "missing-launcher")
			if tc.command != "" {
				body := "printf '%s' " + shellQuote(outcomeStdoutSecret) + "\n"
				body += "printf '%s' " + shellQuote("node:internal/modules/cjs/loader: "+outcomeStderrSecret) + " >&2\n"
				if tc.command == "node" {
					body += "exit 17"
				} else {
					body += "exec sleep 6"
				}
				executable = agentScript(t, f.logDir, "fixture-agent", body)
			}
			config := nextRead(t, f.root, "fireweed.yaml")
			first := strings.Index(config, "    fixture-worker:")
			last := strings.Index(config, "    fixture-auditor:")
			nextWrite(t, f.root, "fireweed.yaml", config[:first]+
				fmt.Sprintf("    fixture-worker: [%q, \"{prompt}\", %q]\n", executable, outcomeArgSecret)+config[last:])
			// An ignored regular file prevents creation of any invocation log.
			nextWrite(t, f.root, ".gitignore", ".fireweed/runs\n")
			nextCommit(t, f.root, "configure invocation fixture")
			held, err := workflow.Start(f.root, nextChange)
			if err != nil {
				t.Fatal(err)
			}
			if tc.noLog {
				nextWrite(t, f.root, ".fireweed/runs", "regular file\n")
			}
			prompt, err := workflow.Context(f.root, nextChange, true)
			if err != nil {
				t.Fatal(err)
			}
			result, err := runner.Next(context.Background(), runner.NextRequest{
				Root: f.root, Bin: outcomeBinSecret, Timeout: time.Second,
			})
			switch tc.command {
			case "":
				if !errors.Is(err, os.ErrNotExist) {
					t.Errorf("launch lost the missing executable cause: %v", err)
				}
			case "node":
				var exit *exec.ExitError
				if !errors.As(err, &exit) || exit.ExitCode() != 17 {
					t.Errorf("process failure lost exit 17: %v", err)
				}
			case "sleep":
				if !errors.Is(err, context.DeadlineExceeded) {
					t.Errorf("timeout lost deadline cause: %v", err)
				}
			}
			if len(result.Outcomes) != 1 || len(result.Steps) != 1 {
				t.Fatalf("Next reported %d outcomes and %d captured steps, want one of each", len(result.Outcomes), len(result.Steps))
			}
			outcome, step := result.Outcomes[0], result.Steps[0].Agent
			if outcome.Change != nextChange || outcome.Run != held.Run || outcome.Phase != held.Phase ||
				outcome.Alias != "fixture-worker" || outcome.Attempt != 1 || outcome.ClaimOID != held.ClaimOID ||
				outcome.Kind != tc.kind || outcome.Action != runner.ActionStop || result.State.ClaimOID != held.ClaimOID {
				t.Errorf("outcome = %+v and returned claim = %q, want held %s outcome %s", outcome, result.State.ClaimOID, held.Run, tc.kind)
			}
			if outcome.Transport != project.PromptInline || outcome.PromptBytes != len(prompt) || outcome.SavedRef != "" {
				t.Errorf("transport = %q, prompt bytes = %d, saved ref = %q", outcome.Transport, outcome.PromptBytes, outcome.SavedRef)
			}
			if tc.command == "node" {
				if outcome.ExitCode == nil || *outcome.ExitCode != 17 {
					t.Error("outcome did not report numeric exit 17")
				}
			} else if outcome.ExitCode != nil {
				t.Error("outcome reported an exit status without a numeric exit")
			}
			if tc.command != "" && (step.Stdout != outcomeStdoutSecret || !strings.Contains(step.Stderr, outcomeStderrSecret)) {
				t.Error("captured step lost the fake agent's raw streams")
			}
			if tc.noLog {
				if outcome.LogPath != "" {
					t.Errorf("outcome advertised an uncreated log %q", outcome.LogPath)
				}
			} else {
				assertOutcomeLog(t, f.root, outcome, step)
			}
			assertSafeOutcome(t, outcome, outcomePromptSecret, outcomeArgSecret, outcomeBinSecret,
				outcomeStdoutSecret, outcomeStderrSecret, executable)
			assertExecutionQueue(t, result.Queue, workflow.QueueCounts{Active: 1, Total: 1}, 0)
		})
	}
}

func Test_RUN_085_RUN_086_NextReportsOversizedInlineLaunch(t *testing.T) {
	f := newNextFixture(t, true, true, "normal")
	held, err := workflow.Start(f.root, nextChange)
	if err != nil {
		t.Fatal(err)
	}
	work := "packages/alpha/evals/held-work.txt"
	nextWrite(t, f.root, work, largeAgentPrompt())
	nextGit(t, f.root, "add", "--", work)
	prompt, err := workflow.Context(f.root, nextChange, true)
	if err != nil {
		t.Fatal(err)
	}
	result, err := f.run(false)
	if !errors.Is(err, syscall.E2BIG) {
		t.Errorf("Next lost the argument-size cause: %v", err)
	}
	if len(result.Outcomes) != 1 || len(result.Steps) != 1 {
		t.Fatalf("Next reported %d outcomes and %d steps after oversized launch, want one of each", len(result.Outcomes), len(result.Steps))
	}
	outcome := result.Outcomes[0]
	if outcome.Kind != runner.OutcomeLaunchFailure || outcome.ExitCode != nil || outcome.ClaimOID != held.ClaimOID ||
		outcome.Action != runner.ActionStop || outcome.Transport != project.PromptInline || outcome.PromptBytes != len(prompt) {
		t.Errorf("oversized launch outcome = %+v, want launch failure with held claim and %d inline bytes", outcome, len(prompt))
	}
	assertOutcomeLog(t, f.root, outcome, result.Steps[0].Agent)
	assertSafeOutcome(t, outcome, streamPromptMarker, f.logDir)
	f.noAgent(t)
}

func Test_RUN_085_RUN_086_NextOrdersVerificationUsageAndAuditOutcomes(t *testing.T) {
	f := auditReturnFixture(t, "retry-impl", true)
	usagePolicy(t, f.root, "limit_wait: 5ms\nlimit_budget: 5ms\n")
	nextUsageAgent(t, f, "first")
	result, err := f.run(false)
	if err != nil || result.State.Phase != "applied" {
		t.Fatalf("fixture ended in %q: %v", result.State.Phase, err)
	}
	want := []struct {
		phase, alias  string
		attempt, exit int
		kind          runner.OutcomeKind
		action        runner.OutcomeAction
	}{
		{"evals", "fixture-worker", 1, 9, runner.OutcomeUsageLimit, runner.ActionWait},
		{"evals", "fixture-worker", 1, 0, runner.OutcomeSuccess, runner.ActionAdvance},
		{"audit", "fixture-auditor", 1, 0, runner.OutcomeAuditFindings, runner.ActionReturnToEvals},
		{"evals", "fixture-worker", 2, 0, runner.OutcomeSuccess, runner.ActionAdvance},
		{"audit", "fixture-auditor", 1, 0, runner.OutcomeSuccess, runner.ActionAdvance},
		{"impl", "fixture-worker", 1, 0, runner.OutcomeVerificationFailure, runner.ActionRetry},
		{"impl", "fixture-worker", 2, 0, runner.OutcomeSuccess, runner.ActionApplied},
	}
	if len(result.Outcomes) != len(want) || len(result.Steps) != len(want) {
		t.Fatalf("Next reported %d outcomes and %d steps, want %d of each", len(result.Outcomes), len(result.Steps), len(want))
	}
	for i, expected := range want {
		outcome, step := result.Outcomes[i], result.Steps[i].Agent
		if outcome.Change != nextChange || outcome.Run != result.State.Run || outcome.Phase != expected.phase ||
			outcome.Alias != expected.alias || outcome.Attempt != expected.attempt ||
			outcome.Kind != expected.kind || outcome.Action != expected.action {
			t.Errorf("outcome %d = %+v, want %+v for change %q in run %q", i, outcome, expected, nextChange, result.State.Run)
		}
		if held := i < len(want)-1; (outcome.ClaimOID != "") != held {
			t.Errorf("outcome %d claim = %q, want held=%t", i, outcome.ClaimOID, held)
		}
		if outcome.ExitCode == nil || *outcome.ExitCode != expected.exit ||
			outcome.Transport != project.PromptInline || outcome.PromptBytes <= 0 ||
			outcome.PromptBytes != step.PromptBytes || outcome.SavedRef != "" {
			t.Errorf("outcome %d did not report the invocation's exit status or prompt metadata: %+v", i, outcome)
		}
		assertOutcomeLog(t, f.root, outcome, step)
		assertSafeOutcome(t, outcome, "One new value is needed.", "RATE LIMIT", "limited evals", "/fixture/next-bin", f.logDir)
	}
	assertExecutionQueue(t, result.Queue, workflow.QueueCounts{}, 1)
}
