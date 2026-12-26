package evals_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lurkshark/fireweed/packages/checks"
	"github.com/lurkshark/fireweed/packages/contracts"
	"github.com/lurkshark/fireweed/packages/runner"
	"github.com/lurkshark/fireweed/packages/workflow"
)

const (
	reviewSlug    = "rate-calculation"
	reviewChange  = "changes/0001-rate-calculation.md"
	reviewArchive = "changes/archive/0001-rate-calculation.md"
	reviewEval    = "packages/alpha/evals/rate.txt"
	reviewValue   = "packages/alpha/internal/rate.txt"
	reviewSaved   = "packages/alpha/internal/rounding.txt"
	reviewID      = "ALP-002"
	reviewClause  = "Alpha MUST return the new rate."
	reviewWork    = "saved rounding work"
	evalRationale = "The assertion expects the obsolete rate."
	implRationale = "The frozen assertion follows the approved rate."
	specRationale = "The rate requirement conflicts with the rounding obligation."
)

type reviewCLI struct {
	bin, root, dir, logs, base, run string
	evidence                        workflow.Challenge
}

func reviewCLIProject(t *testing.T, bin, reviewer string, falseChallenge bool) reviewCLI {
	t.Helper()
	root, logs := t.TempDir(), t.TempDir()
	root, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	bin, err = filepath.EvalSymlinks(bin)
	if err != nil {
		t.Fatal(err)
	}
	appPut(t, root, "fireweed.yaml", appFixtureConfig+fmt.Sprintf(`hooks:
  eval: [sh, %q, %q, "{module}", "{report}"]
  boundaries: [sh, %q, %q]
agent:
  commands:
    worker: [sh, %q, %q, "{prompt_file}"]
    auditor: [sh, %q, %q, "{prompt_file}"]
    reviewer: [sh, %q, %q]
  stdin: [reviewer]
  default: worker
audit:
  enabled: true
  agent: auditor
  max_rounds: 2
challenge:
  reviewer: %s
verify_dependents: direct
limit_patterns: [RATE LIMIT]
limit_wait: 5ms
limit_budget: 5ms
attempts: 2
timeout: 5s
`, filepath.Join(logs, "eval.sh"), logs, filepath.Join(logs, "boundaries.sh"), logs,
		filepath.Join(logs, "worker.sh"), logs, filepath.Join(logs, "auditor.sh"), logs,
		filepath.Join(logs, "reviewer.sh"), logs, reviewer))
	appPut(t, root, ".gitignore", ".fireweed/runs/\n")
	appPut(t, root, "packages/alpha/SPEC.md", "---\nname: alpha\nid_prefix: ALP\n---\n\n## Specs\n\n### ALP-001\nAlpha MUST expose a nonempty rate.\n")
	appPut(t, root, "packages/beta/SPEC.md", "---\nname: beta\nid_prefix: BET\ndepends_on: [alpha]\n---\n\n## Specs\n\n### BET-001\nBeta MUST be able to read Alpha's rate.\n")
	appPut(t, root, "packages/alpha/api.go", "package alpha\n")
	appPut(t, root, "packages/alpha/api.sh", "cat packages/alpha/internal/rate.txt\n")
	appPut(t, root, reviewValue, "old\n")
	authoringChange(t, root, filepath.Base(reviewChange), "Users need the revised rate.\n", "### new:rate\n"+reviewClause+"\n", "")
	expected, observed := "obsolete", "new"
	if falseChallenge {
		expected, observed = "new", "wrong"
	}
	appPut(t, logs, "frozen", expected+"\n")
	appPut(t, logs, "proposal", observed+"\n")
	data, err := json.Marshal(workflow.Challenge{
		ID: reviewID, Path: reviewEval, Assertion: "Rate must equal the fixture expectation",
		Expected: expected, Observed: observed, Reproduction: "Read the public rate and compare it to the frozen expectation.",
	})
	if err != nil {
		t.Fatal(err)
	}
	appPut(t, logs, "challenge", "\n## Notes\n\n```fireweed-challenge\n"+string(data)+"\n```\n")
	appPut(t, logs, "worker.sh", reviewWorkerScript)
	appPut(t, logs, "auditor.sh", reviewAuditorScript)
	appPut(t, logs, "reviewer.sh", reviewReviewerScript)
	appPut(t, logs, "eval.sh", reviewEvalScript)
	appPut(t, logs, "boundaries.sh", `set -eu
printf 'boundaries|%s\n' "$FIREWEED_BIN" >> "$1/checks"
"$FIREWEED_BIN" modules --json >/dev/null
`)
	cliGit(t, root, "init", "-q", "-b", "main")
	cliGit(t, root, "config", "user.name", "Challenge Fixture")
	cliGit(t, root, "config", "user.email", "challenge-fixture@example.invalid")
	cliCommit(t, root, "approve the rate change and fixture")
	base := cliGit(t, root, "rev-parse", "HEAD")
	cliGit(t, root, "checkout", "-qb", "rate-feature")
	return reviewCLI{bin: bin, root: root, dir: filepath.Join(root, "packages", "alpha"), logs: logs, base: base}
}

const reviewWorkerScript = `set -eu
change=changes/0001-rate-calculation.md
eval=packages/alpha/evals/rate.txt
value=packages/alpha/internal/rate.txt
saved=packages/alpha/internal/rounding.txt
phase=$(sed -n 's/^phase: //p' "$change")
if [ "$phase" = evals ] && grep -q '^eval_correction:' "$change"; then phase=correction; fi
count=0
if [ -f "$1/$phase.count" ]; then count=$(cat "$1/$phase.count"); fi
count=$((count + 1))
printf '%s\n' "$count" > "$1/$phase.count"
printf 'worker-%s\n' "$phase" >> "$1/agents"
case "$phase/$count" in
  evals/1) mkdir -p "$(dirname "$eval")"; cp "$1/frozen" "$eval" ;;
  correction/*)
    cp "$2" "$1/correction-prompt"
    test "$(cat "$value")" = old && test ! -e "$saved" || exit 15
    case "$count" in
      1) if [ -f "$1/mixed" ]; then printf 'old\n' > "$eval"; exit 0; fi ;;
      2|3) if [ -f "$1/mixed" ]; then printf 'RATE LIMIT\n' >&2; exit 9; fi ;;
    esac
    printf 'new\n' > "$eval"
    ;;
  impl/1)
    cp "$1/proposal" "$value"
    printf 'saved rounding work\n' > "$saved"
    cat "$1/challenge" >> "$change"
    ;;
  impl/*)
    test "$(cat "$saved")" = 'saved rounding work' || exit 16
    test "$(cat "$eval")" = new || exit 17
    if [ -f "$1/mixed" ]; then
      test "$(cat "$value")" = new || exit 18
      if [ "$count" -le 3 ]; then printf 'RATE LIMIT\n' >&2; exit 9; fi
    else
      printf 'new\n' > "$value"
    fi
    ;;
  *) exit 19 ;;
esac
`

const reviewAuditorScript = `set -eu
change=changes/0001-rate-calculation.md
step=initial
if grep -q '^eval_correction:' "$change"; then step=correction; fi
printf 'auditor-%s\n' "$step" >> "$1/agents"
printf '%s|%s\n' "$(pwd -P)" "$FIREWEED_BIN" > "$1/audit-$step"
cp "$2" "$1/audit-$step.prompt"
cp packages/alpha/evals/rate.txt "$1/audit-$step.eval"
test ! -e packages/alpha/internal/rate.txt
awk '
  function pass() { print "No findings"; print "Checked IDs: ALP-002" }
  /^## Audit$/ { print; pass(); print ""; found=1; replacing=1; next }
  /^## / { replacing=0 }
  !replacing { print }
  END { if (!found) { print ""; print "## Audit"; pass() } }
' "$change" > "$1/audit-submission"
cp "$1/audit-submission" "$change"
`

const reviewReviewerScript = `set -eu
printf 'reviewer\n' >> "$1/agents"
printf '%s|%s\n' "$(pwd -P)" "$FIREWEED_BIN" >> "$1/reviews"
cat > "$1/review.prompt"
cp packages/alpha/evals/rate.txt "$1/reviewer.eval"
cp packages/alpha/SPEC.md "$1/reviewer.spec"
printf 'reviewer scratch edit\n' > packages/alpha/evals/rate.txt
cat "$1/reply"
if [ -f "$1/interrupt-review" ]; then kill -TERM "$$"; fi
`

const reviewEvalScript = `set -eu
actual=$(sh packages/alpha/api.sh)
if [ "$2" = beta ]; then
  test -n "$actual"
  printf 'beta|%s|%s\n' "$actual" "$FIREWEED_BIN" >> "$1/checks"
  printf '<testsuite><testcase name="BET-001_ReadRate"/></testsuite>' > "$3"
  exit 0
fi
test "$2" = alpha
expected=$(cat packages/alpha/evals/rate.txt)
printf 'alpha|%s|%s|%s\n' "$actual" "$expected" "$FIREWEED_BIN" >> "$1/checks"
printf '<testsuite><testcase name="ALP-001_Nonempty"/>' > "$3"
if [ "$actual" = "$expected" ]; then
  printf '<testcase name="ALP-002_ApprovedRate"/></testsuite>' >> "$3"
else
  printf '<testcase name="ALP-002_ApprovedRate"><failure message="expected %s, got %s"/></testcase></testsuite>' "$expected" "$actual" >> "$3"
  exit 1
fi
`

func (f reviewCLI) call(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	return runNextCLI(t, f.bin, f.dir, args...)
}

func (f *reviewCLI) block(t *testing.T) {
	t.Helper()
	status, out, stderr := f.call(t, "next", "--json")
	nextCLIDiagnostic(t, status, 1, out, stderr, true, "P06")
	evidence, err := workflow.SavedChallenge(f.root, reviewSlug)
	if err != nil || evidence.ID != reviewID || evidence.Path != reviewEval || evidence.AttemptRef == "" || evidence.AttemptOID == "" {
		t.Fatalf("next did not save the implementation challenge: %+v, %v", evidence, err)
	}
	f.evidence = evidence
	f.run, _ = recoverCLIDocument(t, f.root, reviewChange).Frontmatter["run"].(string)
	if f.run == "" || !strings.Contains(out, evidence.AttemptRef) {
		t.Fatalf("block lost the run or saved attempt: %s", out)
	}
	f.assertSaved(t)
	if got := readInitFile(t, f.root, reviewValue); got != "old\n" {
		t.Errorf("blocked checkout rate=%q; want original rate", got)
	}
	newModuleAbsent(t, f.root, reviewSaved)
	f.assertClean(t)
}

func (f reviewCLI) assertSaved(t *testing.T) {
	t.Helper()
	if got := cliGit(t, f.root, "rev-parse", f.evidence.AttemptRef); got != f.evidence.AttemptOID {
		t.Fatalf("saved ref moved to %s from %s", got, f.evidence.AttemptOID)
	}
	if got := cliGit(t, f.root, "show", f.evidence.AttemptRef+":"+reviewSaved); got != reviewWork {
		t.Errorf("saved attempt lost implementation work: %q", got)
	}
	if got := cliGit(t, f.root, "show", f.evidence.AttemptRef+":"+reviewValue); got != strings.TrimSpace(readInitFile(t, f.logs, "proposal")) {
		t.Errorf("saved attempt lost proposed rate: %q", got)
	}
}

func (f reviewCLI) assertClean(t *testing.T) {
	t.Helper()
	if got := cliGit(t, f.root, "--no-optional-locks", "status", "--porcelain", "-uall"); got != "" {
		t.Errorf("expected clean checkout, got %s", got)
	}
	if got := cliGit(t, f.root, "for-each-ref", "--format=%(refname)", "refs/fireweed/claims"); got != "" {
		t.Errorf("unexpected claims: %s", got)
	}
}

func (f reviewCLI) reply(t *testing.T, verdict, rationale string) {
	t.Helper()
	data, err := json.Marshal(map[string]string{
		"attempt_oid": f.evidence.AttemptOID, "id": reviewID, "disposition": verdict, "rationale": rationale,
	})
	if err != nil {
		t.Fatal(err)
	}
	appPut(t, f.logs, "reply", string(data)+"\n")
}

func (f reviewCLI) resolve(t *testing.T, verdict, rationale string, jsonMode bool) {
	t.Helper()
	f.reply(t, verdict, rationale)
	args := []string{"review-challenge", reviewChange}
	if jsonMode {
		args = append(args, "--json")
	}
	status, out, stderr := f.call(t, args...)
	if status != 0 || stderr != "" {
		t.Fatalf("review %s: exit=%d stdout=%q stderr=%q", verdict, status, out, stderr)
	}
	if jsonMode {
		fields := cliJSONResult(t, out)
		statusEqualField(t, fields, "change", reviewSlug)
		statusEqualField(t, fields, "attempt", 1)
		statusEqualField(t, fields, "disposition", verdict)
		statusEqualField(t, fields, "rationale", rationale)
		var action string
		if err := json.Unmarshal(fields["next_action"], &action); err != nil || !strings.Contains(action, "fireweed next") {
			t.Errorf("eval verdict should direct the operator to next: %q (%v)", action, err)
		}
	} else {
		for _, token := range []string{reviewSlug, verdict, rationale} {
			if !strings.Contains(out, token) {
				t.Errorf("review output lacks %q: %q", token, out)
			}
		}
		if !regexp.MustCompile(`(?i)\battempt\b[^\d\n]*1\b`).MatchString(out) ||
			!regexp.MustCompile(`(?i)\bfireweed (verify|next)\b`).MatchString(out) {
			t.Errorf("review output lacks attempt 1 or the next command: %q", out)
		}
	}
	f.assertSaved(t)
	if got := readInitFile(t, f.root, reviewEval); got != readInitFile(t, f.logs, "frozen") {
		t.Errorf("review changed frozen eval to %q", got)
	}
}

func (f reviewCLI) failure(t *testing.T, want int, code string, args ...string) string {
	t.Helper()
	status, out, stderr := f.call(t, args...)
	jsonMode := slices.Contains(args, "--json")
	nextCLIDiagnostic(t, status, want, out, stderr, jsonMode, code)
	if jsonMode {
		return string(decodeEnvelope(t, out)["diagnostics"])
	}
	return stderr
}

func (f reviewCLI) pendingStatus(t *testing.T, field, label, command string) {
	t.Helper()
	before := migrateCapture(t, f.root)
	status, plain, stderr := f.call(t, "status")
	if status != 0 || !strings.Contains(plain, reviewSlug) ||
		!strings.Contains(strings.ToLower(plain), label) || !strings.Contains(plain, command) ||
		strings.Contains(plain, "fireweed recover "+reviewSlug+" ") {
		t.Errorf("plain status should report %s and %q distinctly: exit=%d stdout=%q stderr=%q", label, command, status, plain, stderr)
	}
	status, out, stderr := f.call(t, "status", "--json")
	if status != 0 || stderr != "" {
		t.Fatalf("JSON status: exit=%d stdout=%q stderr=%q", status, out, stderr)
	}
	data, _ := statusData(t, out)
	var queue []map[string]json.RawMessage
	if err := json.Unmarshal(data["queue"], &queue); err != nil || len(queue) != 1 {
		t.Fatalf("expected one status row, got %s: %v", data["queue"], err)
	}
	row := queue[0]
	statusEqualField(t, row, "slug", reviewSlug)
	present := func(key string) bool {
		return len(row[key]) > 0 && !slices.Contains([]string{`null`, `false`, `""`}, string(row[key]))
	}
	other := "pending_challenge"
	if field == other {
		other = "pending_replay"
	}
	if !present(field) || present(other) || present("recover_command") {
		t.Errorf("status must distinguish %s from %s and ordinary recovery: %s", field, other, data["queue"])
	}
	if !strings.Contains(string(data["queue"]), command) {
		t.Errorf("status row lacks the supported command %q: %s", command, data["queue"])
	}
	if after := migrateCapture(t, f.root); !reflect.DeepEqual(after, before) {
		t.Error("status changed the pending work, index, HEAD or refs")
	}
}

func (f reviewCLI) report(t *testing.T, path, id, result, detail string) {
	t.Helper()
	var report checks.Report
	if err := json.Unmarshal(staleCLIText(t, f.root, ".fireweed/runs/"+f.run+"/"+path), &report); err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(report.Cases, func(c checks.Case) bool {
		return slices.Contains(c.IDs, id) && c.Result == result && strings.Contains(c.Failure, detail)
	}) {
		t.Errorf("%s lacks %s %s with detail %q: %+v", path, id, result, detail, report.Cases)
	}
}

func (f reviewCLI) applied(t *testing.T) {
	t.Helper()
	status, out, stderr := f.call(t, "next", "--json")
	if status != 0 || stderr != "" {
		t.Fatalf("next should apply the corrected change: exit=%d stdout=%q stderr=%q", status, out, stderr)
	}
	result := cliJSONResult(t, out)
	statusEqualField(t, result, "change", reviewSlug)
	statusEqualField(t, result, "run", f.run)
	statusEqualField(t, result, "phase", "applied")
	doc := recoverCLIDocument(t, f.root, reviewArchive)
	if doc.Frontmatter["phase"] != "applied" || doc.Frontmatter["run"] != f.run ||
		!strings.Contains(readInitFile(t, f.root, "packages/alpha/SPEC.md"), reviewClause) {
		t.Error("verified application did not archive the original run and apply the approved spec")
	}
	for _, key := range []string{"pending_challenge", "pending_replay", "eval_correction", "already_satisfied"} {
		if _, found := doc.Frontmatter[key]; found {
			t.Errorf("applied change retains unexpected %s", key)
		}
	}
	newModuleAbsent(t, f.root, reviewChange)
	if got := readInitFile(t, f.root, reviewSaved); got != reviewWork+"\n" {
		t.Errorf("application lost saved implementation addition: %q", got)
	}
	f.assertSaved(t)
	f.assertClean(t)
	f.report(t, "impl/alpha.json", "ALP-001", "pass", "")
	f.report(t, "impl/alpha.json", reviewID, "pass", "")
	f.report(t, "impl/beta.json", "BET-001", "pass", "")
	checksLog := readInitFile(t, f.logs, "checks")
	for _, check := range []string{"alpha|new|new|", "beta|new|", "boundaries|"} {
		if !strings.Contains(checksLog, check+f.bin+"\n") {
			t.Errorf("full verification lacks %q with the invoking binary: %s", check, checksLog)
		}
	}

	status, out, stderr = f.call(t, "check-commits", f.base+"..HEAD", "--json")
	if status != 0 || stderr != "" {
		t.Fatalf("check-commits across the lifecycle: exit=%d stdout=%q stderr=%q", status, out, stderr)
	}
	commits, _ := checkCommitsJSON(t, out)
	want := strings.Fields(cliGit(t, f.root, "rev-list", "--reverse", f.base+"..HEAD"))
	if len(want) == 0 || !slices.Equal(commits, want) {
		t.Errorf("check-commits returned %v, want full phase history %v", commits, want)
	}
}

func Test_APP_179_APP_180_APP_181_ChallengeCLI(t *testing.T) {
	bin := buildAppBinary(t)
	t.Run("usage-lookup-and-config", func(t *testing.T) {
		f := reviewCLIProject(t, bin, "reviewer", false)
		for _, args := range [][]string{
			{"review-challenge", "--json"},
			{"review-challenge", reviewSlug, "eval", "--json"},
			{"review-challenge", reviewSlug, "--verdict", "eval", "--json"},
		} {
			f.failure(t, 2, "U01", args...)
		}
		f.failure(t, 2, "U02", "review-challenge", "unknown-dispute", "--json")
		f.failure(t, 1, "P01", "review-challenge", reviewSlug, "--json")
		appPut(t, f.root, "fireweed.yaml", "modules: [broken\n")
		f.failure(t, 2, "C01", "review-challenge", reviewSlug, "--json")
		newModuleAbsent(t, f.logs, "agents")
	})

	t.Run("mixed-rate-eval-verdict", func(t *testing.T) {
		f := reviewCLIProject(t, bin, "reviewer", false)
		f.block(t)
		f.pendingStatus(t, "pending_challenge", "challenge review", "fireweed review-challenge "+reviewSlug)
		f.report(t, "evals/alpha.json", reviewID, "fail", "expected obsolete, got old")
		f.reply(t, "eval", evalRationale)
		before := migrateCapture(t, f.root)
		f.failure(t, 2, "U01", "review-challenge", reviewSlug, "--disposition", "eval", "--json")
		if !reflect.DeepEqual(migrateCapture(t, f.root), before) {
			t.Error("a caller-supplied verdict changed the pending challenge")
		}
		newModuleAbsent(t, f.logs, "reviews")
		appPut(t, f.logs, "interrupt-review", "yes\n")
		head := cliGit(t, f.root, "rev-parse", "HEAD")
		frozen := staleCLIText(t, f.root, reviewEval)
		if diag := f.failure(t, 1, "P01", "review-challenge", reviewSlug, "--json"); !strings.Contains(diag, f.evidence.AttemptRef) {
			t.Errorf("interrupted review diagnostics lost the saved ref: %s", diag)
		}
		if got := cliGit(t, f.root, "rev-parse", "HEAD"); got != head || !bytes.Equal(frozen, staleCLIText(t, f.root, reviewEval)) {
			t.Error("the interrupted reviewer changed HEAD or frozen evals")
		}
		f.assertSaved(t)
		f.assertClean(t)
		f.pendingStatus(t, "pending_challenge", "challenge review", "fireweed review-challenge "+reviewSlug)
		if err := os.Remove(filepath.Join(f.logs, "interrupt-review")); err != nil {
			t.Fatal(err)
		}
		f.resolve(t, "eval", evalRationale, true)
		reviews := strings.Split(strings.TrimSpace(readInitFile(t, f.logs, "reviews")), "\n")
		if len(reviews) != 2 || reviews[0] == reviews[1] {
			t.Errorf("review retry should run in a fresh workspace: %v", reviews)
		}
		for _, review := range reviews {
			dir, executable, _ := strings.Cut(review, "|")
			if dir == f.root || executable != f.bin {
				t.Errorf("review used workspace %q and FIREWEED_BIN %q", dir, executable)
			}
		}
		if readInitFile(t, f.logs, "reviewer.eval") != string(frozen) ||
			!strings.Contains(readInitFile(t, f.logs, "reviewer.spec"), reviewClause) {
			t.Error("configured reviewer did not receive the frozen eval and projected spec")
		}
		if got := readInitFile(t, f.root, reviewValue); got != "old\n" {
			t.Errorf("eval review did not reopen on the original implementation: %q", got)
		}
		newModuleAbsent(t, f.root, reviewSaved)
		const unrelatedEval = "packages/alpha/evals/outside-reviewed-file.txt"
		appPut(t, f.root, unrelatedEval, "changes outside the reviewed eval file\n")
		status, out, stderr := f.call(t, "verify", reviewSlug, "--json")
		if status != 1 || stderr != "" {
			t.Errorf("out-of-scope eval verify: exit=%d stdout=%q stderr=%q", status, out, stderr)
		}
		if message := assertFailedJSON(t, out, "Z01"); !strings.Contains(message, unrelatedEval) {
			t.Errorf("scoped correction diagnostic omits the disallowed eval: %s", message)
		}
		if err := os.Remove(filepath.Join(f.root, unrelatedEval)); err != nil {
			t.Fatal(err)
		}

		appPut(t, f.logs, "mixed", "yes\n")
		status, out, stderr = f.call(t, "next", "--json")
		if status != 3 || stderr != "" {
			t.Fatalf("correction usage stop: exit=%d stdout=%q stderr=%q", status, out, stderr)
		}
		result, _ := cliStopEnvelope(t, out, "5ms", "5ms", "5ms")
		statusEqualField(t, result, "phase", "evals")
		statusEqualField(t, result, "run", f.run)
		var outcomes []map[string]json.RawMessage
		if err := json.Unmarshal(result["outcomes"], &outcomes); err != nil || len(outcomes) != 3 {
			t.Fatalf("want one verification retry and two usage outcomes: %s, %v", result["outcomes"], err)
		}
		for i, want := range []struct {
			kind, action string
			attempt      int
		}{
			{"verification_failure", "retry", 1}, {"usage_limit", "wait", 2}, {"usage_limit", "stop", 2},
		} {
			statusEqualField(t, outcomes[i], "kind", want.kind)
			statusEqualField(t, outcomes[i], "action", want.action)
			statusEqualField(t, outcomes[i], "attempt", want.attempt)
		}
		newModuleAbsent(t, f.logs, "audit-correction")
		f.assertSaved(t)

		status, out, stderr = f.call(t, "next", "--json")
		if status != 3 || stderr != "" {
			t.Fatalf("resumed correction should reach replayed implementation before its usage stop: exit=%d stdout=%q stderr=%q", status, out, stderr)
		}
		result, _ = cliStopEnvelope(t, out, "5ms", "5ms", "5ms")
		statusEqualField(t, result, "phase", "impl")
		statusEqualField(t, result, "run", f.run)
		if got := readInitFile(t, f.root, reviewSaved); got != reviewWork+"\n" {
			t.Errorf("replay did not restore saved work before launch: %q", got)
		}
		if got := readInitFile(t, f.root, reviewEval); got != "new\n" {
			t.Errorf("replay overwrote the corrected assertion: %q", got)
		}
		prompt := readInitFile(t, f.logs, "correction-prompt")
		for _, token := range []string{reviewID, reviewEval, evalRationale} {
			if !strings.Contains(prompt, token) {
				t.Errorf("correction prompt lacks reviewed scope or rationale %q", token)
			}
		}
		initialAudit := readInitFile(t, f.logs, "audit-initial")
		correctionAudit := readInitFile(t, f.logs, "audit-correction")
		auditDir, auditBin, _ := strings.Cut(strings.TrimSpace(correctionAudit), "|")
		auditPrompt := readInitFile(t, f.logs, "audit-correction.prompt")
		if correctionAudit == initialAudit || auditDir == f.root || auditBin != f.bin ||
			readInitFile(t, f.logs, "audit-correction.eval") != "new\n" ||
			!strings.Contains(auditPrompt, "IDs open for reconsideration: "+reviewID) {
			t.Errorf("correction did not get a fresh scoped audit with corrected evals: %q", correctionAudit)
		}
		evidenceDir := "evals/challenge-" + f.evidence.AttemptOID + "/"
		f.report(t, evidenceDir+"original/alpha.json", reviewID, "fail", "expected obsolete, got old")
		f.report(t, evidenceDir+"round-1/alpha.json", reviewID, "fail", "expected new, got old")
		f.report(t, "evals/alpha.json", "ALP-001", "pass", "")
		f.assertSaved(t)
		f.applied(t)
		archive := recoverCLIDocument(t, f.root, reviewArchive)
		if archive.Frontmatter["audit_rounds"] != 1 || !strings.Contains(archive.Body, evalRationale) ||
			!strings.Contains(archive.Body, f.evidence.AttemptOID) {
			t.Error("archive lost the scoped review or its audit return")
		}
		want := "worker-evals\nauditor-initial\nworker-impl\nreviewer\nreviewer\n" +
			"worker-correction\nworker-correction\nworker-correction\nworker-correction\nauditor-correction\n" +
			"worker-impl\nworker-impl\nworker-impl\n"
		if got := readInitFile(t, f.logs, "agents"); got != want {
			t.Errorf("unexpected agent sequence:\n%s\nwant:\n%s", got, want)
		}
	})

	t.Run("false-challenge", func(t *testing.T) {
		f := reviewCLIProject(t, bin, "reviewer", true)
		f.block(t)
		frozen := staleCLIText(t, f.root, reviewEval)
		f.resolve(t, "implementation", implRationale, false)
		if got := readInitFile(t, f.root, reviewValue); got != "wrong\n" {
			t.Errorf("implementation verdict did not restore the disputed implementation: %q", got)
		}
		f.failure(t, 1, "E01", "verify", reviewSlug, "--json")
		f.applied(t)
		if !bytes.Equal(frozen, staleCLIText(t, f.root, reviewEval)) {
			t.Error("implementation correction modified the frozen test")
		}
		if got := readInitFile(t, f.logs, "agents"); got != "worker-evals\nauditor-initial\nworker-impl\nreviewer\nworker-impl\n" {
			t.Errorf("implementation verdict should return directly to the implementation worker: %q", got)
		}
	})

	t.Run("unresolved-spec-conflict", func(t *testing.T) {
		f := reviewCLIProject(t, bin, "reviewer", false)
		f.block(t)
		f.reply(t, "spec", specRationale)
		diag := f.failure(t, 1, "P06", "review-challenge", reviewSlug, "--json")
		for _, detail := range []string{reviewSlug, f.evidence.AttemptRef, specRationale} {
			if !strings.Contains(diag, detail) {
				t.Errorf("spec block diagnostic omits %q: %s", detail, diag)
			}
		}
		doc := recoverCLIDocument(t, f.root, reviewChange)
		questions, _ := contracts.Section(doc.Body, "Questions")
		if doc.Frontmatter["blocked"] == nil || !strings.Contains(questions, specRationale) {
			t.Errorf("review should leave a spec conflict blocked with the rationale in Questions: %q", questions)
		}
		calls := readInitFile(t, f.logs, "agents")
		f.call(t, "next")
		if got := readInitFile(t, f.logs, "agents"); got != calls {
			t.Errorf("unresolved spec conflict invoked agents: %q", got)
		}
		newModuleAbsent(t, f.root, reviewArchive)
		f.assertSaved(t)
		f.assertClean(t)
	})

	t.Run("attempted-self-approval", func(t *testing.T) {
		f := reviewCLIProject(t, bin, "worker", false)
		f.block(t)
		f.reply(t, "eval", evalRationale)
		before := migrateCapture(t, f.root)
		calls := readInitFile(t, f.logs, "agents")
		if diag := f.failure(t, 2, "C01", "review-challenge", reviewSlug, "--json"); !strings.Contains(diag, f.evidence.AttemptRef) {
			t.Errorf("self-review refusal lost the saved ref: %s", diag)
		}
		if got := readInitFile(t, f.logs, "agents"); got != calls {
			t.Errorf("self-review invoked an agent: %q", got)
		}
		if after := migrateCapture(t, f.root); !reflect.DeepEqual(before, after) {
			t.Error("self-review changed the blocked checkout or saved evidence")
		}
	})
}

func Test_APP_180_APP_181_PendingChallengeReplayCLI(t *testing.T) {
	f := reviewCLIProject(t, buildAppBinary(t), "reviewer", false)
	f.block(t)
	// Prepare a pending replay through public dependency APIs so this test
	// reaches status and next independently of review command dispatch.
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	f.reply(t, "eval", evalRationale)
	review, err := runner.ReviewChallenge(ctx, runner.ReviewChallengeRequest{Root: f.root, Change: reviewSlug, Bin: f.bin})
	if err != nil || review.Disposition != "eval" {
		t.Fatalf("fixture eval verdict=%q: %v", review.Disposition, err)
	}
	request := workflow.Request{Root: f.root, Change: reviewSlug, Bin: f.bin, Timeout: 5 * time.Second}
	appPut(t, f.root, reviewEval, "new\n")
	if done, err := workflow.Done(ctx, request); err != nil || done.State.Phase != "audit" {
		t.Fatalf("fixture correction phase=%q: %v", done.State.Phase, err)
	}
	doc := recoverCLIDocument(t, f.root, reviewChange)
	doc.Body = contracts.ReplaceSection(doc.Body, "Audit", "\nNo findings\nChecked IDs: "+reviewID+"\n")
	rendered, err := contracts.RenderDocument(doc)
	if err != nil {
		t.Fatal(err)
	}
	appPut(t, f.root, reviewChange, rendered)
	f.failure(t, 1, "P09", "done", reviewSlug, "--json")
	if pending, err := workflow.PendingReplay(f.root, reviewSlug); err != nil || pending != nil {
		t.Fatalf("unattested correction audit created pending replay: %+v, %v", pending, err)
	}
	request.AgentAlias = "auditor"
	if done, err := workflow.Done(ctx, request); err != nil || done.State.Phase != "impl" || done.State.ClaimOID != "" {
		t.Fatalf("fixture pending replay phase=%q claim=%q: %v", done.State.Phase, done.State.ClaimOID, err)
	}
	if pending, err := workflow.PendingReplay(f.root, reviewSlug); err != nil || pending == nil || pending.AttemptRef != f.evidence.AttemptRef {
		t.Fatalf("fixture missing pending replay for %s: %+v, %v", f.evidence.AttemptRef, pending, err)
	}
	f.pendingStatus(t, "pending_replay", "pending replay", "fireweed next")

	// An operator's untracked draft prevents clean replay. Removing that
	// draft lets the advertised command resume without manual Git edits.
	const draft = "operator-draft.txt"
	appPut(t, f.root, draft, "unsaved operator work\n")
	before := migrateCapture(t, f.root)
	calls := readInitFile(t, f.logs, "agents")
	if diag := f.failure(t, 1, "P01", "next", "--json"); !strings.Contains(diag, f.evidence.AttemptRef) {
		t.Errorf("replay stop diagnostic omits saved ref: %s", diag)
	}
	if after := migrateCapture(t, f.root); !reflect.DeepEqual(after, before) || readInitFile(t, f.logs, "agents") != calls {
		t.Error("refused replay changed the checkout or invoked an agent")
	}
	f.assertSaved(t)
	if err := os.Remove(filepath.Join(f.root, draft)); err != nil {
		t.Fatal(err)
	}
	f.pendingStatus(t, "pending_replay", "pending replay", "fireweed next")
	f.applied(t)
}
