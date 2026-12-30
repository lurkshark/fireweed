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
	delegateSlug    = "new-value"
	delegateChange  = "changes/0002-new-value.md"
	delegateArchive = "changes/archive/0002-new-value.md"
	delegateOld     = "changes/archive/0001-old-value.md"
	delegateValue   = "packages/alpha/internal/value"
	delegateFirst   = "packages/alpha/evals/value.sh"
	delegateSecond  = "packages/alpha/evals/subsequent.sh"
	delegateClause  = "Alpha MUST return the new value on subsequent calls."
	delegateFinding = "- ALP-002: \"" + delegateClause + "\" — No eval checks a subsequent call."
	delegatePass    = "## Audit\n\nNo findings\nChecked IDs: ALP-002, ALP-003\n"
	delegatePrivate = "DELEGATION_PRIVATE_PROMPT_CONTENT"
	delegateRaw     = "DELEGATION_RAW_PROVIDER_OUTPUT"
)

type delegateFixture struct {
	bin, root, dir, logs, remote, base string
	held                               workflow.State
}

func newDelegateFixture(t *testing.T, bin string, hostAudit, largePrompt bool) delegateFixture {
	t.Helper()
	bin, err := filepath.EvalSymlinks(bin)
	if err != nil {
		t.Fatal(err)
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f := delegateFixture{bin: bin, root: root, dir: appNestedDir(t, root), logs: t.TempDir(), remote: t.TempDir()}
	config := appFixtureConfig + fmt.Sprintf(`verify_dependents: none
attempts: 3
timeout: 30s
budgets:
  cases_per_spec: 1
hooks:
  setup: [sh, %q, %q, setup]
  eval: [sh, %q, %q, "{module}", "{report}"]
  boundaries: [sh, %q, %q]
agent:
  default: writer
  commands:
    writer: [sh, %q, %q, worker, "{prompt_file}"]
    critic: [sh, %q, %q, audit, "{prompt_file}"]
  host:
    worker: {model: fixture-writer, effort: high}
`, filepath.Join(f.logs, "unexpected.sh"), f.logs, filepath.Join(f.logs, "eval.sh"), f.logs,
		filepath.Join(f.logs, "boundaries.sh"), f.logs, filepath.Join(f.logs, "unexpected.sh"), f.logs,
		filepath.Join(f.logs, "audit.sh"), f.logs)
	if hostAudit {
		config += "    audit: {model: fixture-critic, effort: medium}\n"
	}
	appPut(t, root, "fireweed.yaml", config+"audit: {enabled: true, agent: critic, max_rounds: 2}\n")
	appPut(t, root, ".gitignore", ".fireweed/runs/\n")
	system := "# Delegation fixture\n" + delegatePrivate + "\n"
	if largePrompt {
		system += delegatePadding()
	}
	appPut(t, root, "SYSTEM.md", system)
	appPut(t, root, "packages/alpha/SPEC.md", strings.Replace(authoringSpec, "evals: []\n", "", 1))
	appPut(t, root, delegateValue, "old\n")
	appHistoryArchive(t, root, delegateOld, "alpha", "Record the original value.\n\n",
		"### ALP-001\nAlpha MUST keep its current text.\n\n", "", "", "", "- impl 2026-01-01T12:00:00Z agent=manual\n")
	authoringChange(t, root, filepath.Base(delegateChange), "Hosts need the new value.\n",
		"### new:value\nAlpha MUST return the new value.\n"+delegateClause+"\n\n"+
			"### new:retire-old\nAlpha MUST stop returning the old value.\n", "")
	listChange(t, root, "0003-other.md", "alpha", "")
	appPut(t, f.logs, "eval.sh", delegateEvalScript)
	appPut(t, f.logs, "boundaries.sh", "printf 'boundaries|%s\\n' \"$FIREWEED_BIN\" >> \"$1/calls\"\n")
	appPut(t, f.logs, "unexpected.sh", "printf '%s\\n' \"$2\" >> \"$1/unexpected\"\nexit 17\n")
	appPut(t, f.logs, "audit.sh", `set -eu
printf 'audit|%s\n' "$FIREWEED_BIN" >> "$1/calls"
printf '%s\n' "$(pwd -P)" > "$1/audit-directory"
test ! -e packages/alpha/internal/value
test ! -e SYSTEM.md
test -f packages/alpha/evals/value.sh
printf '\n`+delegatePass+`' >> changes/0002-new-value.md
printf '%s\n' '`+delegateRaw+`'
`)
	cliGit(t, f.remote, "init", "-q", "--bare")
	cliGit(t, root, "init", "-q", "-b", "main")
	cliGit(t, root, "config", "user.name", "Delegation Fixture")
	cliGit(t, root, "config", "user.email", "delegation@example.invalid")
	cliGit(t, root, "remote", "add", "origin", f.remote)
	appPut(t, root, ".git/hooks/pre-push", fmt.Sprintf("#!/bin/sh\nprintf 'push\\n' >> %q\nexit 17\n", filepath.Join(f.logs, "unexpected")))
	if err := os.Chmod(filepath.Join(root, ".git/hooks/pre-push"), 0700); err != nil {
		t.Fatal(err)
	}
	cliCommit(t, root, "approve delegated value change")
	f.base = cliGit(t, root, "rev-parse", "HEAD")
	cliGit(t, root, "checkout", "-qb", "delegated-work")
	t.Cleanup(func() {
		if got := doctorCLIFile(t, filepath.Join(f.logs, "unexpected")); got != "" {
			t.Errorf("delegate invoked unrelated work: %q", got)
		}
		if refs := cliGit(t, f.remote, "for-each-ref", "--format=%(refname)"); refs != "" {
			t.Errorf("delegate published refs to the fixture remote: %s", refs)
		}
		if doc := recoverCLIDocument(t, root, "changes/0003-other.md"); doc.Frontmatter["run"] != nil || doc.Frontmatter["phase"] != nil {
			t.Errorf("delegate started unrelated work: %+v", doc.Frontmatter)
		}
	})
	return f
}

const delegateEvalScript = `set -eu
phase=$(sed -n 's/^phase: //p' changes/0002-new-value.md)
printf '%s|%s\n' "$phase" "$FIREWEED_BIN" >> "$1/calls"
test "$2" = alpha
failed=0
{
  printf '<testsuite><testcase name="ALP-001_baseline">'
  if [ -f "$1/fail-baseline" ]; then
    printf '<failure message="fixture baseline regression"/>'
    failed=1
  fi
  printf '</testcase>'
  if [ -f packages/alpha/evals/value.sh ]; then
    for id in ALP-002 ALP-003; do
      printf '<testcase name="%s_value">' "$id"
      if ! sh packages/alpha/evals/value.sh "$id"; then
        printf '<failure message="fixture value assertion failed"/>'
        failed=1
      fi
      printf '</testcase>'
    done
  fi
  if [ -f packages/alpha/evals/subsequent.sh ]; then
    printf '<testcase name="ALP-002_subsequent">'
    if ! sh packages/alpha/evals/subsequent.sh; then printf '<failure/>'; failed=1; fi
    printf '</testcase>'
  fi
  printf '</testsuite>'
} > "$3"
printf '%s\n' '` + delegateRaw + `' >&2
exit "$failed"
`

func delegatePadding() string { return strings.Repeat("Fixture payload café.\n", 100000) }

func (f *delegateFixture) hold(t *testing.T) {
	t.Helper()
	var err error
	f.held, err = workflow.Start(f.root, delegateSlug)
	if err != nil || f.held.ClaimOID == "" || f.held.Phase != "evals" ||
		len(f.held.Change.Added) != 2 || f.held.Change.Added[0].ID != "ALP-002" || f.held.Change.Added[1].ID != "ALP-003" {
		t.Fatalf("prepare delegated evals: phase=%q, change=%+v, err=%v", f.held.Phase, f.held.Change.Added, err)
	}
}

func delegateCapabilities(stoppedID string) string {
	data := map[string]any{
		"fresh_history": true, "cancellation": true, "workspace_confined": false,
		"tools_disabled": true, "filesystem_disabled": true,
		"models": []string{"fixture-writer", "fixture-critic"}, "efforts": []string{"high", "medium"},
	}
	if stoppedID != "" {
		data["stopped_invocation_id"] = stoppedID
	}
	raw, _ := json.Marshal(data)
	return string(raw)
}

func delegateReport(role, session string, outcome runner.OutcomeKind, verdict string) string {
	model, effort := "fixture-writer", "high"
	if role == "audit" {
		model, effort = "fixture-critic", "medium"
	}
	data := map[string]any{"role": role, "session": session, "model": model, "effort": effort, "outcome": outcome}
	if verdict != "" {
		data["audit"] = verdict
	}
	raw, _ := json.Marshal(data)
	return string(raw)
}

func (f delegateFixture) call(t *testing.T, dir, input string, args ...string) (int, string, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, f.bin, append([]string{"delegate"}, args...)...)
	cmd.Dir, cmd.Stdin = dir, strings.NewReader(input)
	var out, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &stderr
	err := cmd.Run()
	if ctx.Err() != nil || cmd.ProcessState == nil {
		t.Fatalf("delegate %v did not complete: %v", args, err)
	}
	for _, secret := range []string{delegatePrivate, delegateRaw, delegateFinding, delegateMalformedVerdict} {
		if strings.Contains(out.String()+stderr.String(), secret) {
			t.Errorf("delegate %v disclosed payload or raw output %q", args, secret)
		}
	}
	return cmd.ProcessState.ExitCode(), out.String(), stderr.String()
}

type delegateData map[string]json.RawMessage

// The specification requires these facts. Accept either the public runner
// field names or their snake-case JSON spelling.
func (d delegateData) field(names ...string) json.RawMessage {
	for _, name := range names {
		for key, value := range d {
			if strings.EqualFold(strings.ReplaceAll(key, "_", ""), strings.ReplaceAll(name, "_", "")) {
				return value
			}
		}
	}
	return nil
}

func (d delegateData) object(name string) delegateData {
	var value delegateData
	_ = json.Unmarshal(d.field(name), &value)
	return value
}

func (d delegateData) string(names ...string) string {
	var value string
	_ = json.Unmarshal(d.field(names...), &value)
	return value
}

func (d delegateData) want(t *testing.T, key string, value any) {
	t.Helper()
	statusEqualField(t, map[string]json.RawMessage{key: d.field(key)}, key, value)
}

func (f delegateFixture) result(t *testing.T, want int, input string, args ...string) (delegateData, string) {
	t.Helper()
	exit, out, stderr := f.call(t, f.dir, input, append(args, "--json")...)
	if exit != want || stderr != "" {
		t.Fatalf("delegate %v: exit=%d stdout=%q stderr=%q, want exit %d and empty stderr", args, exit, out, stderr, want)
	}
	return cliJSONResult(t, out), out
}

func (f delegateFixture) failure(t *testing.T, dir, input string, exits []int, args ...string) string {
	t.Helper()
	exit, out, stderr := f.call(t, dir, input, append(args, "--json")...)
	if !slices.Contains(exits, exit) || stderr != "" {
		t.Errorf("delegate %v: exit=%d stdout=%q stderr=%q, want exit in %v and empty stderr", args, exit, out, stderr, exits)
	}
	message := assertFailedJSON(t, out)
	if !strings.Contains(message, "delegate status") {
		t.Errorf("delegate %v failure omits status recovery guidance: %q", args, message)
	}
	return message
}

func (f delegateFixture) calls(t *testing.T, want ...string) {
	t.Helper()
	var lines []string
	for _, step := range want {
		lines = append(lines, step+"|"+f.bin)
	}
	var got []string
	if log := doctorCLIFile(t, filepath.Join(f.logs, "calls")); log != "" {
		got = strings.Split(strings.TrimSuffix(log, "\n"), "\n")
	}
	if !slices.Equal(got, lines) {
		t.Errorf("hook and command audit calls = %v, want %v", got, lines)
	}
}

func (f delegateFixture) status(t *testing.T, selector, id, phase string, remaining int) delegateData {
	t.Helper()
	before := migrateCapture(t, f.root)
	calls := doctorCLIFile(t, filepath.Join(f.logs, "calls"))
	data, _ := f.result(t, 0, "", "status", selector)
	exit, plain, stderr := f.call(t, f.dir, "", "status", selector)
	if got := data.string("invocation_id", "id"); id != got {
		t.Errorf("status ID=%q, want %q", got, id)
	}
	data.want(t, "phase", phase)
	data.want(t, "attempts_remaining", remaining)
	action := data.string("next_action")
	if action == "" || exit != 0 || !strings.Contains(plain+stderr, phase) ||
		!strings.Contains(plain+stderr, id) || !strings.Contains(plain+stderr, fmt.Sprint(remaining)) ||
		!strings.Contains(strings.ReplaceAll(strings.ToLower(plain+stderr), "_", " "), strings.ReplaceAll(strings.ToLower(action), "_", " ")) {
		t.Errorf("status plain output and schema-1 data disagree: exit=%d stdout=%q stderr=%q action=%q", exit, plain, stderr, action)
	}
	if after := migrateCapture(t, f.root); !reflect.DeepEqual(after, before) ||
		doctorCLIFile(t, filepath.Join(f.logs, "calls")) != calls {
		t.Error("delegate status changed the checkout, refs or index, or invoked a hook or agent")
	}
	return data
}

func (f delegateFixture) request(t *testing.T, stopped, phase, role string, attempt int) (id, payload string) {
	t.Helper()
	data, _ := f.result(t, 0, delegateCapabilities(stopped), "request", delegateChange)
	envelope := data.object("envelope")
	id, payload = envelope.string("invocation_id", "id"), data.string("payload_path")
	if id == "" || !filepath.IsAbs(payload) {
		t.Fatalf("request must identify the delivery and its local payload: %v", data)
	}
	envelope.want(t, "phase", phase)
	envelope.want(t, "role", role)
	envelope.want(t, "run", f.held.Run)
	envelope.want(t, "attempt", attempt)
	envelope.object("declared").want(t, "workspace_confined", false)
	envelope.object("declared").want(t, "fresh_history", true)
	envelope.object("checked").want(t, "approved_change", true)
	envelope.object("checked").want(t, "protected_inputs", true)
	if role == "worker" {
		envelope.want(t, "workspace", f.root)
		envelope.want(t, "required_model", "fixture-writer")
		envelope.want(t, "required_effort", "high")
	} else {
		envelope.want(t, "required_model", "fixture-critic")
		envelope.want(t, "required_effort", "medium")
		if envelope.string("workspace") != "" {
			t.Error("the hosted audit envelope offers a worker checkout")
		}
		envelope.object("declared").want(t, "tools_disabled", true)
		envelope.object("declared").want(t, "filesystem_disabled", true)
	}
	body := mustReadNextCLI(t, payload)
	envelope.want(t, "prompt_bytes", len(body))
	return id, payload
}

func assertDelegateAction(t *testing.T, data delegateData, words ...string) {
	t.Helper()
	action := strings.ReplaceAll(strings.ToLower(data.string("next_action")), "_", " ")
	if !slices.ContainsFunc(words, func(word string) bool { return strings.Contains(action, word) }) {
		t.Errorf("next action %q, want guidance for %v", action, words)
	}
}

func (f delegateFixture) work(t *testing.T, payload, path, content string) string {
	t.Helper()
	body := string(mustReadNextCLI(t, payload))
	if !strings.Contains(body, "ALP-002") {
		t.Fatal("fake host did not receive the assigned requirement")
	}
	if path != "" {
		appPut(t, f.root, path, content)
	}
	return body
}

const delegateInitialEval = `value=$(cat packages/alpha/internal/value)
case "$1" in ALP-002) test "$value" = new ;; ALP-003) test "$value" != old ;; *) exit 2 ;; esac
`

func Test_APP_195_APP_196_APP_197_DelegateHostLifecycleAndLostReply(t *testing.T) {
	f := newDelegateFixture(t, buildAppBinary(t), true, true)
	before := migrateCapture(t, f.root)
	f.failure(t, f.dir, delegateCapabilities(""), []int{1}, "request", delegateSlug)
	if after := migrateCapture(t, f.root); !reflect.DeepEqual(after, before) {
		t.Fatal("request without a claim changed the repository")
	}
	f.hold(t)
	f.status(t, delegateSlug, "", "evals", 3)

	worker, payload := f.request(t, "", "evals", "worker", 1)
	assertDelegateAction(t, f.status(t, delegateSlug, worker, "evals", 2), "wait", "complete")
	before = migrateCapture(t, f.root)
	exit, plain, stderr := f.call(t, f.dir, delegateCapabilities(""), "request", delegateSlug)
	if exit != 0 || !strings.Contains(plain, worker) || !strings.Contains(plain, payload) {
		t.Errorf("plain redelivery should return the pending ID and exact payload path: exit=%d stdout=%q stderr=%q", exit, plain, stderr)
	}
	if after := migrateCapture(t, f.root); !reflect.DeepEqual(after, before) {
		t.Error("redelivery changed the held checkout, index or refs")
	}
	f.calls(t)
	if prompt := f.work(t, payload, delegateFirst, delegateInitialEval); len(prompt) < 2<<20 || !strings.Contains(prompt, delegatePadding()) {
		t.Error("fake worker did not receive the full large payload")
	}
	first := delegateReport("worker", "evals-A", runner.OutcomeSuccess, "")
	f.failure(t, f.dir, delegateReport("worker", "evals-A", runner.OutcomeSuccess, delegatePass), []int{1, 2}, "complete", worker)
	f.failure(t, f.dir, strings.Replace(first, "fixture-writer", "fixture-critic", 1), []int{1, 2}, "complete", worker)
	f.calls(t)
	data, _ := f.result(t, 0, first, "complete", worker)
	assertDelegateAction(t, data, "advance", "audit", "request")
	f.calls(t, "evals")

	f.failure(t, f.dir, "", []int{1, 2}, "audit", delegateSlug)
	missingTools := strings.Replace(delegateCapabilities(""), `"tools_disabled":true,`, "", 1)
	if message := f.failure(t, f.dir, missingTools, []int{1, 2}, "request", delegateSlug); !strings.Contains(strings.ToLower(message), "tools") {
		t.Errorf("missing tool denial is not identified: %q", message)
	}
	auditor, payload := f.request(t, "", "audit", "audit", 1)
	prompt := f.work(t, payload, "", "")
	if strings.Contains(prompt, delegatePrivate) || !strings.Contains(prompt, delegateInitialEval) {
		t.Error("hosted audit payload must contain target evals and exclude worker-only context")
	}
	linked := filepath.Join(t.TempDir(), "other-worktree")
	cliGit(t, f.root, "worktree", "add", "-q", "--detach", linked, f.base)
	finding := delegateReport("audit", "audit-B", runner.OutcomeSuccess, "## Audit\n\n"+delegateFinding+"\n")
	before = migrateCapture(t, f.root)
	f.failure(t, linked, finding, []int{1}, "complete", auditor)
	if after := migrateCapture(t, f.root); !reflect.DeepEqual(after, before) {
		t.Fatal("late submission from another worktree changed the owner state")
	}
	data, _ = f.result(t, 0, finding, "complete", auditor)
	assertDelegateAction(t, data, "eval", "request")
	f.failure(t, linked, finding, []int{1}, "complete", auditor)

	correction, payload := f.request(t, "", "evals", "worker", 2)
	prompt = f.work(t, payload, delegateSecond, "cat packages/alpha/internal/value >/dev/null\ntest \"$(cat packages/alpha/internal/value)\" = new\n")
	if !strings.Contains(prompt, delegateFinding) {
		t.Error("correction worker did not receive the earlier finding")
	}
	f.failure(t, f.dir, delegateReport("worker", "evals-A", runner.OutcomeSuccess, ""), []int{1, 2}, "complete", correction)
	_, corrected := f.result(t, 0, delegateReport("worker", "evals-C", runner.OutcomeSuccess, ""), "complete", correction)
	if !slices.ContainsFunc(migrateDiagnostics(t, corrected), func(d project.Diagnostic) bool { return d.Warning && d.Code == "B02" }) {
		t.Errorf("correction omitted the measured B02 warning: %s", corrected)
	}
	reaudit, payload := f.request(t, "", "audit", "audit", 2)
	prompt = f.work(t, payload, "", "")
	if !strings.Contains(prompt, "IDs open for reconsideration: ALP-002\n") ||
		!strings.Contains(prompt, "Required pass IDs: ALP-002, ALP-003") {
		t.Error("re-audit did not narrow reconsideration while retaining the full pass scope")
	}
	f.result(t, 0, delegateReport("audit", "audit-D", runner.OutcomeSuccess, delegatePass), "complete", reaudit)
	implementation, payload := f.request(t, "", "impl", "worker", 1)
	f.work(t, payload, delegateValue, "new\n")
	last := delegateReport("worker", "impl-E", runner.OutcomeSuccess, "")
	// Discard the final reply. The next process knows only the change slug.
	exit, _, stderr = f.call(t, f.dir, last, "complete", implementation, "--json")
	if exit != 0 || stderr != "" {
		t.Fatalf("final complete: exit=%d stderr=%q", exit, stderr)
	}
	terminal := f.status(t, delegateSlug, implementation, "applied", 2)
	assertDelegateAction(t, terminal, "applied", "stop", "none")
	verified := terminal.object("outcome")
	verified.want(t, "kind", runner.OutcomeSuccess)
	verified.want(t, "action", runner.ActionApplied)
	recovered, recoveredJSON := f.result(t, 0, last, "complete", implementation)
	repeated, repeatedJSON := f.result(t, 0, last, "complete", implementation)
	if !reflect.DeepEqual(recovered, repeated) || !reflect.DeepEqual(migrateDiagnostics(t, recoveredJSON), migrateDiagnostics(t, repeatedJSON)) ||
		!strings.Contains(recoveredJSON, "impl-E") || !strings.Contains(recoveredJSON, "fixture-writer") || !strings.Contains(recoveredJSON, "high") {
		t.Errorf("exact redelivery failed to return the same result and reported session facts: %s / %s", recoveredJSON, repeatedJSON)
	}
	recovered.object("outcome").want(t, "action", runner.ActionApplied)
	exit, plain, stderr = f.call(t, f.dir, last, "complete", implementation)
	for _, word := range []string{"impl-E", "fixture-writer", "high", "applied", "report", "verif"} {
		if exit != 0 || !strings.Contains(strings.ToLower(plain+stderr), strings.ToLower(word)) {
			t.Errorf("plain completion omits %q: exit=%d stdout=%q stderr=%q", word, exit, plain, stderr)
		}
	}
	f.failure(t, f.dir, delegateReport("worker", "another-session", runner.OutcomeSuccess, ""), []int{1, 2}, "complete", implementation)
	f.failure(t, f.dir, delegateReport("worker", "impl-E", runner.OutcomeExitFailure, ""), []int{1, 2}, "complete", implementation)
	f.calls(t, "evals", "evals", "impl", "boundaries")
	f.assertApplied(t, "audit", "evals", "audit", "impl", "applied")
}

func (f delegateFixture) assertApplied(t *testing.T, phases ...string) {
	t.Helper()
	commits := strings.Fields(cliGit(t, f.root, "rev-list", "--reverse", f.base+"..HEAD"))
	if len(commits) != len(phases) {
		t.Fatalf("phase commits = %v, want %v", commits, phases)
	}
	for i, phase := range phases {
		path := delegateChange
		if phase == "applied" {
			path = delegateArchive
		}
		if doc := cliGit(t, f.root, "show", commits[i]+":"+path); !strings.Contains(doc, "phase: "+phase+"\n") ||
			!strings.Contains(doc, "run: "+f.held.Run+"\n") {
			t.Errorf("commit %s does not record %s for the held run: %s", commits[i], phase, doc)
		}
	}
	doc := recoverCLIDocument(t, f.root, delegateArchive)
	audit, _ := contracts.Section(doc.Body, "Audit")
	verdict, err := contracts.ParseAudit(audit)
	if err != nil || !verdict.Pass || !slices.Equal(verdict.CheckedIDs, []string{"ALP-002", "ALP-003"}) {
		t.Errorf("the archive lost the accepted audit verdict: %q, %v", audit, err)
	}
	provenance, _ := contracts.Section(doc.Body, "Provenance")
	if strings.Count(provenance, "- impl ") != 1 {
		t.Errorf("the archive must retain one implementation verification: %q", provenance)
	}
	if got := cliGit(t, f.root, "for-each-ref", "--format=%(refname)", "refs/fireweed/claims"); got != "" {
		t.Errorf("application retained a claim: %s", got)
	}
	old := cliGit(t, f.root, "show", f.base+":"+delegateOld)
	if got := cliGit(t, f.root, "show", "HEAD:"+delegateOld); got != old {
		t.Error("delegate modified an older archive")
	}
	exit, out, stderr := runLifecycleBinary(t, f.bin, f.dir, "show", "alpha", "ALP-001", "--history", "--json")
	if exit != 0 || stderr != "" || !strings.Contains(out, delegateOld) || !strings.Contains(out, "agent=manual") {
		t.Errorf("old archive is no longer readable: exit=%d stdout=%q stderr=%q", exit, out, stderr)
	}
}

func Test_APP_196_DelegateCommandAuditAndInterruptedCompletion(t *testing.T) {
	f := newDelegateFixture(t, buildAppBinary(t), false, false)
	f.hold(t)
	worker, payload := f.request(t, "", "evals", "worker", 1)
	f.work(t, payload, delegateFirst, delegateInitialEval)
	f.result(t, 0, delegateReport("worker", "command-evals", runner.OutcomeSuccess, ""), "complete", worker)
	f.failure(t, f.dir, delegateCapabilities(""), []int{1, 2}, "request", delegateSlug)
	f.calls(t, "evals")

	data, _ := f.result(t, 0, "", "audit", delegateSlug)
	data.object("outcome").want(t, "kind", runner.OutcomeSuccess)
	assertDelegateAction(t, data, "advance", "impl", "request")
	f.calls(t, "evals", "audit")
	dir := strings.TrimSpace(readInitFile(t, f.logs, "audit-directory"))
	if dir == "" || dir == f.root {
		t.Errorf("command audit did not use a separate workspace: %q", dir)
	}
	f.failure(t, f.dir, "", []int{1, 2}, "audit", delegateSlug)
	f.calls(t, "evals", "audit")

	id, payload := f.request(t, "", "impl", "worker", 1)
	f.work(t, payload, delegateValue, "new\n")
	report := delegateReport("worker", "interrupted-impl", runner.OutcomeSuccess, "")
	prior := cliGit(t, f.root, "rev-parse", "HEAD")
	// Simulate Git index contention using its ordinary index lock. The
	// application can publish its phase commit before index settlement fails.
	appPut(t, f.root, ".git/index.lock", "")
	f.failure(t, f.dir, report, []int{1}, "complete", id)
	if err := os.Remove(filepath.Join(f.root, ".git/index.lock")); err != nil {
		t.Fatal(err)
	}
	published := cliGit(t, f.root, "rev-parse", "HEAD")
	if prior == published {
		t.Fatal("fixture did not interrupt completion after publication")
	}
	before := migrateCapture(t, f.root)
	pending, _ := f.result(t, 0, "", "status", delegateSlug)
	if pending.string("invocation_id", "id") != id {
		t.Errorf("interrupted status lost its ID: %v", pending)
	}
	pending.want(t, "status", workflow.InvocationInterrupted)
	pending.want(t, "attempts_remaining", 2)
	assertDelegateAction(t, pending, "cancel")
	if after := migrateCapture(t, f.root); !reflect.DeepEqual(after, before) {
		t.Error("status attempted to settle the interrupted completion")
	}
	resolved, _ := f.result(t, 0, "", "cancel", id)
	assertDelegateAction(t, resolved, "applied", "stop", "none")
	resolved.object("outcome").want(t, "action", runner.ActionApplied)
	if head := cliGit(t, f.root, "rev-parse", "HEAD"); head != published {
		t.Errorf("cancel republished the phase: %s -> %s", published, head)
	}
	if dirty := cliGit(t, f.root, "--no-optional-locks", "status", "--porcelain", "-uall"); dirty != "" {
		t.Errorf("cancel did not finish index settlement: %s", dirty)
	}
	f.status(t, delegateSlug, id, "applied", 2)
	f.calls(t, "evals", "audit", "impl", "boundaries")
	f.assertApplied(t, "audit", "impl", "applied")
}

func Test_APP_197_DelegateFailuresCleanStopsAndCancellation(t *testing.T) {
	bin := buildAppBinary(t)
	t.Run("command audit dispatch failure", func(t *testing.T) {
		f := newDelegateFixture(t, bin, false, false)
		f.hold(t)
		id, payload := f.request(t, "", "evals", "worker", 1)
		f.work(t, payload, delegateFirst, delegateInitialEval)
		f.result(t, 0, delegateReport("worker", "dispatch-evals", runner.OutcomeSuccess, ""), "complete", id)
		appPut(t, f.logs, "audit.sh", `printf 'audit|%s\n' "$FIREWEED_BIN" >> "$1/calls"
printf '%s\n' '`+delegateRaw+`' >&2
exit 17
`)
		f.failure(t, f.dir, "", []int{1}, "audit", delegateSlug)
		f.calls(t, "evals", "audit")
		data, _ := f.result(t, 0, "", "status", delegateSlug)
		data.want(t, "phase", "audit")
		data.want(t, "attempts_remaining", 2)
		data.object("outcome").want(t, "kind", runner.OutcomeExitFailure)
	})

	t.Run("usage and retry", func(t *testing.T) {
		f := newDelegateFixture(t, bin, false, false)
		f.hold(t)
		id, payload := f.request(t, "", "evals", "worker", 1)
		f.work(t, payload, delegateFirst, delegateInitialEval)

		before := migrateCapture(t, f.root)
		report := delegateReport("worker", "evals-fail", runner.OutcomeSuccess, "")
		for _, malformed := range []string{
			"", "null", "[]", "{", report + "\n{}", strings.TrimSuffix(report, "}") + `,"stdout":"` + delegateRaw + `"}`,
		} {
			f.failure(t, f.dir, malformed, []int{2}, "complete", id)
		}
		f.failure(t, f.dir, "", []int{2}, "complete", id, delegatePass)
		if after := migrateCapture(t, f.root); !reflect.DeepEqual(after, before) {
			t.Fatal("invalid completion input changed pending work")
		}
		f.calls(t)

		appPut(t, f.logs, "fail-baseline", "yes\n")
		f.failure(t, f.dir, report, []int{1}, "complete", id)
		f.failure(t, f.dir, report, []int{1}, "complete", id)
		f.calls(t, "evals")
		status := f.status(t, delegateSlug, id, "evals", 2)
		assertDelegateAction(t, status, "retry", "request")
		status.object("outcome").want(t, "kind", runner.OutcomeVerificationFailure)
		if current, err := workflow.Current(f.root, delegateSlug); err != nil || current.ClaimOID != f.held.ClaimOID || current.Head != f.held.Head {
			t.Errorf("failed checks lost the claim or advanced HEAD: phase=%q head=%q err=%v", current.Phase, current.Head, err)
		}

		retry, _ := f.request(t, "", "evals", "worker", 2)
		if retry == id {
			t.Fatal("retry reused the failed delivery ID")
		}
		stop := delegateReport("worker", "evals-usage", runner.OutcomeUsageLimit, "")
		data, _ := f.result(t, 3, stop, "complete", retry)
		data.want(t, "phase", "evals")
		data.want(t, "attempts_remaining", 2)
		data.object("outcome").want(t, "kind", runner.OutcomeUsageLimit)
		data.object("outcome").want(t, "claim_oid", f.held.ClaimOID)
		assertDelegateAction(t, data, "stop", "resum")
		exit, plain, stderr := f.call(t, f.dir, stop, "complete", retry)
		if exit != 3 || stderr != "" || !strings.Contains(plain, "evals-usage") || !strings.Contains(plain, f.held.ClaimOID) ||
			!strings.Contains(strings.ToLower(plain), "usage") || !strings.Contains(strings.ToLower(plain), "report") {
			t.Errorf("plain stop lacks reported session, cause or retained claim: exit=%d stdout=%q stderr=%q", exit, plain, stderr)
		}
		f.calls(t, "evals")
		// Usage returns its allowance. Cancel the replacement and confirm a
		// different ID can only be issued after acknowledging termination.
		replacement, path := f.request(t, "", "evals", "worker", 3)
		canceled, _ := f.result(t, 0, "", "cancel", replacement)
		canceled.want(t, "status", workflow.InvocationCancelled)
		canceled.want(t, "needs_stop_report", true)
		if canceled.string("next_action") == "" {
			t.Error("cancel omitted what work remains")
		}
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("cancel did not invalidate payload path: %v", err)
		}
		f.failure(t, f.dir, delegateReport("worker", "late-after-cancel", runner.OutcomeSuccess, ""), []int{1, 2}, "complete", replacement)
		f.failure(t, f.dir, delegateCapabilities(""), []int{1, 2}, "request", delegateSlug)
		fresh, _ := f.request(t, replacement, "evals", "worker", 4)
		if fresh == replacement || fresh == retry || fresh == id {
			t.Errorf("replacement reused an earlier invocation ID: %s", fresh)
		}
		f.calls(t, "evals")
	})

	t.Run("time stop", func(t *testing.T) {
		f := newDelegateFixture(t, bin, false, false)
		f.hold(t)
		id, payload := f.request(t, "", "evals", "worker", 1)
		f.work(t, payload, delegateFirst, delegateInitialEval)
		stop := delegateReport("worker", "evals-timeout", runner.OutcomeTimeout, "")
		data, _ := f.result(t, 3, stop, "complete", id)
		data.want(t, "attempts_remaining", 2)
		data.object("outcome").want(t, "kind", runner.OutcomeTimeout)
		assertDelegateAction(t, data, "stop", "resum")
		if current, err := workflow.Current(f.root, delegateSlug); err != nil || current.ClaimOID != f.held.ClaimOID || current.Head != f.held.Head {
			t.Errorf("time stop did not preserve held work: phase=%q err=%v", current.Phase, err)
		}
		if got := readInitFile(t, f.root, delegateFirst); got != delegateInitialEval {
			t.Error("time stop lost the worker's edits")
		}
		f.calls(t)
	})

	t.Run("input and configuration", func(t *testing.T) {
		f := newDelegateFixture(t, bin, false, false)
		before := migrateCapture(t, f.root)
		request := delegateCapabilities("")
		for _, malformed := range []string{"", request + " " + request, strings.TrimSuffix(request, "}") + `,"prompt":"` + delegatePrivate + `"}`} {
			f.failure(t, f.dir, malformed, []int{2}, "request", delegateSlug)
		}
		f.failure(t, f.dir, "", []int{2}, "request", delegateSlug, delegatePrivate)
		if after := migrateCapture(t, f.root); !reflect.DeepEqual(after, before) {
			t.Error("bad request input changed repository state")
		}
		appPut(t, f.root, "fireweed.yaml", "modules: [broken\n")
		f.failure(t, f.dir, request, []int{2}, "request", delegateSlug)
		f.calls(t)
	})
}
