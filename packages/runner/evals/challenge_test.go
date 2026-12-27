package evals_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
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
	disputedEval       = "packages/alpha/evals/value.sh"
	disputedSpec       = "packages/alpha/SPEC.md"
	disputedValue      = "packages/alpha/internal/value.go"
	disputedSavedFile  = "packages/alpha/internal/saved.go"
	disputedID         = "ALP-002"
	reviewAlias        = "fixture-reviewer"
	reviewBin          = "/fixture/review-bin"
	reviewRationale    = "The assertion requires the obsolete value instead of the projected value."
	implRationale      = "The assertion matches the specification, but Value returns the wrong value."
	specRationale      = "The proposed value conflicts with the retained contract."
	reproductionMarker = "REPRODUCE_FROZEN_VALUE with the retained assertion"
	savedWorkMarker    = "SAVED_IMPLEMENTATION_WORK"
)

type challengeFixture struct {
	nextFixture
	challenge workflow.Challenge
	runID     string
}

func newChallengeFixture(t *testing.T, goodImpl bool, reviewer, maxRounds string) challengeFixture {
	t.Helper()
	return newConfiguredChallengeFixture(t, goodImpl, reviewer, maxRounds, nil)
}

func newConfiguredChallengeFixture(t *testing.T, goodImpl bool, reviewer, maxRounds string, configure func(nextFixture)) challengeFixture {
	t.Helper()
	f := newNextFixture(t, true, true, "normal")
	expected, proposed := "new", "wrong"
	if goodImpl {
		expected, proposed = "obsolete", "new"
	}
	nextWrite(t, f.logDir, "frozen-eval", challengeEvalSource(expected))
	nextWrite(t, f.logDir, "corrected-eval", challengeEvalSource("new"))
	nextWrite(t, f.logDir, "proposed-value", fmt.Sprintf("package internal\nfunc Value() string { return %q }\n", proposed))
	nextWrite(t, f.logDir, "saved-work", "package internal\n// "+savedWorkMarker+"\n")
	evidence := workflow.Challenge{
		ID: disputedID, Path: disputedEval, Assertion: "FROZEN_EXPECTATION for Value",
		Expected: "FROZEN_EXPECTED_VALUE=" + expected, Observed: "DISPUTED_OBSERVED_VALUE=" + proposed, Reproduction: reproductionMarker,
	}
	payload, err := json.Marshal(evidence)
	if err != nil {
		t.Fatal(err)
	}
	nextWrite(t, f.logDir, "challenge-notes", "\n## Notes\n\n```fireweed-challenge\n"+string(payload)+"\n```\n")

	config := nextRead(t, f.root, "fireweed.yaml")
	start := strings.Index(config, "    fixture-worker:")
	end := strings.Index(config, "    fixture-auditor:")
	workerCommand := fmt.Sprintf("[bash, %q, %q, \"{prompt}\"]", filepath.Join(f.logDir, "worker.sh"), f.logDir)
	reviewCommand := fmt.Sprintf("[bash, %q, %q]", filepath.Join(f.logDir, "reviewer.sh"), f.logDir)
	alias := reviewAlias
	switch reviewer {
	case "missing":
		alias = ""
	case "unlisted":
		alias = "unlisted-reviewer"
	case "worker":
		alias = "fixture-worker"
	case "duplicate":
		reviewCommand = workerCommand
	}
	commands := fmt.Sprintf("    fixture-worker: %s\n    %s: %s\n", workerCommand, reviewAlias, reviewCommand)
	config = config[:start] + commands + config[end:]
	transport := "  stdin: [" + reviewAlias + "]\n"
	if reviewer == "duplicate" {
		transport = ""
	}
	config = strings.Replace(config, "audit:\n", fmt.Sprintf(
		"  wrap: [bash, %q, %q, \"{git_common_dir}\"]\n%saudit:\n  max_rounds: %s\n",
		filepath.Join(f.logDir, "wrap.sh"), f.logDir, transport, maxRounds), 1)
	config = strings.Replace(config, "timeout: 50ms", "timeout: 2s", 1)
	config += "attempts: 2\nlimit_patterns: [RATE LIMIT]\nlimit_wait: 5ms\nlimit_budget: 5ms\n"
	if alias != "" {
		config += "challenge:\n  reviewer: " + alias + "\n"
	}
	nextWrite(t, f.root, "fireweed.yaml", config)
	nextWrite(t, f.root, ".fireweed/eval.sh", `#!/bin/sh
set -eu
printf '<testsuite><testcase name="ALP-001"/>' > "$2"
outcome=
status=0
if ! sh packages/alpha/evals/value.sh; then
  outcome='<failure message="Value differs from the frozen assertion"/>'
  status=1
fi
printf '<testcase name="ALP-002_fixture_value">%s</testcase></testsuite>' "$outcome" >> "$2"
exit "$status"
`)
	nextWrite(t, f.logDir, "wrap.sh", `#!/bin/sh
printf '%s|%s|%s\n' "$(pwd -P)" "$FIREWEED_BIN" "$2" >> "$1/wrapped"
shift 2
exec "$@"
`)
	nextWrite(t, f.logDir, "worker.sh", `#!/bin/bash
set -eu
held=changes/0001-next.md
phase=$(sed -n 's/^phase: //p' "$held")
step=$phase
if [ "$phase" = evals ] && grep -q '^eval_correction:' "$held"; then step=correction; fi
count=0
if [ -f "$1/$step.count" ]; then count=$(cat "$1/$step.count"); fi
count=$((count + 1))
printf '%s' "$count" > "$1/$step.count"
printf '%s' "$2" > "$1/$step-$count.prompt"
printf '%s|%s|%s\n' "$step" "$PWD" "$FIREWEED_BIN" >> "$1/invocations"
case "$step" in
  evals) cp "$1/frozen-eval" packages/alpha/evals/value.sh ;;
  correction)
    if [ -f "$1/correction-mode" ]; then
      mode=$(cat "$1/correction-mode")
      case "$mode/$count" in
        verification-bound/*|retry/1) printf 'exit 0\n' > packages/alpha/evals/value.sh; exit 0 ;;
        usage-bound/*|retry/2) printf 'RATE LIMIT' >&2; exit 9 ;;
      esac
    fi
    cp "$1/corrected-eval" packages/alpha/evals/value.sh ;;
  impl)
    if [ "$count" -eq 1 ]; then
      cp "$1/proposed-value" packages/alpha/internal/value.go
      cp "$1/saved-work" packages/alpha/internal/saved.go
      cat "$1/challenge-notes" >> "$held"
    else
      cmp "$1/saved-work" packages/alpha/internal/saved.go || exit 18
      printf 'package internal\nfunc Value() string { return "new" }\n' > packages/alpha/internal/value.go
    fi ;;
  *) exit 19 ;;
esac
printf 'worker-%s' "$step"
`)
	nextWrite(t, f.logDir, "auditor.sh", `#!/bin/bash
set -eu
held=changes/0001-next.md
step=normal
if grep -q '^eval_correction:' "$held"; then step=correction; fi
printf 'audit-%s|%s|%s\n' "$step" "$PWD" "$FIREWEED_BIN" >> "$1/invocations"
printf '%s' "$2" > "$1/audit-$step.prompt"
printf '%s' "$PWD" > "$1/audit-$step.cwd"
find . -path './.git' -prune -o ! -type d -print > "$1/audit-$step.files"
cp "$held" "$1/audit-$step.change"
cp packages/alpha/SPEC.md "$1/audit-$step.spec"
cp packages/alpha/evals/value.sh "$1/audit-$step.eval"
if [ -f "$1/saved-oid" ] && git cat-file -e "$(cat "$1/saved-oid")^{commit}" 2>/dev/null; then
  printf exposed > "$1/audit-$step.history"
fi
submission=$'No findings\nChecked IDs: ALP-002'
if [ "$step" = correction ] && [ -f "$1/correction-finding" ]; then
  submission='- ALP-002: "Alpha MUST return the new value." — The test still omits the new value.'
fi
`+replaceFixtureAudit+`printf 'auditor-%s' "$step"
`)
	nextWrite(t, f.logDir, "reviewer.sh", `#!/bin/bash
set -eu
cwd=$(pwd -P)
printf '%s\n' "$cwd" >> "$1/reviewer.cwds"
printf '%s|%s\n' "$#" "$FIREWEED_BIN" > "$1/reviewer.env"
cat > "$1/reviewer.prompt"
find . -path './.git' -prune -o -type f -print | sort > "$1/reviewer.files"
while IFS= read -r file; do
  cat "$file"
  printf '\n'
done < "$1/reviewer.files" > "$1/reviewer.contents"
change=$(find . -path './.git' -prune -o -type f -name '0001-next.md' -print)
spec=$(find . -path './.git' -prune -o -type f -name 'SPEC.md' -print)
eval=$(find . -path './.git' -prune -o -type f -name 'value.sh' -print)
cp "$change" "$1/reviewer.change"
cp "$spec" "$1/reviewer.spec"
cp "$eval" "$1/reviewer.eval"
git rev-parse --is-inside-work-tree > "$1/reviewer.git"
git for-each-ref --format='%(refname)' > "$1/reviewer.refs"
for oid in "$(cat "$1/saved-oid")" "$(cat "$1/blocked-oid")" "$(cat "$1/phase-oid")"; do
  if git cat-file -e "$oid^{commit}" 2>/dev/null; then printf '%s\n' "$oid" >> "$1/reviewer.leak"; fi
done
printf 'REVIEWER_EDIT' > "$change"
printf 'REVIEWER_EDIT' > "$eval"
printf 'REVIEWER_EDIT' > extra.txt
cat "$1/reply"
printf 'reviewer diagnostic %s' "$cwd" >&2
printf ready > "$1/reviewer.ready"
case "$(cat "$1/reply-mode")" in
  exit) exit 9 ;;
  wait) exec sleep 8 ;;
esac
`)
	if configure != nil {
		configure(f)
	}
	nextCommit(t, f.root, "approve challenge fixture")
	block, err := f.run(false)
	if code, _, _ := contracts.ErrorCode(err); code != "P06" || block.State.Phase != "impl" || block.State.ClaimOID != "" {
		t.Fatalf("fixture Next did not block for challenge, phase=%q claim=%q error=%v", block.State.Phase, block.State.ClaimOID, err)
	}
	challenge, err := workflow.SavedChallenge(f.root, "next")
	if err != nil || challenge.ID != evidence.ID || challenge.Path != evidence.Path || challenge.Assertion != evidence.Assertion ||
		challenge.Expected != evidence.Expected || challenge.Observed != evidence.Observed || challenge.Reproduction != evidence.Reproduction ||
		challenge.AttemptOID == "" || challenge.AttemptRef == "" {
		t.Fatalf("fixture did not save the challenge: %+v, %v", challenge, err)
	}
	nextWrite(t, f.logDir, "saved-oid", challenge.AttemptOID)
	nextWrite(t, f.logDir, "blocked-oid", nextGit(t, f.root, "rev-parse", "HEAD"))
	nextWrite(t, f.logDir, "phase-oid", nextGit(t, f.root, "rev-parse", challenge.AttemptOID+"^"))
	fc := challengeFixture{f, challenge, block.State.Run}
	fc.reply(t, "implementation", challenge.AttemptOID, challenge.ID, implRationale, "")
	return fc
}

func challengeEvalSource(expected string) string {
	return "grep -Fq 'return \"" + expected + "\"' packages/alpha/internal/value.go # FROZEN_TEST_CONTENT\n"
}

func (f challengeFixture) reply(t *testing.T, verdict, oid, id, rationale, mode string) {
	t.Helper()
	data, err := json.Marshal(map[string]string{
		"attempt_oid": oid, "id": id, "disposition": verdict, "rationale": rationale,
	})
	if err != nil {
		t.Fatal(err)
	}
	nextWrite(t, f.logDir, "reply", string(data)+"\n")
	nextWrite(t, f.logDir, "reply-mode", mode+"\n")
}

func (f challengeFixture) review(ctx context.Context) (runner.ReviewChallengeResult, error) {
	return runner.ReviewChallenge(ctx, runner.ReviewChallengeRequest{Root: f.root, Change: "next", Bin: reviewBin})
}

func (f challengeFixture) decide(t *testing.T, verdict string) workflow.State {
	t.Helper()
	state, err := workflow.Review(context.Background(), workflow.ReviewRequest{
		Root: f.root, Change: "next", Reviewer: reviewAlias, AttemptOID: f.challenge.AttemptOID,
		Disposition: verdict, Rationale: reviewRationale,
	})
	if err != nil {
		t.Fatalf("prepare recorded %s decision: %v", verdict, err)
	}
	return state
}

func assertChallengeFileAbsent(t *testing.T, root, name string) {
	t.Helper()
	if _, err := os.Lstat(filepath.Join(root, name)); !os.IsNotExist(err) {
		t.Errorf("%s exists or could not be inspected: %v", name, err)
	}
}

func (f challengeFixture) assertUnresolved(t *testing.T, before string) {
	t.Helper()
	if actual := nextGit(t, f.root, "rev-parse", "HEAD"); actual != before {
		t.Errorf("unresolved challenge moved HEAD from %s to %s", before, actual)
	}
	challenge, err := workflow.SavedChallenge(f.root, "next")
	if err != nil || challenge != f.challenge {
		t.Errorf("saved challenge changed to %+v, error %v", challenge, err)
	}
	if refs := nextGit(t, f.root, "for-each-ref", "--format=%(refname)", "refs/fireweed/claims/"); refs != "" {
		t.Errorf("unresolved review acquired a claim: %s", refs)
	}
	if status := nextGit(t, f.root, "--no-optional-locks", "status", "--porcelain", "-uall"); status != "" {
		t.Errorf("unresolved review changed the checkout: %s", status)
	}
}

func Test_RUN_089_ReviewRejectsMissingOrNonindependentCommandsBeforeLaunch(t *testing.T) {
	for _, mode := range []string{"missing", "unlisted", "worker", "duplicate"} {
		t.Run(mode, func(t *testing.T) {
			f := newChallengeFixture(t, false, mode, "2")
			before := nextGit(t, f.root, "rev-parse", "HEAD")
			calls, wrapped := nextRead(t, f.logDir, "invocations"), nextRead(t, f.logDir, "wrapped")
			_, err := f.review(context.Background())
			if code, _, _ := contracts.ErrorCode(err); code != "C01" {
				t.Errorf("reviewer preflight returned %q, want C01: %v", code, err)
			}
			if nextRead(t, f.logDir, "invocations") != calls || nextRead(t, f.logDir, "wrapped") != wrapped {
				t.Error("invalid reviewer configuration launched a worker, auditor or wrapper")
			}
			assertChallengeFileAbsent(t, f.logDir, "reviewer.cwds")
			f.assertUnresolved(t, before)
		})
	}
}

func Test_RUN_089_ReviewDoesNotLaunchAReplacementForTheApprovedReviewer(t *testing.T) {
	f := newChallengeFixture(t, false, "independent", "2")
	replacement := filepath.Join(f.logDir, "replacement.sh")
	nextWrite(t, f.logDir, "replacement.sh", "#!/bin/sh\nprintf launched > \"$1/replacement-invoked\"\ncat \"$1/reply\"\n")
	config := nextRead(t, f.root, "fireweed.yaml")
	config = strings.Replace(config, filepath.Join(f.logDir, "reviewer.sh"), replacement, 1)
	nextWrite(t, f.root, "fireweed.yaml", config)
	nextCommit(t, f.root, "replace the reviewer command after saving the approval")
	before := nextGit(t, f.root, "rev-parse", "HEAD")
	_, err := f.review(context.Background())
	if err == nil {
		t.Error("review resolved a challenge after its approved reviewer command was replaced")
	}
	assertChallengeFileAbsent(t, f.logDir, "replacement-invoked")
	f.assertUnresolved(t, before)
}

func Test_RUN_089_RUN_090_IndependentReviewerDisagreesWithIncorrectImplementation(t *testing.T) {
	f := newChallengeFixture(t, false, "independent", "2")
	frozen := nextRead(t, f.root, disputedEval)
	unrelatedCalls := nextRead(t, f.logDir, "invocations")
	result, err := f.review(context.Background())
	f.assertReviewed(t, result, err, "implementation", "impl", implRationale)
	if result.State.ClaimOID == "" {
		t.Error("implementation decision did not restore a held step")
	}
	if nextRead(t, f.logDir, "invocations") != unrelatedCalls {
		t.Error("review also invoked an ordinary worker or auditor")
	}
	f.assertReviewWorkspace(t)
	f.assertReviewLog(t)
	f.assertAuditInputs(t, "normal")
	if got := nextRead(t, f.root, disputedValue); got != nextRead(t, f.logDir, "proposed-value") {
		t.Errorf("implementation verdict restored %q, want the disputed implementation", got)
	}
	if _, err := workflow.Verify(context.Background(), workflow.Request{Root: f.root, Change: "next"}); err == nil {
		t.Error("original implementation passed its good frozen assertion")
	} else if code, subject, _ := contracts.ErrorCode(err); code != "E01" || subject != disputedID {
		t.Errorf("original implementation failed for %s %q, want E01 for %s: %v", code, subject, disputedID, err)
	}
	applied, err := f.run(false)
	if err != nil || applied.State.Phase != "applied" || nextRead(t, f.root, disputedEval) != frozen {
		t.Fatalf("corrected implementation did not apply against the unchanged eval: phase=%q err=%v", applied.State.Phase, err)
	}
}

func (f challengeFixture) assertReviewed(t *testing.T, result runner.ReviewChallengeResult, err error, verdict, phase, rationale string) {
	t.Helper()
	code, _, _ := contracts.ErrorCode(err)
	if (verdict != "spec" && err != nil) || (verdict == "spec" && code != "P06") ||
		result.Disposition != verdict || result.Rationale != rationale ||
		result.State.Phase != phase || result.State.Run != f.runID || result.AttemptRef != f.challenge.AttemptRef {
		t.Fatalf("review result disposition=%q phase=%q ref=%q run=%q rationale=%q err=%v",
			result.Disposition, result.State.Phase, result.AttemptRef, result.State.Run, result.Rationale, err)
	}
	if got := nextGit(t, f.root, "rev-parse", result.AttemptRef); got != f.challenge.AttemptOID {
		t.Errorf("review changed saved attempt to %s, want %s", got, f.challenge.AttemptOID)
	}
	if _, err := workflow.SavedChallenge(f.root, "next"); err == nil {
		t.Error("review decision left the original dispute pending")
	}
	change := nextRead(t, f.root, nextChange)
	for _, marker := range []string{verdict, rationale, f.challenge.AttemptOID, reviewAlias} {
		if !strings.Contains(change, marker) {
			t.Errorf("recorded review lacks %q", marker)
		}
	}
	for _, path := range []string{nextChange, disputedEval} {
		if strings.Contains(nextRead(t, f.root, path), "REVIEWER_EDIT") {
			t.Errorf("reviewer edits reached %s", path)
		}
	}
	assertChallengeFileAbsent(t, f.root, "extra.txt")
}

func (f challengeFixture) assertReviewWorkspace(t *testing.T) {
	t.Helper()
	cwds := strings.Fields(nextRead(t, f.logDir, "reviewer.cwds"))
	if len(cwds) == 0 {
		t.Fatal("reviewer did not record a workspace")
	}
	seen := map[string]bool{}
	for _, cwd := range cwds {
		if !filepath.IsAbs(cwd) || cwd == f.root || strings.HasPrefix(cwd, f.root+string(os.PathSeparator)) || seen[cwd] {
			t.Errorf("reviewer workspace %q was reused or is not separate from held checkout %q", cwd, f.root)
		}
		seen[cwd] = true
	}
	cwd := cwds[len(cwds)-1]
	if got := nextRead(t, f.logDir, "reviewer.env"); got != "1|"+reviewBin+"\n" {
		t.Errorf("reviewer stdin profile received unexpected arguments or FIREWEED_BIN: %q", got)
	}
	wrapped := strings.Split(nextRead(t, f.logDir, "wrapped"), "\n")
	if !slices.ContainsFunc(wrapped, func(line string) bool {
		common, found := strings.CutPrefix(line, cwd+"|"+reviewBin+"|")
		return found && filepath.IsAbs(common) && !strings.HasPrefix(common, f.root+string(os.PathSeparator))
	}) {
		t.Error("reviewer wrapper did not receive its own Git directory and the requested Bin")
	}
	if nextRead(t, f.logDir, "reviewer.git") != "true\n" || strings.Contains(nextRead(t, f.logDir, "reviewer.refs"), "refs/fireweed/") {
		t.Error("reviewer did not receive independent Git metadata")
	}
	assertChallengeFileAbsent(t, f.logDir, "reviewer.leak")
	// Check workspace contents without using the prompt or another input to
	// supply the required evidence. Check the projected spec at its own path.
	contents := nextRead(t, f.logDir, "reviewer.contents")
	for _, marker := range []string{f.challenge.Assertion, f.challenge.Expected, f.challenge.Observed, f.challenge.Reproduction} {
		if !strings.Contains(contents, marker) {
			t.Errorf("review workspace files omitted disputed evidence %q", marker)
		}
	}
	if change := nextRead(t, f.logDir, "reviewer.change"); !strings.Contains(change, "One new value is needed.") {
		t.Error("reviewer's change file omitted the approved change motivation")
	}
	spec, err := contracts.ParseDocument(nextRead(t, f.logDir, "reviewer.spec"))
	if err != nil {
		t.Fatal(err)
	}
	body, _ := contracts.Section(spec.Body, "Specs")
	items, err := contracts.ParseItems(body)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(items, func(item contracts.Item) bool {
		return item.ID == disputedID && strings.TrimSpace(item.Body) == "Alpha MUST return the new value."
	}) {
		t.Errorf("reviewer's SPEC.md omitted the projected item %s", disputedID)
	}
	if got := nextRead(t, f.logDir, "reviewer.eval"); got != nextRead(t, f.logDir, "frozen-eval") {
		t.Errorf("reviewer did not receive the exact disputed eval: %q", got)
	}
	prompt := nextRead(t, f.logDir, "reviewer.prompt")
	for _, identity := range []string{f.challenge.AttemptOID, f.challenge.ID} {
		if !strings.Contains(contents, identity) && !strings.Contains(prompt, identity) {
			t.Errorf("reviewer received no response identity %q", identity)
		}
	}
	if strings.TrimSpace(prompt) == "" {
		t.Error("reviewer received no prompt on stdin")
	}
}

func (f challengeFixture) assertReviewLog(t *testing.T) {
	t.Helper()
	reply := nextRead(t, f.logDir, "reply")
	cwds := strings.Fields(nextRead(t, f.logDir, "reviewer.cwds"))
	if len(cwds) == 0 {
		t.Fatal("reviewer did not record an invocation")
	}
	stderr := "reviewer diagnostic " + cwds[len(cwds)-1]
	found := false
	err := filepath.WalkDir(filepath.Join(f.root, ".fireweed", "runs"), func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() || filepath.Ext(path) != ".log" {
			return err
		}
		data, err := os.ReadFile(path)
		if strings.Contains(string(data), reply) && strings.Contains(string(data), stderr) {
			found = true
		}
		return err
	})
	if err != nil || !found {
		t.Errorf("project did not retain both reviewer streams in an invocation log: %v", err)
	}
}

func (f challengeFixture) assertAuditInputs(t *testing.T, step string) {
	t.Helper()
	prefix := "audit-" + step
	cwd := nextRead(t, f.logDir, prefix+".cwd")
	if !filepath.IsAbs(cwd) || cwd == f.root || strings.HasPrefix(cwd, f.root+string(os.PathSeparator)) {
		t.Errorf("%s auditor workspace = %q", step, cwd)
	}
	assertChallengeFileAbsent(t, filepath.Dir(cwd), filepath.Base(cwd))
	files := strings.Fields(nextRead(t, f.logDir, prefix+".files"))
	slices.Sort(files)
	if want := []string{"./" + nextChange, "./" + disputedSpec, "./packages/alpha/evals/existing_test.go", "./" + disputedEval}; !slices.Equal(files, want) {
		t.Errorf("%s audit files = %v, want %v", step, files, want)
	}
	assertChallengeFileAbsent(t, f.logDir, prefix+".history")
	contents := nextRead(t, f.logDir, prefix+".prompt") + nextRead(t, f.logDir, prefix+".change") +
		nextRead(t, f.logDir, prefix+".eval") + nextRead(t, f.logDir, prefix+".spec")
	for _, forbidden := range []string{savedWorkMarker, reproductionMarker, "FULL_INTERNAL_SECRET", "REVIEWER_EDIT", "func Value() string"} {
		if strings.Contains(contents, forbidden) {
			t.Errorf("%s audit inputs exposed %q", step, forbidden)
		}
	}
	if data, err := os.ReadFile(filepath.Join(f.logDir, "reviewer.cwds")); err == nil {
		for _, reviewDir := range strings.Fields(string(data)) {
			if cwd == reviewDir || strings.Contains(contents, reviewDir) {
				t.Errorf("%s audit received the reviewer workspace %q", step, reviewDir)
			}
		}
	} else if !os.IsNotExist(err) {
		t.Fatal(err)
	}
}

func Test_RUN_090_FailedOrInvalidReviewLeavesEvidenceRetryable(t *testing.T) {
	f := newChallengeFixture(t, false, "independent", "2")
	before := nextGit(t, f.root, "rev-parse", "HEAD")
	for _, tc := range []struct {
		name, verdict, id, rationale, mode string
		stale                              bool
		cause                              error
	}{
		{name: "malformed"},
		{name: "stale attempt", verdict: "implementation", stale: true},
		{name: "wrong ID", verdict: "implementation", id: "ALP-001"},
		{name: "blank rationale", verdict: "implementation", rationale: " \t"},
		{name: "unknown verdict", verdict: "accept"},
		{name: "multiple responses", verdict: "implementation"},
		{name: "multiple verdicts", verdict: "implementation"},
		{name: "nonzero exit with valid reply", verdict: "implementation", mode: "exit"},
		{name: "configured timeout with valid reply", verdict: "implementation", mode: "wait", cause: context.DeadlineExceeded},
	} {
		t.Run(tc.name, func(t *testing.T) {
			oid, id, rationale := f.challenge.AttemptOID, disputedID, implRationale
			if tc.stale {
				oid = before
			}
			if tc.id != "" {
				id = tc.id
			}
			if tc.rationale != "" {
				rationale = tc.rationale
			}
			f.reply(t, tc.verdict, oid, id, rationale, tc.mode)
			switch tc.name {
			case "malformed":
				nextWrite(t, f.logDir, "reply", "{incomplete")
			case "multiple responses":
				single := nextRead(t, f.logDir, "reply")
				nextWrite(t, f.logDir, "reply", single+single)
			case "multiple verdicts":
				single := nextRead(t, f.logDir, "reply")
				nextWrite(t, f.logDir, "reply", "{\"disposition\":\"spec\","+strings.TrimPrefix(single, "{"))
			}
			result, err := f.review(context.Background())
			if err == nil || (tc.cause != nil && !errors.Is(err, tc.cause)) || result.Disposition != "" {
				t.Errorf("invalid review returned disposition=%q error=%v, want failure with no disposition", result.Disposition, err)
			}
			f.assertUnresolved(t, before)
			f.assertReviewLog(t)
		})
	}
	t.Run("cancel after response", func(t *testing.T) {
		ready := filepath.Join(f.logDir, "reviewer.ready")
		if err := os.Remove(ready); err != nil && !os.IsNotExist(err) {
			t.Fatalf("reset the fixture readiness signal: %v", err)
		}
		f.reply(t, "implementation", f.challenge.AttemptOID, disputedID, implRationale, "wait")
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		go func() {
			ticker := time.NewTicker(10 * time.Millisecond)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					if _, err := os.Stat(ready); err == nil {
						cancel()
						return
					}
				}
			}
		}()
		result, err := f.review(ctx)
		if !errors.Is(err, context.Canceled) || result.Disposition != "" {
			t.Errorf("interrupted review returned disposition=%q error=%v", result.Disposition, err)
		}
		f.assertUnresolved(t, before)
		f.assertReviewLog(t)
	})

	f.reply(t, "spec", f.challenge.AttemptOID, disputedID, specRationale, "")
	result, err := f.review(context.Background())
	f.assertReviewed(t, result, err, "spec", "impl", specRationale)
	f.assertReviewWorkspace(t)
	f.assertReviewLog(t)
	questions, _ := contracts.Section(result.State.Change.Document.Body, "Questions")
	if !strings.Contains(questions, specRationale) || result.State.ClaimOID != "" {
		t.Errorf("spec verdict did not leave review rationale in blocked Questions: %q", questions)
	}
}

func Test_RUN_090_RUN_091_ReviewedEvalCorrectionAuditsAndReplaysCorrectImplementation(t *testing.T) {
	f := newChallengeFixture(t, true, "independent", "2")
	f.reply(t, "eval", f.challenge.AttemptOID, disputedID, reviewRationale, "")
	reviewed, err := f.review(context.Background())
	f.assertReviewed(t, reviewed, err, "eval", "evals", reviewRationale)
	if got := nextRead(t, f.root, disputedEval); got != nextRead(t, f.logDir, "frozen-eval") {
		t.Errorf("review changed the frozen eval before correction: %q", got)
	}
	f.assertReviewWorkspace(t)
	nextWrite(t, f.logDir, "correction-mode", "retry\n")
	result, err := f.run(false)
	if err != nil || result.State.Phase != "applied" || result.State.Run != f.runID || result.State.ClaimOID != "" {
		t.Fatalf("reviewed correction ended in phase=%q run=%q claim=%q error=%v",
			result.State.Phase, result.State.Run, result.State.ClaimOID, err)
	}
	prompt := nextRead(t, f.logDir, "correction-1.prompt")
	for _, marker := range []string{disputedID, disputedEval, reviewRationale} {
		if !strings.Contains(prompt, marker) {
			t.Errorf("correction prompt omitted reviewed scope or rationale %q", marker)
		}
	}
	if len(result.Steps) < 4 {
		t.Fatalf("correction steps = %d, want verification and usage retries followed by audit", len(result.Steps))
	}
	first, retry := result.Steps[0], result.Steps[1]
	if first.Phase != "evals" || first.Agent.UsageLimit ||
		retry.Phase != "evals" || !retry.Agent.UsageLimit || first.Agent.LogPath == retry.Agent.LogPath ||
		result.Steps[2].Phase != "evals" || result.Steps[2].Agent.LogPath != retry.Agent.LogPath ||
		result.Steps[3].Phase != "audit" || result.Steps[3].Role != "audit" || result.Steps[3].Agent.Stdout != "auditor-correction" {
		t.Fatalf("correction did not spend one verification retry, reuse the usage attempt and invoke the independent auditor: %+v", result.Steps)
	}
	if got := nextRead(t, f.logDir, "correction.count"); got != "3" {
		t.Errorf("correction worker invoked %s times, want three", got)
	}
	f.assertAuditInputs(t, "normal")
	f.assertAuditInputs(t, "correction")
	if nextRead(t, f.logDir, "audit-normal.cwd") == nextRead(t, f.logDir, "audit-correction.cwd") {
		t.Error("correction reused the ordinary audit workspace")
	}
	archive, err := contracts.ParseDocument(nextRead(t, f.root, "changes/archive/0001-next.md"))
	if err != nil {
		t.Fatal(err)
	}
	if archive.Frontmatter["audit_rounds"] != 1 {
		t.Errorf("reviewed correction consumed %v audit returns, want one", archive.Frontmatter["audit_rounds"])
	}
	if got := nextRead(t, f.root, disputedEval); got != challengeEvalSource("new") {
		t.Errorf("application lost the corrected assertion: %q", got)
	}
	if got := nextRead(t, f.root, disputedSavedFile); got != nextRead(t, f.logDir, "saved-work") {
		t.Errorf("application lost the saved implementation addition: %q", got)
	}
	var report checks.Report
	impl := nextRead(t, f.root, ".fireweed/runs/"+f.runID+"/impl/alpha.json")
	if err := json.Unmarshal([]byte(impl), &report); err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(report.Cases, func(c checks.Case) bool {
		return c.Name == nextValueCase && c.Result == "pass" && slices.Contains(c.IDs, disputedID)
	}) {
		t.Errorf("implementation did not record a passing verification of the corrected testcase: %+v", report.Cases)
	}
}

func (f challengeFixture) advanceCorrectionToAudit(t *testing.T) workflow.State {
	t.Helper()
	f.decide(t, "eval")
	nextWrite(t, f.root, disputedEval, challengeEvalSource("new"))
	result, err := workflow.Done(context.Background(), workflow.Request{Root: f.root, Change: "next"})
	if err != nil || result.State.Phase != "audit" || result.State.ClaimOID == "" {
		t.Fatalf("prepare correction audit: phase=%q claim=%q error=%v", result.State.Phase, result.State.ClaimOID, err)
	}
	return result.State
}

func Test_RUN_091_CorrectionAuditRefusesImplementationWorkerBeforeInvocation(t *testing.T) {
	for _, mode := range []string{"same alias", "identical command"} {
		t.Run(mode, func(t *testing.T) {
			f := newChallengeFixture(t, true, "independent", "2")
			f.advanceCorrectionToAudit(t)
			if err := workflow.Release(f.root, "next"); err != nil {
				t.Fatal(err)
			}
			config := nextRead(t, f.root, "fireweed.yaml")
			if mode == "same alias" {
				config = strings.Replace(config, "agent: fixture-auditor", "agent: fixture-worker", 1)
			} else {
				_, worker, _ := strings.Cut(config, "    fixture-worker: ")
				command, _, _ := strings.Cut(worker, "\n")
				_, auditor, _ := strings.Cut(config, "    fixture-auditor: ")
				original, _, _ := strings.Cut(auditor, "\n")
				config = strings.Replace(config, "    fixture-auditor: "+original, "    fixture-auditor: "+command, 1)
			}
			nextWrite(t, f.root, "fireweed.yaml", config)
			nextCommit(t, f.root, "configure correction audit to reuse the implementation worker")
			held, err := workflow.Start(f.root, "next")
			if err != nil || held.Phase != "audit" {
				t.Fatalf("prepare held correction audit: phase=%q err=%v", held.Phase, err)
			}

			calls, wrapped := nextRead(t, f.logDir, "invocations"), nextRead(t, f.logDir, "wrapped")
			result, err := f.run(false)
			if err == nil || len(result.Steps) != 0 || result.State.Phase != "audit" || result.State.ClaimOID != held.ClaimOID {
				t.Errorf("self-audit refusal = phase=%q claim=%q steps=%d err=%v",
					result.State.Phase, result.State.ClaimOID, len(result.Steps), err)
			}
			if nextRead(t, f.logDir, "invocations") != calls || nextRead(t, f.logDir, "wrapped") != wrapped {
				t.Error("correction audit launched the implementation worker or its wrapper")
			}
			if pending, err := workflow.PendingReplay(f.root, "next"); err != nil || pending != nil {
				t.Errorf("self-audit produced pending replay %+v, error %v", pending, err)
			}
		})
	}
}

func Test_RUN_091_CorrectionKeepsVerificationAndUsageBounds(t *testing.T) {
	for _, tc := range []struct {
		mode      string
		usageStop bool
	}{
		{"verification-bound", false},
		{"usage-bound", true},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			f := newChallengeFixture(t, true, "independent", "2")
			held := f.decide(t, "eval")
			nextWrite(t, f.logDir, "correction-mode", tc.mode+"\n")
			result, err := f.run(false)
			if err == nil || runner.IsUsageStop(err) != tc.usageStop || len(result.Steps) != 2 ||
				result.State.Phase != "evals" || result.State.Run != held.Run {
				t.Fatalf("correction bound returned phase=%q run=%q steps=%d error=%v",
					result.State.Phase, result.State.Run, len(result.Steps), err)
			}
			if sameLog := result.Steps[0].Agent.LogPath == result.Steps[1].Agent.LogPath; sameLog != tc.usageStop {
				t.Errorf("correction steps reused the log attempt = %t, want %t", sameLog, tc.usageStop)
			}
			if tc.usageStop {
				if result.State.ClaimOID != held.ClaimOID || result.State.Head != held.Head {
					t.Error("usage stop changed the held correction")
				}
			} else {
				code, subject, _ := contracts.ErrorCode(err)
				if code != "P2-01" || subject != disputedID || result.State.ClaimOID != "" ||
					!strings.Contains(err.Error(), "refs/fireweed/attempts/next/2") {
					t.Errorf("verification exhaustion did not block and retain the correction's failed work: %v", err)
				}
			}
			if actual := nextGit(t, f.root, "rev-parse", f.challenge.AttemptRef); actual != f.challenge.AttemptOID {
				t.Errorf("correction stop moved the original attempt to %s", actual)
			}
			assertChallengeFileAbsent(t, f.logDir, "audit-correction.cwd")
		})
	}
}

func Test_RUN_091_CorrectionAuditKeepsTheAuditRoundBound(t *testing.T) {
	f := newChallengeFixture(t, true, "independent", "1")
	f.advanceCorrectionToAudit(t)
	nextWrite(t, f.logDir, "correction-finding", "yes\n")
	result, err := f.run(false)
	if code, _, _ := contracts.ErrorCode(err); code != "P06" || result.State.Phase != "audit" ||
		result.State.ClaimOID != "" || len(result.Steps) != 1 || result.Steps[0].Agent.Stdout != "auditor-correction" {
		t.Errorf("correction audit bound = phase=%q claim=%q steps=%d error=%v",
			result.State.Phase, result.State.ClaimOID, len(result.Steps), err)
	}
	if pending, err := workflow.PendingReplay(f.root, "next"); err != nil || pending != nil {
		t.Errorf("failed correction audit produced pending replay %+v, error %v", pending, err)
	}
	f.assertAuditInputs(t, "correction")
}

func Test_RUN_091_PendingReplayStopsOnConflictAndResumesBeforeImplementation(t *testing.T) {
	f := newChallengeFixture(t, true, "independent", "2")
	held := f.advanceCorrectionToAudit(t)
	data, err := contracts.RenderDocument(contracts.Document{
		Frontmatter: held.Change.Document.Frontmatter,
		Body:        contracts.ReplaceSection(held.Change.Document.Body, "Audit", "\nNo findings\nChecked IDs: ALP-002\n"),
	})
	if err != nil {
		t.Fatal(err)
	}
	nextWrite(t, f.root, nextChange, data)
	audited, err := workflow.Done(context.Background(), workflow.Request{
		Root: f.root, Change: "next", AgentAlias: "fixture-auditor", Agent: "bash",
	})
	if err != nil || audited.State.Phase != "impl" || audited.State.ClaimOID != "" {
		t.Fatalf("prepare pending replay: phase=%q claim=%q error=%v", audited.State.Phase, audited.State.ClaimOID, err)
	}
	f.assertPendingReplay(t)

	const conflict = "package internal\n// independent same-path addition\n"
	nextWrite(t, f.root, disputedSavedFile, conflict)
	nextCommit(t, f.root, "introduce a conflicting saved implementation path")
	head := nextGit(t, f.root, "rev-parse", "HEAD")
	calls := nextRead(t, f.logDir, "invocations")
	stopped, err := f.run(false)
	if err == nil || !strings.Contains(err.Error(), f.challenge.AttemptRef) || len(stopped.Steps) != 0 {
		t.Errorf("replay conflict returned %d steps and error %v, want stop identifying %s", len(stopped.Steps), err, f.challenge.AttemptRef)
	}
	if err != nil {
		message := strings.ToLower(err.Error())
		if !strings.Contains(message, "replay") || !(strings.Contains(message, "resolve") ||
			strings.Contains(message, "retry") || strings.Contains(message, "recover")) {
			t.Errorf("replay conflict did not name a recovery action: %v", err)
		}
	}
	if nextRead(t, f.logDir, "invocations") != calls || nextGit(t, f.root, "rev-parse", "HEAD") != head ||
		nextRead(t, f.root, disputedSavedFile) != conflict {
		t.Error("replay conflict invoked an agent, moved HEAD or overwrote the conflicting file")
	}
	if got := nextGit(t, f.root, "--no-optional-locks", "status", "--porcelain", "-uall"); got != "" {
		t.Errorf("conflicting replay left partial work: %q", got)
	}
	f.assertPendingReplay(t)

	nextGit(t, f.root, "revert", "--no-edit", "HEAD")
	result, err := f.run(false)
	if err != nil || result.State.Phase != "applied" || result.State.Run != f.runID {
		t.Fatalf("Next did not resume and apply the pending replay: phase=%q run=%q err=%v",
			result.State.Phase, result.State.Run, err)
	}
	if got := nextRead(t, f.root, disputedSavedFile); got != nextRead(t, f.logDir, "saved-work") {
		t.Errorf("resumed replay lost saved implementation work: %q", got)
	}
}

func (f challengeFixture) assertPendingReplay(t *testing.T) {
	t.Helper()
	pending, err := workflow.PendingReplay(f.root, "next")
	if err != nil || pending == nil || pending.AttemptRef != f.challenge.AttemptRef || pending.AttemptOID != f.challenge.AttemptOID {
		t.Fatalf("pending replay = %+v, error %v, want %s at %s", pending, err, f.challenge.AttemptRef, f.challenge.AttemptOID)
	}
}
