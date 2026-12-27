package evals_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/lurkshark/fireweed/packages/contracts"
	"github.com/lurkshark/fireweed/packages/project"
	"github.com/lurkshark/fireweed/packages/runner"
	"github.com/lurkshark/fireweed/packages/workflow"
)

type budgetCLIFixture struct {
	root, observations, transcript string
}

func newBudgetCLIFixture(t *testing.T, fail bool) budgetCLIFixture {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	observations := t.TempDir()
	f := budgetCLIFixture{root, observations, filepath.Join(observations, "output")}
	appPut(t, observations, "output", "")
	if fail {
		appPut(t, observations, "fail", "yes\n")
	}
	// The fixture rotates the live budget between changes. The current
	// change still uses its held configuration. Git tracks the rest of the
	// fixture, including the hook commands and all queued requirements.
	appPut(t, root, ".gitignore", ".fireweed/runs/\n/fireweed.yaml\n")
	appPut(t, root, "fireweed.yaml", appFixtureConfig+fmt.Sprintf(`verify_dependents: direct
attempts: 2
timeout: 5s
limit_patterns: [RATE LIMIT]
limit_wait: 5ms
limit_budget: 0s
agent:
  default: worker
  commands:
    worker: [sh, %q, %q, worker, "{prompt_file}"]
    auditor: [sh, %q, %q, audit, "{prompt_file}"]
audit:
  enabled: true
  agent: auditor
hooks:
  eval: [sh, %q, %q, "{module}", "{report}"]
  boundaries: [sh, %q, %q]
budgets:
  cases_per_spec: 15
  verify_time: 1s
  eval_ratio: 2
`, filepath.Join(observations, "agent.sh"), observations,
		filepath.Join(observations, "agent.sh"), observations,
		filepath.Join(observations, "eval.sh"), observations,
		filepath.Join(observations, "boundaries.sh"), observations))
	appPut(t, observations, "agent.sh", budgetCLIAgent)
	appPut(t, observations, "eval.sh", budgetCLIEval)
	appPut(t, observations, "boundaries.sh", `set -eu
if [ -f changes/0001-introduce.md ]; then
  sed 's/cases_per_spec: 15/cases_per_spec: 14/' fireweed.yaml > "$1/updated-config"
  cp "$1/updated-config" fireweed.yaml
fi
`)
	appPut(t, root, "packages/cue/SPEC.md", `---
name: cue
id_prefix: CUE
boundaries_opt_out: fixture has a synthetic eval hook
---

## Specs

### CUE-005
The fixture MUST expose its existing cue.

### CUE-013
The fixture MUST expose its alternate cue.
`)
	appPut(t, root, "packages/cue/internal/cue.txt", "stub\nsecond line\n")
	appPut(t, root, "packages/follower/SPEC.md", `---
name: follower
id_prefix: FOL
depends_on: [cue]
---

## Specs

### FOL-001
The follower MUST read a cue.
`)
	appPut(t, root, "packages/other/SPEC.md", `---
name: other
id_prefix: OTH
---

## Specs

### OTH-001
The independent module MUST work.
`)
	for _, change := range []struct{ file, module, added string }{
		{"0001-introduce.md", "cue", "### new:cue\nThe fixture MUST expose a new cue.\n"},
		{"0002-unrelated.md", "other", ""},
		{"0003-adjust.md", "cue", "### new:adjustment\nThe fixture MUST expose an adjusted cue.\n"},
		{"0004-final.md", "cue", ""},
	} {
		appPut(t, root, "changes/"+change.file, "---\nmodule: "+change.module+"\n---\n\n"+
			"## Motivation\nExercise budget warning presentation.\n\n## Interface\n\n## Added\n\n"+change.added+
			"\n## Modified\n\n## Removed\n\n## Decisions\n")
	}
	cliGit(t, root, "init", "-q", "-b", "main")
	cliGit(t, root, "config", "user.name", "Budget CLI Fixture")
	cliGit(t, root, "config", "user.email", "budget-cli@example.invalid")
	cliCommit(t, root, "approve budget warning fixtures")
	return f
}

// Each launch records the byte count already visible on the public CLI
// output file. The fake agents only submit work for their assigned step.
const budgetCLIAgent = `set -eu
for file in changes/*.md; do
  [ -f "$file" ] || continue
  if grep -q '^blocked:' "$file"; then continue; fi
  phase=$(sed -n 's/^phase: //p' "$file")
  case "$2/$phase" in worker/evals|worker/impl|audit/audit) break;; esac
done
step=$(basename "$file" .md)/$phase
printf '%s %s\n' "$step" "$(wc -c < "$1/output")" >> "$1/launches"
countfile="$1/$(basename "$file" .md)-$phase"
count=0
if [ -f "$countfile" ]; then count=$(cat "$countfile"); fi
count=$((count + 1))
printf '%s\n' "$count" > "$countfile"
if [ "$step/$count" = 0004-final/impl/2 ] && [ -f "$1/stop" ]; then
  printf 'RATE LIMIT\n' >&2
  exit 9
fi
case "$step" in
  0001-introduce/evals) mkdir -p packages/cue/evals
    printf 'a\nb\nc\nd\ne\nf\ng\nh\n' > packages/cue/evals/cases.txt ;;
  0001-introduce/audit) printf '\n## Audit\nNo findings\nChecked IDs: CUE-014\n' >> "$file" ;;
  0001-introduce/impl) printf 'a\nb\nc\nd\ne\nf\ng\nh\n' > packages/cue/internal/cue.txt ;;
  0002-unrelated/impl) ;;
  0003-adjust/evals) ;;
  0003-adjust/audit) printf '\n## Audit\nNo findings\nChecked IDs: CUE-015\n' >> "$file" ;;
  0003-adjust/impl) printf 'updated\nsecond line\n' > packages/cue/internal/cue.txt ;;
  0004-final/impl) ;;
  *) exit 11 ;;
esac
printf '%s/%s\n' "$step" "$count" > "$1/current-step"
`

const budgetCLIEval = `set -eu
step=$(cat "$1/current-step")
case "$2" in
  other) printf '<testsuite><testcase name="OTH-001" time="0.5"/></testsuite>' > "$3"; exit 0 ;;
  follower)
    seconds=0.25
    case "$step" in 0003-adjust/*|0004-final/*) seconds=2.5;; esac
    printf '<testsuite><testcase name="FOL-001" time="%s"/></testsuite>' "$seconds" > "$3"
    exit 0 ;;
  cue) ;;
  *) exit 12 ;;
esac
seconds=2
primary=17
alternate=16
introduced=''
adjusted=''
fail=0
case "$step" in
  0001-introduce/evals/1) alternate=1 ;;
  0001-introduce/evals/2) introduced=fail; fail=1 ;;
  0001-introduce/impl/1) introduced=pass; seconds=0.25 ;;
  0003-adjust/evals/1) introduced=pass ;;
  0003-adjust/evals/2) introduced=pass; adjusted=fail; fail=1; seconds=0.25; alternate=1 ;;
  0003-adjust/impl/1) introduced=pass; adjusted=pass; seconds=0.5; primary=18 ;;
  0004-final/impl/1) exit 0 ;; # No JUnit report, so there is no measurement.
  0004-final/impl/2)
    introduced=pass; adjusted=pass; seconds=0.5; primary=18
    if [ -f "$1/fail" ]; then introduced=fail; fail=1; fi ;;
  *) exit 13 ;;
esac
emit_cases() {
  i=1
  while [ "$i" -le "$2" ]; do
    printf '<testcase name="%s_%s" time="%s"/>' "$1" "$i" "$3"
    i=$((i + 1))
  done
}
emit_new() {
  if [ -z "$2" ]; then return; fi
  printf '<testcase name="%s_fixture">' "$1"
  if [ "$2" = fail ]; then printf '<failure message="cue fixture assertion failed"/>'; fi
  printf '</testcase>'
}
{
  printf '<testsuite><testcase name="CUE-005_baseline" time="%s"/>' "$seconds"
  emit_cases CUE-005 "$((primary - 1))" 0
  emit_cases CUE-013 "$alternate" 0
  emit_new CUE-014 "$introduced"
  emit_new CUE-015 "$adjusted"
  if [ "$step" = 0004-final/impl/2 ]; then emit_cases CUE-014 15 0; fi
  printf '</testsuite>\n'
} > "$3"
exit "$fail"
`

func (f budgetCLIFixture) plainRun(t *testing.T, bin string) (int, string) {
	t.Helper()
	log, err := os.OpenFile(f.transcript, os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "run")
	cmd.Dir = f.root
	cmd.Stdout, cmd.Stderr = log, log
	err = cmd.Run()
	if ctx.Err() != nil || (err != nil && cmd.ProcessState == nil) {
		t.Fatalf("plain run: %v", err)
	}
	return cmd.ProcessState.ExitCode(), readInitFile(t, f.observations, "output")
}

type budgetWarning struct {
	code, scope, id string
	value, limit    string
}

func (w budgetWarning) identifies(line string) bool {
	for _, label := range append([]string{w.code, w.id}, strings.Fields(w.scope)...) {
		if label != "" && !regexp.MustCompile(`\b`+regexp.QuoteMeta(label)+`\b`).MatchString(line) {
			return false
		}
	}
	return true
}

func (w budgetWarning) matches(line string) bool {
	number := func(value string) string {
		return `(?:^|[^\d.])` + regexp.QuoteMeta(value) + `(?:\.0+)?(?:[^\d.]|$)`
	}
	if !w.identifies(line) || !regexp.MustCompile(number(w.value)).MatchString(line) {
		return false
	}
	labeledLimit := `(?i)\b(?:limit|threshold|budget)\b\s*[:=]?\s*` + regexp.QuoteMeta(w.limit) + `(?:\.0+)?(?:[^\d.]|$)`
	comparison := regexp.QuoteMeta(w.value) + `(?:\.0+)?\s*(?:s|cases)?\s*(?:>|/|against|vs\.?|over|exceeds)\s*` + regexp.QuoteMeta(w.limit) + `(?:\.0+)?(?:[^\d.]|$)`
	return regexp.MustCompile(labeledLimit).MatchString(line) || regexp.MustCompile(comparison).MatchString(line)
}

var (
	budgetRepeat  = regexp.MustCompile(`(?i)\b(?:repeats?|repeated|repetitions?|suppressed|unchanged|additional|duplicates?|more occurrences?)\b`)
	budgetResolve = regexp.MustCompile(`(?i)\b(?:resolved|resolution|cleared|within (?:its |the )?(?:limit|budget)|back under|no longer exceeds?)\b`)
	budgetCode    = regexp.MustCompile(`\bB0[123]\b`)
)

func budgetLines(text string, selectLine func(string) bool) []string {
	return slices.DeleteFunc(strings.Split(text, "\n"), func(line string) bool { return !selectLine(line) })
}

func budgetNewWarning(line string) bool {
	return budgetCode.MatchString(line) && !budgetRepeat.MatchString(line) && !budgetResolve.MatchString(line)
}

// The same measured sequence yields 11 new warnings and 11 unchanged repeats
// when the last verification runs, regardless of whether it passes.
const budgetWarningCount = 22

func budgetIntervals(t *testing.T, f budgetCLIFixture, output string, steps []string) []string {
	t.Helper()
	launches := strings.Split(strings.TrimSpace(readInitFile(t, f.observations, "launches")), "\n")
	if len(launches) != len(steps) {
		t.Fatalf("fixture launches = %q, want %v\n%s", launches, steps, output)
	}
	offsets := make([]int, 0, len(steps)+1)
	for i, line := range launches {
		fields := strings.Fields(line)
		if len(fields) != 2 || fields[0] != steps[i] {
			t.Fatalf("launch %d = %q, want %s", i, line, steps[i])
		}
		at, err := strconv.Atoi(fields[1])
		if err != nil || at > len(output) || at < 0 || (i > 0 && at < offsets[i-1]) {
			t.Fatalf("invalid output offset in %q", line)
		}
		offsets = append(offsets, at)
	}
	offsets = append(offsets, len(output))
	var intervals []string
	for i := range steps {
		intervals = append(intervals, output[offsets[i]:offsets[i+1]])
	}
	return intervals
}

var budgetCLISteps = []string{
	"0001-introduce/evals", "0001-introduce/evals", "0001-introduce/audit", "0001-introduce/impl",
	"0002-unrelated/impl", "0003-adjust/evals", "0003-adjust/evals", "0003-adjust/audit",
	"0003-adjust/impl", "0004-final/impl", "0004-final/impl",
}

func Test_APP_192_RunPrintsNewBudgetWarningsBeforeNextAgent(t *testing.T) {
	bin := buildAppBinary(t)
	f := newBudgetCLIFixture(t, true)
	status, output := f.plainRun(t, bin)
	if status != 1 || !regexp.MustCompile(`(?m)^E01:.*CUE-014`).MatchString(output) {
		t.Errorf("plain failure exit=%d, want the final E01 for CUE-014\n%s", status, output)
	}
	intervals := budgetIntervals(t, f, output, budgetCLISteps)
	want := [][]budgetWarning{
		{{"B01", "cue", "", "2", "1"}, {"B02", "cue", "CUE-005", "17", "15"}, {"B03", "cue", "", "4", "2"}},
		{{"B02", "cue", "CUE-013", "16", "15"}},
		nil, nil, nil,
		{{"B02", "cue", "CUE-005", "17", "14"}, {"B02", "cue", "CUE-013", "16", "14"}},
		nil, nil,
		{{"B01", "cue follower", "", "3", "1"}, {"B02", "cue", "CUE-005", "18", "14"},
			{"B02", "cue", "CUE-013", "16", "14"}, {"B03", "cue", "", "4", "2"}},
		nil,
		{{"B02", "cue", "CUE-014", "16", "14"}},
	}
	for i, expected := range want {
		lines := budgetLines(intervals[i], budgetNewWarning)
		if len(lines) != len(expected) {
			t.Errorf("after launch %d (%s) got %d new warnings, want %d: %q", i+1, budgetCLISteps[i], len(lines), len(expected), lines)
		}
		for _, warning := range expected {
			if !slices.ContainsFunc(lines, func(line string) bool {
				return warning.matches(line) && strings.Contains(strings.ToLower(line), "warn")
			}) {
				t.Errorf("after launch %d (%s) missing warning %+v in %q", i+1, budgetCLISteps[i], warning, lines)
			}
		}
	}
	if total := len(budgetLines(output, budgetNewWarning)); total != budgetWarningCount/2 {
		t.Errorf("plain failure printed %d new warnings, want %d", total, budgetWarningCount/2)
	}
}

func Test_APP_193_RunSummarizesRepeatsAndOnlyResolvesComparableMeasurements(t *testing.T) {
	bin := buildAppBinary(t)
	for _, ending := range []struct {
		name string
		exit int
	}{{"queue-completed", 0}, {"verification-failed", 1}, {"usage-stop", 3}} {
		t.Run(ending.name, func(t *testing.T) {
			f := newBudgetCLIFixture(t, ending.exit == 1)
			if ending.exit == 3 {
				appPut(t, f.observations, "stop", "yes\n")
			}
			status, output := f.plainRun(t, bin)
			if status != ending.exit {
				t.Errorf("plain run exit=%d, want %d\n%s", status, ending.exit, output)
			}
			intervals := budgetIntervals(t, f, output, budgetCLISteps)
			resolutions := map[int][]budgetWarning{
				3: {{"B03", "cue", "", "", ""}},
				6: {{"B01", "cue", "", "", ""}, {"B02", "cue", "CUE-013", "", ""}},
			}
			for i, interval := range intervals {
				lines := budgetLines(interval, func(line string) bool {
					return budgetCode.MatchString(line) && budgetResolve.MatchString(line)
				})
				if len(lines) != len(resolutions[i]) {
					t.Errorf("after launch %d (%s) got resolutions %q, want %+v", i+1, budgetCLISteps[i], lines, resolutions[i])
				}
				for _, warning := range resolutions[i] {
					if !slices.ContainsFunc(lines, warning.identifies) {
						t.Errorf("after launch %d (%s) missing resolution for %+v", i+1, budgetCLISteps[i], warning)
					}
				}
			}
			// The original B03 reading recurs after the stub shrinks. The
			// intervening missing report cannot resolve it or make its repeat new.
			recurrence := budgetWarning{"B03", "cue", "", "4", "2"}
			for _, occurs := range []int{0, 8} {
				if !slices.ContainsFunc(budgetLines(intervals[occurs], budgetNewWarning), recurrence.matches) {
					t.Errorf("launch %d missing original or recurrent B03: %q", occurs+1, intervals[occurs])
				}
			}
			budgetRepeatCounts(t, f, output, ending.exit != 3)
		})
	}
}

func budgetCLIExit(fail bool) int {
	if fail {
		return 1
	}
	return 0
}

func budgetRepeatCounts(t *testing.T, f budgetCLIFixture, output string, finalMeasurement bool) {
	t.Helper()
	reports, err := workflow.Costs(f.root)
	if err != nil {
		t.Fatal(err)
	}
	paths := regexp.MustCompile(`[^\s"'\x60(),;]*\.fireweed/runs(?:/[^\s"'\x60(),;]*)?`)
	count := regexp.MustCompile(`(?i)\b(?:(?:repeats?|repetitions?|count)\s*[:=]?\s*(\d+)|(\d+)\s+(?:times|repeats?|repetitions?|duplicates?|additional|suppressed|unchanged|more)|(?:repeated|suppressed)\s+(\d+))\b`)
	lines := budgetLines(output, func(line string) bool { return budgetCode.MatchString(line) && budgetRepeat.MatchString(line) })
	totalRepeats := 0
	for _, expected := range []struct {
		warning budgetWarning
		repeats int
		final   int
	}{
		{budgetWarning{"B01", "cue", "", "", ""}, 2, 0},
		{budgetWarning{"B01", "cue follower", "", "", ""}, 0, 1},
		{budgetWarning{"B02", "cue", "CUE-005", "", ""}, 3, 1},
		{budgetWarning{"B02", "cue", "CUE-013", "", ""}, 1, 1},
		{budgetWarning{"B03", "cue", "", "", ""}, 1, 1},
	} {
		if finalMeasurement {
			expected.repeats += expected.final
		}
		total := 0
		for _, line := range lines {
			w := expected.warning
			if !w.identifies(line) || (w.code == "B01" && w.scope == "cue" && strings.Contains(line, "follower")) {
				continue
			}
			for _, digits := range count.FindStringSubmatch(line) {
				if n, err := strconv.Atoi(digits); err == nil {
					total += n
				}
			}
			if !slices.ContainsFunc(paths.FindAllString(line, -1), func(path string) bool {
				return budgetReportForWarning(f.root, strings.TrimRight(path, ".:"), reports, w)
			}) {
				t.Errorf("repeat summary lacks a path to retained details for %+v: %q", w, line)
			}
		}
		if total != expected.repeats {
			t.Errorf("%+v summarized %d repeats, want %d: %q", expected.warning, total, expected.repeats, lines)
		}
		totalRepeats += total
	}
	if finalMeasurement {
		if got := len(budgetLines(output, budgetNewWarning)) + totalRepeats; got != budgetWarningCount {
			t.Errorf("plain run accounts for %d warnings including repeats, want %d", got, budgetWarningCount)
		}
	}
}

func budgetReportForWarning(root, path string, reports []workflow.CostSnapshot, warning budgetWarning) bool {
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, filepath.FromSlash(path))
	}
	for _, report := range reports {
		reportPath := filepath.Join(root, ".fireweed", "runs", report.Run, report.Phase, "costs.json")
		relative, err := filepath.Rel(path, reportPath)
		if err != nil || !filepath.IsLocal(relative) {
			continue
		}
		for _, comparison := range report.BudgetObservations {
			if comparison.Code == warning.code && comparison.SpecID == warning.id && comparison.Exceeded &&
				slices.Equal(slices.Sorted(slices.Values(comparison.Modules)), strings.Fields(warning.scope)) {
				return true
			}
		}
	}
	return false
}

func Test_APP_194_RunJSONKeepsEveryRunnerVerification(t *testing.T) {
	bin := buildAppBinary(t)
	for _, fail := range []bool{false, true} {
		t.Run(fmt.Sprintf("failed=%t", fail), func(t *testing.T) {
			reference := newBudgetCLIFixture(t, fail)
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			run, err := runner.Run(ctx, runner.RunRequest{Root: reference.root, Bin: bin})
			var want []runner.VerificationRecord
			warningCount := 0
			for _, outcome := range run.Outcomes {
				if record := outcome.Verification; record != nil {
					want = append(want, *record)
					warningCount += len(record.Diagnostics)
				}
			}
			if (err != nil) != fail || len(want) != 8 || len(run.Outcomes) != len(budgetCLISteps) || warningCount != budgetWarningCount {
				t.Fatalf("reference run returned %d records, %d outcomes, %d warnings, stop %q: %v", len(want), len(run.Outcomes), warningCount, run.Stop, err)
			}
			// Boundary warnings are carried by the step state, outside the
			// verification record's budget diagnostics.
			var wantBoundary []project.Diagnostic
			for _, step := range run.Applied {
				wantBoundary = append(wantBoundary, budgetBoundaryDiagnostics(step.State.Diagnostics)...)
			}
			if len(wantBoundary) < 2 || !wantBoundary[0].Warning || wantBoundary[0] != wantBoundary[1] {
				t.Fatalf("reference run must return repeated X03 warnings: %+v", wantBoundary)
			}

			f := newBudgetCLIFixture(t, fail)
			status, out, stderr := runNextCLI(t, bin, f.root, "run", "--json")
			if status != budgetCLIExit(fail) || stderr != "" {
				t.Errorf("run --json: exit=%d stderr=%q, want %d and empty stderr", status, stderr, budgetCLIExit(fail))
			}
			if fail {
				code, _, ok := contracts.ErrorCode(err)
				if !ok {
					t.Fatalf("fixture failure lacks a cause code: %v", err)
				}
				assertFailedJSON(t, out, code)
			}
			if got := budgetBoundaryDiagnostics(migrateDiagnostics(t, out)); !slices.Equal(got, wantBoundary) {
				t.Errorf("JSON X03 diagnostics = %+v, want %+v from the runner", got, wantBoundary)
			}
			data := executionJSON(t, out, fail)
			got := budgetJSONRecords(t, data)
			if len(got) != len(want) {
				t.Fatalf("run --json retained %d verification records, want %d", len(got), len(want))
			}
			records := make(map[string]runner.VerificationRecord)
			warnings := 0
			for i, record := range got {
				expected := want[i]
				if record.Change != expected.Change || record.Phase != expected.Phase || record.Attempt != expected.Attempt ||
					!reflect.DeepEqual(record.BudgetObservations, expected.BudgetObservations) ||
					!slices.Equal(record.Diagnostics, expected.Diagnostics) {
					t.Errorf("JSON verification %d differs from runner\ngot  %+v\nwant %+v", i, record, expected)
				}
				docPath := record.Change
				if _, err := os.Stat(filepath.Join(f.root, docPath)); os.IsNotExist(err) {
					docPath = filepath.Join("changes", "archive", filepath.Base(docPath))
				}
				doc := recoverCLIDocument(t, f.root, docPath)
				runID, _ := doc.Frontmatter["run"].(string)
				if record.Run == "" || record.Run != runID || !filepath.IsLocal(record.ReportPath) {
					t.Errorf("record %d lost run identity or retained report path: %+v", i, record)
				}
				warnings += len(record.Diagnostics)
				records[record.ReportPath] = record
			}
			if warnings != budgetWarningCount {
				t.Errorf("JSON preserved %d warning occurrences, want %d", warnings, budgetWarningCount)
			}
			for file, record := range records {
				var retained workflow.CostSnapshot
				if err := json.Unmarshal(staleCLIText(t, f.root, file), &retained); err != nil {
					t.Fatalf("retained phase report %s: %v", file, err)
				}
				if retained.Run != record.Run || retained.Phase != record.Phase ||
					!reflect.DeepEqual(retained.BudgetObservations, record.BudgetObservations) ||
					!slices.Equal(retained.Diagnostics, record.Diagnostics) {
					t.Errorf("latest JSON record for %s differs from retained costs: %+v", file, retained)
				}
			}
		})
	}
}

func budgetBoundaryDiagnostics(diagnostics []project.Diagnostic) []project.Diagnostic {
	var boundary []project.Diagnostic
	for _, d := range diagnostics {
		if d.Code == "X03" {
			boundary = append(boundary, d)
		}
	}
	return boundary
}

// Accept the public field names or schema-1 snake case in an ordered record
// list or on the corresponding outcomes.
func budgetJSONRecords(t *testing.T, data map[string]json.RawMessage) []runner.VerificationRecord {
	t.Helper()
	var raw []json.RawMessage
	if field := budgetJSONField(data, "verifications", "verification_records"); field != nil {
		if err := json.Unmarshal(field, &raw); err != nil {
			t.Fatalf("verification records = %s: %v", field, err)
		}
	} else {
		var outcomes []map[string]json.RawMessage
		if err := json.Unmarshal(data["outcomes"], &outcomes); err != nil {
			t.Fatalf("outcomes = %s: %v", data["outcomes"], err)
		}
		for _, outcome := range outcomes {
			if field := budgetJSONField(outcome, "verification"); field != nil && string(field) != "null" {
				raw = append(raw, field)
			}
		}
	}
	var records []runner.VerificationRecord
	for _, field := range raw {
		var record runner.VerificationRecord
		var value any
		if err := json.Unmarshal(field, &value); err != nil {
			t.Fatal(err)
		}
		normalized, err := json.Marshal(budgetNormalizeKeys(value))
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(normalized, &record); err != nil {
			t.Fatalf("verification record = %s: %v", field, err)
		}
		records = append(records, record)
	}
	return records
}

func budgetJSONField(fields map[string]json.RawMessage, keys ...string) json.RawMessage {
	for key, value := range fields {
		for _, expected := range keys {
			if strings.EqualFold(strings.ReplaceAll(key, "_", ""), strings.ReplaceAll(expected, "_", "")) {
				return value
			}
		}
	}
	return nil
}

func budgetNormalizeKeys(value any) any {
	switch value := value.(type) {
	case map[string]any:
		normalized := make(map[string]any, len(value))
		for key, field := range value {
			normalized[strings.ToLower(strings.ReplaceAll(key, "_", ""))] = budgetNormalizeKeys(field)
		}
		return normalized
	case []any:
		for i, field := range value {
			value[i] = budgetNormalizeKeys(field)
		}
	}
	return value
}

func Test_APP_194_StandaloneWarningsAreIndependent(t *testing.T) {
	bin := buildAppBinary(t)
	f := newBudgetCLIFixture(t, false)
	status, out, stderr := runNextCLI(t, bin, f.root, "run", "--max", "3")
	runCLISuccess(t, status, out, stderr, false)
	x03 := regexp.MustCompile(`(?im)^.*\bX03\b.*\bwarn\w*\b.*synthetic eval hook.*$`)
	if got := len(x03.FindAllString(out+stderr, -1)); got != 3 {
		t.Errorf("plain run showed %d boundary warnings, want one per completed verification\n%s", got, out+stderr)
	}
	held, err := workflow.Start(f.root, "final")
	if err != nil || held.Phase != "impl" {
		t.Fatalf("hold final change: phase=%q error=%v", held.Phase, err)
	}
	appPut(t, f.observations, "current-step", "0004-final/impl/2\n")
	for _, command := range []string{"verify", "verify", "done", "status"} {
		status, out, stderr := runNextCLI(t, bin, f.root, command)
		if status != 0 {
			t.Fatalf("%s exit=%d stdout=%q stderr=%q", command, status, out, stderr)
		}
		for _, warning := range []budgetWarning{
			{"B02", "cue", "CUE-005", "18", "14"}, {"B03", "cue", "", "4", "2"},
		} {
			if !slices.ContainsFunc(budgetLines(out+stderr, budgetNewWarning), warning.matches) {
				t.Errorf("%s omitted warning %+v after the earlier run\n%s", command, warning, out+stderr)
			}
		}
	}

	// B04 is reported by pr-body. Both files are distinct warning subjects
	// even though their sizes and budget code match.
	root := authoringFixture(t)
	cliGit(t, root, "init", "-q", "-b", "main")
	cliCommit(t, root, "approve binary reporting fixture")
	for _, path := range []string{"packages/alpha/internal/first.dat", "packages/alpha/internal/second.dat"} {
		appPut(t, root, path, "\x00\x01\x02")
	}
	cliCommit(t, root, "record two disposable binary additions")
	for range 2 {
		status, out, stderr := runNextCLI(t, bin, root, "pr-body", "HEAD^..HEAD")
		if status != 0 {
			t.Fatalf("pr-body exit=%d stdout=%q stderr=%q", status, out, stderr)
		}
		for _, name := range []string{"first.dat", "second.dat"} {
			if !slices.ContainsFunc(strings.Split(out+stderr, "\n"), func(line string) bool {
				return strings.Contains(line, "B04") && strings.Contains(line, name) && strings.Contains(strings.ToLower(line), "warn")
			}) {
				t.Errorf("pr-body omitted B04 for %s\n%s", name, out+stderr)
			}
		}
	}
}
