package evals_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/lurkshark/fireweed/packages/contracts"
	"github.com/lurkshark/fireweed/packages/workflow"
)

const recoverReason = "Resume the work and address the audit finding."
const recoverNextPath = "changes/0001-next.md"

func recoverCLIBlock(t *testing.T, root, slug, reason string) (workflow.State, workflow.BlockResult) {
	t.Helper()
	started, err := workflow.Start(root, slug)
	if err != nil {
		t.Fatalf("prepare saved attempt: %v", err)
	}
	appPut(t, root, "packages/alpha/evals/saved.txt", "work from the initial eval attempt\n")
	blocked, err := workflow.Block(workflow.BlockRequest{Root: root, Change: slug, Reason: reason})
	if err != nil || blocked.AttemptOID == "" {
		t.Fatalf("save fixture attempt: result=%+v err=%v", blocked, err)
	}
	return started, blocked
}

func recoverCLIStatusEntry(t *testing.T, root, slug string) workflow.StatusEntry {
	t.Helper()
	report, err := workflow.Status(root)
	if err != nil {
		t.Fatalf("workflow.Status: %v", err)
	}
	for _, entry := range report.Queue {
		if entry.Slug == slug && entry.Blocked != "" {
			return entry
		}
	}
	t.Fatalf("workflow.Status did not report a block for %q: %+v", slug, report.Queue)
	return workflow.StatusEntry{}
}

func recoverCLIStatus(t *testing.T, bin, dir string, want workflow.StatusEntry) {
	t.Helper()
	status, plain, stderr := runAppBinary(t, bin, dir, "status")
	if status != 0 {
		t.Fatalf("status: exit=%d stdout=%q stderr=%q", status, plain, stderr)
	}
	status, out, stderr := runAppBinary(t, bin, dir, "status", "--json")
	if status != 0 || stderr != "" {
		t.Fatalf("status --json: exit=%d stdout=%q stderr=%q", status, out, stderr)
	}
	data, _ := statusData(t, out)
	var queue []struct {
		Slug, Blocked  string
		SavedAttempts  []workflow.SavedAttempt `json:"saved_attempts"`
		RecoverCommand string                  `json:"recover_command"`
		RecoveryReason string                  `json:"recovery_reason"`
	}
	if err := json.Unmarshal(data["queue"], &queue); err != nil {
		t.Fatalf("status queue=%s: %v", data["queue"], err)
	}
	for _, row := range queue {
		if row.Slug != want.Slug {
			continue
		}
		saved := want.SavedAttempts
		if saved == nil {
			saved = []workflow.SavedAttempt{}
		}
		if row.Blocked != want.Blocked || !reflect.DeepEqual(row.SavedAttempts, saved) {
			t.Errorf("status row=%+v; want block %q and attempts %+v", row, want.Blocked, saved)
		}
		hasCompatible, showsCommand := false, false
		for _, attempt := range saved {
			compatibility := "compatible"
			if !attempt.Compatible {
				compatibility = "incompatible"
			}
			pattern := regexp.MustCompile(fmt.Sprintf(`(?i)\battempt\b[^\d\n]*%d\b.*\b%s\b|\b%s\b.*\battempt\b[^\d\n]*%d\b`, attempt.Number, compatibility, compatibility, attempt.Number))
			if !pattern.MatchString(plain) || !strings.Contains(plain, attempt.Reason) {
				t.Errorf("plain status omitted saved attempt %+v: %q", attempt, plain)
			}
			if attempt.Compatible {
				hasCompatible = true
				command := regexp.MustCompile(fmt.Sprintf(`\bfireweed recover ["']?%s["']? --attempt %d --reason (?:"[^"\n]+"|'[^'\n]+'|[^\s<>"']+)`, regexp.QuoteMeta(want.Slug), attempt.Number))
				showsCommand = showsCommand || command.MatchString(row.RecoverCommand) && command.MatchString(plain)
			}
		}
		if hasCompatible && !showsCommand {
			t.Errorf("status needs a recover command selecting a compatible attempt: row=%+v plain=%q", row, plain)
		}
		if !hasCompatible {
			why := "no compatible"
			if len(saved) == 0 {
				why = "no saved attempt"
			}
			if row.RecoverCommand != "" || !strings.Contains(strings.ToLower(row.RecoveryReason), why) ||
				!strings.Contains(strings.ToLower(plain), why) {
				t.Errorf("status should explain why recovery is unavailable: row=%+v plain=%q", row, plain)
			}
		}
		return
	}
	t.Errorf("status queue has no row for %q: %s", want.Slug, data["queue"])
}

func recoverCLISuccess(t *testing.T, status int, out, stderr, slug, run, phase string, attempt int, jsonMode bool) {
	t.Helper()
	if status != 0 || stderr != "" {
		t.Fatalf("recover: exit=%d stdout=%q stderr=%q", status, out, stderr)
	}
	verify := regexp.MustCompile(`\bfireweed verify\s+["']?` + regexp.QuoteMeta(slug) + `\b`)
	if !jsonMode {
		number := regexp.MustCompile(`(?i)\battempt\b[^\d\n]*` + strconv.Itoa(attempt) + `\b`)
		if !strings.Contains(out, slug) || !strings.Contains(out, run) || !strings.Contains(out, phase) || !number.MatchString(out) || !verify.MatchString(out) {
			t.Errorf("recover output %q must identify %s, run %s, phase %s, attempt %d and the verification command", out, slug, run, phase, attempt)
		}
		return
	}
	var data struct {
		Change, Run, Phase string
		Attempt            int
		NextAction         string `json:"next_action"`
	}
	env := decodeEnvelope(t, out)
	if err := json.Unmarshal(env["data"], &data); err != nil || data.Change != slug || data.Run != run ||
		data.Phase != phase || data.Attempt != attempt || !verify.MatchString(data.NextAction) {
		t.Errorf("recover data=%s: want %s, run %s, phase %s, attempt %d and the verification command: %v", env["data"], slug, run, phase, attempt, err)
	}
}

func recoverCLIDocument(t *testing.T, root, path string) contracts.Document {
	t.Helper()
	doc, err := contracts.ParseDocument(string(staleCLIText(t, root, path)))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func recoverCLIEditAudit(t *testing.T, root, verdict string) {
	t.Helper()
	doc := recoverCLIDocument(t, root, recoverNextPath)
	doc.Body = contracts.ReplaceSection(doc.Body, "Audit", "\n"+verdict+"\n\n")
	rendered, err := contracts.RenderDocument(doc)
	if err != nil {
		t.Fatal(err)
	}
	appPut(t, root, recoverNextPath, rendered)
}

func Test_APP_173_APP_174_RecoverExhaustedAuditThroughNormalPhases(t *testing.T) {
	bin := buildAppBinary(t)
	root, logs := nextCLIProject(t, bin, true, true)
	config := string(staleCLIText(t, root, "fireweed.yaml"))
	appPut(t, root, "fireweed.yaml", config+"attempts: 2\ntimeout: 30s\n")
	const clause = "Alpha MUST return the new value on subsequent calls."
	change := string(staleCLIText(t, root, recoverNextPath))
	appPut(t, root, recoverNextPath, strings.Replace(change, "Alpha MUST return the new value.\n", "Alpha MUST return the new value.\n"+clause+"\n", 1))
	const badFinding = `- ALP-002: "Incorrect quote." — missing an assertion for subsequent calls`
	appPut(t, logs, "auditor.sh", `#!/bin/sh
set -eu
printf 'audit\n' >> "$1/audits"
change=changes/0001-next.md
if grep -q '^## Audit$' "$change"; then
  sed 's/Initial incorrect quote[.]/Incorrect quote./' "$change" > "$1/second-audit"
  cat "$1/second-audit" > "$change"
else
  printf '\n## Audit\n%s\n' '`+strings.Replace(badFinding, "Incorrect quote.", "Initial incorrect quote.", 1)+`' >> "$change"
fi
`)
	cliCommit(t, root, "configure retry and add audited clause")
	base := cliGit(t, root, "rev-parse", "HEAD")
	cliGit(t, root, "checkout", "-b", "recovery")

	// Seed an earlier, real saved eval attempt for the same run. The later
	// audit block must advertise that attempt as incompatible with audit.
	started, _ := recoverCLIBlock(t, root, "next", "earlier eval interruption")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := workflow.Recover(ctx, workflow.RecoverRequest{Root: root, Change: "next", Attempt: 1, Reason: "Prepare the audit fixture."}); err != nil {
		t.Fatalf("seed recovery: %v", err)
	}
	status, out, stderr := runNextCLI(t, bin, root, "run", "--json")
	nextCLIDiagnostic(t, status, 1, out, stderr, true, "P09")
	if !strings.Contains(out, "refs/fireweed/attempts/next/2") {
		t.Fatalf("fixture run did not save the exhausted audit: %s", out)
	}
	if got := string(staleCLIText(t, logs, "audits")); got != "audit\naudit\n" {
		t.Fatalf("auditor invocations=%q; want exactly two attempts", got)
	}
	want := recoverCLIStatusEntry(t, root, "next")
	if want.Phase != "audit" || len(want.SavedAttempts) != 2 || want.SavedAttempts[0].Number != 1 ||
		want.SavedAttempts[0].Compatible || want.SavedAttempts[0].Reason == "" ||
		want.SavedAttempts[1].Number != 2 || !want.SavedAttempts[1].Compatible {
		t.Fatalf("expected blocked audit with incompatible attempt 1 and compatible attempt 2: %+v", want)
	}
	dir := appNestedDir(t, root)
	before := migrateCapture(t, root)
	recoverCLIStatus(t, bin, dir, want)
	status, out, stderr = runAppBinary(t, bin, dir, "start", "next", "--json")
	nextCLIDiagnostic(t, status, 1, out, stderr, true, "P01")
	// An already blocked queue may be skipped by unattended run. Confirm
	// that it leaves the block in place and invokes neither agent.
	workerCalls := string(staleCLIText(t, logs, "invocations"))
	runNextCLI(t, bin, dir, "run", "--json")
	if got := string(staleCLIText(t, logs, "audits")); got != "audit\naudit\n" ||
		string(staleCLIText(t, logs, "invocations")) != workerCalls {
		t.Error("unattended run invoked an agent for the blocked change")
	}
	if after := migrateCapture(t, root); !reflect.DeepEqual(after, before) {
		t.Fatal("status, start or unattended run changed the blocked repository")
	}

	status, out, stderr = runAppBinary(t, bin, dir, "recover", recoverNextPath, "--attempt", "2", "--reason", recoverReason, "--json")
	recoverCLISuccess(t, status, out, stderr, "next", started.Run, "audit", 2, true)
	held, err := workflow.Current(root, "next")
	if err != nil || held.ClaimOID == "" || held.Phase != "audit" || held.Run != started.Run {
		t.Fatalf("recovered audit is not held in the original run: run=%q phase=%q claim=%q err=%v", held.Run, held.Phase, held.ClaimOID, err)
	}
	doc := recoverCLIDocument(t, root, recoverNextPath)
	audit, _ := contracts.Section(doc.Body, "Audit")
	recovery, _ := contracts.Section(doc.Body, "Recovery")
	if !strings.Contains(audit, badFinding) || !strings.Contains(recovery, recoverReason) || doc.Frontmatter["blocked"] != nil {
		t.Errorf("recover did not restore the selected audit submission, clear the block and record the rationale: %+v", doc)
	}

	step := func(command, phase string) {
		t.Helper()
		status, out, stderr := runNextCLI(t, bin, dir, command, "next", "--json")
		if status != 0 || stderr != "" {
			t.Fatalf("%s: exit=%d stdout=%q stderr=%q", command, status, out, stderr)
		}
		cliResultPhase(t, out, phase)
	}
	recoverCLIEditAudit(t, root, strings.Replace(badFinding, "Incorrect quote.", clause, 1))
	step("verify", "audit")
	step("done", "evals")
	const evalFile = "packages/alpha/evals/next_test.go"
	appPut(t, root, evalFile, string(staleCLIText(t, root, evalFile))+`
func Test_ALP_002_SubsequentCalls(t *testing.T) {
	_ = alpha.Value()
	if got := alpha.Value(); got != "new" { t.Fatalf("second call = %q, want new", got) }
}
`)
	step("done", "audit")
	recoverCLIEditAudit(t, root, "No findings\nChecked IDs: ALP-002")
	step("done", "impl")
	appPut(t, root, "packages/alpha/internal/value.go", "package internal\nfunc Value() string { return \"new\" }\n")
	step("done", "applied")

	archive := recoverCLIDocument(t, root, "changes/archive/0001-next.md")
	if archive.Frontmatter["phase"] != "applied" || archive.Frontmatter["run"] != started.Run ||
		!strings.Contains(archive.Body, recoverReason) {
		t.Errorf("application lost phase, run or recovery rationale: %+v", archive)
	}
	status, out, stderr = runAppBinary(t, bin, dir, "check-commits", base+"..HEAD", "--json")
	if status != 0 || stderr != "" {
		t.Fatalf("check-commits: exit=%d stdout=%q stderr=%q", status, out, stderr)
	}
	commits, squashed := checkCommitsJSON(t, out)
	if !reflect.DeepEqual(commits, strings.Fields(cliGit(t, root, "rev-list", "--reverse", base+"..HEAD"))) || len(squashed) != 0 {
		t.Errorf("check-commits output did not cover the recovered lifecycle: commits=%v squashed=%v", commits, squashed)
	}
}

func recoverCLIManualBlock(t *testing.T) (string, workflow.State, workflow.BlockResult) {
	t.Helper()
	root := lifecycleCLIProject(t, "fixture-start-does-not-run-hooks", false)
	cliGit(t, root, "config", "user.name", "Recovery Fixture")
	cliGit(t, root, "config", "user.email", "recovery-fixture@example.invalid")
	started, blocked := recoverCLIBlock(t, root, "manual", "interrupted eval work")
	return root, started, blocked
}

func Test_APP_173_StatusExplainsUnavailableRecovery(t *testing.T) {
	bin := buildAppBinary(t)
	root, _, blocked := recoverCLIManualBlock(t)
	const path = "changes/0001-manual.md"
	change := string(staleCLIText(t, root, path))
	appPut(t, root, path, strings.Replace(change, "Alpha MUST return the additional value.", "Alpha MUST return the revised value.", 1))
	cliCommit(t, root, "approve an updated obligation")
	dir := appNestedDir(t, root)
	incompatible := recoverCLIStatusEntry(t, root, "manual")
	if len(incompatible.SavedAttempts) != 1 || incompatible.SavedAttempts[0].Compatible || incompatible.SavedAttempts[0].Reason == "" {
		t.Fatalf("expected one incompatible saved attempt: %+v", incompatible)
	}
	recoverCLIStatus(t, bin, dir, incompatible)
	cliGit(t, root, "update-ref", "-d", blocked.AttemptRef, blocked.AttemptOID)
	missing := recoverCLIStatusEntry(t, root, "manual")
	if len(missing.SavedAttempts) != 0 {
		t.Fatalf("expected no saved attempts: %+v", missing)
	}
	recoverCLIStatus(t, bin, dir, missing)
}

func Test_APP_174_RecoverPlainRestoresWorkerEdit(t *testing.T) {
	root, started, _ := recoverCLIManualBlock(t)
	status, out, stderr := runSavedAttemptApp(t, appNestedDir(t, root), "recover", "0001-manual.md", "--attempt", "1", "--reason", recoverReason)
	recoverCLISuccess(t, status, out, stderr, "manual", started.Run, "evals", 1, false)
	if got := string(staleCLIText(t, root, "packages/alpha/evals/saved.txt")); got != "work from the initial eval attempt\n" {
		t.Errorf("restored eval work=%q", got)
	}
}

func assertRecoverCLIRefusal(t *testing.T, root string, args []string, want int, code, subject string) string {
	t.Helper()
	before := migrateCapture(t, root)
	status, out, stderr := runSavedAttemptApp(t, appNestedDir(t, root), args...)
	jsonMode := args[len(args)-1] == "--json"
	if status != want {
		t.Errorf("%v: exit=%d stdout=%q stderr=%q; want %d", args, status, out, stderr, want)
	}
	message := stderr
	if jsonMode {
		if stderr != "" {
			t.Errorf("JSON failure stderr=%q; want empty", stderr)
		}
		message = assertFailedJSON(t, out, code)
	} else if out != "" || !strings.HasPrefix(stderr, code+":") {
		t.Errorf("plain failure: stdout=%q stderr=%q; want %s on stderr", out, stderr, code)
	}
	if !corrective(message) || !strings.Contains(message, subject) {
		t.Errorf("diagnostic %q lacks %q or corrective guidance", message, subject)
	}
	if after := migrateCapture(t, root); !reflect.DeepEqual(after, before) {
		t.Errorf("%v changed files, index, HEAD or refs on refusal", args)
	}
	return message
}

func Test_APP_175_RecoverRejectsInvalidUsageBeforeMutation(t *testing.T) {
	root, _, _ := recoverCLIManualBlock(t)
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"missing-selector", []string{"--attempt", "1", "--reason", recoverReason}},
		{"missing-attempt", []string{"manual", "--reason", recoverReason}},
		{"missing-reason", []string{"manual", "--attempt", "1"}},
		{"missing-attempt-value", []string{"manual", "--reason", recoverReason, "--attempt"}},
		{"missing-reason-value", []string{"manual", "--attempt", "1", "--reason"}},
		{"repeated-attempt", []string{"manual", "--attempt", "1", "--reason", recoverReason, "--attempt", "2"}},
		{"repeated-reason", []string{"manual", "--attempt", "1", "--reason", recoverReason, "--reason", "duplicate"}},
		{"noninteger", []string{"manual", "--attempt", "one", "--reason", recoverReason}},
		{"zero", []string{"manual", "--attempt", "0", "--reason", recoverReason}},
		{"negative", []string{"manual", "--attempt", "-1", "--reason", recoverReason}},
		{"blank-reason", []string{"manual", "--attempt", "1", "--reason", " \t\n "}},
		{"unknown-option", []string{"manual", "--attempt", "1", "--reason", recoverReason, "--bogus"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := append([]string{"recover"}, tc.args...)
			message := assertRecoverCLIRefusal(t, root, append(args, "--json"), 2, "U01", "recover")
			if !strings.Contains(message, "--attempt") || !strings.Contains(message, "--reason") {
				t.Errorf("usage diagnostic must show both required options: %q", message)
			}
		})
	}
}

func Test_APP_175_RecoverLookupConfigurationAndLifecycleRefusals(t *testing.T) {
	root, started, _ := recoverCLIManualBlock(t)
	args := func(selector, attempt string) []string {
		return []string{"recover", selector, "--attempt", attempt, "--reason", recoverReason, "--json"}
	}
	assertRecoverCLIRefusal(t, root, args("missing", "1"), 2, "U02", "missing")
	assertRecoverCLIRefusal(t, root, args("manual", "9"), 1, "P01", "refs/fireweed/attempts/manual/9")

	appPut(t, root, "local-draft.txt", "keep the operator's work\n")
	assertRecoverCLIRefusal(t, root, args("manual", "1"), 1, "P01", "clean")
	if err := os.Remove(filepath.Join(root, "local-draft.txt")); err != nil {
		t.Fatal(err)
	}

	linked := filepath.Join(t.TempDir(), "claim-owner")
	cliGit(t, root, "worktree", "add", "-b", "claim-owner", linked, started.PhaseBase)
	owner, err := workflow.Start(linked, "manual")
	if err != nil || owner.ClaimOID == "" {
		t.Fatalf("foreign claimant: claim=%q err=%v", owner.ClaimOID, err)
	}
	plain := args("manual", "1")
	assertRecoverCLIRefusal(t, root, plain[:len(plain)-1], 1, "P02", "manual")
	if current, err := workflow.Current(linked, "manual"); err != nil || current.ClaimOID != owner.ClaimOID {
		t.Errorf("recover disturbed foreign claim: claim=%q err=%v", current.ClaimOID, err)
	}

	config := string(staleCLIText(t, root, "fireweed.yaml"))
	for _, bad := range []string{"modules: [broken\n", incompatibleConfig(config)} {
		appPut(t, root, "fireweed.yaml", bad)
		assertRecoverCLIRefusal(t, root, args("manual", "1"), 2, "C01", "fireweed.yaml")
	}
}
