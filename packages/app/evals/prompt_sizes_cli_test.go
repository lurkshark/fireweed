package evals_test

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/lurkshark/fireweed/packages/runner"
	"github.com/lurkshark/fireweed/packages/workflow"
)

const promptSizeMarker = executionPromptSecret + " café Ω界"

func promptSizeFixture(t *testing.T, bin, mode string, budget int, usageStop bool) (root, logs string) {
	t.Helper()
	root, logs = nextCLIProject(t, bin, true, true)
	doctorCLIConfig(t, root, func(config map[string]any) {
		agent := config["agent"].(map[string]any)
		for _, command := range agent["commands"].(map[string]any) {
			command.([]any)[3] = "{prompt_file}"
		}
		if mode == "compact" {
			agent["context"] = mode
		}
		if budget > 0 {
			agent["max_prompt_bytes"] = budget
		}
		config["attempts"], config["timeout"] = 2, "5s"
		config["limit_patterns"], config["limit_wait"], config["limit_budget"] = []string{"RATE LIMIT"}, "5ms", "0s"
	})
	const change = "changes/0001-next.md"
	appPut(t, root, change, strings.Replace(readInitFile(t, root, change), "New value needed.", "New value needed. "+promptSizeMarker, 1))
	t.Setenv("FIREWEED_FIXTURE_PROMPT_SIZE_ENV", executionEnvSecret)
	const capturePrompt = `#!/bin/sh
set -eu
phase=$(sed -n 's/^phase: //p' changes/0001-next.md)
printf '%s\n' "$phase" >> "$1/launched"
attempt=1
if [ -f "$1/$phase-1.prompt" ]; then attempt=2; fi
cp "$2" "$1/$phase-$attempt.prompt"
cat "$2"
printf '%s\n' "$FIREWEED_FIXTURE_PROMPT_SIZE_ENV" >&2
`
	worker := `case "$phase/$attempt" in
  evals/1) exit 0 ;; # Force a retry by leaving the new ID uncovered.
  evals/2) printf 'new\n' > packages/alpha/evals/expected.txt ;;
  impl/1) printf 'package internal\nfunc Value() string { return "new" }\n' > packages/alpha/internal/value.go ;;
  *) exit 12 ;;
esac
`
	if usageStop {
		worker = `printf 'RATE LIMIT\n' >&2
exit 9
`
	}
	appPut(t, logs, "worker.sh", capturePrompt+worker)
	appPut(t, logs, "auditor.sh", capturePrompt+`test -f packages/alpha/evals/expected.txt
printf '\n## Audit\nNo findings\nChecked IDs: ALP-002\n' >> changes/0001-next.md
`)
	appPut(t, root, ".fireweed/eval.sh", `#!/bin/sh
result=''
status=0
if [ -f packages/alpha/evals/expected.txt ]; then
  failure=''
  if ! grep -q '"new"' packages/alpha/internal/value.go; then
    failure='<failure message="value is still old"/>'
    status=1
  fi
  result="<testcase name=\"ALP-002\">$failure</testcase>"
fi
printf '<testsuite><testcase name="ALP-001"/>%s</testsuite>' "$result" > "$2"
exit "$status"
`)
	cliCommit(t, root, "approve prompt measurement fixture")
	return root, logs
}

type promptSizeAttempt struct {
	phase   string
	attempt int
	size    int
}

func capturedPromptSize(t *testing.T, logs, phase string, attempt int) promptSizeAttempt {
	t.Helper()
	prompt := mustReadNextCLI(t, filepath.Join(logs, fmt.Sprintf("%s-%d.prompt", phase, attempt)))
	if !strings.Contains(string(prompt), promptSizeMarker) {
		t.Fatalf("%s attempt %d fixture prompt lacks the multibyte marker", phase, attempt)
	}
	return promptSizeAttempt{phase, attempt, len(prompt)}
}

func assertPromptSizeOutcomes(t *testing.T, plain string, data map[string]json.RawMessage, mode string, want ...promptSizeAttempt) {
	t.Helper()
	if data != nil {
		var outcomes []map[string]json.RawMessage
		if err := json.Unmarshal(data["outcomes"], &outcomes); err != nil || len(outcomes) != len(want) {
			t.Fatalf("outcomes=%s; want %d ordered attempts: %v", data["outcomes"], len(want), err)
		}
		for i, row := range outcomes {
			statusEqualField(t, row, "phase", want[i].phase)
			statusEqualField(t, row, "attempt", want[i].attempt)
			statusEqualField(t, row, "context_mode", mode)
			statusEqualField(t, row, "prompt_bytes", want[i].size)
		}
		return
	}
	lines := strings.Split(plain, "\n")
	for _, attempt := range want {
		phase := regexp.MustCompile(`\b` + attempt.phase + `\b`)
		number := regexp.MustCompile(fmt.Sprintf(`(?i)\battempt[ =:#]+%d\b`, attempt.attempt))
		selected := regexp.MustCompile(`\b` + mode + `\b`)
		size := regexp.MustCompile(fmt.Sprintf(`(?i)\b(?:prompt[ _-]+bytes[ =:]+%d\b|%d\s+bytes\b)`, attempt.size, attempt.size))
		found := false
		for i, line := range lines {
			if phase.MatchString(line) && number.MatchString(line) && selected.MatchString(line) && size.MatchString(line) {
				lines, found = lines[i+1:], true
				break
			}
		}
		if !found {
			t.Errorf("plain outcomes lack %s attempt %d with %s mode and %d bytes in order: %q", attempt.phase, attempt.attempt, mode, attempt.size, plain)
		}
	}
}

func Test_APP_182_PromptSizesAcrossRetriesAndPhases(t *testing.T) {
	bin := buildAppBinary(t)
	for _, tc := range []struct {
		command, mode string
		jsonMode      bool
	}{
		{"next", "full", false},
		{"next", "compact", true},
		{"run", "compact", false},
		{"run", "full", true},
	} {
		t.Run(fmt.Sprintf("%s/%s/json=%t", tc.command, tc.mode, tc.jsonMode), func(t *testing.T) {
			root, logs := promptSizeFixture(t, bin, tc.mode, 0, false)
			args := []string{tc.command}
			if tc.jsonMode {
				args = append(args, "--json")
			}
			status, out, stderr := runNextCLI(t, bin, root, args...)
			runCLISuccess(t, status, out, stderr, tc.jsonMode)
			assertExecutionRedacted(t, out, stderr)
			first := capturedPromptSize(t, logs, "evals", 1)
			retry := capturedPromptSize(t, logs, "evals", 2)
			if retry.size <= first.size {
				t.Errorf("fixture retry has %d bytes; want more than first attempt's %d", retry.size, first.size)
			}
			want := []promptSizeAttempt{first, retry, capturedPromptSize(t, logs, "audit", 1), capturedPromptSize(t, logs, "impl", 1)}
			var data map[string]json.RawMessage
			if tc.jsonMode {
				data = executionJSON(t, out, false)
			}
			assertPromptSizeOutcomes(t, out, data, tc.mode, want...)
		})
	}
}

func Test_APP_182_PromptBudgetRefusalAndCleanUsageStop(t *testing.T) {
	bin := buildAppBinary(t)
	for _, command := range []string{"next", "run"} {
		for _, jsonMode := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/budget/json=%t", command, jsonMode), func(t *testing.T) {
				const budget = 137
				root, logs := promptSizeFixture(t, bin, "compact", budget, false)
				held, err := workflow.Start(root, "next")
				if err != nil || held.ClaimOID == "" {
					t.Fatalf("fixture must hold a claim before refusal: %v", err)
				}
				prompt, err := workflow.Context(root, "next", false)
				if err != nil || len(prompt) <= budget || !strings.Contains(prompt, promptSizeMarker) {
					t.Fatalf("fixture must render mandatory context over budget: bytes=%d err=%v", len(prompt), err)
				}
				args := []string{command}
				if jsonMode {
					args = append(args, "--json")
				}
				status, out, stderr := runNextCLI(t, bin, root, args...)
				nextCLIDiagnostic(t, status, 1, out, stderr, jsonMode, "P01")
				assertExecutionRedacted(t, out, stderr)
				newModuleAbsent(t, logs, "launched")
				if current := cliHeldState(t, root, "next", "ALP", held.Head); current.ClaimOID != held.ClaimOID || current.Run != held.Run {
					t.Error("budget refusal did not retain the original claim and run")
				}
				message, _, _ := strings.Cut(stderr, "\n")
				var data map[string]json.RawMessage
				if jsonMode {
					data = executionJSON(t, out, true)
					message = assertFailedJSON(t, out, "P01")
				}
				for _, token := range []string{"evals", fmt.Sprint(len(prompt)), fmt.Sprint(budget)} {
					if !regexp.MustCompile(`\b` + token + `\b`).MatchString(message) {
						t.Errorf("budget diagnostic must report %s: %q", token, message)
					}
				}
				remedy := regexp.MustCompile(`(?i)\b(?:increase|raise|adjust|change|set|remove|unset)\b`)
				if !strings.Contains(message, "agent.max_prompt_bytes") || !remedy.MatchString(message) {
					t.Errorf("budget diagnostic must identify the setting and how to correct it: %q", message)
				}
				assertPromptSizeOutcomes(t, stderr, data, "compact", promptSizeAttempt{"evals", 1, len(prompt)})
			})
			t.Run(fmt.Sprintf("%s/usage/json=%t", command, jsonMode), func(t *testing.T) {
				root, logs := promptSizeFixture(t, bin, "full", 0, true)
				args := []string{command}
				if jsonMode {
					args = append(args, "--json")
				}
				status, out, stderr := runNextCLI(t, bin, root, args...)
				if status != 3 || stderr != "" {
					t.Fatalf("usage stop: exit=%d stdout=%q stderr=%q; want exit 3 and empty stderr", status, out, stderr)
				}
				assertExecutionRedacted(t, out, stderr)
				var data map[string]json.RawMessage
				if jsonMode {
					data, _ = cliStopEnvelope(t, out, "0s", "5ms", "0s")
					if command == "run" {
						statusEqualField(t, data, "stop", runner.RunUsageStop)
					}
				} else {
					cliStopReason(t, out, "0s", "5ms", "0s")
				}
				assertPromptSizeOutcomes(t, out, data, "full", capturedPromptSize(t, logs, "evals", 1))
			})
		}
	}
}
