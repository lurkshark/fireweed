package evals_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/lurkshark/fireweed/packages/contracts"
	"github.com/lurkshark/fireweed/packages/runner"
	"github.com/lurkshark/fireweed/packages/workflow"
)

func phaseBudgetFixture(t *testing.T) runFixture {
	t.Helper()
	f := newRunFixture(t, 3, false, false)
	auditReturnChange(t, f.root, "changes/0001-alpha.md")
	config := nextRead(t, f.root, "fireweed.yaml")
	config = strings.Replace(config, `"{module}", "{report}"]`,
		fmt.Sprintf(`"{module}", "{report}", %q]`, f.agents), 1)
	nextWrite(t, f.root, "fireweed.yaml", config+`budgets:
  cases_per_spec: 15
  verify_time: 1s
  eval_ratio: 100
`)

	timeAgentAfterWork(t, f, `count_file="$1/$module-$phase.count"
count=0
if [ -f "$count_file" ]; then count=$(cat "$count_file"); fi
count=$((count + 1))
printf '%s' "$count" > "$count_file"
if [ "$module/$phase/$count" = alpha/evals/2 ]; then
  cat >> packages/alpha/evals/added_test.go <<'GO'
func Test_ALP_002_SubsequentCalls(t *testing.T) {
    _ = alpha.Value()
    if got := alpha.Value(); got != "new" { t.Fatalf("subsequent call = %q", got) }
}
GO
fi
if [ "$module/$phase/$count" = alpha/impl/1 ]; then
  printf 'package internal\nfunc Value() string { return "wrong" }\n' > packages/alpha/internal/value.go
fi
`)
	auditor := nextRead(t, f.agents, "auditor.sh")
	anchor := "sleep 0.12\n"
	if !strings.Contains(auditor, anchor) {
		t.Fatal("fixture auditor insertion point missing")
	}
	nextWrite(t, f.agents, "auditor.sh", strings.Replace(auditor, anchor, `set -eu
case "$module" in
  alpha)
    if grep -q 'func Test_ALP_002_SubsequentCalls' packages/alpha/evals/added_test.go; then
      submission=$'No findings\nChecked IDs: ALP-002'
    else
      submission='- ALP-002: "`+auditReturnClause+`" — the eval tests only the first call.'
    fi
    `+replaceFixtureAudit+`
    exit 0
    ;;
  gamma) exit 17 ;;
  *) exit 19 ;;
esac
`, 1))

	// Snapshot the preceding same-phase report before workflow replaces it.
	// Fixed JUnit times also give a second, independent budget diagnostic.
	nextWrite(t, f.root, ".fireweed/eval.sh", `#!/bin/sh
set -eu
module=$1
case "$module" in
  alpha) prefix=ALP; held=changes/0001-alpha.md ;;
  beta) prefix=BET; held=changes/0002-beta.md ;;
  gamma) prefix=GAM; held=changes/0003-gamma.md ;;
  *) exit 35 ;;
esac
phase=$(sed -n 's/^phase: //p' "$held")
run=$(sed -n 's/^run: //p' "$held")
attempt=$(cat "$3/$module-$phase.count")
report=".fireweed/runs/$run/$phase/costs.json"
if [ -f "$report" ]; then
  cp "$report" "$3/previous-$module-$phase.json"
fi
count=17
seconds=2
failed=0
case "$module/$phase/$attempt" in
  alpha/evals/*|gamma/evals/1) failed=1 ;;
  alpha/impl/1) count=18; failed=1 ;;
  alpha/impl/2) count=1; seconds=0 ;;
  beta/evals/1) count=16 ;;
  beta/evals/2) count=19 ;;
  *) exit 36 ;;
esac
{
  printf '<testsuite><testcase name="%s-001" time="%s"/>' "$prefix" "$seconds"
  i=1
  while [ "$i" -le "$count" ]; do
    printf '<testcase name="%s-002_check_%s">' "$prefix" "$i"
    if [ "$i" -eq 1 ] && [ "$failed" -eq 1 ]; then
      printf '<failure message="fixture value assertion failed"/>'
    fi
    printf '</testcase>'
    i=$((i + 1))
  done
  printf '</testsuite>\n'
} > "$2"
exit "$failed"
`)
	nextCommit(t, f.root, "approve ordered phase budget fixture")
	return f
}

type budgetOutcomeWant struct {
	module, phase  string
	attempt, cases int
	kind           runner.OutcomeKind
	action         runner.OutcomeAction
}

var alphaBudgetOutcomes = []budgetOutcomeWant{
	{"alpha", "evals", 1, 17, runner.OutcomeSuccess, runner.ActionAdvance},
	{"alpha", "audit", 1, 0, runner.OutcomeAuditFindings, runner.ActionReturnToEvals},
	{"alpha", "evals", 2, 17, runner.OutcomeSuccess, runner.ActionAdvance},
	{"alpha", "audit", 1, 0, runner.OutcomeSuccess, runner.ActionAdvance},
	{"alpha", "impl", 1, 18, runner.OutcomeVerificationFailure, runner.ActionRetry},
	{"alpha", "impl", 2, 1, runner.OutcomeSuccess, runner.ActionApplied},
}

var betaBudgetOutcomes = []budgetOutcomeWant{
	{"beta", "evals", 1, 16, runner.OutcomeVerificationFailure, runner.ActionRetry},
	{"beta", "evals", 2, 19, runner.OutcomeVerificationFailure, runner.ActionBlocked},
}

func readBudgetSnapshot(t *testing.T, root, path string) workflow.CostSnapshot {
	t.Helper()
	var snapshot workflow.CostSnapshot
	if err := json.Unmarshal([]byte(nextRead(t, root, path)), &snapshot); err != nil {
		t.Fatalf("read workflow cost snapshot %s: %v", path, err)
	}
	return snapshot
}

func assertBudgetHistory(t *testing.T, f runFixture, outcomes []runner.PhaseOutcome, want []budgetOutcomeWant) {
	t.Helper()
	if len(outcomes) != len(want) {
		t.Fatalf("got %d phase outcomes, want %d", len(outcomes), len(want))
	}
	snapshots, err := workflow.Costs(f.root)
	if err != nil {
		t.Fatal(err)
	}
	for i, outcome := range outcomes {
		item := want[i]
		module := runModules[indexRunModule(item.module)]
		change := fmt.Sprintf("changes/%04d-%s.md", indexRunModule(item.module)+1, module.name)
		docPath := change
		if module.name == "alpha" {
			docPath = "changes/archive/" + filepath.Base(change)
		}
		doc, err := contracts.ParseDocument(nextRead(t, f.root, docPath))
		if err != nil {
			t.Fatal(err)
		}
		run, _ := doc.Frontmatter["run"].(string)
		if run == "" || outcome.Change != change || outcome.Run != run ||
			outcome.Phase != item.phase || outcome.Attempt != item.attempt ||
			outcome.Kind != item.kind || outcome.Action != item.action {
			t.Errorf("outcome %d = %+v, want %+v for %s in run %q", i, outcome, item, change, run)
		}
		record := outcome.Verification
		if item.cases == 0 {
			if record != nil {
				t.Errorf("outcome %d has a budget record without any budget measurement: %+v", i, record)
			}
			continue
		}

		index := slices.IndexFunc(snapshots, func(s workflow.CostSnapshot) bool {
			return s.Run == run && s.Phase == item.phase
		})
		if index < 0 {
			t.Fatalf("workflow retained no costs for %s %s", run, item.phase)
		}
		source := snapshots[index]
		if slices.ContainsFunc(want[i+1:], func(later budgetOutcomeWant) bool {
			return later.module == item.module && later.phase == item.phase && later.cases > 0
		}) {
			source = readBudgetSnapshot(t, f.agents, "previous-"+item.module+"-"+item.phase+".json")
		}
		assertFixtureBudgetSnapshot(t, source, module.prefix+"-002", item.cases)
		if record == nil {
			t.Errorf("outcome %d lost the workflow measurements for %s %s attempt %d", i, change, item.phase, item.attempt)
			continue
		}
		if record.Change != change || record.Run != run || record.Phase != item.phase || record.Attempt != item.attempt {
			t.Errorf("record %d identity = %+v, want %s %s %s attempt %d", i, record, change, run, item.phase, item.attempt)
		}
		if !reflect.DeepEqual(record.BudgetObservations, source.BudgetObservations) ||
			!slices.Equal(record.Diagnostics, source.Diagnostics) {
			t.Errorf("record %d budget data differs from workflow\nobservations: got %+v, want %+v\ndiagnostics: got %+v, want %+v",
				i, record.BudgetObservations, source.BudgetObservations, record.Diagnostics, source.Diagnostics)
		}
		if !filepath.IsLocal(record.ReportPath) {
			t.Errorf("record %d phase report = %q, want a repository-relative path", i, record.ReportPath)
		} else if report := readBudgetSnapshot(t, f.root, record.ReportPath); report.Run != run || report.Phase != item.phase {
			t.Errorf("record %d links to a report for %s %s, want %s %s", i, report.Run, report.Phase, run, item.phase)
		}
	}
}

func assertFixtureBudgetSnapshot(t *testing.T, snapshot workflow.CostSnapshot, id string, cases int) {
	t.Helper()
	index := slices.IndexFunc(snapshot.BudgetObservations, func(observation workflow.BudgetObservation) bool {
		return observation.Code == "B02" && observation.SpecID == id
	})
	exceeded := cases > 15
	if index < 0 {
		t.Fatalf("workflow budget fixture lacks B02 for %s", id)
	}
	b02 := snapshot.BudgetObservations[index]
	if b02.Observed == nil || *b02.Observed != float64(cases) || b02.Limit != 15 || b02.Exceeded != exceeded {
		t.Fatalf("workflow B02 for %s = %+v, want %d cases (limit 15, exceeded=%t)", id, b02, cases, exceeded)
	}
	var codes []string
	for _, diagnostic := range snapshot.Diagnostics {
		if !diagnostic.Warning {
			t.Fatalf("unexpected error diagnostic in workflow budget fixture: %+v", diagnostic)
		}
		codes = append(codes, diagnostic.Code)
	}
	var wantCodes []string
	if exceeded {
		wantCodes = []string{"B01", "B02"}
	}
	if !slices.Equal(codes, wantCodes) {
		t.Fatalf("workflow diagnostics = %+v, want %v", snapshot.Diagnostics, wantCodes)
	}
}

func Test_RUN_097_NextRetainsVerificationAcrossAuditRetryAndBlock(t *testing.T) {
	f := phaseBudgetFixture(t)
	request := runner.NextRequest{Root: f.root, Timeout: f.request(0, false).Timeout}
	applied, err := runner.Next(context.Background(), request)
	if err != nil || applied.State.Phase != "applied" {
		t.Fatalf("alpha fixture ended in %q: %v", applied.State.Phase, err)
	}
	assertBudgetHistory(t, f, applied.Outcomes, alphaBudgetOutcomes)

	blocked, err := runner.Next(context.Background(), request)
	if code, subject, _ := contracts.ErrorCode(err); code != "P2-01" || subject != "BET-002" || blocked.State.ClaimOID != "" {
		t.Fatalf("beta fixture did not block on the expected verification error: %v", err)
	}
	assertBudgetHistory(t, f, blocked.Outcomes, betaBudgetOutcomes)
}

func Test_RUN_098_RunRetainsAllBudgetRecordsThroughEarlyFailure(t *testing.T) {
	f := phaseBudgetFixture(t)
	result, err := runner.Run(context.Background(), f.request(0, false))
	assertBudgetRunStop(t, result, err)

	want := slices.Concat(alphaBudgetOutcomes, betaBudgetOutcomes, []budgetOutcomeWant{
		{"gamma", "evals", 1, 17, runner.OutcomeSuccess, runner.ActionAdvance},
		{"gamma", "audit", 1, 0, runner.OutcomeExitFailure, runner.ActionStop},
	})
	assertBudgetHistory(t, f, result.Outcomes, want)
	if !reflect.DeepEqual(result.Applied[0].Outcomes, result.Outcomes[:len(alphaBudgetOutcomes)]) ||
		!reflect.DeepEqual(result.Stopped.Outcomes, result.Outcomes[len(alphaBudgetOutcomes)+len(betaBudgetOutcomes):]) {
		t.Error("Run returned different outcomes for the applied or held change")
	}
}

func Test_RUN_099_ObserverStreamsExactlyTheReturnedBudgetRecords(t *testing.T) {
	f := phaseBudgetFixture(t)
	request := f.request(0, false)
	var observed []runner.VerificationRecord
	var duringInvocation []int
	request.ObserveVerification = func(record runner.VerificationRecord) {
		observed = append(observed, record)
		duringInvocation = append(duringInvocation, len(runInvocations(t, f)))
	}
	result, err := runner.Run(context.Background(), request)
	assertBudgetRunStop(t, result, err)
	// The intervening audits do not measure budgets. Gamma's last audit exits
	// early, after its evals record must already have been delivered.
	if want := []int{1, 3, 5, 6, 7, 8, 9}; !slices.Equal(duringInvocation, want) {
		t.Errorf("observer called after agent invocations %v, want %v in that order", duringInvocation, want)
	}
	var returned []runner.VerificationRecord
	for _, outcome := range result.Outcomes {
		if record := outcome.Verification; record != nil {
			returned = append(returned, *record)
		}
	}
	if !reflect.DeepEqual(observed, returned) {
		t.Errorf("observer delivered %d records differing from the %d returned records", len(observed), len(returned))
	}
}

func assertBudgetRunStop(t *testing.T, result runner.RunResult, err error) {
	t.Helper()
	if result.Stop != runner.RunHeldFailure || len(result.Applied) != 1 ||
		result.Applied[0].State.Change.Slug != "alpha" || result.Stopped == nil ||
		result.Stopped.State.Change.Slug != "gamma" || result.Stopped.State.ClaimOID == "" {
		t.Fatalf("fixture Run ended %q with %d applied and stopped=%t: %v",
			result.Stop, len(result.Applied), result.Stopped != nil, err)
	}
	code, subject, _ := contracts.ErrorCode(err)
	var exit *exec.ExitError
	if code != "P2-01" || subject != "BET-002" ||
		!strings.Contains(err.Error(), "refs/fireweed/attempts/beta/1") ||
		!errors.As(err, &exit) || exit.ExitCode() != 17 {
		t.Fatalf("Run did not retain the blocked verification and early exit causes: %v", err)
	}
}
