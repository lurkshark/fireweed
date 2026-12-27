package evals_test

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/lurkshark/fireweed/packages/checks"
	"github.com/lurkshark/fireweed/packages/contracts"
	"github.com/lurkshark/fireweed/packages/project"
)

const (
	conditionalID      = "CUE-001"
	conditionalClass   = "qa.Glossary.CUE-001"
	conditionalName    = "TestResolveTerm"
	conditionalSibling = `<testcase classname="qa.Scene" name="CUE-001_scene_basics"/>`
	conditionalGuard   = `<skipped message="availability guard was false: glossary command unavailable"/>`
	conditionalError   = `<error message="glossary returned an invalid entry">resolve failed</error>`
)

func conditionalDeclaration() project.ConditionalCase {
	return project.ConditionalCase{
		Module: "cue", ID: conditionalID, Classname: conditionalClass, Name: conditionalName,
		Change: "add-scene-lookup", Requires: "add-glossary-command", Reason: "Lookup needs the glossary command.",
	}
}

func conditionalTestcase(classname, name, outcome string) string {
	return fmt.Sprintf(`<testcase classname="%s" name="%s" time="0.25">%s</testcase>`, classname, name, outcome)
}

func conditionalReport(t *testing.T, cases ...string) checks.Report {
	t.Helper()
	specs := []contracts.Item{{ID: conditionalID}, {ID: "CUE-002"}}
	data := []byte(`<testsuite>` + strings.Join(cases, "") + `</testsuite>`)
	report, err := checks.ParseJUnit(data, specs)
	if err != nil {
		t.Fatalf("parse fixture JUnit: %v", err)
	}
	return report
}

func requireConditionalError(t *testing.T, err error, code string, declaration project.ConditionalCase) {
	t.Helper()
	if got, subject, ok := contracts.ErrorCode(err); !ok || got != code || subject != declaration.ID {
		t.Errorf("conditional check error = %v (%q, %q); want %s for %s", err, got, subject, code, declaration.ID)
	}
	if err == nil {
		return
	}
	for _, field := range []string{declaration.Change, declaration.Requires, declaration.Classname, declaration.Name} {
		if !strings.Contains(err.Error(), field) {
			t.Errorf("conditional check error %q does not identify %q", err, field)
		}
	}
}

func requireConditionalResult(t *testing.T, results []checks.ConditionalCaseResult, declaration project.ConditionalCase, original checks.Case, deferred bool) {
	t.Helper()
	for _, result := range results {
		if result.Declaration == declaration {
			if result.Deferred != deferred || !reflect.DeepEqual(result.Case, original) {
				t.Errorf("conditional result = %#v; want case %#v and Deferred=%t", result, original, deferred)
			}
			return
		}
	}
	t.Errorf("no result for declaration %#v in %#v", declaration, results)
}

func Test_CHK_090_ConditionalCaseRequiresExactUniqueReferencingMatch(t *testing.T) {
	const otherClass = "qa.Other.CUE-002"
	for _, tc := range []struct {
		name, classname string
		cases           []string
	}{
		{name: "missing", classname: conditionalClass},
		{name: "renamed with same ID", classname: conditionalClass, cases: []string{
			conditionalTestcase(conditionalClass, conditionalName+"Renamed", ""),
		}},
		{name: "same name and ID in another class", classname: conditionalClass, cases: []string{
			conditionalTestcase("qa.Other.CUE-001", conditionalName, ""),
		}},
		{name: "ambiguous exact matches", classname: conditionalClass, cases: []string{
			conditionalTestcase(conditionalClass, conditionalName, ""),
			conditionalTestcase(conditionalClass, conditionalName, conditionalGuard),
		}},
		{name: "exact match maps to a different ID", classname: otherClass, cases: []string{
			conditionalTestcase(otherClass, conditionalName, ""),
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			declaration := conditionalDeclaration()
			declaration.Classname = tc.classname
			report := conditionalReport(t, append([]string{conditionalSibling}, tc.cases...)...)
			_, err := checks.RequireConditionalCases(report, []project.ConditionalCase{declaration})
			requireConditionalError(t, err, "C10", declaration)
		})
	}
}

func Test_CHK_090_ConditionalCheckEnforcesEachDeclaration(t *testing.T) {
	present := conditionalDeclaration()
	present.Due = true
	absent := present
	absent.Name = "TestResolveAlias"
	assertion := conditionalTestcase(present.Classname, present.Name, "")
	report := conditionalReport(t, conditionalSibling, assertion)
	results, err := checks.RequireConditionalCases(report, []project.ConditionalCase{present, absent})
	requireConditionalError(t, err, "C10", absent)
	if len(results) != 2 {
		t.Errorf("got %d results, want one per declaration", len(results))
	}
	requireConditionalResult(t, results, present, report.Cases[1], false)
	requireConditionalResult(t, results, absent, checks.Case{}, false)
}

func Test_CHK_091_OnlyPendingMatchingSkipsAreDeferred(t *testing.T) {
	deferred := conditionalDeclaration()
	executed := project.ConditionalCase{
		Module: "cue", ID: "CUE-002", Classname: "qa.Glossary.CUE-002", Name: conditionalName,
		Change: "add-scene-listing", Requires: "add-glossary-command", Reason: "Listing needs the glossary command.",
	}
	cases := []string{
		conditionalTestcase(deferred.Classname, deferred.Name, conditionalGuard),
		conditionalTestcase(executed.Classname, executed.Name, ""),
		conditionalSibling,
		`<testcase classname="qa.Scene" name="CUE-002_scene_basics"/>`,
		`<testcase classname="qa.Scene" name="CUE-001_ordinary_skip"><skipped/></testcase>`,
	}
	report, original := conditionalReport(t, cases...), conditionalReport(t, cases...)
	results, err := checks.RequireConditionalCases(report, []project.ConditionalCase{deferred, executed})
	if err != nil {
		t.Errorf("pending declarations with executed coverage: %v", err)
	}
	if len(results) != 2 {
		t.Errorf("got %d results, want one per declaration", len(results))
	}
	requireConditionalResult(t, results, deferred, original.Cases[0], true)
	requireConditionalResult(t, results, executed, original.Cases[1], false)
	if !reflect.DeepEqual(report, original) {
		t.Errorf("conditional check changed original JUnit report: %#v", report)
	}
	if err := checks.RequireCoverage(report, []contracts.Item{{ID: conditionalID}, {ID: executed.ID}}); err != nil {
		t.Errorf("executed referencing siblings should supply coverage: %v", err)
	}
	requireFailFirstError(t, checks.RequireFailFirst(report, []string{conditionalID}, nil), conditionalID)
}

func Test_CHK_091_PassingPendingCaseStillRequiresExecutedSibling(t *testing.T) {
	declaration := conditionalDeclaration()
	report := conditionalReport(t, conditionalTestcase(declaration.Classname, declaration.Name, ""))
	if err := checks.RequireCoverage(report, []contracts.Item{{ID: declaration.ID}}); err != nil {
		t.Fatalf("passing fixture must satisfy ordinary coverage: %v", err)
	}

	results, err := checks.RequireConditionalCases(report, []project.ConditionalCase{declaration})
	requireConditionalError(t, err, "C10", declaration)
	requireConditionalResult(t, results, declaration, report.Cases[0], false)
}

func Test_CHK_091_DeferredSkipSuppliesNeitherCoverageNorFailFirst(t *testing.T) {
	declaration := conditionalDeclaration()
	for _, tc := range []struct{ name, sibling string }{
		{name: "only deferred skip"},
		{name: "ordinary skipped sibling", sibling: `<testcase name="CUE-001_other"><skipped/></testcase>`},
		{name: "executed case for another ID", sibling: `<testcase name="CUE-002_other"/>`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			report := conditionalReport(t, conditionalTestcase(declaration.Classname, declaration.Name, conditionalGuard), tc.sibling)
			_, err := checks.RequireConditionalCases(report, []project.ConditionalCase{declaration})
			requireConditionalError(t, err, "C10", declaration)
			requireDiagnosticError(t, checks.RequireCoverage(report, []contracts.Item{{ID: conditionalID}}), "C10", conditionalID)
			requireFailFirstError(t, checks.RequireFailFirst(report, []string{conditionalID}, nil), conditionalID)
		})
	}
}

func Test_CHK_091_PendingFailuresRemainOrdinaryFailureEvidence(t *testing.T) {
	declaration := conditionalDeclaration()
	for _, tc := range []struct {
		name, assertion, sibling string
		deferred                 bool
	}{
		{name: "declared case errored", assertion: conditionalError, sibling: conditionalSibling},
		{name: "reachable sibling failed", assertion: conditionalGuard, sibling: `<testcase name="CUE-001_scene_basics"><failure/></testcase>`, deferred: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assertion := conditionalTestcase(declaration.Classname, declaration.Name, tc.assertion)
			report := conditionalReport(t, assertion, tc.sibling)
			original := conditionalReport(t, assertion, tc.sibling).Cases[0]
			results, err := checks.RequireConditionalCases(report, []project.ConditionalCase{declaration})
			if err != nil {
				t.Errorf("pending declaration with executed sibling: %v", err)
			}
			requireConditionalResult(t, results, declaration, original, tc.deferred)
			requireDiagnosticError(t, checks.RequirePass(report, []contracts.Item{{ID: conditionalID}}), "E01", conditionalID)
			if err := checks.RequireFailFirst(report, []string{conditionalID}, nil); err != nil {
				t.Errorf("executed failure must still supply fail-first evidence: %v", err)
			}
		})
	}
}

func Test_CHK_092_DueConditionalCaseMustExecuteAndPass(t *testing.T) {
	declaration := conditionalDeclaration()
	declaration.Due = true
	for _, tc := range []struct{ name, outcome, code string }{
		{name: "false availability guard", outcome: conditionalGuard, code: "C10"},
		{name: "JUnit error", outcome: conditionalError, code: "E01"},
		{name: "assertion failure", outcome: `<failure message="resolved the wrong term"/>`, code: "E01"},
		{name: "executed pass"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assertion := conditionalTestcase(declaration.Classname, declaration.Name, tc.outcome)
			otherClass := conditionalTestcase("qa.Other.CUE-001", declaration.Name, "")
			report := conditionalReport(t, conditionalSibling, otherClass, assertion)
			original := conditionalReport(t, conditionalSibling, otherClass, assertion)
			results, err := checks.RequireConditionalCases(report, []project.ConditionalCase{declaration})
			if tc.code != "" {
				requireConditionalError(t, err, tc.code, declaration)
			} else if err != nil {
				t.Errorf("due case passed: %v", err)
			}
			if len(results) != 1 {
				t.Errorf("got %d results, want one for declared case", len(results))
			}
			requireConditionalResult(t, results, declaration, original.Cases[2], false)
			if !reflect.DeepEqual(report, original) {
				t.Errorf("conditional check changed original JUnit report: %#v", report)
			}
		})
	}
}
