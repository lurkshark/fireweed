package evals_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/lurkshark/fireweed/packages/project"
	"github.com/lurkshark/fireweed/packages/runner"
	"github.com/lurkshark/fireweed/packages/workflow"
)

// On failure these fields belong to the primary diagnostic. On success and
// clean stops they belong to data, alongside the legacy result fields.
func executionJSON(t *testing.T, out string, failed bool) map[string]json.RawMessage {
	t.Helper()
	if !failed {
		return cliJSONResult(t, out)
	}
	envelope := decodeEnvelope(t, out)
	var diagnostics []map[string]json.RawMessage
	if err := json.Unmarshal(envelope["diagnostics"], &diagnostics); err != nil || len(diagnostics) == 0 {
		t.Fatalf("execution diagnostics=%s: %v", envelope["diagnostics"], err)
	}
	return diagnostics[0]
}

type expectedPhaseOutcome struct {
	phase, alias, change, run, claim string
	attempt                          int
	kind                             runner.OutcomeKind
	action                           runner.OutcomeAction
	savedRef                         string
}

func phaseLog(run, phase string, attempt int) string {
	return fmt.Sprintf(".fireweed/runs/%s/%s-%d.log", run, phase, attempt)
}

func assertExecutionOutcomes(t *testing.T, root, plain string, data map[string]json.RawMessage, want ...expectedPhaseOutcome) {
	t.Helper()
	var rows []map[string]json.RawMessage
	if data != nil {
		if err := json.Unmarshal(data["outcomes"], &rows); err != nil || rows == nil || len(rows) != len(want) {
			t.Errorf("outcomes=%s; want %d ordered outcomes: %v", data["outcomes"], len(want), err)
			return
		}
	}

	lines := strings.Split(plain, "\n")
	for i, outcome := range want {
		logPath := phaseLog(outcome.run, outcome.phase, outcome.attempt)
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(logPath))); err != nil {
			t.Fatalf("fixture log %s: %v", logPath, err)
		}
		if data != nil {
			for key, value := range map[string]any{
				"phase": outcome.phase, "alias": outcome.alias, "change": outcome.change,
				"run": outcome.run, "attempt": outcome.attempt,
				"kind": outcome.kind, "action": outcome.action, "log_path": logPath,
			} {
				statusEqualField(t, rows[i], key, value)
			}
			if outcome.claim == "held" {
				var oid string
				if err := json.Unmarshal(rows[i]["claim_oid"], &oid); err != nil || !regexp.MustCompile(`^[0-9a-f]{40}$`).MatchString(oid) {
					t.Errorf("outcome %d claim_oid=%s; want held claim: %v", i, rows[i]["claim_oid"], err)
				}
			} else {
				statusEqualField(t, rows[i], "claim_oid", outcome.claim)
			}
			if outcome.savedRef != "" {
				statusEqualField(t, rows[i], "saved_ref", outcome.savedRef)
			}
			continue
		}
		attempt := regexp.MustCompile(fmt.Sprintf(`(?i)\battempt[ =:#]+%d\b`, outcome.attempt))
		claim := `(?i)claim[^\n]*(?:released|none)`
		if outcome.claim != "" {
			claim = `(?i)claim[^\n]*(?:held|` + regexp.QuoteMeta(outcome.claim) + `)`
		}
		claimState := regexp.MustCompile(claim)
		kind := strings.ReplaceAll(string(outcome.kind), "_", " ")
		action := strings.ReplaceAll(string(outcome.action), "_", " ")
		found := false
		for j, line := range lines {
			words := strings.NewReplacer("_", " ", "-", " ").Replace(strings.ToLower(line))
			if strings.Contains(line, outcome.change) && strings.Contains(line, outcome.alias) &&
				strings.Contains(line, logPath) && strings.Contains(line, outcome.phase) &&
				strings.Contains(line, outcome.savedRef) && strings.Contains(words, kind) &&
				strings.Contains(words, action) && attempt.MatchString(line) && claimState.MatchString(line) {
				lines, found = lines[j+1:], true
				break
			}
		}
		if !found {
			t.Errorf("plain outcome %d does not report %+v in order with log %s: %q", i, outcome, logPath, plain)
		}
	}
}

// Read diagnostic text fields individually so unrelated JSON fields cannot
// supply the subject or wording of a remedy.
func executionTextFields(row map[string]json.RawMessage) []string {
	var fields []string
	for _, raw := range row {
		var value string
		if json.Unmarshal(raw, &value) == nil && value != "" {
			fields = append(fields, value)
		}
	}
	return fields
}

func assertCoverageRetryDetails(t *testing.T, stderr string, data map[string]json.RawMessage, change, logPath string) {
	t.Helper()
	var details []string
	if data != nil {
		var rows []map[string]json.RawMessage
		if err := json.Unmarshal(data["outcomes"], &rows); err != nil || len(rows) == 0 {
			t.Errorf("missing first retry outcome in %s: %v", data["outcomes"], err)
			return
		}
		// assertExecutionOutcomes checks that row 0 is this change's first retry.
		details = executionTextFields(rows[0])
	} else {
		for _, line := range strings.Split(stderr, "\n") {
			if strings.Contains(line, change) && strings.Contains(line, logPath) && strings.Contains(strings.ToLower(line), "retry") {
				details = []string{line}
				break
			}
		}
	}
	cause := regexp.MustCompile(`(?i)\b(?:C10|no coverage|missing coverage|uncovered)\b`)
	remedy := regexp.MustCompile(`(?i)\b(?:add|fix|correct|update|provide|restore|check|review|inspect|run|see|use)\b.*\b(?:evals?|tests?|testcases?|coverage|reports?|feedback|logs?)\b|\bcover\s+ALP-002\b`)
	var hasCause, hasRemedy bool
	for _, detail := range details {
		hasCause = hasCause || cause.MatchString(detail)
		hasRemedy = hasRemedy || remedy.MatchString(detail)
	}
	if !hasCause || !hasRemedy {
		t.Errorf("first retry for %s needs the coverage cause and a corrective action on its own outcome: cause=%t remedy=%t details=%q", change, hasCause, hasRemedy, details)
	}
}

func assertExecutionQueue(t *testing.T, plain string, data map[string]json.RawMessage, state string, pending *workflow.QueueCounts, applied int) {
	t.Helper()
	if data != nil {
		var summary map[string]json.RawMessage
		if err := json.Unmarshal(data["queue_summary"], &summary); err != nil || summary == nil {
			t.Errorf("queue_summary=%s; want state %q: %v", data["queue_summary"], state, err)
			return
		}
		statusEqualField(t, summary, "state", state)
		if applied >= 0 {
			statusEqualField(t, summary, "applied_count", applied)
		}
		if pending == nil {
			statusEqualField(t, summary, "pending", nil)
			return
		}
		var partition map[string]json.RawMessage
		if err := json.Unmarshal(summary["pending"], &partition); err != nil || partition == nil {
			t.Errorf("pending=%s; want counts %+v: %v", summary["pending"], pending, err)
			return
		}
		for label, count := range map[string]int{"eligible": pending.Eligible, "active": pending.Active, "waiting": pending.Waiting, "blocked": pending.Blocked, "total": pending.Total} {
			statusEqualField(t, partition, label, count)
		}
		return
	}

	plain = strings.NewReplacer("_", " ", "-", " ").Replace(strings.ToLower(plain))
	stateText := strings.ReplaceAll(state, "_", " ")
	if !regexp.MustCompile(`\bqueue state\b[^\n]*\b`+stateText+`\b`).MatchString(plain) ||
		state != "empty" && strings.Contains(plain, "queue is empty") {
		t.Errorf("plain output should label queue state %q: %q", state, plain)
	}
	counted := func(label string, count int) bool {
		return regexp.MustCompile(fmt.Sprintf(`\b(?:%s[ :=]+%d|%d\s+%s)\b`, label, count, count, label)).MatchString(plain)
	}
	if applied >= 0 && (!counted("applied", applied) || !strings.Contains(plain, "this invocation")) {
		t.Errorf("plain output should report %d applied this invocation: %q", applied, plain)
	}
	if pending == nil {
		unavailable := regexp.MustCompile(`\bpending\b(?:[ \t]+(?:counts?|partition))?(?:[ \t]+(?:is|are))?[ :=]+(?:unavailable|unknown)\b|\bunavailable[ \t]+pending[ \t]+counts?\b`)
		numericPending := regexp.MustCompile(`\b(?:(?:pending(?:[ \t]+counts?)?|total|eligible|active|waiting|blocked)[ :=]+[0-9]+|[0-9]+[ \t]+(?:changes?[ \t]+)?(?:pending|eligible|active|waiting|blocked))\b`)
		if !unavailable.MatchString(plain) || numericPending.MatchString(plain) {
			t.Errorf("plain output should identify the pending counts as unavailable: %q", plain)
		}
		return
	}
	for label, count := range map[string]int{"eligible": pending.Eligible, "active": pending.Active, "waiting": pending.Waiting, "blocked": pending.Blocked, "(?:total|pending)": pending.Total} {
		if !counted(label, count) {
			t.Errorf("plain output should count %s=%d: %q", label, count, plain)
		}
	}
}

const (
	executionAlias        = "cue-legacy"
	executionPromptSecret = "FIXTURE_PRIVATE_PROMPT"
	executionArgSecret    = "FIXTURE_PRIVATE_ARGUMENT"
	executionEnvSecret    = "FIXTURE_PRIVATE_ENVIRONMENT"
	executionStderrSecret = "FIXTURE_PRIVATE_NODE_FRAME"
	executionStdoutSecret = "FIXTURE_PRIVATE_STDOUT"
)

func assertExecutionRedacted(t *testing.T, out, stderr string) {
	t.Helper()
	for _, stream := range []string{out, stderr} {
		for _, marker := range []string{executionPromptSecret, executionArgSecret, executionEnvSecret, executionStderrSecret, executionStdoutSecret, "Maximum call stack size exceeded"} {
			if strings.Contains(stream, marker) {
				t.Errorf("default CLI output exposed %q", marker)
			}
		}
	}
}

func executionHeldFixture(t *testing.T, bin, script, work string) (root, logs string, held workflow.State) {
	t.Helper()
	root, logs = nextCLIProject(t, bin, true, true)
	doctorCLIConfig(t, root, func(config map[string]any) {
		agent := config["agent"].(map[string]any)
		commands := agent["commands"].(map[string]any)
		commands[executionAlias] = append(commands["worker"].([]any), executionArgSecret)
		agent["default"] = executionAlias
		config["attempts"], config["timeout"] = 2, "2s"
	})
	appPut(t, root, "SYSTEM.md", "# Fixture\n"+executionPromptSecret+"\n")
	appPut(t, logs, "worker.sh", script)
	cliCommit(t, root, "configure local launcher fixture")
	var err error
	held, err = workflow.Start(root, "next")
	if err != nil || held.Phase != "evals" || held.ClaimOID == "" {
		t.Fatalf("fixture Start: phase=%q claim=%q error=%v", held.Phase, held.ClaimOID, err)
	}
	const workPath = "packages/alpha/evals/held.txt"
	appPut(t, root, workPath, work)
	cliGit(t, root, "add", "--", workPath)
	t.Cleanup(func() {
		current, err := workflow.Current(root, "next")
		if err != nil || current.Phase != held.Phase || current.Run != held.Run || current.ClaimOID != held.ClaimOID || current.Head != held.Head {
			t.Errorf("launch failure changed held phase, run, claim or HEAD: phase=%q run=%q claim=%q head=%q error=%v", current.Phase, current.Run, current.ClaimOID, current.Head, err)
		}
		if !bytes.Equal(mustReadNextCLI(t, filepath.Join(root, workPath)), []byte(work)) ||
			cliGit(t, root, "diff", "--cached", "--name-only", "--", workPath) != workPath ||
			cliGit(t, root, "diff", "--name-only", "--", workPath) != "" {
			t.Error("launch failure changed the held work or its staged state")
		}
	})
	return
}

func Test_APP_176_APP_177_LauncherExitAndOSArgumentLimit(t *testing.T) {
	bin := buildAppBinary(t)
	t.Setenv("FIREWEED_FIXTURE_LAUNCHER_VALUE", executionEnvSecret)
	const call = `printf 'call\n' >> "$1/calls"`
	script := call + `
printf '%s\n' ` + executionStdoutSecret + `
printf '%s\n' 'RangeError: Maximum call stack size exceeded' '    at Module._compile (` + executionStderrSecret + `)' "$FIREWEED_FIXTURE_LAUNCHER_VALUE" "$4" >&2
exit 1
`
	for _, command := range []string{"next", "run"} {
		for _, jsonMode := range []bool{false, true} {
			for _, oversized := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/json=%t/oversized=%t", command, jsonMode, oversized), func(t *testing.T) {
					work := "Staged eval work.\n"
					if oversized {
						work = strings.Repeat("Large staged eval Ω.\n", (2<<20)/len("Large staged eval Ω.\n")+1)
					}
					root, logs, held := executionHeldFixture(t, bin, script, work)
					prompt, err := workflow.Context(root, "next", true)
					if err != nil || !strings.Contains(prompt, executionPromptSecret) {
						t.Fatalf("fixture prompt lacks the sentinel: %v", err)
					}
					args := []string{command}
					if jsonMode {
						args = append(args, "--json")
					}
					status, out, stderr := runNextCLI(t, bin, root, args...)
					assertExecutionRedacted(t, out, stderr)
					nextCLIDiagnostic(t, status, 1, out, stderr, jsonMode, "P01")

					var data map[string]json.RawMessage
					message := stderr
					if jsonMode {
						data = executionJSON(t, out, true)
						message = assertFailedJSON(t, out, "P01")
					}
					kind := runner.OutcomeExitFailure
					if oversized {
						kind = runner.OutcomeLaunchFailure
						if calls := doctorCLIFile(t, filepath.Join(logs, "calls")); calls != "" {
							t.Errorf("oversized command launched: %q", calls)
						}
						output := out + stderr
						for _, marker := range []string{executionAlias, "evals", string(project.PromptInline), strconv.Itoa(len(prompt))} {
							if !strings.Contains(output, marker) {
								t.Errorf("oversized launch output omits %q", marker)
							}
						}
						if !strings.Contains(strings.ToLower(message), "argument list too long") {
							t.Errorf("diagnostic lost the OS argument-size cause: %q", message)
						}
						if !executionDeliveryRemedy(stderr, data) {
							t.Errorf("diagnostic lacks a concrete delivery edit for %s: %q", executionAlias, output)
						}
					} else {
						if calls := doctorCLIFile(t, filepath.Join(logs, "calls")); calls != "call\n" {
							t.Errorf("fake launcher calls=%q; want one", calls)
						}
						log := doctorCLIFile(t, filepath.Join(root, phaseLog(held.Run, "evals", 1)))
						for _, marker := range []string{executionStderrSecret, executionStdoutSecret, executionEnvSecret, executionArgSecret} {
							if !strings.Contains(log, marker) {
								t.Errorf("fixture log lacks %q", marker)
							}
						}
					}
					assertExecutionOutcomes(t, root, stderr, data, expectedPhaseOutcome{
						phase: "evals", alias: executionAlias, change: held.Change.Path, run: held.Run,
						claim: held.ClaimOID, attempt: 1, kind: kind, action: runner.ActionStop,
					})
				})
			}
		}
	}
}

func executionDeliveryRemedy(plain string, diagnostic map[string]json.RawMessage) bool {
	alias := `(?-i:` + regexp.QuoteMeta(executionAlias) + `)`
	selectedCommand := `(?:agent\.commands(?:\.` + alias + `|\[\s*` + alias + `\s*\])|` +
		`(?:the\s+)?(?:command|template)\s+for\s+(?:alias\s+)?` + alias + `|` + alias + `'s\s+(?:command|template))`
	target := `(?:` + selectedCommand + `|(?:alias\s+)?` + alias + `)`
	fileEdit := `(?:replace\s+\{prompt\}\s+with\s+\{prompt_file\}|` +
		`(?:switch|change)\s+(?:from\s+)?\{prompt\}\s+to\s+\{prompt_file\}|` +
		`use\s+\{prompt_file\}\s+(?:instead of|in place of)\s+\{prompt\})`
	// The alias must be the target of the edit, even if the same line also
	// names the failed agent in an outcome or introductory clause.
	const targetEnd = `(?:$|[^[:alnum:]_.-]|\.(?:$|\s))`
	fileRemedy := regexp.MustCompile(`(?i)\b` + fileEdit + `\s+(?:in|for|under)\s+` + target + targetEnd)
	scopedFileRemedy := regexp.MustCompile(`(?im)\b(?:in|for|under)\s+` + target + `\s*[:,]\s*` + fileEdit + `\s*(?:$|[.!?;])`)
	removeInline := `(?:remove|drop|omit)\s+(?:the\s+)?\{prompt\}`
	removeFromAlias := regexp.MustCompile(`(?i)\b` + removeInline + `\s+from\s+` + target + targetEnd)
	addAliasToStdin := `(?:add|list|include|register)\s+(?:(?:the\s+)?alias\s+)?` + alias + `\s+(?:in|to|under)\s+agent\.stdin\b`
	stdinRegistration := regexp.MustCompile(`(?i)\b` + addAliasToStdin)
	stdinRemedy := regexp.MustCompile(`(?i)\b` + removeInline + `,?\s+and\s+` + addAliasToStdin)
	fields := []string{plain}
	if diagnostic != nil {
		fields = executionTextFields(diagnostic)
		var rows []map[string]json.RawMessage
		if json.Unmarshal(diagnostic["outcomes"], &rows) == nil {
			for _, row := range rows {
				fields = append(fields, executionTextFields(row)...)
			}
		}
	}
	unquote := strings.NewReplacer("`", "", `"`, "", "'"+executionAlias+"'", executionAlias)
	for _, field := range fields {
		field = unquote.Replace(field)
		if fileRemedy.MatchString(field) || scopedFileRemedy.MatchString(field) || stdinRemedy.MatchString(field) ||
			removeFromAlias.MatchString(field) && stdinRegistration.MatchString(field) {
			return true
		}
	}
	return false
}

// Use the existing bounded agents with a fast, deterministic report. In the
// blocked fixture, alpha deliberately has no coverage for its added spec.
func executionBatchFixture(t *testing.T, bin string, blocked bool) runCLISetup {
	t.Helper()
	f := newRunCLISetup(t, bin, 2, false)
	appPut(t, f.root, ".fireweed/eval.sh", `#!/bin/sh
case "$1" in alpha) prefix=ALP;; beta) prefix=BET;; *) exit 2;; esac
extra=''
status=0
if [ -f "packages/$1/evals/added_test.go" ] && ! { [ "$1" = alpha ] && [ -f .fireweed/omit-added ]; }; then
  failure=''
  if ! grep -q '"new"' "packages/$1/internal/value.go"; then
    failure='<failure message="value still old"/>'
    status=1
  fi
  extra="<testcase name=\"$prefix-002\">$failure</testcase>"
fi
printf '<testsuite><testcase name="%s-001"/>%s</testsuite>' "$prefix" "$extra" > "$2"
exit "$status"
`)
	listChange(t, f.root, "archive/0000-previous.md", "beta", "phase: applied\nrun: earlier-invocation\n")
	if blocked {
		appPut(t, f.root, ".fireweed/omit-added", "yes\n")
		appPut(t, f.root, "packages/gamma/SPEC.md", "---\nname: gamma\nid_prefix: GAM\ndepends_on: [alpha]\n---\n\n## Specs\n")
		listChange(t, f.root, "0003-depends-on-alpha.md", "gamma", "")
		listChange(t, f.root, "0004-same-module.md", "alpha", "")
		// This fake worker must select the held document, even after alpha
		// has been blocked and its evals phase remains in the queue.
		script := readInitFile(t, f.logs, "worker.sh")
		const anchor = "  [ -f \"$file\" ] || continue\n"
		appPut(t, f.logs, "worker.sh", strings.Replace(script, anchor, anchor+"  grep -q '^blocked: ' \"$file\" && continue\n", 1))
	}
	cliCommit(t, f.root, "approve the queue and record the earlier archive")
	return f
}

func Test_APP_176_APP_178_BlockedRunRetainsOrderedOutcomesAndPendingPartition(t *testing.T) {
	bin := buildAppBinary(t)
	for _, jsonMode := range []bool{false, true} {
		t.Run(fmt.Sprintf("json=%t", jsonMode), func(t *testing.T) {
			f := executionBatchFixture(t, bin, true)
			dir := appNestedDir(t, f.root)
			format := []string{}
			if jsonMode {
				format = []string{"--json"}
			}
			head, err := workflow.Start(f.root, "alpha")
			if err != nil {
				t.Fatal(err)
			}
			status, out, stderr := runNextCLI(t, bin, dir, append([]string{"run"}, format...)...)
			nextCLIDiagnostic(t, status, 1, out, stderr, jsonMode, "C10")
			want := workflow.QueueCounts{Blocked: 1, Waiting: 2, Total: 3}
			if got, err := workflow.QueueSummary(f.root); err != nil || got != want {
				t.Fatalf("fixture queue=%+v; want %+v: %v", got, want, err)
			}
			runForCalls(t, f, bin, "alpha|evals", "alpha|evals", "beta|evals", "beta|audit", "beta|impl")
			archive := recoverCLIDocument(t, f.root, "changes/archive/0002-beta.md")
			betaRun, ok := archive.Frontmatter["run"].(string)
			if !ok || archive.Frontmatter["phase"] != "applied" {
				t.Fatal("fixture did not apply independent beta")
			}
			saved := "refs/fireweed/attempts/alpha/1"
			if got := cliGit(t, f.root, "for-each-ref", "--format=%(refname)", saved); got != saved {
				t.Fatalf("fixture did not save %s", saved)
			}
			var data map[string]json.RawMessage
			if jsonMode {
				data = executionJSON(t, out, true)
				statusEqualField(t, data, "stop", runner.RunExhausted)
			}
			assertExecutionOutcomes(t, f.root, stderr, data,
				expectedPhaseOutcome{"evals", "worker", head.Change.Path, head.Run, head.ClaimOID, 1, runner.OutcomeVerificationFailure, runner.ActionRetry, ""},
				expectedPhaseOutcome{"evals", "worker", head.Change.Path, head.Run, "", 2, runner.OutcomeVerificationFailure, runner.ActionBlocked, saved},
				expectedPhaseOutcome{"evals", "worker", "changes/0002-beta.md", betaRun, "held", 1, runner.OutcomeSuccess, runner.ActionAdvance, ""},
				expectedPhaseOutcome{"audit", "auditor", "changes/0002-beta.md", betaRun, "held", 1, runner.OutcomeSuccess, runner.ActionAdvance, ""},
				expectedPhaseOutcome{"impl", "worker", "changes/0002-beta.md", betaRun, "", 1, runner.OutcomeSuccess, runner.ActionApplied, ""},
			)
			assertCoverageRetryDetails(t, stderr, data, head.Change.Path, phaseLog(head.Run, "evals", 1))
			assertExecutionQueue(t, stderr, data, "no_eligible", &want, 1)
			for _, command := range []string{"next", "run", "status"} {
				status, out, stderr := runNextCLI(t, bin, f.root, append([]string{command}, format...)...)
				if status != 0 || stderr != "" {
					t.Errorf("%s over existing block: exit=%d stdout=%q stderr=%q", command, status, out, stderr)
				}
				data = nil
				if jsonMode {
					data = executionJSON(t, out, false)
					switch command {
					case "next":
						runCLIFlag(t, data, "empty", true) // The legacy flag means no eligible change.
					case "run":
						runCLIFlag(t, data, "empty", false)
						runCLIFlag(t, data, "limited", false)
						statusEqualField(t, data, "stop", runner.RunExhausted)
					}
				}
				applied := 0
				if command == "status" {
					applied = -1
				}
				assertExecutionQueue(t, out, data, "no_eligible", &want, applied)
			}
			// Reporting and later invocations must not run the blocked head
			// or waiting successors, or count the earlier archive again.
			runForCalls(t, f, bin, "alpha|evals", "alpha|evals", "beta|evals", "beta|audit", "beta|impl")
		})
	}
}

func Test_APP_178_MaxStopVersusCompletion(t *testing.T) {
	bin := buildAppBinary(t)
	for _, jsonMode := range []bool{false, true} {
		t.Run(fmt.Sprintf("json=%t", jsonMode), func(t *testing.T) {
			f := executionBatchFixture(t, bin, false)
			args := []string{"run", "--max", "1"}
			if jsonMode {
				args = append(args, "--json")
			}
			for _, limited := range []bool{true, false} {
				status, out, stderr := runNextCLI(t, bin, f.root, args...)
				runCLISuccess(t, status, out, stderr, jsonMode)
				state, change, stop, counts := "empty", "beta", runner.RunCompleted, workflow.QueueCounts{}
				if limited {
					state, change, stop, counts = "eligible", "alpha", runner.RunMaxReached, workflow.QueueCounts{Eligible: 1, Total: 1}
				}
				var data map[string]json.RawMessage
				if jsonMode {
					var applied []map[string]json.RawMessage
					data, applied = runCLIData(t, out)
					runCLISummaries(t, applied, change)
					runCLIFlag(t, data, "empty", !limited)
					runCLIFlag(t, data, "limited", limited)
					statusEqualField(t, data, "stop", stop)
				} else {
					runCLIPlain(t, out, 1, change, state)
					limitText := regexp.MustCompile(`(?i)\b(?:max|maximum|limit)\b`)
					if limitText.MatchString(out) != limited {
						t.Errorf("run did not distinguish Max from completion: %q", out)
					}
				}
				assertExecutionQueue(t, out, data, state, &counts, 1)
			}
			runCLIAssertCalls(t, f, bin, "alpha", "beta")
			statusArgs := []string{"status"}
			if jsonMode {
				statusArgs = append(statusArgs, "--json")
			}
			status, out, stderr := runNextCLI(t, bin, f.root, statusArgs...)
			if status != 0 || stderr != "" {
				t.Errorf("status after completion: exit=%d stdout=%q stderr=%q", status, out, stderr)
			}
			var data map[string]json.RawMessage
			if jsonMode {
				data = executionJSON(t, out, false)
			}
			assertExecutionQueue(t, out, data, "empty", &workflow.QueueCounts{}, -1)
		})
	}
}

func Test_APP_176_APP_178_CleanUsageStopWhenPendingCountsUnavailable(t *testing.T) {
	bin := buildAppBinary(t)
	for _, command := range []string{"next", "run"} {
		for _, jsonMode := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/json=%t", command, jsonMode), func(t *testing.T) {
				f := executionBatchFixture(t, bin, false)
				cliUsagePolicy(t, f.root, "0s")
				appPut(t, f.logs, "worker.sh", `printf '%s\n' 'modules: [' > changes/0005-invalid.md
printf 'RATE LIMIT\n' >&2
exit 9
`)
				held, err := workflow.Start(f.root, "alpha")
				if err != nil {
					t.Fatal(err)
				}
				args := []string{command}
				if jsonMode {
					args = append(args, "--json")
				}
				status, out, stderr := runNextCLI(t, bin, f.root, args...)
				if status != 3 || stderr != "" {
					t.Errorf("usage stop exit=%d stdout=%q stderr=%q; want 3 and empty stderr", status, out, stderr)
				}
				if _, err := workflow.QueueSummary(f.root); err == nil {
					t.Fatal("fixture must make pending counts unavailable")
				}
				var data map[string]json.RawMessage
				if jsonMode {
					data, _ = cliStopEnvelope(t, out, "0s", "5ms", "0s")
					runCLIFlag(t, data, "empty", false)
					if command == "run" {
						runCLIFlag(t, data, "limited", false)
					} else {
						statusEqualField(t, data, "change", "alpha")
						statusEqualField(t, data, "run", held.Run)
						statusEqualField(t, data, "phase", held.Phase)
					}
				} else {
					cliStopReason(t, out, "0s", "5ms", "0s")
				}
				assertExecutionQueue(t, out, data, "unavailable", nil, 0)
				assertExecutionOutcomes(t, f.root, out, data, expectedPhaseOutcome{
					phase: held.Phase, alias: "worker", change: held.Change.Path, run: held.Run,
					claim: held.ClaimOID, attempt: 1, kind: runner.OutcomeUsageLimit, action: runner.ActionStop,
				})
			})
		}
	}
}

func Test_APP_176_NextOrdersAcceptedAuditFindingAndAppliedPhases(t *testing.T) {
	bin := buildAppBinary(t)
	for _, jsonMode := range []bool{false, true} {
		t.Run(fmt.Sprintf("json=%t", jsonMode), func(t *testing.T) {
			root, logs := nextCLIProject(t, bin, true, true)
			const path = "changes/0001-next.md"
			const clause = "Alpha MUST return the new value on subsequent calls."
			change := readInitFile(t, root, path)
			appPut(t, root, path, strings.Replace(change, "Alpha MUST return the new value.\n", "Alpha MUST return the new value.\n"+clause+"\n", 1))
			worker := readInitFile(t, logs, "worker.sh")
			const anchor = "case \"$phase\" in\n"
			correction := `if [ "$phase" = evals ] && grep -q '^## Audit$' changes/0001-next.md; then
  cat >> packages/alpha/evals/next_test.go <<'GO'
func Test_ALP_002_SecondCall(t *testing.T) {
  _ = alpha.Value()
  if alpha.Value() != "new" { t.Fatal("expected new value again") }
}
GO
  exit 0
fi
`
			appPut(t, logs, "worker.sh", strings.Replace(worker, anchor, correction+anchor, 1))
			appPut(t, logs, "auditor.sh", `#!/bin/sh
set -eu
change=changes/0001-next.md
if grep -q 'Test_ALP_002_SecondCall' packages/alpha/evals/next_test.go; then
  awk '/^## Audit$/ {exit} {print}' "$change" > "$1/passing-audit"
  cat "$1/passing-audit" > "$change"
  printf '\n## Audit\nNo findings\nChecked IDs: ALP-002\n' >> "$change"
else
  printf '\n## Audit\n%s\n' '- ALP-002: "`+clause+`" — missing an assertion for subsequent calls' >> "$change"
fi
`)
			cliCommit(t, root, "approve the extra audit clause")
			held, err := workflow.Start(root, "next")
			if err != nil {
				t.Fatal(err)
			}
			args := []string{"next"}
			if jsonMode {
				args = append(args, "--json")
			}
			status, out, stderr := runNextCLI(t, bin, root, args...)
			if status != 0 || jsonMode && stderr != "" {
				t.Fatalf("next exit=%d stdout=%q stderr=%q; want successful application and empty JSON stderr", status, out, stderr)
			}
			var data map[string]json.RawMessage
			if jsonMode {
				data = executionJSON(t, out, false)
				runCLIFlag(t, data, "empty", false)
				statusEqualField(t, data, "phase", "applied")
			}
			assertExecutionOutcomes(t, root, out, data,
				expectedPhaseOutcome{"evals", "worker", path, held.Run, "held", 1, runner.OutcomeSuccess, runner.ActionAdvance, ""},
				expectedPhaseOutcome{"audit", "auditor", path, held.Run, "held", 1, runner.OutcomeAuditFindings, runner.ActionReturnToEvals, ""},
				expectedPhaseOutcome{"evals", "worker", path, held.Run, "held", 2, runner.OutcomeSuccess, runner.ActionAdvance, ""},
				expectedPhaseOutcome{"audit", "auditor", path, held.Run, "held", 1, runner.OutcomeSuccess, runner.ActionAdvance, ""},
				expectedPhaseOutcome{"impl", "worker", path, held.Run, "", 1, runner.OutcomeSuccess, runner.ActionApplied, ""},
			)
			assertExecutionQueue(t, out, data, "empty", &workflow.QueueCounts{}, 1)
		})
	}
}

func Test_APP_176_RunTimeStopReportsInterruptedOutcome(t *testing.T) {
	bin := buildAppBinary(t)
	f := executionBatchFixture(t, bin, false)
	appPut(t, f.logs, "worker.sh", "exec sleep 9\n")
	held, err := workflow.Start(f.root, "alpha")
	if err != nil {
		t.Fatal(err)
	}
	const limit = "3s"
	status, out, stderr := runNextCLI(t, bin, f.root, "run", "--for", limit, "--json")
	if status != 3 || stderr != "" {
		t.Fatalf("time stop exit=%d stdout=%q stderr=%q", status, out, stderr)
	}
	data, applied := runCLIData(t, out)
	runCLISummaries(t, applied)
	runCLIFlag(t, data, "empty", false)
	runCLIFlag(t, data, "limited", false)
	var reason string
	if err := json.Unmarshal(data["reason"], &reason); err != nil {
		t.Errorf("time-stop reason=%s: %v", data["reason"], err)
	}
	runForReason(t, reason, limit)
	statusEqualField(t, data, "stop", runner.RunTimeStop)
	assertExecutionQueue(t, "", data, "eligible", &workflow.QueueCounts{Eligible: 1, Active: 1, Total: 2}, 0)
	assertExecutionOutcomes(t, f.root, "", data, expectedPhaseOutcome{
		phase: "evals", alias: "worker", change: held.Change.Path, run: held.Run,
		claim: held.ClaimOID, attempt: 1, kind: runner.OutcomeTimeout, action: runner.ActionStop,
	})
}
