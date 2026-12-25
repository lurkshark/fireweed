package evals_test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/lurkshark/fireweed/packages/assets"
	"github.com/lurkshark/fireweed/packages/contracts"
	"github.com/lurkshark/fireweed/packages/project"
	"github.com/lurkshark/fireweed/packages/runner"
	"github.com/lurkshark/fireweed/packages/workflow"
)

func automaticContextSettings(t *testing.T, f nextFixture, settings string) {
	t.Helper()
	config := nextRead(t, f.root, "fireweed.yaml")
	nextWrite(t, f.root, "fireweed.yaml", strings.Replace(config, "agent:\n", "agent:\n"+settings, 1))
}

func automaticPromptFiles(t *testing.T, f nextFixture) {
	t.Helper()
	config := nextRead(t, f.root, "fireweed.yaml")
	nextWrite(t, f.root, "fireweed.yaml", strings.ReplaceAll(config, "{prompt}", "{prompt_file}"))
	for _, agent := range []struct{ file, capture string }{
		{"worker.sh", `printf '%s' "$3" > "$1/worker-`},
		{"auditor.sh", `printf '%s' "$2" > "$1/audit.prompt"`},
	} {
		script := nextRead(t, f.logDir, agent.file)
		if !strings.Contains(script, agent.capture) {
			t.Fatalf("%s lacks its prompt capture", agent.file)
		}
		nextWrite(t, f.logDir, agent.file, strings.ReplaceAll(script, agent.capture, strings.Replace(agent.capture, "printf '%s' ", "cat ", 1)))
	}
}

func assertAutomaticPrompt(t *testing.T, outcome runner.PhaseOutcome, phase, mode, prompt string) {
	t.Helper()
	if outcome.Phase != phase || outcome.ContextMode != mode || outcome.PromptBytes != len(prompt) {
		t.Errorf("outcome phase=%q mode=%q bytes=%d, want %s %s %d bytes",
			outcome.Phase, outcome.ContextMode, outcome.PromptBytes, phase, mode, len(prompt))
	}
}

func assertAutomaticInventory(t *testing.T, prompt, path string, size int) {
	t.Helper()
	for _, line := range strings.Split(prompt, "\n") {
		prefix, suffix, found := strings.Cut(line, path)
		if !found || strings.HasSuffix(strings.TrimSuffix(prefix, "./"), "/") {
			continue
		}
		numbers := strings.FieldsFunc(suffix, func(r rune) bool { return r < '0' || r > '9' })
		if slices.Contains(numbers, strconv.Itoa(size)) {
			return
		}
	}
	t.Errorf("prompt lacks inventory entry for %s with %d bytes", path, size)
}

func Test_RUN_013_RUN_092_RUN_093_AutomaticContextSizeAndRequiredInputs(t *testing.T) {
	const (
		sourcePath = "packages/alpha/internal/context-source.txt"
		evalPath   = "packages/alpha/evals/context-sample.txt"
		sourceMark = "UNRELATED_SOURCE_Ω"
		evalMark   = "UNRELATED_EVAL_界"
		auditBook  = "# Project audit playbook\n\nInspect the retained fixture evals. Ω\n"
		growth     = 1 << 20
	)
	for _, mode := range []string{"compact", "full"} {
		t.Run(mode, func(t *testing.T) {
			sizes := map[string]int{}
			for _, extra := range []int{0, growth} {
				f := singleVerificationFixture(t)
				automaticPromptFiles(t, f)
				if mode == "compact" {
					automaticContextSettings(t, f, "  context: compact\n")
				}
				source := sourceMark + strings.Repeat("s", extra)
				eval := evalMark + strings.Repeat("e", extra)
				nextWrite(t, f.root, sourcePath, source)
				nextWrite(t, f.root, evalPath, eval)
				nextWrite(t, f.root, ".fireweed/playbooks/audit.md", auditBook)
				nextCommit(t, f.root, "approve fixture context inputs")
				base := nextGit(t, f.root, "rev-parse", "HEAD")
				auditBeforeEdit(t, f, `set -e
find . -path './.git' -prune -o ! -type d -print > "$1/audit.files"
git rev-parse --is-inside-work-tree > "$1/audit.git"
if git cat-file -e `+shellQuote(base+"^{commit}")+` 2>/dev/null; then exit 19; fi
cp `+evalPath+` "$1/on-demand-eval"
`)
				result, err := f.run(false)
				if err != nil || result.State.Phase != "applied" || len(result.Outcomes) != 3 {
					t.Fatalf("Next with %d added bytes per file returned phase=%q, %d outcomes, error=%v",
						extra, result.State.Phase, len(result.Outcomes), err)
				}
				assertAuditReturnSteps(t, f, result, []string{"evals", "audit", "impl"})
				if got := nextRead(t, f.logDir, "on-demand-eval"); got != eval {
					t.Error("the restricted workspace did not provide the exact eval bytes on demand")
				}
				files := strings.Fields(nextRead(t, f.logDir, "audit.files"))
				slices.Sort(files)
				wantFiles := []string{"./" + nextChange, "./packages/alpha/SPEC.md", "./" + evalPath,
					"./packages/alpha/evals/existing_test.go", "./packages/alpha/evals/next_test.go"}
				if !slices.Equal(files, wantFiles) || nextRead(t, f.logDir, "audit.git") != "true\n" {
					t.Errorf("audit workspace has files %v, want %v with independent Git metadata", files, wantFiles)
				}
				for i, phase := range []string{"evals", "audit", "impl"} {
					promptFile := "worker-" + phase + ".prompt"
					book := auditBook
					if phase == "audit" {
						promptFile = "audit.prompt"
					} else {
						book, err = assets.Playbook(phase)
						if err != nil {
							t.Fatal(err)
						}
					}
					prompt := nextRead(t, f.logDir, promptFile)
					assertAutomaticPrompt(t, result.Outcomes[i], phase, mode, prompt)
					assertSafeOutcome(t, result.Outcomes[i], sourceMark, evalMark, "One new value is needed.", f.logDir)
					for _, required := range []string{"One new value is needed.", "### ALP-002", "Alpha MUST return the new value.", "Alpha MUST return its value.", book} {
						if !strings.Contains(prompt, required) {
							t.Errorf("%s prompt lacks %q", phase, required)
						}
					}
					if phase == "audit" {
						for _, forbidden := range []string{sourceMark, "FULL_INTERNAL_SECRET", "SYSTEM_CONTEXT_MARKER", "func Value() string", f.root} {
							if strings.Contains(prompt, forbidden) {
								t.Errorf("audit prompt exposed %q", forbidden)
							}
						}
					} else {
						for _, required := range []string{"Existing Value function.", "func Value() string { return internal.Value() }", "SYSTEM_CONTEXT_MARKER"} {
							if !strings.Contains(prompt, required) {
								t.Errorf("%s worker prompt lacks %q", phase, required)
							}
						}
					}
					if mode == "compact" {
						assertAutomaticInventory(t, prompt, evalPath, len(eval))
						if phase == "audit" {
							for _, path := range []string{"packages/alpha/evals/existing_test.go", "packages/alpha/evals/next_test.go"} {
								assertAutomaticInventory(t, prompt, path, len(nextRead(t, f.root, path)))
							}
						} else {
							assertAutomaticInventory(t, prompt, sourcePath, len(source))
						}
						for _, forbidden := range []string{evalMark, sourceMark, "func Test_ALP_001_Value", "EVAL_CONTENT_MARKER", "FULL_INTERNAL_SECRET"} {
							if strings.Contains(prompt, forbidden) {
								t.Errorf("compact %s prompt inlined %q", phase, forbidden)
							}
						}
					} else if !strings.Contains(prompt, eval) || (phase != "audit" && !strings.Contains(prompt, source)) {
						t.Errorf("full %s prompt omitted one of the file bodies", phase)
					}
					if extra == 0 {
						sizes[phase] = len(prompt)
					} else if delta := len(prompt) - sizes[phase]; mode == "compact" {
						// Only size labels grow. Leave room for differing lifecycle timestamps.
						if delta < -32 || delta > 32 {
							t.Errorf("compact %s prompt changed by %d bytes after growing the same files by 1 MiB each", phase, delta)
						}
					} else {
						want := growth
						if phase != "audit" {
							want += growth
						}
						if delta < want-32 {
							t.Errorf("full %s prompt grew by %d bytes, fewer than the inlined file bodies", phase, delta)
						}
					}
				}
			}
		})
	}
}

func Test_RUN_092_AuditRejectsEscapingInputsBeforeInvocation(t *testing.T) {
	for _, mode := range []string{"full", "compact"} {
		for _, input := range []string{"packages/alpha/evals/escape.txt", ".fireweed/playbooks/audit.md"} {
			t.Run(mode+"/"+input, func(t *testing.T) {
				f := singleVerificationFixture(t)
				automaticContextSettings(t, f, "  context: "+mode+"\n")
				nextCommit(t, f.root, "approve audit context mode")
				prepareHeldAudit(t, runner.RunRequest{Root: f.root, Timeout: 20 * time.Second})
				held, err := workflow.Current(f.root, nextChange)
				if err != nil {
					t.Fatal(err)
				}
				before := nextInvocations(t, f)
				link := filepath.Join(f.root, filepath.FromSlash(input))
				if err := os.MkdirAll(filepath.Dir(link), 0755); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(filepath.Join(f.root, "packages/alpha/internal/value.go"), link); err != nil {
					t.Fatal(err)
				}
				auditBeforeEdit(t, f, "exit 9\n")

				result, err := f.run(false)
				if err == nil || len(result.Steps) != 0 || !slices.Equal(nextInvocations(t, f), before) {
					t.Errorf("escaping audit input %s returned %d steps and error=%v", input, len(result.Steps), err)
				}
				if result.State.Phase != "audit" || result.State.Run != held.Run || result.State.ClaimOID != held.ClaimOID {
					t.Error("audit input refusal changed the held step")
				}
			})
		}
	}
}

func Test_RUN_022_RUN_093_CompactCorrectionRetryRetainsOriginalContextAndEvidence(t *testing.T) {
	const (
		work   = "packages/alpha/evals/correction-work.txt"
		detail = "CORRECTION_JUNIT_DETAIL_Ω"
	)
	f := auditReturnFixture(t, "normal", true)
	automaticContextSettings(t, f, "  context: compact\n")
	script := nextRead(t, f.logDir, "worker.sh")
	anchor := `printf 'worker-%s' "$phase"`
	nextWrite(t, f.logDir, "worker.sh", strings.Replace(script, anchor, `if [ "$phase/$attempt" = evals/2 ]; then
  printf 'CORRECTION_PARTIAL_WORK' > `+work+`
fi
`+anchor, 1))
	hook := nextRead(t, f.root, ".fireweed/eval.sh")
	nextWrite(t, f.root, ".fireweed/eval.sh", strings.Replace(hook, "#!/bin/sh\n", `#!/bin/sh
if grep -q '^phase: evals$' changes/0001-next.md && [ "$(cat "$3/evals-attempts")" = 2 ]; then
  printf '%s' '<testsuite><testcase name="ALP-001_regression" classname="correction.fixture"><failure message="`+detail+`"/></testcase><testcase name="ALP-002"/></testsuite>' > "$2"
  printf 'CORRECTION_VERIFICATION_OUTPUT\n' >&2
  exit 1
fi
`, 1))
	nextAttempts(t, f, 3)

	result, err := f.run(false)
	if err != nil || result.State.Phase != "applied" || len(result.Outcomes) != 6 {
		t.Fatalf("compact correction ended in %q with %d outcomes, error=%v", result.State.Phase, len(result.Outcomes), err)
	}
	assertAuditReturnSteps(t, f, result, []string{"evals", "audit", "evals", "evals", "audit", "impl"})
	first := nextRead(t, f.logDir, "worker-evals-2.prompt")
	retry := nextRead(t, f.logDir, "worker-evals-3.prompt")
	assertAutomaticPrompt(t, result.Outcomes[2], "evals", "compact", first)
	assertAutomaticPrompt(t, result.Outcomes[3], "evals", "compact", retry)
	for _, prompt := range []string{first, retry} {
		if !strings.Contains(prompt, "missing an assertion for subsequent calls in audit 1") {
			t.Error("compact correction prompt omitted the accepted finding")
		}
		if strings.Contains(prompt, "FULL_INTERNAL_SECRET") || strings.Contains(prompt, work) {
			t.Error("compact correction context included a source body or refreshed the inventory")
		}
	}
	feedback, ok := strings.CutPrefix(retry, first)
	if !ok || first == "" {
		t.Fatal("verification retry did not start with the original compact correction prompt")
	}
	for _, required := range []string{"CORRECTION_VERIFICATION_OUTPUT", "alpha", "correction.fixture", "ALP-001_regression", detail} {
		if !strings.Contains(feedback, required) {
			t.Errorf("retry feedback lacks %q", required)
		}
	}
	if got := nextRead(t, f.root, work); got != "CORRECTION_PARTIAL_WORK" {
		t.Error("verification retry lost work from the first correction attempt")
	}
}

func retryPromptBudgetFixture(t *testing.T, limit int) nextFixture {
	t.Helper()
	f := newNextFixture(t, true, true, "retry-both")
	settings := "  context: compact\n"
	if limit > 0 {
		settings += fmt.Sprintf("  max_prompt_bytes: %d\n", limit)
	}
	automaticContextSettings(t, f, settings)
	nextWrite(t, f.root, ".fireweed/eval.sh", `#!/bin/sh
printf '%s' '<testsuite><testcase name="ALP-001"/><testcase name="ALP-002"/></testsuite>' > "$2"
printf 'BUDGET_VERIFICATION_OUTPUT_Ω\n' >&2
`)
	script := nextRead(t, f.logDir, "worker.sh")
	anchor := `case "$2/$phase" in`
	nextWrite(t, f.logDir, "worker.sh", strings.Replace(script, anchor, `if [ "$phase/$attempt" = evals/2 ]; then exit 9; fi
`+anchor, 1))
	nextCommit(t, f.root, "approve retry prompt budget fixture")
	return f
}

func assertPromptBudgetRefusal(t *testing.T, result runner.NextResult, err error, held workflow.State, attempt, measured, limit int, alias string) {
	t.Helper()
	if measured <= limit {
		t.Errorf("measured prompt bytes = %d, want more than the limit of %d", measured, limit)
	}
	if code, _, _ := contracts.ErrorCode(err); code != "P01" || runner.IsApprovalRequired(err) {
		t.Errorf("prompt budget refusal returned %q, want P01 precondition: %v", code, err)
	}
	if err != nil {
		message := strings.ToLower(err.Error())
		numbers := strings.FieldsFunc(message, func(r rune) bool { return r < '0' || r > '9' })
		if !strings.Contains(message, held.Phase) || !strings.Contains(message, "agent.max_prompt_bytes") ||
			!slices.Contains(numbers, strconv.Itoa(measured)) || !slices.Contains(numbers, strconv.Itoa(limit)) {
			t.Errorf("budget error lacks phase %s, measured bytes %d or configured limit %d: %v", held.Phase, measured, limit, err)
		}
		remedies := []string{"increase", "raise", "reduce", "remove", "adjust", "unset", "shorten",
			"set agent.max_prompt_bytes", "configure agent.max_prompt_bytes"}
		if !slices.ContainsFunc(remedies, func(remedy string) bool { return strings.Contains(message, remedy) }) {
			t.Errorf("budget error gives no remedy: %v", err)
		}
	}
	if result.State.Phase != held.Phase || result.State.Run != held.Run || result.State.ClaimOID != held.ClaimOID ||
		!slices.Equal(result.State.Change.Added, held.Change.Added) {
		t.Error("budget refusal changed the held phase, run, claim or assigned items")
	}
	if len(result.Outcomes) != attempt {
		t.Errorf("got %d outcomes, want %d including the unlaunched attempt", len(result.Outcomes), attempt)
		return
	}
	outcome := result.Outcomes[attempt-1]
	if outcome.Phase != held.Phase || outcome.Change != nextChange || outcome.Run != held.Run ||
		outcome.Alias != alias || outcome.Attempt != attempt || outcome.ClaimOID != held.ClaimOID ||
		outcome.ContextMode != "compact" || outcome.PromptBytes != measured || outcome.Transport != project.PromptInline ||
		outcome.Action != runner.ActionStop || outcome.ExitCode != nil || outcome.LogPath != "" || outcome.SavedRef != "" {
		t.Errorf("refused attempt outcome = %+v, want held %s attempt %d with %d compact bytes and no launch artifacts",
			outcome, held.Phase, attempt, measured)
	}
	assertSafeOutcome(t, outcome, "SYSTEM_CONTEXT_MARKER", "BUDGET_VERIFICATION_OUTPUT_Ω", "One new value is needed.")
}

func Test_RUN_093_ExactBudgetAllowsFirstAttemptAndRefusesRetryWithFeedback(t *testing.T) {
	reference := retryPromptBudgetFixture(t, 0)
	calibration, err := reference.run(false)
	if err == nil || len(calibration.Steps) != 2 || calibration.Steps[1].Agent.ExitCode != 9 {
		t.Fatalf("unlimited fixture did not reach its second worker, steps=%d error=%v", len(calibration.Steps), err)
	}
	first := nextRead(t, reference.logDir, "worker-evals-1.prompt")
	retry := nextRead(t, reference.logDir, "worker-evals-2.prompt")
	if !strings.HasPrefix(retry, first) || len(retry) <= len(first) || !strings.Contains(retry[len(first):], "BUDGET_VERIFICATION_OUTPUT_Ω") {
		t.Fatal("unlimited fixture did not append verification feedback")
	}

	f := retryPromptBudgetFixture(t, len(first))
	held, err := workflow.Start(f.root, nextChange)
	if err != nil {
		t.Fatal(err)
	}
	result, err := f.run(false)
	assertPromptBudgetRefusal(t, result, err, held, 2, len(retry), len(first), "fixture-worker")
	if len(result.Steps) != 1 || len(nextInvocations(t, f)) != 1 {
		t.Fatalf("budget allows the exact-limit attempt only, got %d steps and error=%v", len(result.Steps), err)
	}
	prompt := nextRead(t, f.logDir, "worker-evals-1.prompt")
	if len(prompt) != len(first) {
		t.Errorf("first invocation received %d bytes, want exact limit %d", len(prompt), len(first))
	}
	if len(result.Outcomes) > 0 {
		assertAutomaticPrompt(t, result.Outcomes[0], "evals", "compact", prompt)
	}
	if got := nextRead(t, f.root, "packages/alpha/evals/retained_test.go"); !strings.Contains(got, "RETAINED_EVAL_WORK") {
		t.Error("the over-budget retry lost earlier eval work")
	}
	usageHeld(t, f.root, "next", "evals", held.Run, held.Head, held.ClaimOID)
}

func Test_RUN_093_ApprovedBudgetRefusesMandatoryContextAndKeepsStagedWork(t *testing.T) {
	const limit = 100
	f := newNextFixture(t, true, true, "exit")
	automaticContextSettings(t, f, fmt.Sprintf("  context: compact\n  max_prompt_bytes: %d\n", limit))
	system := strings.Repeat("SYSTEM_CONTEXT_MARKER Ω\n", 20)
	nextWrite(t, f.root, "SYSTEM.md", system)
	nextCommit(t, f.root, "approve a budget smaller than mandatory context")
	held, err := workflow.Start(f.root, nextChange)
	if err != nil {
		t.Fatal(err)
	}
	const work = "packages/alpha/evals/staged-work.txt"
	nextWrite(t, f.root, work, "staged evidence\n")
	nextGit(t, f.root, "add", "--", work)
	config := nextRead(t, f.root, "fireweed.yaml")
	nextWrite(t, f.root, "fireweed.yaml", strings.Replace(config, "  context: compact\n  max_prompt_bytes: 100\n", "  context: full\n", 1))
	prompt, err := workflow.Context(f.root, nextChange, false)
	if err != nil || !strings.Contains(prompt, system) || len(system) <= limit {
		t.Fatalf("fixture does not supply mandatory context over budget: %v", err)
	}

	result, err := f.run(false)
	assertPromptBudgetRefusal(t, result, err, held, 1, len(prompt), limit, "fixture-worker")
	if len(result.Steps) != 0 {
		t.Errorf("mandatory context over budget produced %d invocations", len(result.Steps))
	}
	f.noAgent(t)
	usageHeld(t, f.root, "next", "evals", held.Run, held.Head, held.ClaimOID)
	if nextGit(t, f.root, "diff", "--cached", "--name-only", "--", work) != work ||
		nextGit(t, f.root, "diff", "--name-only", "--", work) != "" || nextRead(t, f.root, work) != "staged evidence\n" {
		t.Error("budget refusal changed the contents or staging of the held eval")
	}
}

func Test_RUN_093_AuditBudgetRefusesBeforeLaunch(t *testing.T) {
	const limit = 127
	f := singleVerificationFixture(t)
	automaticContextSettings(t, f, "  context: compact\n")
	nextCommit(t, f.root, "approve compact audit context without a budget")
	prepareHeldAudit(t, runner.RunRequest{Root: f.root, Timeout: 20 * time.Second})
	change := nextRead(t, f.root, nextChange)

	// Capture the complete prompt without advancing audit or editing its inputs.
	auditBeforeEdit(t, f, "exit 19\n")
	calibration, err := f.run(false)
	if err == nil || len(calibration.Steps) != 1 || calibration.Steps[0].Agent.ExitCode != 19 {
		t.Fatalf("unlimited audit did not capture a prompt: steps=%d error=%v", len(calibration.Steps), err)
	}
	prompt := nextRead(t, f.logDir, "audit.prompt")
	if len(prompt) <= len(change) || !strings.Contains(prompt, change) {
		t.Fatal("captured audit prompt must include the change and additional inputs")
	}
	auditWorkspaceGone(t, f)

	// Reapprove with a budget while keeping the same audit inputs and run.
	if err := workflow.Release(f.root, nextChange); err != nil {
		t.Fatal(err)
	}
	automaticContextSettings(t, f, fmt.Sprintf("  max_prompt_bytes: %d\n", limit))
	nextCommit(t, f.root, "approve audit prompt budget fixture")
	if _, err := workflow.Start(f.root, nextChange); err != nil {
		t.Fatal(err)
	}
	held, err := workflow.Current(f.root, nextChange)
	if err != nil {
		t.Fatal(err)
	}
	if held.Phase != "audit" || held.Run != calibration.State.Run || nextRead(t, f.root, nextChange) != change {
		t.Fatal("reapproval changed the audit inputs or run")
	}
	before := nextInvocations(t, f)

	result, err := f.run(false)
	assertPromptBudgetRefusal(t, result, err, held, 1, len(prompt), limit, "fixture-auditor")
	if len(result.Steps) != 0 || !slices.Equal(nextInvocations(t, f), before) || nextRead(t, f.root, nextChange) != change {
		t.Error("budget refusal launched the auditor or modified the held change")
	}
}

func Test_RUN_093_InvalidAutomaticContextSettingsRefuseBeforeInvocation(t *testing.T) {
	for _, tc := range []struct{ key, value string }{
		{"context", "lean"}, {"context", `""`}, {"context", "false"}, {"context", "null"},
		{"max_prompt_bytes", "0"}, {"max_prompt_bytes", "-1"}, {"max_prompt_bytes", "1.5"},
		{"max_prompt_bytes", `"2000"`}, {"max_prompt_bytes", "null"},
	} {
		t.Run(tc.key+"="+tc.value, func(t *testing.T) {
			f := newNextFixture(t, true, true, "exit")
			automaticContextSettings(t, f, "  "+tc.key+": "+tc.value+"\n")
			nextCommit(t, f.root, "invalid fixture prompt policy")
			result, err := f.run(false)
			code, subject, _ := contracts.ErrorCode(err)
			if code != "C01" || !(strings.Contains(subject, "agent."+tc.key) ||
				err != nil && strings.Contains(err.Error(), "agent."+tc.key)) {
				t.Errorf("invalid setting returned code=%q subject=%q error=%v, want C01 identifying agent.%s",
					code, subject, err, tc.key)
			}
			if len(result.Steps) != 0 {
				t.Errorf("invalid setting produced %d invocations", len(result.Steps))
			}
			f.noAgent(t)
		})
	}
}
