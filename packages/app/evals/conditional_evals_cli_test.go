package evals_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lurkshark/fireweed/packages/checks"
	"github.com/lurkshark/fireweed/packages/contracts"
	"github.com/lurkshark/fireweed/packages/project"
	"github.com/lurkshark/fireweed/packages/workflow"
)

const (
	conditionalScene        = "scene-lookup"
	conditionalPrerequisite = "glossary"
	conditionalScenePath    = "changes/0001-scene-lookup.md"
	conditionalSceneArchive = "changes/archive/0001-scene-lookup.md"
	conditionalGlossaryPath = "changes/0002-glossary.md"
	conditionalRequirement  = "ALP-002"
	conditionalClass        = "fixture.Scene.ALP-002"
	conditionalName         = "TestLookupTerm"
	conditionalReason       = "Scene terms require the glossary command."
	conditionalLookup       = "packages/beta/internal/glossary"
	conditionalSceneMode    = "packages/alpha/evals/lookup-mode"
	conditionalSceneReady   = "packages/alpha/internal/scene"
)

func conditionalCLIProject(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	appPut(t, root, ".gitignore", ".fireweed/runs/\n")
	appPut(t, root, "fireweed.yaml", appFixtureConfig+`verify_dependents: none
hooks:
  eval: [sh, .fireweed/eval.sh, "{module}", "{report}"]
  boundaries: [sh, -c, "exit 0"]
audit:
  enabled: false
`)
	appPut(t, root, "packages/alpha/SPEC.md", authoringSpec)
	appPut(t, root, "packages/beta/SPEC.md", "---\nname: beta\nid_prefix: BET\n---\n\n## Specs\n\n### BET-001\nBeta MUST accept queries.\n")
	appPut(t, root, conditionalScenePath, fmt.Sprintf(`---
module: alpha
conditional_cases:
  - id: new:scene
    classname: %s
    name: %s
    requires: %s
    reason: %s
---

## Motivation
Readers need scenes with terms they can look up.

## Interface

## Added
### new:scene
Alpha MUST open a scene and resolve its glossary terms.

## Modified

## Removed

## Decisions
`, conditionalClass, conditionalName, conditionalPrerequisite, conditionalReason))
	listChange(t, root, filepath.Base(conditionalGlossaryPath), "beta", "")
	appPut(t, root, ".fireweed/eval.sh", `#!/bin/sh
set -eu
printf 'fixture hook for %s\n' "$1"
if [ "$1" = beta ]; then
  printf '<testsuite><testcase name="BET-001_Query"/></testsuite>' > "$2"
  exit 0
fi
test "$1" = alpha
status=0
{
  printf '<testsuite><testcase name="ALP-001_Baseline"/><testcase name="ALP-001_Optional"><skipped/></testcase>'
  if [ -f "`+conditionalSceneMode+`" ]; then
    reachable=''
    if [ ! -f "`+conditionalSceneReady+`" ]; then
      reachable='<failure message="scene did not open"/>'
      status=1
    fi
    printf '<testcase name="ALP-002_OpenScene">%s</testcase>' "$reachable"
    mode=$(cat "`+conditionalSceneMode+`")
    if [ "$mode" != absent ]; then
      name=`+conditionalName+`
      if [ "$mode" = rename ]; then name=TestRenamedLookup; fi
      result=''
      if [ ! -f "`+conditionalLookup+`" ] || [ "$(sh "`+conditionalLookup+`")" = unavailable ]; then
        result='<skipped message="lookup unavailable"/>'
      elif [ "$(sh "`+conditionalLookup+`")" != "scene term" ]; then
        result='<failure message="wrong glossary term"/>'
        status=1
      fi
      printf '<testcase classname="`+conditionalClass+`" name="%s">%s</testcase>' "$name" "$result"
    fi
  fi
  printf '</testsuite>'
} > "$2"
exit "$status"
`)
	cliGit(t, root, "init", "-q", "-b", "main")
	cliGit(t, root, "config", "user.name", "Conditional CLI Fixture")
	cliGit(t, root, "config", "user.email", "conditional-cli@example.invalid")
	cliCommit(t, root, "approve scene and glossary changes")
	return root
}

func startConditionalCLI(t *testing.T, root, slug, phase string) {
	t.Helper()
	if state, err := workflow.Start(root, slug); err != nil || state.Phase != phase {
		t.Fatalf("fixture Start(%s) phase=%q, want %s: %v", slug, state.Phase, phase, err)
	}
}

func doneConditionalCLI(root, slug string) (workflow.Result, error) {
	return workflow.Done(context.Background(), workflow.Request{Root: root, Change: slug, Timeout: 3 * time.Second})
}

func conditionalCLISceneReady(t *testing.T, root string) {
	t.Helper()
	startConditionalCLI(t, root, conditionalScene, "evals")
	appPut(t, root, conditionalSceneMode, "normal\n")
	if result, err := doneConditionalCLI(root, conditionalScene); err != nil || result.State.Phase != "impl" {
		t.Fatalf("fixture scene evals phase=%q: %v", result.State.Phase, err)
	}
	appPut(t, root, conditionalSceneReady, "ready\n")
}

func applyConditionalCLI(t *testing.T, root, slug string) {
	t.Helper()
	if result, err := doneConditionalCLI(root, slug); err != nil || result.State.Phase != "applied" {
		t.Fatalf("fixture apply %s: phase=%q error=%v", slug, result.State.Phase, err)
	}
}

func conditionalText(t *testing.T, text string, markers ...string) {
	t.Helper()
	for _, marker := range markers {
		if !strings.Contains(strings.ToLower(text), strings.ToLower(marker)) {
			t.Errorf("output missing %q: %s", marker, text)
		}
	}
}

func conditionalDetails(t *testing.T, text string) {
	t.Helper()
	conditionalText(t, text, conditionalScene, conditionalPrerequisite, conditionalRequirement,
		conditionalClass, conditionalName, conditionalReason)
}

func conditionalCount(text, label string, count int) bool {
	pattern := fmt.Sprintf(`(?i)\b(?:(?:%[1]s)[ :=]+%[2]d|%[2]d[ \t]+(?:%[1]s))\b`, label, count)
	return regexp.MustCompile(pattern).MatchString(text)
}

func conditionalCounts(t *testing.T, text string, passed, skipped, deferred int) {
	t.Helper()
	for _, count := range []struct {
		label string
		value int
	}{{"(?:executed )?pass(?:es|ed|ing)?", passed}, {"(?:ordinary )?skip(?:s|ped)?", skipped}, {"deferred", deferred}} {
		if !conditionalCount(text, count.label, count.value) {
			t.Errorf("expected count %d for %s in %q", count.value, count.label, text)
		}
	}
}

// The extension can use schema-1 snake case or the field names of the
// embedded public report types.
func conditionalRows[T any](t *testing.T, data map[string]json.RawMessage, field string) []T {
	t.Helper()
	var rows []T
	for key, value := range data {
		if strings.EqualFold(strings.ReplaceAll(key, "_", ""), field) {
			if err := json.Unmarshal(value, &rows); err != nil {
				t.Errorf("%s=%s: %v", key, value, err)
			}
			return rows
		}
	}
	t.Errorf("report missing %s: %v", field, data)
	return nil
}

func conditionalDeclaration(due bool) project.ConditionalCase {
	return project.ConditionalCase{
		Change: conditionalScene, Module: "alpha", ID: conditionalRequirement, Classname: conditionalClass,
		Name: conditionalName, Requires: conditionalPrerequisite, Reason: conditionalReason, Due: due,
	}
}

func assertConditionalCoverage(t *testing.T, root string, due bool, selection ...string) {
	t.Helper()
	args := append([]string{"coverage", "alpha"}, selection...)
	status, plain, stderr := runSavedAttemptApp(t, root, args...)
	if status != 0 || stderr != "" {
		t.Errorf("coverage %v: exit=%d stdout=%q stderr=%q", selection, status, plain, stderr)
	}
	if !conditionalCount(plain, "(?:ordinary )?skip(?:s|ped)?", 1) &&
		!regexp.MustCompile(`(?im)^.*ALP-001_Optional.*\bskip(?:ped)?\b.*$`).MatchString(plain) {
		t.Errorf("plain coverage does not identify the ordinary skip: %q", plain)
	}
	if !regexp.MustCompile(`(?im)^.*\bpass(?:es|ed|ing)?\b.*$`).MatchString(plain) {
		t.Errorf("plain coverage does not report executed passes: %q", plain)
	}
	if !due {
		conditionalDetails(t, plain)
		conditionalText(t, plain, "deferred")
	} else if strings.Contains(strings.ToLower(plain), "deferred") && !conditionalCount(plain, "deferred", 0) {
		t.Errorf("plain coverage still reports a deferral after glossary passed: %q", plain)
	}
	status, out, stderr := runSavedAttemptApp(t, root, append(args, "--json")...)
	if status != 0 || stderr != "" {
		t.Errorf("JSON coverage %v: exit=%d stdout=%q stderr=%q", selection, status, out, stderr)
		return
	}
	data := decodeEnvelope(t, out)["data"]
	var report checks.Report
	if err := json.Unmarshal(data, &report); err != nil {
		t.Fatalf("coverage report data=%s: %v", data, err)
	}
	if report.HookExit != 0 || !strings.Contains(report.Stdout, "fixture hook for alpha") || len(report.Cases) != 4 {
		t.Errorf("coverage lost the original report: %+v", report)
	}
	var original checks.Case
	wantLookup := "skip"
	if due {
		wantLookup = "pass"
	}
	expected := map[string]string{"ALP-001_Baseline": "pass", "ALP-001_Optional": "skip",
		"ALP-002_OpenScene": "pass", conditionalName: wantLookup}
	for _, testcase := range report.Cases {
		if testcase.Result != expected[testcase.Name] {
			t.Errorf("original JUnit result for %q=%q, want %q", testcase.Name, testcase.Result, expected[testcase.Name])
		}
		if testcase.Name == conditionalName {
			original = testcase
		}
		delete(expected, testcase.Name)
	}
	if len(expected) != 0 || original.Classname != conditionalClass || !slices.Contains(original.IDs, conditionalRequirement) {
		t.Errorf("coverage lost JUnit case identity or results: missing=%v lookup=%+v", expected, original)
	}
	if !due {
		rows := conditionalRows[checks.ConditionalCaseResult](t, cliJSONResult(t, out), "ConditionalCases")
		if len(rows) != 1 || !rows[0].Deferred || rows[0].Declaration != conditionalDeclaration(false) ||
			rows[0].Case.Name != original.Name || rows[0].Case.Classname != original.Classname || rows[0].Case.Result != "skip" {
			t.Errorf("deferred results=%+v, want only the declared lookup with its original skip", rows)
		}
	}
}

func assertConditionalStatus(t *testing.T, root string, due bool, evidence string) {
	t.Helper()
	field, other, label := "DeferredCases", "DueCases", "deferred"
	if due {
		field, other, label = other, field, "due"
	}
	status, plain, stderr := runSavedAttemptApp(t, root, "status")
	if status != 0 {
		t.Errorf("status exit=%d stdout=%q stderr=%q", status, plain, stderr)
	}
	conditionalDetails(t, plain)
	conditionalText(t, plain, label)
	if evidence == "" {
		if !regexp.MustCompile(`(?i)\b(no (?:retained |execution )?(?:evidence|results?)|unavailable|unknown|unverified|not (?:recorded|available|run))\b`).MatchString(plain) ||
			regexp.MustCompile(`(?i)\b(pass|passed|passing)\b`).MatchString(plain) {
			t.Errorf("plain status should show that execution evidence is unavailable: %q", plain)
		}
	} else {
		conditionalText(t, plain, evidence)
	}
	status, out, stderr := runSavedAttemptApp(t, root, "status", "--json")
	if status != 0 || stderr != "" {
		t.Errorf("JSON status exit=%d stdout=%q stderr=%q", status, out, stderr)
		return
	}
	data, _ := statusData(t, out)
	rows := conditionalRows[workflow.ConditionalCaseStatus](t, data, field)
	if len(rows) != 1 || rows[0].ConditionalCase != conditionalDeclaration(due) ||
		len(conditionalRows[workflow.ConditionalCaseStatus](t, data, other)) != 0 {
		t.Errorf("status %s=%+v, want one declaration %+v in that state only", field, rows, conditionalDeclaration(due))
		return
	}
	got := rows[0].Evidence
	if evidence == "" {
		if got != nil {
			t.Errorf("status inferred testcase evidence: %+v", got)
		}
	} else if got == nil || got.Result != evidence || got.Name != conditionalName || got.Classname != conditionalClass {
		t.Errorf("status evidence=%+v, want lookup with result %q", got, evidence)
	}
}

func assertConditionalCI(t *testing.T, root string, passed, deferred int) {
	t.Helper()
	args := []string{"ci", "HEAD..HEAD", "--no-doctor"}
	status, plain, stderr := runSavedAttemptApp(t, root, args...)
	if status != 0 || stderr != "" {
		t.Errorf("CI: exit=%d stdout=%q stderr=%q", status, plain, stderr)
	}
	status, out, stderr := runSavedAttemptApp(t, root, append(args, "--json")...)
	if status != 0 || stderr != "" {
		t.Errorf("JSON CI: exit=%d stdout=%q stderr=%q", status, out, stderr)
		return
	}
	confirmation := ciCLISuccess(t, out)
	if strings.TrimSpace(plain) != confirmation {
		t.Errorf("schema-1 confirmation differs from plain CI: %q vs %q", confirmation, plain)
	}
	for _, text := range []string{plain, confirmation} {
		conditionalCounts(t, text, passed, 1, deferred)
		if deferred > 0 {
			conditionalDetails(t, text)
		}
	}
}

func Test_APP_185_ConditionalOutputDuringGlossaryLifecycle(t *testing.T) {
	root := conditionalCLIProject(t)
	conditionalCLISceneReady(t, root)

	t.Run("held projection", func(t *testing.T) {
		config := readInitFile(t, root, "fireweed.yaml")
		change := readInitFile(t, root, conditionalScenePath)
		t.Cleanup(func() {
			appPut(t, root, "fireweed.yaml", config)
			appPut(t, root, conditionalScenePath, change)
		})
		appPut(t, root, "fireweed.yaml", "modules: [broken\n")
		appPut(t, root, conditionalScenePath, strings.Replace(change, conditionalReason, "Unapproved replacement reason.", 1))
		assertConditionalCoverage(t, root, false, "--with-change", conditionalScenePath)
	})

	applyConditionalCLI(t, root, conditionalScene)
	assertConditionalCoverage(t, root, false)
	assertConditionalCI(t, root, 3, 1)
	assertConditionalStatus(t, root, false, "skip")

	startConditionalCLI(t, root, conditionalPrerequisite, "impl")
	appPut(t, root, conditionalLookup, "printf 'scene term\\n'\n")
	applyConditionalCLI(t, root, conditionalPrerequisite)
	assertConditionalStatus(t, root, true, "pass")
	fresh := cloneConditionalCLI(t, root)
	// Activation survives cloning, while local execution evidence stays in the source repository.
	assertConditionalStatus(t, fresh, true, "")
	assertConditionalCoverage(t, fresh, true)
	assertConditionalCI(t, fresh, 4, 0)
}

func cloneConditionalCLI(t *testing.T, root string) string {
	t.Helper()
	clone := filepath.Join(t.TempDir(), "fresh")
	cliGit(t, root, "clone", "--no-local", "--", root, clone)
	if refs := cliGit(t, clone, "for-each-ref", "--format=%(refname)", "refs/fireweed"); refs != "" {
		t.Fatalf("fresh clone unexpectedly has Fireweed refs: %s", refs)
	}
	if _, err := os.Stat(filepath.Join(clone, ".fireweed/runs")); !os.IsNotExist(err) {
		t.Fatalf("fresh clone unexpectedly has local reports: %v", err)
	}
	return clone
}

func assertConditionalFailure(t *testing.T, root, code, detail string, args ...string) {
	t.Helper()
	for _, jsonMode := range []bool{false, true} {
		call := slices.Clone(args)
		if jsonMode {
			call = append(call, "--json")
		}
		status, out, stderr := runSavedAttemptApp(t, root, call...)
		if status != 1 {
			t.Errorf("%v exit=%d stdout=%q stderr=%q, want 1", call, status, out, stderr)
			continue
		}
		var messages []string
		if jsonMode {
			if stderr != "" {
				t.Errorf("JSON failure stderr=%q, want empty", stderr)
			}
			env := decodeEnvelope(t, out)
			if string(env["data"]) != "null" {
				t.Errorf("failure data=%s, want null", env["data"])
			}
			for _, d := range migrateDiagnostics(t, out) {
				if d.Code == code && !d.Warning {
					messages = append(messages, d.Path+" "+d.Message)
				}
			}
		} else {
			for _, line := range strings.Split(stderr, "\n") {
				if strings.HasPrefix(line, code+":") {
					messages = append(messages, line)
				}
			}
		}
		markers := []string{conditionalScene, conditionalPrerequisite, conditionalRequirement, detail}
		if code != "C07" {
			markers = append(markers, conditionalClass, conditionalName)
		}
		found := slices.ContainsFunc(messages, func(message string) bool {
			for _, marker := range markers {
				if !strings.Contains(strings.ToLower(message), strings.ToLower(marker)) {
					return false
				}
			}
			return true
		})
		if !found {
			t.Errorf("%v missing %s diagnostic with %q: stdout=%s stderr=%s", call, code, markers, out, stderr)
		}
	}
}

func Test_APP_186_CIReconstructsGlossaryObligations(t *testing.T) {
	root := conditionalCLIProject(t)
	conditionalCLISceneReady(t, root)
	applyConditionalCLI(t, root, conditionalScene)
	ci := []string{"ci", "HEAD..HEAD", "--no-doctor"}
	coverage := []string{"coverage", "alpha"}

	t.Run("unresolved with empty queue", func(t *testing.T) {
		fresh := cloneConditionalCLI(t, root)
		if _, err := workflow.Abandon(fresh, conditionalPrerequisite); err != nil {
			t.Fatalf("fixture abandon prerequisite: %v", err)
		}
		if queued, err := project.Queue(fresh); err != nil || len(queued) != 0 {
			t.Fatalf("fixture queue must be drained: %v, %v", queued, err)
		}
		assertConditionalFailure(t, fresh, "C07", "unknown change", ci...)
		assertConditionalFailure(t, fresh, "C07", "unknown change", coverage...)
	})

	startConditionalCLI(t, root, conditionalPrerequisite, "impl")
	appPut(t, root, conditionalLookup, "printf 'unavailable\\n'\n")
	if _, err := doneConditionalCLI(root, conditionalPrerequisite); err == nil {
		t.Fatal("fixture must still skip after a broken glossary implementation")
	} else if code, _, _ := contracts.ErrorCode(err); code != "C10" {
		t.Fatalf("fixture glossary activation cause=%v, want C10", err)
	}

	// Record a broken application in an independent fixture repository to
	// exercise CI when history alone says the prerequisite was applied.
	broken := cloneConditionalCLI(t, root)
	appPut(t, broken, conditionalLookup, readInitFile(t, root, conditionalLookup))
	archive := "changes/archive/0002-glossary.md"
	cliGit(t, broken, "mv", conditionalGlossaryPath, archive)
	doc := recoverCLIDocument(t, broken, archive)
	doc.Frontmatter["phase"] = "applied"
	rendered, err := contracts.RenderDocument(doc)
	if err != nil {
		t.Fatal(err)
	}
	appPut(t, broken, archive, rendered)
	cliCommit(t, broken, "record glossary application with a skipped assertion")
	fresh := cloneConditionalCLI(t, broken)

	for _, tc := range []struct{ name, mode, script, code, detail string }{
		{"still skipped", "normal", "", "C10", "skip"},
		{"removed testcase", "absent", "printf 'scene term\\n'\n", "C10", "missing"},
		{"renamed testcase keeps ID", "rename", "printf 'scene term\\n'\n", "C10", "missing"},
		{"executed failure", "normal", "printf 'wrong term\\n'\n", "E01", "fail"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.script != "" {
				appPut(t, fresh, conditionalLookup, tc.script)
			}
			appPut(t, fresh, conditionalSceneMode, tc.mode+"\n")
			assertConditionalFailure(t, fresh, tc.code, tc.detail, ci...)
			assertConditionalFailure(t, fresh, tc.code, tc.detail, coverage...)
		})
	}

	t.Run("uncommitted declaration removal cannot hide an obligation from CI", func(t *testing.T) {
		doc := recoverCLIDocument(t, fresh, conditionalSceneArchive)
		delete(doc.Frontmatter, "conditional_cases")
		rendered, err := contracts.RenderDocument(doc)
		if err != nil {
			t.Fatal(err)
		}
		appPut(t, fresh, conditionalSceneArchive, rendered)
		appPut(t, fresh, conditionalLookup, "printf 'unavailable\\n'\n")
		assertConditionalFailure(t, fresh, "C10", "skip", ci...)
	})

	t.Run("legitimate requirement removal retires the obligation", func(t *testing.T) {
		appPut(t, root, conditionalLookup, "printf 'scene term\\n'\n")
		applyConditionalCLI(t, root, conditionalPrerequisite)
		original := readInitFile(t, root, conditionalSceneArchive)
		staleCLIChange(t, root, "changes/0003-retire-scene.md", "", "The scene is no longer available.\n", "", "### ALP-002\n")
		if err := project.Stamp(root, "retire-scene"); err != nil {
			t.Fatal(err)
		}
		cliCommit(t, root, "approve removal of the scene requirement")
		startConditionalCLI(t, root, "retire-scene", "evals")
		if err := os.Remove(filepath.Join(root, conditionalSceneMode)); err != nil {
			t.Fatal(err)
		}
		if result, err := doneConditionalCLI(root, "retire-scene"); err != nil || result.State.Phase != "impl" {
			t.Fatalf("fixture removal evals phase=%q: %v", result.State.Phase, err)
		}
		applyConditionalCLI(t, root, "retire-scene")
		retired := cloneConditionalCLI(t, root)
		if got := readInitFile(t, retired, conditionalSceneArchive); got != original {
			t.Fatal("fixture lost historical declaration")
		}
		if status, out, stderr := runSavedAttemptApp(t, retired, ci...); status != 0 || stderr != "" {
			t.Errorf("CI must accept the retired requirement: exit=%d stdout=%q stderr=%q", status, out, stderr)
		}
	})
}
