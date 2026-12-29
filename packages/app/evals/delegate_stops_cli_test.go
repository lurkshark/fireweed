package evals_test

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/lurkshark/fireweed/packages/project"
	"github.com/lurkshark/fireweed/packages/runner"
)

const delegateMalformedVerdict = "DELEGATION_PRIVATE_MALFORMED_VERDICT"

func delegateFailureCause(t *testing.T, f delegateFixture, input string, args []string, code string, detail *regexp.Regexp, subjects ...string) {
	t.Helper()
	for _, jsonMode := range []bool{false, true} {
		call := slices.Clone(args)
		if jsonMode {
			call = append(call, "--json")
		}
		exit, out, stderr := f.call(t, f.dir, input, call...)
		nextCLIDiagnostic(t, exit, 1, out, stderr, jsonMode, code)
		matches := func(text string) bool {
			if !detail.MatchString(text) {
				return false
			}
			for _, subject := range subjects {
				if !strings.Contains(text, subject) {
					return false
				}
			}
			return true
		}
		if jsonMode {
			if !slices.ContainsFunc(migrateDiagnostics(t, out), func(d project.Diagnostic) bool {
				return d.Code == code && !d.Warning && matches(d.Path+" "+d.Message)
			}) || !strings.Contains(assertFailedJSON(t, out), "delegate status") {
				t.Errorf("delegate %v lacks a %s diagnostic with %s, %v and recovery guidance: %s", args, code, detail, subjects, out)
			}
		} else if !matches(stderr) || !strings.Contains(stderr, "delegate status") {
			t.Errorf("delegate %v lacks %s, %v or recovery guidance in plain diagnostics: %s", args, detail, subjects, stderr)
		}
	}
}

func Test_APP_198_DelegateReportsZoneRefusalAndPreconditions(t *testing.T) {
	bin := buildAppBinary(t)
	t.Run("forbidden edit during completion", func(t *testing.T) {
		f := newDelegateFixture(t, bin, true, false)
		f.hold(t)
		id, payload := f.request(t, "", "evals", "worker", 1)
		f.work(t, payload, delegateValue, "forbidden evals edit\n")
		delegateFailureCause(t, f, delegateReport("worker", "zone-refusal", runner.OutcomeSuccess, ""),
			[]string{"complete", id}, "Z01", regexp.MustCompile(`(?i)evals.*(?:cannot|forbid|disallow)|(?:cannot|forbid|disallow).*evals`),
			delegateValue, "disposable")
		f.calls(t)
	})

	for _, setting := range []string{"agent.wrap", "build.env"} {
		t.Run(setting, func(t *testing.T) {
			f := newDelegateFixture(t, bin, true, false)
			doctorCLIConfig(t, f.root, func(config map[string]any) {
				if setting == "agent.wrap" {
					config["agent"].(map[string]any)["wrap"] = []string{"env"}
				} else {
					config["build"] = map[string]any{"env": map[string]any{"DELEGATE_TEST_KEY": delegatePrivate}}
				}
			})
			f.approveConfig(t)
			delegateFailureCause(t, f, delegateCapabilities(""), []string{"request", delegateSlug}, "P01",
				regexp.MustCompile(`(?is)(?:cannot|unsupported|unable|incompatible).*\b(?:use|run|try)\s+(?:fireweed\s+)?next\b`), setting)
			f.calls(t)
		})
	}

	t.Run("worker left a commit after cancellation", func(t *testing.T) {
		f := newDelegateFixture(t, bin, true, false)
		f.hold(t)
		id, payload := f.request(t, "", "evals", "worker", 1)
		f.work(t, payload, delegateFirst, delegateInitialEval)
		cliGit(t, f.root, "add", "--", delegateFirst)
		cliGit(t, f.root, "commit", "-m", "simulated worker commit")
		f.result(t, 0, "", "cancel", id)
		delegateFailureCause(t, f, delegateCapabilities(id), []string{"request", delegateSlug}, "P01",
			regexp.MustCompile(`(?is)HEAD.*changed.*restore.*base`), delegateChange)
		f.calls(t)
	})
}

func (f *delegateFixture) approveConfig(t *testing.T) {
	t.Helper()
	cliCommit(t, f.root, "approve fixture configuration")
	cliGit(t, f.root, "branch", "-f", "main", "HEAD")
	f.hold(t)
}

func (f delegateFixture) toAudit(t *testing.T) {
	t.Helper()
	id, payload := f.request(t, "", "evals", "worker", 1)
	f.work(t, payload, delegateFirst, delegateInitialEval)
	f.result(t, 0, delegateReport("worker", "submitted-evals", runner.OutcomeSuccess, ""), "complete", id)
}

func (f delegateFixture) statusOutputs(t *testing.T) (delegateData, string) {
	t.Helper()
	data, _ := f.result(t, 0, "", "status", delegateSlug)
	exit, out, stderr := f.call(t, f.dir, "", "status", delegateSlug)
	if exit != 0 {
		t.Fatalf("plain delegate status: exit=%d stdout=%q stderr=%q", exit, out, stderr)
	}
	return data, out + stderr
}

func Test_APP_198_APP_199_DelegateVerificationCauseAndRedaction(t *testing.T) {
	bin := buildAppBinary(t)
	const failingCase = "ReadUpdatedValue"
	for _, tc := range []struct {
		name, phase, code, detail string
		subjects                  []string
	}{
		{"failed case", "impl", "E01", `(?i)fail`, []string{failingCase, "ALP-002"}},
		{"boundary hook", "impl", "X02", `(?i)(?:boundar[^\n]*(?:fail|exit|error|complet|unable)|(?:fail|exit|error|unable)[^\n]*boundar)`, nil},
		{"malformed verdict", "audit", "P09", `(?i)(?:(?:malformed|invalid|syntax|parse|format)[^\n]*(?:audit|verdict)|(?:audit|verdict)[^\n]*(?:malformed|invalid|syntax|parse|format))`, []string{delegateChange}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newDelegateFixture(t, bin, true, false)
			if tc.code == "E01" {
				// Keep the testcase name and the mapped requirement independently identifiable.
				script := strings.Replace(delegateEvalScript, `<testcase name="%s_value">`, `<testcase classname="%s" name="`+failingCase+`">`, 1)
				appPut(t, f.logs, "eval.sh", script)
			}
			f.hold(t)
			f.toAudit(t)
			id, _ := f.request(t, "", "audit", "audit", 1)
			role, verdict := "audit", "## Audit\n\n"+delegateMalformedVerdict+"\n"
			if tc.phase == "impl" {
				f.result(t, 0, delegateReport("audit", "accepted-audit", runner.OutcomeSuccess, delegatePass), "complete", id)
				id, _ = f.request(t, "", "impl", "worker", 1)
				role, verdict = "worker", ""
				if tc.code == "X02" {
					appPut(t, f.root, delegateValue, "new\n")
					appPut(t, f.logs, "boundaries.sh", `printf 'boundaries|%s\n' "$FIREWEED_BIN" >> "$1/calls"
printf '%s\n' '`+delegateRaw+`' >&2
exit 17
`)
				}
			}
			report := delegateReport(role, "failed-verification", runner.OutcomeSuccess, verdict)
			detail := regexp.MustCompile(tc.detail)
			delegateFailureCause(t, f, report, []string{"complete", id}, tc.code, detail, tc.subjects...)

			before := migrateCapture(t, f.root)
			data, plain := f.statusOutputs(t)
			data.want(t, "invocation_id", id)
			data.object("outcome").want(t, "kind", runner.OutcomeVerificationFailure)
			for _, shown := range []string{delegateStatusDataText(data), plain} {
				for _, subject := range tc.subjects {
					if !strings.Contains(shown, subject) {
						t.Errorf("settled status omits %q: %s", subject, shown)
					}
				}
				if !detail.MatchString(shown) {
					t.Errorf("settled status omits the %s cause: %s", tc.name, shown)
				}
			}
			migrateUnchanged(t, f.root, before)

			retry, _ := f.request(t, "", tc.phase, role, 2)
			status, retryPlain := f.statusOutputs(t)
			status.want(t, "invocation_id", retry)
			oldCause := detail
			if tc.code == "E01" {
				oldCause = regexp.MustCompile(failingCase)
			}
			if oldCause.MatchString(retryPlain) || oldCause.MatchString(delegateStatusDataText(status)) {
				t.Errorf("status still reports the previous failure after reserving %s: %s", retry, retryPlain)
			}
			if tc.phase == "audit" {
				f.calls(t, "evals")
			} else {
				f.calls(t, "evals", "impl", "boundaries")
			}
		})
	}
}

func delegateStatusDataText(data delegateData) string {
	// Inspect the data object without assuming where within it the cause is stored.
	encoded, _ := json.Marshal(data)
	return string(encoded)
}

func Test_APP_200_DelegateSpentAllowanceNamesBlockingCommand(t *testing.T) {
	bin := buildAppBinary(t)
	for _, tc := range []struct {
		name, phase, command string
		needsStop            bool
		calls                []string
	}{
		{"host failure", "evals", "request", false, nil},
		{"cancellation", "evals", "request", true, nil},
		{"audit returns to spent evals", "evals", "request", false, []string{"evals"}},
		{"command audit failure", "audit", "audit", false, []string{"evals", "audit"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newDelegateFixture(t, bin, tc.command != "audit", false)
			doctorCLIConfig(t, f.root, func(config map[string]any) { config["attempts"] = 1 })
			f.approveConfig(t)
			var id string
			switch tc.name {
			case "host failure", "cancellation":
				var payload string
				id, payload = f.request(t, "", "evals", "worker", 1)
				f.work(t, payload, delegateFirst, delegateInitialEval)
				if tc.needsStop {
					data, _ := f.result(t, 0, "", "cancel", id)
					exit, plain, stderr := f.call(t, f.dir, "", "cancel", id)
					if exit != 0 {
						t.Errorf("repeated plain cancel: exit=%d stdout=%q stderr=%q", exit, plain, stderr)
					}
					delegateBlockingCommand(t, data, plain+stderr, tc.command, id, true)
				} else {
					f.failure(t, f.dir, delegateReport("worker", "failed-worker", runner.OutcomeExitFailure, ""), []int{1}, "complete", id)
				}
			case "audit returns to spent evals":
				f.toAudit(t)
				id, _ = f.request(t, "", "audit", "audit", 1)
				f.result(t, 0, delegateReport("audit", "audit-finding", runner.OutcomeSuccess, "## Audit\n\n"+delegateFinding+"\n"), "complete", id)
			case "command audit failure":
				f.toAudit(t)
				appPut(t, f.logs, "audit.sh", `printf 'audit|%s\n' "$FIREWEED_BIN" >> "$1/calls"
printf '%s\n' '`+delegateRaw+`' >&2
exit 17
`)
				f.failure(t, f.dir, "", []int{1}, "audit", delegateSlug)
			}

			before := migrateCapture(t, f.root)
			data, plain := f.statusOutputs(t)
			data.want(t, "phase", tc.phase)
			if data.string("claim_oid") == "" {
				t.Fatal("fixture stopped holding the change before the advertised command")
			}
			command := delegateBlockingCommand(t, data, plain, tc.command, id, tc.needsStop)
			migrateUnchanged(t, f.root, before)
			f.calls(t, tc.calls...)
			if len(command) == 0 {
				// Check the fixture can reach the block even on a build with bad guidance.
				command = []string{tc.command, delegateSlug}
			}
			input := ""
			if tc.command == "request" {
				if !tc.needsStop {
					id = ""
				}
				input = delegateCapabilities(id)
			}
			f.failure(t, f.dir, input, []int{1}, command...)
			f.calls(t, tc.calls...)
			entry := recoverCLIStatusEntry(t, f.root, delegateSlug)
			if entry.Phase != tc.phase || len(entry.SavedAttempts) == 0 ||
				cliGit(t, f.root, "for-each-ref", "--format=%(refname)", "refs/fireweed/claims") != "" {
				t.Fatalf("advertised command did not save and block the held phase: %+v", entry)
			}
			saved := cliGit(t, f.root, "for-each-ref", "--format=%(refname)", "refs/fireweed/attempts/"+delegateSlug)
			if got := cliGit(t, f.root, "show", saved+":"+delegateFirst); got != strings.TrimSpace(delegateInitialEval) {
				t.Errorf("blocked attempt lost the evals: %q", got)
			}
		})
	}
}

func delegateBlockingCommand(t *testing.T, data delegateData, plain, op, id string, needsStop bool) []string {
	t.Helper()
	data.want(t, "attempts_remaining", 0)
	data.want(t, "needs_stop_report", needsStop)
	command := data.string("next_command")
	fields := strings.Fields(command)
	if len(fields) != 4 || fields[0] != "fireweed" || fields[1] != "delegate" || fields[2] != op {
		t.Errorf("spent allowance next command=%q, want fireweed delegate %s <change>", command, op)
		return nil
	}
	if !strings.Contains(plain, command) {
		t.Errorf("plain output omits the blocking command %q: %s", command, plain)
	}
	noWork := regexp.MustCompile(`(?i)\b(?:(?:starts?|launch(?:es)?|dispatch(?:es)?) no|` +
		`(?:will not|won't|does not) (?:start|launch|dispatch)|without (?:starting|launching|dispatching)) ` +
		`(?:any |new )?(?:work|agents?|invocations?)\b`)
	for _, text := range []string{delegateStatusDataText(data), plain} {
		lower := strings.ToLower(text)
		if !noWork.MatchString(text) || !strings.Contains(lower, "sav") || !strings.Contains(lower, "block") {
			t.Errorf("spent allowance did not explain that the command saves and blocks without dispatching: %s", text)
		}
	}
	if needsStop && (!strings.Contains(plain, "stopped_invocation_id") || !strings.Contains(plain, id)) {
		t.Errorf("spent allowance output lost the required stop report for %s: %s", id, plain)
	}
	fields[3] = strings.Trim(fields[3], "\x22\x27")
	return fields[2:]
}
