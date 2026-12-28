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
	"time"

	"github.com/lurkshark/fireweed/packages/contracts"
	"github.com/lurkshark/fireweed/packages/workflow"
)

const (
	doneExpected = "packages/alpha/evals/expected.txt"
	doneActual   = "packages/alpha/internal/value.txt"
	doneOverride = "packages/alpha/internal/override.txt"
)

func verifiedWorkFixture(t *testing.T, phase string) (root, control string, held workflow.State) {
	t.Helper()
	root, control = countingWorkFixture(t, "audit:\n  enabled: false\n")
	held = start(t, root)
	if phase == "impl" {
		result, err := done(root)
		if err != nil || result.State.Phase != "impl" {
			t.Fatalf("fixture evals Done = phase %q, error %v", result.State.Phase, err)
		}
		held = result.State
		write(t, root, doneActual, "ready\n")
	}
	write(t, control, "calls", "")
	return root, control, held
}

func countingWorkFixture(t *testing.T, configExtra string) (root, control string) {
	t.Helper()
	root = blockFixture(t, configExtra+"budgets:\n  verify_time: 1s\n", "", "", "", "")
	exposeRunArtifacts(t, root)
	control = t.TempDir()
	config := readFile(t, root, "fireweed.yaml")
	config = strings.Replace(config, `"{report}"]`, fmt.Sprintf(`"{report}", %q]`, control), 1)
	config = strings.Replace(config, "boundaries.sh]", fmt.Sprintf("boundaries.sh, %q]", control), 1)
	write(t, root, "fireweed.yaml", config)
	write(t, root, doneExpected, "ready\n")
	write(t, root, doneActual, "baseline\n")
	write(t, root, ".fireweed/eval.sh", `#!/bin/sh
set -eu
control=$3
printf '%s\n' "$1" >> "$control/calls"
case "$1" in
alpha)
  expected=$(cat packages/alpha/evals/expected.txt)
  actual=missing
  if [ -f packages/alpha/internal/override.txt ]; then
    actual=$(cat packages/alpha/internal/override.txt)
  elif [ -f packages/alpha/internal/value.txt ]; then
    actual=$(cat packages/alpha/internal/value.txt)
  fi
  printf 'expected=%s actual=%s\n' "$expected" "$actual"
  printf 'alpha checked the inputs\n' >&2
  if [ -f "$control/pause-alpha" ]; then
    : > "$control/inputs-read"
    until [ -f "$control/resume" ]; do sleep 0.02; done
  fi
  failure='' status=0
  if [ "$actual" != "$expected" ]; then failure='<failure/>'; status=1; fi
  printf '<testsuite><testcase name="ALP-001" time="2">%s</testcase><testcase name="ALP-002"/></testsuite>' "$failure" > "$2"
  exit "$status"
  ;;
beta) id=BET-001 ;;
gamma) id=GAM-001 ;;
*) exit 2 ;;
esac
printf '<testsuite><testcase name="%s"/></testsuite>' "$id" > "$2"
`)
	write(t, root, ".fireweed/boundaries.sh", `#!/bin/sh
set -eu
printf 'boundaries\n' >> "$1/calls"
if [ -f "$1/pause-boundaries" ]; then
  : > "$1/inputs-read"
  until [ -f "$1/resume" ]; do sleep 0.02; done
fi
`)
	commit(t, root, "approve counting verification hooks and work inputs")
	return root, control
}

func assertDoneHooks(t *testing.T, control string, want ...string) {
	t.Helper()
	got := strings.Fields(readFile(t, control, "calls"))
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("verification hook calls = %v, want %v", got, want)
	}
}

func assertDoneEvidence(t *testing.T, root string, held workflow.State, result workflow.Result, stdout, outcome string) {
	t.Helper()
	requireCostWarning(t, result.Diagnostics, "B01", "2", "1")
	want := map[string]map[string]string{"alpha": {"ALP-001": outcome, "ALP-002": "pass"}}
	if held.Phase == "impl" {
		want["beta"] = map[string]string{"BET-001": "pass"}
	}
	if len(result.Reports) != len(want) {
		t.Errorf("Done returned reports for %d modules, want %d", len(result.Reports), len(want))
	}
	for module, cases := range want {
		report, found := result.Reports[module]
		if !found {
			t.Errorf("Done omitted the %s report", module)
			continue
		}
		if module == "alpha" && (strings.TrimSpace(report.Stdout) != stdout || strings.TrimSpace(report.Stderr) != "alpha checked the inputs") {
			t.Errorf("alpha hook output = %q / %q, want %q and the fixture stderr", report.Stdout, report.Stderr, stdout)
		}
		got := make(map[string]string)
		for _, c := range report.Cases {
			for _, id := range c.IDs {
				got[id] = c.Result
			}
		}
		if len(report.Cases) != len(cases) || !reflect.DeepEqual(got, cases) {
			t.Errorf("%s coverage and outcomes = %v, want %v", module, report.Cases, cases)
		}
		path := filepath.Join(root, ".fireweed", "runs", held.Run, held.Phase, module+".json")
		if saved := readRetainedReport(t, path); !reflect.DeepEqual(saved, report) {
			t.Errorf("retained %s report = %+v, want %+v", module, saved, report)
		}
	}
	if saved, ok := costAt(t, root, held.Run, held.Phase); ok {
		if !reflect.DeepEqual(saved.Modules, result.Costs) || len(saved.Modules) != len(want) {
			t.Errorf("saved cost measurements = %+v, returned %+v, want values for %d modules", saved.Modules, result.Costs, len(want))
		}
		requireCostWarning(t, saved.Diagnostics, "B01", "2", "1")
	}
}

func assertDoneStillHeld(t *testing.T, root string, held workflow.State, pending string) {
	t.Helper()
	now, err := workflow.Current(root, held.Change.Path)
	if err != nil || now.ClaimOID != held.ClaimOID || now.Phase != held.Phase ||
		now.PhaseBase != held.PhaseBase || now.Head != held.Head || now.Run != held.Run {
		t.Fatalf("refused Done changed phase, base, HEAD, run or claim: phase %q, base %s, HEAD %s, run %q, claim %s, error %v",
			now.Phase, now.PhaseBase, now.Head, now.Run, now.ClaimOID, err)
	}
	if readFile(t, root, held.Change.Path) != pending || attemptRefs(t, root) != "" {
		t.Error("refused Done rewrote the pending change or saved an attempt")
	}
}

func assertVerifiedCommit(t *testing.T, root string, held workflow.State, result workflow.Result, pending, next, counts string) {
	t.Helper()
	if result.State.Phase != next || git(t, root, "rev-parse", "HEAD^") != held.Head {
		t.Fatalf("Done returned phase %q, want %s in one commit over %s", result.State.Phase, next, held.Head)
	}
	if paths := git(t, root, "ls-tree", "-r", "--name-only", "HEAD", "--", ".fireweed/runs"); paths != "" {
		t.Errorf("Done committed generated run artifacts: %s", paths)
	}
	old, _ := contracts.Section(pending, "Provenance")
	after, _ := contracts.Section(git(t, root, "show", "HEAD:"+result.State.Change.Path), "Provenance")
	lines := func(body string) []string {
		return slices.DeleteFunc(strings.Split(body, "\n"), func(line string) bool { return strings.TrimSpace(line) == "" })
	}
	before, committed := lines(old), lines(after)
	if len(committed) != len(before)+1 || !slices.Equal(before, committed[:len(before)]) ||
		!strings.HasPrefix(committed[len(before)], "- "+held.Phase+" ") || !strings.Contains(committed[len(before)], counts) {
		t.Errorf("committed Provenance = %q, want %q followed by one %s entry with %s", committed, before, held.Phase, counts)
	}
}

func Test_FLOW_168_DoneRunsFreshFullVerificationOnce(t *testing.T) {
	for _, prior := range []string{"quick Verify", "full Verify", "failed Done"} {
		t.Run(prior, func(t *testing.T) {
			root, control, held := verifiedWorkFixture(t, "impl")
			pending := readFile(t, root, held.Change.Path)
			if prior == "failed Done" {
				write(t, root, doneActual, "wrong\n")
				result, err := done(root)
				assertErrorCode(t, prior, err, "E01")
				assertDoneHooks(t, control, "alpha", "beta", "boundaries")
				assertDoneStillHeld(t, root, held, pending)
				assertDoneEvidence(t, root, held, result, "expected=ready actual=wrong", "fail")
				write(t, root, doneActual, "ready\n")
			} else {
				if _, err := verify(root, prior == "quick Verify"); err != nil {
					t.Fatalf("%s: %v", prior, err)
				}
				if prior == "quick Verify" {
					assertDoneHooks(t, control, "alpha")
				} else {
					assertDoneHooks(t, control, "alpha", "beta", "boundaries")
				}
			}
			write(t, control, "calls", "")

			result, err := done(root)
			if err != nil {
				t.Fatalf("Done after %s: %v", prior, err)
			}
			assertDoneHooks(t, control, "alpha", "beta", "boundaries")
			assertDoneEvidence(t, root, held, result, "expected=ready actual=ready", "pass")
			assertVerifiedCommit(t, root, held, result, pending, "applied", "tests=3 failing=0 passing=3")
			if git(t, root, "show", "HEAD:"+doneActual) != "ready" {
				t.Error("application did not commit the verified implementation")
			}
		})
	}
}

// Pause a real fixture hook until the caller has changed the checkout or refs.
func doneWithConcurrentEdit(t *testing.T, root, control, hook string, edit func()) (workflow.Result, error) {
	t.Helper()
	write(t, control, "pause-"+hook, "")
	req := request(root)
	req.Timeout = 10 * time.Second
	ctx, cancel := context.WithTimeout(context.Background(), req.Timeout)
	defer cancel()
	type completion struct {
		result workflow.Result
		err    error
	}
	finished := make(chan struct{})
	var call completion
	go func() {
		defer close(finished)
		call.result, call.err = workflow.Done(ctx, req)
	}()
	defer func() {
		cancel()
		<-finished
	}()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		if _, err := os.Stat(filepath.Join(control, "inputs-read")); err == nil {
			break
		} else if !os.IsNotExist(err) {
			t.Fatal(err)
		}
		select {
		case <-finished:
			t.Fatalf("Done returned before %s paused: %v", hook, call.err)
		case <-ctx.Done():
			t.Fatalf("timed out waiting for %s hook", hook)
		case <-ticker.C:
		}
	}
	edit()
	write(t, control, "resume", "")
	<-finished
	return call.result, call.err
}

func Test_FLOW_169_DoneRefusesWorkChangedAfterVerificationReadsIt(t *testing.T) {
	for _, tc := range []struct {
		name, phase, hook, path, replacement string
	}{
		{"permitted eval edit", "evals", "alpha", doneExpected, "baseline\n"},
		{"production edit", "impl", "alpha", doneActual, "nope!\n"},
		{"untracked production addition", "impl", "alpha", doneOverride, "wrong\n"},
		{"production deletion during boundaries", "impl", "boundaries", doneActual, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, control, held := verifiedWorkFixture(t, tc.phase)
			pending := readFile(t, root, held.Change.Path)
			stdout, outcome := "expected=ready actual=ready", "pass"
			hooks := []string{"alpha", "beta", "boundaries"}
			if tc.phase == "evals" {
				write(t, root, doneExpected, "revised\n")
				stdout, outcome, hooks = "expected=revised actual=baseline", "fail", []string{"alpha"}
			}
			result, err := doneWithConcurrentEdit(t, root, control, tc.hook, func() {
				if tc.replacement != "" {
					write(t, root, tc.path, tc.replacement)
				} else if err := os.Remove(filepath.Join(root, tc.path)); err != nil {
					t.Fatal(err)
				}
			})
			assertDoneHooks(t, control, hooks...)
			assertDoneEvidence(t, root, held, result, stdout, outcome)
			assertErrorCode(t, "Done after concurrent edit", err, "P03")
			_, subject, _ := contracts.ErrorCode(err)
			if subject != tc.path && (err == nil || !strings.Contains(err.Error(), tc.path)) {
				t.Errorf("Done error %v (subject %q) does not identify %s", err, subject, tc.path)
			}
			assertDoneStillHeld(t, root, held, pending)
			if tc.replacement != "" {
				if got := readFile(t, root, tc.path); got != tc.replacement {
					t.Errorf("refused Done changed the concurrent edit at %s to %q", tc.path, got)
				}
			} else if _, err := os.Lstat(filepath.Join(root, tc.path)); !os.IsNotExist(err) {
				t.Errorf("refused Done did not retain the deletion of %s: %v", tc.path, err)
			}
		})
	}
}

func Test_FLOW_169_DonePreservesZoneClaimAndBaseChecks(t *testing.T) {
	for _, tc := range []struct{ name, code string }{
		{"forbidden edit", "Z01"},
		{"released claim", "P02"},
		{"advanced HEAD", "P05"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, control, held := verifiedWorkFixture(t, "evals")
			pending := readFile(t, root, held.Change.Path)
			wantHead, wantClaim := held.Head, held.ClaimOID
			result, err := doneWithConcurrentEdit(t, root, control, "alpha", func() {
				write(t, root, doneExpected, "baseline\n")
				switch tc.code {
				case "Z01":
					write(t, root, "fireweed.yaml", "modules: [\n")
				case "P02":
					if err := workflow.Release(root, held.Change.Path); err != nil {
						t.Fatal(err)
					}
					wantClaim = ""
				case "P05":
					git(t, root, "commit", "--allow-empty", "-m", "independent HEAD advance")
					wantHead = head(t, root)
				}
			})
			assertErrorCode(t, "Done with "+tc.name, err, tc.code)
			if tc.code == "Z01" {
				if _, subject, _ := contracts.ErrorCode(err); subject != "fireweed.yaml" {
					t.Errorf("Z01 subject = %q, want fireweed.yaml", subject)
				}
			}
			assertDoneHooks(t, control, "alpha")
			assertDoneEvidence(t, root, held, result, "expected=ready actual=baseline", "fail")
			claim := git(t, root, "for-each-ref", "--format=%(objectname)", "refs/fireweed/claims/manual")
			if head(t, root) != wantHead || claim != wantClaim || readFile(t, root, held.Change.Path) != pending ||
				readFile(t, root, doneExpected) != "baseline\n" || attemptRefs(t, root) != "" {
				t.Error("refused Done changed HEAD, claim, pending change, eval edit or attempt refs")
			}
		})
	}
}

func Test_FLOW_169_DoneCommitsUnchangedEvalsWithGeneratedReports(t *testing.T) {
	root, control, held := verifiedWorkFixture(t, "evals")
	pending := readFile(t, root, held.Change.Path)
	write(t, root, doneExpected, "revised\n")
	result, err := done(root)
	if err != nil {
		t.Fatalf("Done with unchanged verification inputs: %v", err)
	}
	assertDoneHooks(t, control, "alpha")
	assertDoneEvidence(t, root, held, result, "expected=revised actual=baseline", "fail")
	assertVerifiedCommit(t, root, held, result, pending, "impl", "tests=2 failing=1 passing=1")
	if git(t, root, "show", "HEAD:"+doneExpected) != "revised" {
		t.Error("phase commit did not contain the verified eval")
	}
}
