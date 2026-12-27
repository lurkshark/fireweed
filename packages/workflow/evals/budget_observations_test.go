package evals_test

import (
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lurkshark/fireweed/packages/contracts"
	"github.com/lurkshark/fireweed/packages/project"
	"github.com/lurkshark/fireweed/packages/workflow"
)

const budgetEvalFile = "packages/cue/evals/weight.txt"
const budgetStubFile = "packages/cue/internal/stub.txt"

const budgetEvalHook = `#!/bin/sh
set -eu
printf 'evaluated %s\n' "$1"
printf 'fixture stderr for %s\n' "$1" >&2
case "$1" in
  cue)
    status=0 failure=''
    if [ ! -f packages/cue/internal/ready ]; then
      status=1 failure='<failure message="implementation pending"/>'
    fi
    {
      printf '<testsuite><testcase name="CUE-005 original" time="2.5">%s</testcase>' "$failure"
      n=1
      while [ "$n" -le 16 ]; do
        printf '<testcase name="CUE-005 variant %d"/>' "$n"
        n=$((n + 1))
      done
      printf '<testcase name="CUE-006 retained"/></testsuite>'
    } > "$2"
    exit "$status"
    ;;
  beta) printf '<testsuite><testcase name="BET-001" time="1.5"/></testsuite>' > "$2" ;;
  gamma) printf '<testsuite><testcase name="GAM-001" time="1000"/></testsuite>' > "$2" ;;
  *) exit 2 ;;
esac
`

func budgetFixture(t *testing.T) string {
	t.Helper()
	root := blockFixture(t, "audit:\n  enabled: false\nbudgets:\n  verify_time: 3500ms\n", "", "", "", "")
	git(t, root, "mv", "packages/alpha", "packages/cue")
	ids := strings.NewReplacer("ALP-001", "CUE-005", "ALP-002", "CUE-006")
	const spec = "packages/cue/SPEC.md"
	specText := strings.NewReplacer("name: alpha", "name: cue", "id_prefix: ALP", "id_prefix: CUE").Replace(readFile(t, root, spec))
	write(t, root, spec, ids.Replace(specText))
	const dependent = "packages/beta/SPEC.md"
	write(t, root, dependent, strings.Replace(readFile(t, root, dependent), "depends_on: [alpha]", "depends_on: [cue]", 1))
	editRecoveryChange(t, root, func(doc *contracts.Document) {
		doc.Frontmatter["module"] = "cue"
		doc.Frontmatter["bases"] = map[string]string{"CUE-005": contracts.SpecHash(contracts.Item{ID: "CUE-005", Body: oldClause})}
		doc.Body = ids.Replace(doc.Body)
	})
	write(t, root, ".fireweed/eval.sh", budgetEvalHook)
	write(t, root, budgetEvalFile, strings.Repeat("eval line\n", 380))
	commit(t, root, "approve the budget fixture")
	return root
}

func budgetNumber(value float64) *float64 { return &value }

func cueModuleBudgets(disposableLines int, ratio *float64, ratioExceeded bool) []workflow.BudgetObservation {
	return []workflow.BudgetObservation{
		{Code: "B02", Modules: []string{"cue"}, SpecID: "CUE-005", Observed: budgetNumber(17), Limit: 15, Exceeded: true},
		{Code: "B02", Modules: []string{"cue"}, SpecID: "CUE-006", Observed: budgetNumber(1), Limit: 15},
		{Code: "B03", Modules: []string{"cue"}, Observed: ratio, Limit: 4, Exceeded: ratioExceeded,
			EvalLines: 380, DisposableLines: disposableLines},
	}
}

func assertBudgetObservations(t *testing.T, got, want []workflow.BudgetObservation) {
	t.Helper()
	if len(got) != len(want) {
		t.Errorf("budget observations = %+v, want %d observations", got, len(want))
		if len(got) == 0 {
			return
		}
	}
	for _, expected := range want {
		var matches int
		for _, observation := range got {
			if observation.Code != expected.Code || observation.SpecID != expected.SpecID ||
				!slices.Equal(slices.Sorted(slices.Values(observation.Modules)), expected.Modules) {
				continue
			}
			matches++
			if !reflect.DeepEqual(observation.Observed, expected.Observed) || observation.Limit != expected.Limit ||
				observation.Exceeded != expected.Exceeded || observation.EvalLines != expected.EvalLines ||
				observation.DisposableLines != expected.DisposableLines {
				t.Errorf("%s %v %s comparison = %v against %g, exceeded=%t, lines=%d/%d; want %v against %g, exceeded=%t, lines=%d/%d",
					expected.Code, expected.Modules, expected.SpecID, budgetValue(observation.Observed), observation.Limit,
					observation.Exceeded, observation.EvalLines, observation.DisposableLines,
					budgetValue(expected.Observed), expected.Limit, expected.Exceeded, expected.EvalLines, expected.DisposableLines)
			}
		}
		if matches != 1 {
			t.Errorf("found %d observations for %s %v %s, want one", matches, expected.Code, expected.Modules, expected.SpecID)
		}
	}
}

func budgetValue(observed *float64) any {
	if observed == nil {
		return nil
	}
	return *observed
}

func budgetDiagnostics(diagnostics []project.Diagnostic) []project.Diagnostic {
	var budgets []project.Diagnostic
	for _, d := range diagnostics {
		if d.Code == "B01" || d.Code == "B02" || d.Code == "B03" {
			budgets = append(budgets, d)
		}
	}
	return budgets
}

func assertBudgetReports(t *testing.T, root, run, phase string, result workflow.Result, modules ...string) {
	t.Helper()
	if len(result.Reports) != len(modules) {
		t.Errorf("%s reports cover %d modules, want %v", phase, len(result.Reports), modules)
	}
	for _, module := range modules {
		report := result.Reports[module]
		var ids []string
		for _, c := range report.Cases {
			ids = append(ids, c.IDs...)
			want := "pass"
			if phase == "evals" && c.Name == "CUE-005 original" {
				want = "fail"
			}
			if c.Result != want {
				t.Errorf("%s case %s = %s, want %s", phase, c.Name, c.Result, want)
			}
		}
		wantIDs := []string{"BET-001"}
		if module == "cue" {
			wantIDs = append(slices.Repeat([]string{"CUE-005"}, 17), "CUE-006")
		}
		if len(report.Cases) != len(wantIDs) || !slices.Equal(ids, wantIDs) || report.Stdout != "evaluated "+module+"\n" ||
			report.Stderr != "fixture stderr for "+module+"\n" {
			t.Errorf("%s did not return all %s cases and hook output: %+v", phase, module, report)
		}
		file := filepath.Join(root, ".fireweed", "runs", run, phase, module+".json")
		if saved := readRetainedReport(t, file); !reflect.DeepEqual(saved, report) {
			t.Errorf("%s retained %s report = %+v, want %+v", phase, module, saved, report)
		}
	}
}

func Test_FLOW_173_VerifyAndDoneExposeMeasuredBudgetComparisons(t *testing.T) {
	root := budgetFixture(t)
	held := start(t, root)
	quickTime := workflow.BudgetObservation{Code: "B01", Modules: []string{"cue"}, Observed: budgetNumber(2.5), Limit: 3.5}
	checked, err := verify(root, true)
	if err != nil {
		t.Fatalf("evals Verify with no stub: %v", err)
	}
	assertBudgetObservations(t, checked.BudgetObservations, append(cueModuleBudgets(0, nil, true), quickTime))
	requireCostWarning(t, checked.Diagnostics, "B02", "CUE-005", "17", "15")
	requireCostWarning(t, checked.Diagnostics, "B03", "cue", "380/0", "4")
	if ds := budgetDiagnostics(checked.Diagnostics); len(ds) != 2 {
		t.Errorf("evals Verify warnings = %+v, want B02 for CUE-005 and B03 for cue only", ds)
	}

	write(t, root, budgetStubFile, strings.Repeat("stub\n", 14))
	evals, err := done(root)
	if err != nil || evals.State.Phase != "impl" {
		t.Fatalf("evals Done with an eval-heavy stub = phase %q, error %v", evals.State.Phase, err)
	}
	assertBudgetObservations(t, evals.BudgetObservations, append(cueModuleBudgets(14, budgetNumber(380.0/14), true), quickTime))
	requireCostWarning(t, evals.Diagnostics, "B02", "CUE-005", "17", "15")
	requireCostWarning(t, evals.Diagnostics, "B03", "cue", "380/14", "4")
	if ds := budgetDiagnostics(evals.Diagnostics); len(ds) != 2 {
		t.Errorf("evals Done warnings = %+v, want B02 for CUE-005 and B03 for cue only", ds)
	}
	assertBudgetReports(t, root, held.Run, "evals", evals, "cue")

	write(t, root, budgetStubFile, strings.Repeat("implementation\n", 99))
	write(t, root, "packages/cue/internal/ready", "ready\n")
	quick, err := verify(root, true)
	if err != nil {
		t.Fatalf("quick impl Verify: %v", err)
	}
	assertBudgetObservations(t, quick.BudgetObservations, append(cueModuleBudgets(100, budgetNumber(3.8), false), quickTime))
	requireCostWarning(t, quick.Diagnostics, "B02", "CUE-005", "17", "15")
	if ds := budgetDiagnostics(quick.Diagnostics); len(ds) != 1 {
		t.Errorf("quick impl warnings = %+v, want only the still-exceeded CUE-005 budget", ds)
	}

	impl, err := done(root)
	if err != nil || impl.State.Phase != "applied" {
		t.Fatalf("impl Done = phase %q, error %v", impl.State.Phase, err)
	}
	assertBudgetObservations(t, impl.BudgetObservations, append(cueModuleBudgets(100, budgetNumber(3.8), false),
		workflow.BudgetObservation{Code: "B01", Modules: []string{"beta", "cue"}, Observed: budgetNumber(4), Limit: 3.5, Exceeded: true},
		workflow.BudgetObservation{Code: "B02", Modules: []string{"beta"}, SpecID: "BET-001", Observed: budgetNumber(1), Limit: 15},
		workflow.BudgetObservation{Code: "B03", Modules: []string{"beta"}, Observed: budgetNumber(0), Limit: 4},
	))
	requireCostWarning(t, impl.Diagnostics, "B01", "4", "3.5")
	requireCostWarning(t, impl.Diagnostics, "B02", "CUE-005", "17", "15")
	if ds := budgetDiagnostics(impl.Diagnostics); len(ds) != 2 {
		t.Errorf("impl Done warnings = %+v, want only B01 and B02 for CUE-005", ds)
	}
	assertBudgetReports(t, root, held.Run, "impl", impl, "cue", "beta")
}

func Test_FLOW_174_CostsKeepPhaseObservationsAndReadOldSnapshots(t *testing.T) {
	root := budgetFixture(t)
	held := start(t, root)
	old := workflow.CostSnapshot{
		Run: "old-run", Phase: "evals", RecordedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		Modules:     []workflow.ModuleCost{{Module: "gamma", Seconds: 2, CasesPerSpec: map[string]int{"GAM-001": 1}, EvalLines: 7}},
		Diagnostics: []project.Diagnostic{{Code: "B03", Path: "packages/gamma", Message: "gamma: old ratio warning", Warning: true}},
	}
	write(t, root, ".fireweed/runs/old-run/evals/costs.json", `{
  "Run": "old-run",
  "Phase": "evals",
  "RecordedAt": "2026-01-01T00:00:00Z",
  "Modules": [{"Module":"gamma","Seconds":2,"CasesPerSpec":{"GAM-001":1},"EvalLines":7,"DisposableLines":0}],
  "Diagnostics": [{"Code":"B03","Path":"packages/gamma","Message":"gamma: old ratio warning","Warning":true}]
}`)
	checked, err := verify(root, true)
	if err != nil {
		t.Fatalf("evals Verify: %v", err)
	}
	before, err := workflow.Costs(root)
	if err != nil || len(before) != 2 {
		t.Fatalf("Costs after Verify = %+v, error %v; want old snapshot and current evals snapshot", before, err)
	}
	if !reflect.DeepEqual(before[0], old) {
		t.Errorf("legacy snapshot = %+v, want %+v with no observations", before[0], old)
	}
	assertBudgetSnapshot(t, before[1], held.Run, "evals", checked)

	write(t, root, budgetStubFile, strings.Repeat("stub\n", 14))
	evals, err := done(root)
	if err != nil || evals.State.Phase != "impl" {
		t.Fatalf("evals Done = phase %q, error %v", evals.State.Phase, err)
	}
	if err := workflow.Release(root, "manual"); err != nil {
		t.Fatal(err)
	}
	const config = "fireweed.yaml"
	revised := strings.Replace(readFile(t, root, config), "verify_time: 3500ms", "verify_time: 5s\n  cases_per_spec: 18\n  eval_ratio: 30.5", 1)
	write(t, root, config, revised)
	commit(t, root, "approve revised budgets before implementation")
	if resumed := start(t, root); resumed.Run != held.Run || resumed.Phase != "impl" {
		t.Fatalf("resumed phase/run = %s/%s, want impl/%s", resumed.Phase, resumed.Run, held.Run)
	}
	write(t, root, "packages/cue/internal/ready", "ready\n")
	impl, err := done(root)
	if err != nil || impl.State.Phase != "applied" {
		t.Fatalf("impl Done under revised budgets = phase %q, error %v", impl.State.Phase, err)
	}
	if ds := budgetDiagnostics(impl.Diagnostics); len(ds) != 0 {
		t.Errorf("impl Done under revised budgets returned warnings: %+v", ds)
	}
	assertBudgetObservations(t, impl.BudgetObservations, []workflow.BudgetObservation{
		{Code: "B01", Modules: []string{"beta", "cue"}, Observed: budgetNumber(4), Limit: 5},
		{Code: "B02", Modules: []string{"cue"}, SpecID: "CUE-005", Observed: budgetNumber(17), Limit: 18},
		{Code: "B02", Modules: []string{"cue"}, SpecID: "CUE-006", Observed: budgetNumber(1), Limit: 18},
		{Code: "B02", Modules: []string{"beta"}, SpecID: "BET-001", Observed: budgetNumber(1), Limit: 18},
		{Code: "B03", Modules: []string{"cue"}, Observed: budgetNumber(380.0 / 15), Limit: 30.5, EvalLines: 380, DisposableLines: 15},
		{Code: "B03", Modules: []string{"beta"}, Observed: budgetNumber(0), Limit: 30.5},
	})

	retained, err := workflow.Costs(root)
	if err != nil || len(retained) != 3 {
		t.Fatalf("Costs after Done = %+v, error %v; want legacy, replaced evals, and impl snapshots", retained, err)
	}
	if !reflect.DeepEqual(retained[0], old) {
		t.Errorf("legacy snapshot changed: %+v, want %+v", retained[0], old)
	}
	assertBudgetSnapshot(t, retained[1], held.Run, "evals", evals)
	assertBudgetSnapshot(t, retained[2], held.Run, "impl", impl)
	if reflect.DeepEqual(retained[1].Modules, before[1].Modules) {
		t.Error("evals Done should replace the measurements taken before the stub was added")
	}

	write(t, root, config, strings.Replace(revised, "cases_per_spec: 18", "cases_per_spec: 2", 1))
	write(t, root, budgetEvalFile, "later eval\n")
	write(t, root, budgetStubFile, "later\nimplementation\n")
	after, err := workflow.Costs(root)
	if err != nil || !reflect.DeepEqual(after, retained) {
		t.Errorf("Costs changed after live budgets and source edits: before %+v, after %+v, error %v", retained, after, err)
	}
}

func assertBudgetSnapshot(t *testing.T, saved workflow.CostSnapshot, run, phase string, result workflow.Result) {
	t.Helper()
	if saved.Run != run || saved.Phase != phase || saved.RecordedAt.IsZero() || !reflect.DeepEqual(saved.Modules, result.Costs) {
		t.Errorf("saved %s snapshot = %+v, want run %s with costs %+v", phase, saved, run, result.Costs)
	}
	if len(saved.BudgetObservations) == 0 || !reflect.DeepEqual(saved.BudgetObservations, result.BudgetObservations) {
		t.Errorf("saved %s observations = %+v, want the returned comparisons %+v", phase, saved.BudgetObservations, result.BudgetObservations)
	}
	if !reflect.DeepEqual(saved.Diagnostics, budgetDiagnostics(result.Diagnostics)) {
		t.Errorf("saved %s diagnostics = %+v, want returned budget warnings %+v", phase, saved.Diagnostics, budgetDiagnostics(result.Diagnostics))
	}
}
