package evals_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/lurkshark/fireweed/packages/checks"
	"github.com/lurkshark/fireweed/packages/contracts"
	"github.com/lurkshark/fireweed/packages/project"
	"github.com/lurkshark/fireweed/packages/workflow"
)

const (
	sceneChange      = "scene-lookup"
	scenePath        = "changes/0001-scene-lookup.md"
	glossaryChange   = "glossary"
	glossaryPath     = "changes/0002-glossary.md"
	glossaryCommand  = "packages/beta/internal/glossary"
	sceneBehavior    = "packages/alpha/internal/scene"
	sceneEvalMode    = "packages/alpha/evals/scene-mode"
	sceneRequirement = "ALP-003"
	sceneCaseClass   = "fixture.Scene.ALP-003"
	sceneCaseName    = "TestLookupGlossary"
	sceneCaseReason  = "Scene lookup needs the glossary command."
	correctGlossary  = "printf 'scene term\\n'\n"
)

type conditionalFixture struct {
	root, observations string
}

func newConditionalFixture(t *testing.T, dependents string) conditionalFixture {
	t.Helper()
	root := blockFixture(t, "audit:\n  enabled: false\nverify_dependents: "+dependents+"\n", "", "", "", "")
	observations := t.TempDir()
	if err := os.Remove(filepath.Join(root, pendingCommitChange)); err != nil {
		t.Fatal(err)
	}
	write(t, root, scenePath, `---
module: alpha
conditional_cases:
  - id: new:scene
    classname: fixture.Scene.ALP-003
    name: TestLookupGlossary
    requires: glossary
    reason: Scene lookup needs the glossary command.
---

## Motivation
Scene readers need to open a scene and resolve its glossary terms.

## Interface

## Added

### new:scene
Scene lookup MUST open a scene and resolve its glossary terms.

## Modified

## Removed

## Decisions
`)
	eligibilityChange(t, root, 2, glossaryChange, "beta", "", "")
	// Alpha is a direct dependent of beta, so "direct" also selects the due module.
	for _, edit := range []struct{ file, before, after string }{
		{"packages/alpha/SPEC.md", "depends_on: []", "depends_on: [beta]"},
		{"packages/beta/SPEC.md", "depends_on: [alpha]", "depends_on: []"},
		{"packages/gamma/SPEC.md", "depends_on: [beta]", "depends_on: [alpha]"},
	} {
		write(t, root, edit.file, strings.Replace(readFile(t, root, edit.file), edit.before, edit.after, 1))
	}
	write(t, root, ".gitignore", readFile(t, root, ".gitignore")+"changes/archive/0003-live-only.md\n")
	write(t, root, ".fireweed/eval.sh", fmt.Sprintf("#!/bin/sh\nset -eu\nobservations=%q\n", observations)+`
printf '%s\n' "$1" >> "$observations/calls"
printf 'evaluated %s\n' "$1"
printf 'fixture hook stderr for %s\n' "$1" >&2
case "$1" in
  beta)  printf '<testsuite><testcase name="BET-001"/></testsuite>' > "$2"; exit 0 ;;
  gamma) printf '<testsuite><testcase name="GAM-001"/><testcase name="GAM-001 glossary help"/></testsuite>' > "$2"; exit 0 ;;
  alpha) ;;
  *) exit 2 ;;
esac

status=0
mode=normal
if [ -f packages/alpha/evals/scene-mode ]; then mode=$(cat packages/alpha/evals/scene-mode); fi
printf '<testsuite><testcase name="ALP-001"/><testcase name="ALP-001 unrelated skip"><skipped/></testcase>' > "$2"
if [ "$mode" != no-baseline ]; then
  printf '<testcase name="ALP-002"/>' >> "$2"
fi
if [ "$mode" != no-scene ]; then
  reachable=''
  if [ "$mode" != already-passes ] && [ ! -f packages/alpha/internal/scene ]; then
    reachable='<failure message="scene implementation is unavailable"/>'
    status=1
  fi
  printf '<testcase name="ALP-003 reachable scene">%s</testcase>' "$reachable" >> "$2"
fi
if [ ! -f "$observations/omit-lookup" ]; then
  lookup=''
  if [ ! -f packages/beta/internal/glossary ]; then
    lookup='<skipped message="glossary command unavailable"/>'
  elif [ "$(sh packages/beta/internal/glossary key)" != "scene term" ]; then
    lookup='<failure message="glossary returned the wrong term"/>'
    status=1
  fi
  printf '<testcase classname="fixture.Scene.ALP-003" name="TestLookupGlossary">%s</testcase>' "$lookup" >> "$2"
fi
printf '</testsuite>' >> "$2"
exit "$status"
`)
	write(t, root, ".fireweed/boundaries.sh", fmt.Sprintf("#!/bin/sh\nprintf 'boundaries\\n' >> %q\n",
		filepath.Join(observations, "calls")))
	readyEligibilityFixture(t, root)
	return conditionalFixture{root, observations}
}

func (f conditionalFixture) start(t *testing.T, slug, phase string) workflow.State {
	t.Helper()
	state, err := workflow.Start(f.root, slug)
	if err != nil || state.Phase != phase {
		t.Fatalf("Start(%s) = phase %q, error %v; want %s", slug, state.Phase, err, phase)
	}
	return state
}

func (f conditionalFixture) step(slug string, quick, complete bool) (workflow.Result, error) {
	req := request(f.root)
	req.Change, req.Quick = slug, quick
	if complete {
		return workflow.Done(context.Background(), req)
	}
	return workflow.Verify(context.Background(), req)
}

func (f conditionalFixture) applyScene(t *testing.T) workflow.Result {
	t.Helper()
	f.start(t, sceneChange, "evals")
	if result, err := f.step(sceneChange, false, true); err != nil || result.State.Phase != "impl" {
		t.Fatalf("scene evals Done = phase %q, error %v", result.State.Phase, err)
	}
	write(t, f.root, sceneBehavior, "ready scene\n")
	result, err := f.step(sceneChange, false, true)
	if err != nil || result.State.Phase != "applied" {
		t.Fatalf("scene impl Done = phase %q, error %v", result.State.Phase, err)
	}
	return result
}

func sceneDeclaration(due bool) project.ConditionalCase {
	return project.ConditionalCase{
		Change: sceneChange, Module: "alpha", ID: sceneRequirement,
		Classname: sceneCaseClass, Name: sceneCaseName, Requires: glossaryChange, Reason: sceneCaseReason, Due: due,
	}
}

func assertSceneCase(t *testing.T, result workflow.Result, due, deferred bool, outcome string) {
	t.Helper()
	want := sceneDeclaration(due)
	var junit checks.Case
	for _, c := range result.Reports["alpha"].Cases {
		if c.Name == want.Name && c.Classname == want.Classname {
			junit = c
		}
	}
	if junit.Result != outcome || (outcome != "" && !slices.Contains(junit.IDs, want.ID)) {
		t.Errorf("JUnit testcase = %+v, want %q outcome and mapping to %s when present", junit, outcome, want.ID)
	}
	var records []checks.ConditionalCaseResult
	for _, record := range result.ConditionalCases {
		if record.Declaration.Module == "alpha" {
			records = append(records, record)
		}
	}
	if len(records) != 1 || records[0].Declaration != want ||
		records[0].Deferred != deferred || !reflect.DeepEqual(records[0].Case, junit) {
		t.Errorf("conditional results = %+v, want declaration %+v, deferred=%t, testcase %+v", records, want, deferred, junit)
	}
}

func assertSceneCaseError(t *testing.T, operation string, err error, code string) {
	t.Helper()
	assertErrorCode(t, operation, err, code)
	_, subject, _ := contracts.ErrorCode(err)
	if subject != sceneRequirement {
		t.Errorf("%s error subject = %q; want %s", operation, subject, sceneRequirement)
	}
	for _, term := range []string{sceneChange, glossaryChange, sceneCaseClass, sceneCaseName} {
		if err == nil || !strings.Contains(err.Error(), term) {
			t.Errorf("%s error %v does not identify %q", operation, err, term)
		}
	}
}

func (f conditionalFixture) assertRetainedAlpha(t *testing.T, result workflow.Result, run, phase string) {
	t.Helper()
	file := filepath.Join(f.root, ".fireweed", "runs", run, phase, "alpha.json")
	if _, err := os.Stat(file); err != nil {
		t.Errorf("retained alpha report for %s/%s: %v", run, phase, err)
		return
	}
	got := readRetainedReport(t, file)
	if want := result.Reports["alpha"]; !reflect.DeepEqual(got, want) ||
		strings.TrimSpace(got.Stdout) != "evaluated alpha" ||
		strings.TrimSpace(got.Stderr) != "fixture hook stderr for alpha" {
		t.Errorf("retained alpha report = %+v; want returned report %+v with fixture hook output", got, want)
	}
}

func Test_FLOW_170_ConditionalVerificationPreservesCoverageAndFailFirst(t *testing.T) {
	f := newConditionalFixture(t, "none")
	held := f.start(t, sceneChange, "evals")
	pending := readFile(t, f.root, scenePath)
	for _, tc := range []struct{ mode, code, id string }{
		{"no-scene", "C10", sceneRequirement},
		{"no-baseline", "C10", "ALP-002"},
		{"already-passes", "P2-01", sceneRequirement},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			write(t, f.root, sceneEvalMode, tc.mode+"\n")
			for _, complete := range []bool{false, true} {
				operation := "Verify"
				if complete {
					operation = "Done"
				}
				result, err := f.step(sceneChange, true, complete)
				if tc.mode == "no-scene" {
					assertSceneCaseError(t, operation, err, tc.code)
				} else {
					assertErrorCode(t, operation, err, tc.code)
					if _, subject, _ := contracts.ErrorCode(err); subject != tc.id {
						t.Errorf("%s error subject = %q; want %s", operation, subject, tc.id)
					}
				}
				assertSceneCase(t, result, false, true, "skip")
				assertDoneStillHeld(t, f.root, held, pending)
			}
		})
	}

	write(t, f.root, sceneEvalMode, "normal\n")
	for _, complete := range []bool{false, true} {
		result, err := f.step(sceneChange, true, complete)
		if err != nil {
			t.Fatalf("reachable scene failure with a deferred glossary case (Done=%t): %v", complete, err)
		}
		assertSceneCase(t, result, false, true, "skip")
		if !slices.ContainsFunc(result.Reports["alpha"].Cases, func(c checks.Case) bool {
			return c.Name == "ALP-003 reachable scene" && c.Result == "fail" && slices.Contains(c.IDs, sceneRequirement)
		}) {
			t.Error("report lost the genuine fail-first result for the reachable scene")
		}
		if complete && (result.State.Phase != "impl" || head(t, f.root) == held.Head) {
			t.Error("successful evals Done did not advance to impl")
		}
		f.assertRetainedAlpha(t, result, held.Run, "evals")
	}
}

func Test_FLOW_170_ConditionalVerificationUsesApprovedDeclarations(t *testing.T) {
	f := newConditionalFixture(t, "none")
	// The command can already be available while its change is still queued.
	write(t, f.root, glossaryCommand, correctGlossary)
	commit(t, f.root, "fixture command available before prerequisite application")
	held := f.start(t, sceneChange, "evals")
	pending := readFile(t, f.root, scenePath)

	// This valid live declaration is outside the held projection. The fixture
	// ignores the archive file in Git so the zone check cannot mask source selection.
	write(t, f.root, "changes/archive/0003-live-only.md", `---
module: alpha
phase: applied
fixes: [ALP-002]
conditional_cases:
  - id: ALP-002
    classname: fixture.Scene
    name: TestLiveOnly
    requires: glossary
    reason: This assertion uses the glossary.
---
`)
	declarations, err := project.ConditionalCases(f.root, scenePath, false)
	if err != nil || !slices.ContainsFunc(declarations, func(c project.ConditionalCase) bool {
		return c.Change == "live-only"
	}) {
		t.Fatalf("live registry does not contain the competing declaration: %v, %v", declarations, err)
	}
	result, err := f.step(sceneChange, true, false)
	if err != nil {
		t.Fatalf("Verify of the approved scene projection: %v", err)
	}
	assertSceneCase(t, result, false, false, "pass")
	assertDoneStillHeld(t, f.root, held, pending)
}

func Test_FLOW_025_GlossaryImplActivatesDeclaredCasesOnce(t *testing.T) {
	for _, mode := range []string{"none", "direct"} {
		t.Run(mode, func(t *testing.T) {
			f := newConditionalFixture(t, mode)
			// Gamma is outside both ordinary selections and also awaits the glossary.
			write(t, f.root, "changes/archive/0000-glossary-help.md", `---
module: gamma
phase: applied
fixes: [GAM-001]
conditional_cases:
  - id: GAM-001
    classname: ""
    name: GAM-001 glossary help
    requires: glossary
    reason: Help includes the glossary command.
---
`)
			readyEligibilityFixture(t, f.root)
			assertSceneCase(t, f.applyScene(t), false, true, "skip")
			held := f.start(t, glossaryChange, "impl")
			pending := readFile(t, f.root, glossaryPath)
			write(t, f.observations, "calls", "")
			quick, err := f.step(glossaryChange, true, false)
			if err != nil || len(quick.Reports) != 1 || len(quick.Reports["beta"].Cases) != 1 ||
				len(quick.ConditionalCases) != 0 {
				t.Errorf("quick glossary Verify = reports %v, conditional results %v, error %v",
					quick.Reports, quick.ConditionalCases, err)
			}
			assertDoneHooks(t, f.observations, "beta")

			for _, tc := range []struct {
				name, command, outcome, code string
			}{
				{"unavailable", "", "skip", "C10"},
				{"missing", correctGlossary, "", "C10"},
				{"failure", "printf 'wrong term\\n'\n", "fail", "E01"},
			} {
				t.Run(tc.name, func(t *testing.T) {
					if tc.command != "" {
						write(t, f.root, glossaryCommand, tc.command)
					}
					omit := filepath.Join(f.observations, "omit-lookup")
					if tc.name == "missing" {
						write(t, f.observations, "omit-lookup", "")
						t.Cleanup(func() {
							if err := os.Remove(omit); err != nil {
								t.Error(err)
							}
						})
					}
					for _, complete := range []bool{false, true} {
						operation := "Verify"
						if complete {
							operation = "Done"
						}
						write(t, f.observations, "calls", "")
						result, err := f.step(glossaryChange, false, complete)
						assertSceneCaseError(t, operation, err, tc.code)
						calls := strings.Fields(readFile(t, f.observations, "calls"))
						modules := slices.DeleteFunc(calls, func(name string) bool { return name == "boundaries" })
						slices.Sort(modules)
						if !slices.Equal(modules, []string{"alpha", "beta", "gamma"}) {
							t.Errorf("%s ran module hooks %v, want alpha, beta and gamma once each", operation, modules)
						}
						assertSceneCase(t, result, true, false, tc.outcome)
						f.assertRetainedAlpha(t, result, held.Run, "impl")
						assertDoneStillHeld(t, f.root, held, pending)
					}
				})
			}

			write(t, f.root, glossaryCommand, correctGlossary)
			for _, complete := range []bool{false, true} {
				write(t, f.observations, "calls", "")
				result, err := f.step(glossaryChange, false, complete)
				if err != nil {
					t.Fatalf("corrected glossary (Done=%t): %v", complete, err)
				}
				assertDoneHooks(t, f.observations, "alpha", "beta", "gamma", "boundaries")
				assertSceneCase(t, result, true, false, "pass")
				if len(result.ConditionalCases) != 2 || !slices.ContainsFunc(result.ConditionalCases, func(c checks.ConditionalCaseResult) bool {
					return c.Declaration.Module == "gamma" && c.Declaration.Requires == glossaryChange && c.Declaration.Due &&
						!c.Deferred && c.Case.Name == "GAM-001 glossary help" && c.Case.Result == "pass"
				}) {
					t.Errorf("activation results = %+v; want the due Gamma case to pass alongside the scene case", result.ConditionalCases)
				}
				f.assertRetainedAlpha(t, result, held.Run, "impl")
				if !complete {
					assertDoneStillHeld(t, f.root, held, pending)
				} else if result.State.Phase != "applied" || git(t, f.root, "rev-parse", "HEAD^") != held.Head ||
					git(t, f.root, "show", "HEAD:"+glossaryCommand) != strings.TrimSpace(correctGlossary) {
					t.Error("Done did not apply the passing correction in one commit")
				}
			}
		})
	}
}

func Test_FLOW_171_ConditionalStatusSeparatesActivationFromExecution(t *testing.T) {
	for _, applied := range []string{"archive move", "verified application"} {
		t.Run(applied, func(t *testing.T) {
			f := newConditionalFixture(t, "none")
			deferred := status(t, f.root)
			queued := sceneDeclaration(false)
			queued.ID = "new:scene"
			if len(deferred.DeferredCases) != 1 || deferred.DeferredCases[0].ConditionalCase != queued ||
				deferred.DeferredCases[0].Evidence != nil || len(deferred.DueCases) != 0 {
				t.Errorf("Status before scene runs = deferred %+v, due %+v; want the queued scene declaration with no evidence",
					deferred.DeferredCases, deferred.DueCases)
			}
			f.applyScene(t)
			deferred = status(t, f.root)
			if len(deferred.DeferredCases) != 1 || deferred.DeferredCases[0].ConditionalCase != sceneDeclaration(false) ||
				len(deferred.DueCases) != 0 {
				t.Errorf("Status before glossary = deferred %+v, due %+v; want archived scene declaration still deferred",
					deferred.DeferredCases, deferred.DueCases)
			}
			f.start(t, glossaryChange, "impl")
			var evidence checks.Case
			if applied == "verified application" {
				write(t, f.root, glossaryCommand, correctGlossary)
				result, err := f.step(glossaryChange, false, true)
				if err != nil || result.State.Phase != "applied" {
					t.Fatalf("glossary Done = phase %q, error %v", result.State.Phase, err)
				}
				for _, c := range result.Reports["alpha"].Cases {
					if c.Name == sceneCaseName && c.Classname == sceneCaseClass {
						evidence = c
					}
				}
			} else {
				// A status reader can encounter an archive produced without local
				// reports for the prerequisite, even with implementation provenance.
				if err := workflow.Release(f.root, glossaryChange); err != nil {
					t.Fatal(err)
				}
				archivedImpl(t, f.root, "0002-glossary", "beta", "2026-10-01T00:00:00Z")
				if err := os.Remove(filepath.Join(f.root, glossaryPath)); err != nil {
					t.Fatal(err)
				}
				commit(t, f.root, "archive glossary without activation evidence")
			}
			due := status(t, f.root)
			if len(due.DueCases) != 1 || due.DueCases[0].ConditionalCase != sceneDeclaration(true) ||
				len(due.DeferredCases) != 0 {
				t.Errorf("Status after %s = due %+v, deferred %+v; want one due declaration", applied, due.DueCases, due.DeferredCases)
				return
			}
			got := due.DueCases[0].Evidence
			if applied == "verified application" {
				if got == nil || got.Result != "pass" || !reflect.DeepEqual(*got, evidence) {
					t.Errorf("Status execution evidence = %+v, want retained passing testcase %+v", got, evidence)
				}
			} else if got != nil && got.Result == "pass" {
				t.Errorf("Status inferred a pass from the archive: %+v", got)
			}
		})
	}
}
