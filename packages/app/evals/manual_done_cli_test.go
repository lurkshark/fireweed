package evals_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/lurkshark/fireweed/packages/checks"
	"github.com/lurkshark/fireweed/packages/contracts"
	"github.com/lurkshark/fireweed/packages/project"
	"github.com/lurkshark/fireweed/packages/workflow"
)

const (
	doneValue = "packages/alpha/internal/value.txt"
	doneCalls = ".fireweed/runs/hook-calls"
)

func manualDoneFixture(t *testing.T, bin string) (string, workflow.State) {
	t.Helper()
	root := lifecycleCLIProject(t, bin, false)
	appPut(t, root, "fireweed.yaml", readInitFile(t, root, "fireweed.yaml")+`verify_dependents: direct
budgets:
  verify_time: 1s
`)
	appPut(t, root, "packages/gamma/SPEC.md", "---\nname: gamma\nid_prefix: GAM\n---\n\n## Specs\n\n### GAM-001\nGamma MUST work independently.\n")
	appPut(t, root, doneValue, "old\n")
	appPut(t, root, ".fireweed/boundaries.sh", "printf 'boundaries\\n' >> "+doneCalls+"\n")
	appPut(t, root, ".fireweed/eval.sh", `#!/bin/sh
set -eu
printf '%s\n' "$1" >> .fireweed/runs/hook-calls
test "$FIREWEED_BIN" -ef "$(cat .fireweed/expected-bin)"
value=$(cat packages/alpha/internal/value.txt)
printf 'checked %s with %s\n' "$1" "$value"
printf '%s fixture eval log\n' "$1" >&2
case "$1" in
  alpha)
    readback=''
    split=''
    status=0
    if [ "$value" != ready ]; then
      split='<failure/>'
      status=1
    fi
    if [ "$value" = wrong ]; then
      readback='<failure message="unexpected readback">received a stale payload</failure>'
    fi
    cat > "$2" <<XML
<testsuite>
  <testcase name="ReadBack" classname="ALP-001_ALP-002" time="2.5">$readback</testcase>
  <testcase name="SplitInput" classname="ALP-002">$split</testcase>
  <testcase name="ReadBaseline" classname="ALP-001"/>
  <testcase name="OptionalRead" classname="ALP-001"><skipped/></testcase>
</testsuite>
XML
    exit "$status"
    ;;
  beta)
    if [ -f .fireweed/runs/missing-report ]; then exit 7; fi
    result=''
    status=0
    if [ "$value" = wrong ]; then
      result='<error message="downstream payload rejected"/>'
      status=1
    fi
    cat > "$2" <<XML
<testsuite>
  <testcase name="RoundTrip" classname="BET-001">$result</testcase>
  <testcase name="OptionalEncoding" classname="BET-001"><skipped/></testcase>
  <testcase name="OptionalDecoding" classname="BET-001"><skipped/></testcase>
</testsuite>
XML
    exit "$status"
    ;;
  gamma) printf '<testsuite><testcase name="GAM-001"/></testsuite>' > "$2" ;;
  *) exit 2 ;;
esac
`)
	cliCommit(t, root, "approve the counting hooks and initial value")
	held, err := workflow.Start(root, "manual")
	if err != nil || held.Phase != "evals" {
		t.Fatalf("start fixture: phase=%q err=%v", held.Phase, err)
	}
	if held.Change.Module != "alpha" || len(held.Change.Added) != 1 || held.Change.Added[0].ID != "ALP-002" {
		t.Fatalf("fixture must assign ALP-002 to alpha: module=%q added=%+v", held.Change.Module, held.Change.Added)
	}
	appPut(t, root, "packages/alpha/extra.go", "package alpha\n")
	return root, held
}

func manualDoneCall(t *testing.T, bin, root string, args, wantCalls []string) (int, string, string) {
	t.Helper()
	appPut(t, root, doneCalls, "")
	status, out, stderr := runLifecycleBinary(t, bin, appNestedDir(t, root), args...)
	got := strings.Fields(readInitFile(t, root, doneCalls))
	slices.Sort(got)
	if want := slices.Sorted(slices.Values(wantCalls)); !slices.Equal(got, want) {
		t.Errorf("%v ran hooks %v, want %v", args, got, want)
	}
	return status, out, stderr
}

func manualDoneGitOutput(t *testing.T, root string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = root
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, stderr.String())
	}
	return strings.TrimSpace(string(out))
}

func manualDoneBudget(t *testing.T, root, run, phase, plain string, diagnostics []project.Diagnostic) workflow.CostSnapshot {
	t.Helper()
	costs, err := workflow.Costs(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, cost := range costs {
		if cost.Run != run || cost.Phase != phase {
			continue
		}
		for _, warning := range cost.Diagnostics {
			if warning.Code != "B01" || !warning.Warning {
				continue
			}
			if diagnostics != nil {
				if !slices.Contains(diagnostics, warning) {
					t.Errorf("JSON diagnostics %v omitted warning %+v", diagnostics, warning)
				}
			} else if !strings.Contains(plain, warning.Code) || !strings.Contains(plain, warning.Message) ||
				!strings.Contains(strings.ToLower(plain), "warn") {
				t.Errorf("plain diagnostics omitted warning %+v: %q", warning, plain)
			}
			return cost
		}
	}
	t.Fatalf("fixture verification for %s/%s did not report a B01 warning", run, phase)
	return workflow.CostSnapshot{}
}

func manualDoneFailure(t *testing.T, status int, out, stderr string, jsonMode bool, code string) ([]string, []project.Diagnostic) {
	t.Helper()
	if status != 1 {
		t.Errorf("done exit=%d, want 1: stdout=%q stderr=%q", status, out, stderr)
	}
	correct := regexp.MustCompile(`(?i)\b(fix|correct|address|resolve|repair|update)\b`)
	retry := regexp.MustCompile(`(?i)\b(?:retry|rerun|re-run|run|try|repeat)\b[^.\n]*\bdone\b|\bdone\b[^.\n]*\bagain\b`)
	if !jsonMode {
		output := out + stderr
		if !strings.Contains(output, code+":") || !correct.MatchString(output) || !retry.MatchString(output) {
			t.Errorf("plain failure needs cause %s and guidance to correct the work and retry done: %q", code, output)
		}
		// A plain diagnostic may include continuation lines for its detail.
		return regexp.MustCompile(`(?m)^[A-Z][0-9]{2}: `).Split(output, -1), nil
	}
	if stderr != "" {
		t.Errorf("JSON stderr=%q, want empty", stderr)
	}
	assertFailedJSON(t, out)
	diagnostics := migrateDiagnostics(t, out)
	var messages []string
	foundCode := false
	for _, d := range diagnostics {
		if !d.Warning {
			foundCode = foundCode || d.Code == code
			messages = append(messages, d.Path+" "+d.Message)
		}
	}
	text := strings.Join(messages, "\n")
	if !foundCode || !correct.MatchString(text) || !retry.MatchString(text) {
		t.Errorf("JSON failure needs cause %s and guidance to correct the work and retry done: %+v", code, diagnostics)
	}
	return messages, diagnostics
}

func manualDoneSummary(t *testing.T, output, module string, executed, failed, skipped int) {
	t.Helper()
	for _, line := range strings.Split(strings.ToLower(output), "\n") {
		if !regexp.MustCompile(`\b` + module + `\b`).MatchString(line) {
			continue
		}
		matches := func(label string, count int) bool {
			pattern := fmt.Sprintf(`\b(?:(?:%s)[ \t:=]+%d|%d\s+(?:cases?\s+)?(?:%s))\b`, label, count, count, label)
			return regexp.MustCompile(pattern).MatchString(line)
		}
		if matches("executed|ran|run", executed) && matches("failed|failures?", failed) && matches("skipped|skips?", skipped) {
			return
		}
	}
	t.Errorf("plain done output lacks %s counts (%d executed, %d failed, %d skipped): %q", module, executed, failed, skipped, output)
}

func assertManualDoneEvidence(t *testing.T, messages []string, betaReported bool) {
	t.Helper()
	cases := []struct {
		module, name string
		ids, details []string
	}{
		{"alpha", "ReadBack", []string{"ALP-001", "ALP-002"}, []string{"unexpected readback", "received a stale payload"}},
		{"alpha", "SplitInput", []string{"ALP-002"}, nil},
		{"beta", "RoundTrip", []string{"BET-001"}, []string{"downstream payload rejected"}},
	}
	if !betaReported {
		cases = cases[:2]
	}
	// A diagnostic can list several cases. Keep each case header and its
	// continuation lines together so adjacent cases cannot supply its details.
	var names []string
	for _, testcase := range cases {
		names = append(names, regexp.QuoteMeta(testcase.name))
	}
	caseLine := regexp.MustCompile(`(?m)^.*\b(?:` + strings.Join(names, "|") + `)\b.*$`)
	var evidence []string
	for _, message := range messages {
		headings := caseLine.FindAllStringIndex(message, -1)
		for i, heading := range headings {
			end := len(message)
			if i+1 < len(headings) {
				end = headings[i+1][0]
			}
			evidence = append(evidence, message[heading[0]:end])
		}
	}
	for _, want := range cases {
		if !slices.ContainsFunc(evidence, func(entry string) bool {
			heading, _, _ := strings.Cut(entry, "\n")
			if !strings.Contains(heading, want.name) || !strings.Contains(heading, want.module) {
				return false
			}
			for _, id := range want.ids {
				if !strings.Contains(heading, id) {
					return false
				}
			}
			for _, detail := range want.details {
				if !strings.Contains(entry, detail) {
					return false
				}
			}
			return true
		}) {
			t.Errorf("diagnostics must identify %s testcase %s with IDs %v and details %q: %q", want.module, want.name, want.ids, want.details, messages)
		}
	}
}

func assertManualDoneJSON(t *testing.T, root, out string, held workflow.State) {
	t.Helper()
	var result workflow.Result
	data := decodeEnvelope(t, out)["data"]
	if err := json.Unmarshal(data, &result); err != nil {
		t.Fatalf("done result data=%s: %v", data, err)
	}
	const archive = "changes/archive/0001-manual.md"
	if state := result.State; state.Phase != "applied" || state.Run != held.Run ||
		state.Head != manualDoneGitOutput(t, root, "rev-parse", "HEAD") {
		t.Errorf("JSON state: phase=%q run=%q head=%q", state.Phase, state.Run, state.Head)
	}
	var raw struct {
		State map[string]json.RawMessage
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("decode done state: %v", err)
	}
	wantChange := held.Change
	wantChange.Path = archive
	wantChange.Document = recoverCLIDocument(t, root, archive)
	statusEqualField(t, raw.State, "Change", wantChange)

	cost := manualDoneBudget(t, root, held.Run, "impl", "", migrateDiagnostics(t, out))
	if !reflect.DeepEqual(result.Costs, cost.Modules) {
		t.Errorf("JSON result costs = %+v, want %+v", result.Costs, cost.Modules)
	}
	for _, warning := range cost.Diagnostics {
		if !slices.Contains(result.Diagnostics, warning) {
			t.Errorf("JSON result diagnostics %v omitted %+v", result.Diagnostics, warning)
		}
	}
	if len(result.Reports) != 2 {
		t.Errorf("JSON result reports = %v, want exactly alpha and beta", result.Reports)
	}
	for _, module := range []string{"alpha", "beta"} {
		var saved checks.Report
		path := filepath.Join(".fireweed", "runs", held.Run, "impl", module+".json")
		if err := json.Unmarshal(staleCLIText(t, root, path), &saved); err != nil {
			t.Fatal(err)
		}
		if got, found := result.Reports[module]; !found || !reflect.DeepEqual(got, saved) {
			t.Errorf("JSON %s report = %+v, want full report %+v", module, got, saved)
		}
	}
}

func Test_APP_183_APP_184_ManualDoneFailureCorrectionAndApplication(t *testing.T) {
	bin := buildAppBinary(t)
	for _, format := range []string{"plain", "json"} {
		t.Run(format, func(t *testing.T) {
			root, started := manualDoneFixture(t, bin)
			done := []string{"done", "manual"}
			jsonMode := format == "json"
			if jsonMode {
				done = append(done, "--json")
			}

			status, out, stderr := manualDoneCall(t, bin, root, []string{"done", "manual"}, []string{"alpha"})
			if status != 0 || !regexp.MustCompile(`\bimpl\b`).MatchString(out) {
				t.Fatalf("evals done: exit=%d stdout=%q stderr=%q, want impl", status, out, stderr)
			}
			manualDoneSummary(t, out, "alpha", 3, 1, 1)
			manualDoneBudget(t, root, started.Run, "evals", stderr+out, nil)
			held, err := workflow.Current(root, "manual")
			if err != nil || held.Phase != "impl" || held.ClaimOID == "" {
				t.Fatalf("fixture did not enter implementation: phase=%q err=%v", held.Phase, err)
			}

			appPut(t, root, doneValue, "wrong\n")
			full := []string{"alpha", "beta", "boundaries"}
			status, out, stderr = manualDoneCall(t, bin, root, done, full)
			messages, diagnostics := manualDoneFailure(t, status, out, stderr, jsonMode, "E01")
			assertManualDoneEvidence(t, messages, true)
			manualDoneBudget(t, root, held.Run, "impl", stderr+out, diagnostics)
			if current, err := workflow.Current(root, "manual"); err != nil || current.Head != held.Head ||
				current.ClaimOID != held.ClaimOID || current.Run != held.Run || current.Phase != held.Phase {
				t.Errorf("failed done changed HEAD, phase, run or claim: phase=%q head=%q err=%v", current.Phase, current.Head, err)
			}

			// The same failing inputs must be evaluated again by a separate verify.
			status, out, stderr = manualDoneCall(t, bin, root, []string{"verify", "manual", "--json"}, full)
			if status != 1 || stderr != "" {
				t.Errorf("fresh verify: exit=%d stdout=%q stderr=%q", status, out, stderr)
			}
			assertFailedJSON(t, out, "E01")

			appPut(t, root, doneValue, "ready\n")
			status, out, stderr = manualDoneCall(t, bin, root, done, full)
			if status != 0 {
				t.Fatalf("corrected done: exit=%d stdout=%q stderr=%q", status, out, stderr)
			}
			if jsonMode {
				if stderr != "" {
					t.Errorf("JSON success stderr=%q, want empty", stderr)
				}
				assertManualDoneJSON(t, root, out, held)
			} else {
				if !regexp.MustCompile(`\bapplied\b`).MatchString(out) {
					t.Errorf("plain done did not identify the applied phase: %q", out)
				}
				manualDoneSummary(t, out, "alpha", 3, 0, 1)
				manualDoneSummary(t, out, "beta", 1, 0, 2)
				if strings.Contains(out, "gamma") {
					t.Errorf("done summarized unevaluated gamma: %q", out)
				}
				manualDoneBudget(t, root, held.Run, "impl", stderr+out, nil)
			}
			if parent := manualDoneGitOutput(t, root, "rev-parse", "HEAD^"); parent != held.Head {
				t.Errorf("application must commit once directly after %s, got parent %s", held.Head, parent)
			}
			archive := recoverCLIDocument(t, root, "changes/archive/0001-manual.md")
			provenance, _ := contracts.Section(archive.Body, "Provenance")
			impl := regexp.MustCompile(`(?m)^- impl \S+ agent=manual fireweed=\S+ playbook=[0-9a-f]{64} tests=7 failing=0 passing=4$`)
			if len(impl.FindAllString(provenance, -1)) != 1 || strings.Count(provenance, "- impl ") != 1 {
				t.Errorf("archive must retain one ordinary impl provenance entry: %q", provenance)
			}
			if refs := manualDoneGitOutput(t, root, "for-each-ref", "--format=%(refname)", "refs/fireweed/attempts"); refs != "" {
				t.Errorf("manual done recorded saved attempts: %s", refs)
			}

			status, out, stderr = manualDoneCall(t, bin, root, []string{"ci", held.Head + "..HEAD", "--no-doctor"}, []string{"alpha", "beta", "gamma", "boundaries"})
			if status != 0 {
				t.Errorf("fresh CI: exit=%d stdout=%q stderr=%q", status, out, stderr)
			}
		})
	}
}

func Test_APP_183_ManualDoneMissingReportRetainsCause(t *testing.T) {
	bin := buildAppBinary(t)
	root, started := manualDoneFixture(t, bin)
	status, out, stderr := manualDoneCall(t, bin, root, []string{"done", "manual"}, []string{"alpha"})
	if status != 0 {
		t.Fatalf("fixture evals done: exit=%d stdout=%q stderr=%q", status, out, stderr)
	}
	cliPhase(t, root, "impl")
	head := manualDoneGitOutput(t, root, "rev-parse", "HEAD")
	// Alpha returns failing cases before beta fails to write a JUnit report.
	appPut(t, root, doneValue, "wrong\n")
	appPut(t, root, ".fireweed/runs/missing-report", "yes\n")
	for _, jsonMode := range []bool{false, true} {
		args := []string{"done", "manual"}
		if jsonMode {
			args = append(args, "--json")
		}
		status, out, stderr := manualDoneCall(t, bin, root, args, []string{"alpha", "beta"})
		messages, diagnostics := manualDoneFailure(t, status, out, stderr, jsonMode, "C11")
		if !slices.ContainsFunc(messages, func(message string) bool {
			return strings.Contains(message, "beta") && strings.Contains(strings.ToLower(message), "report")
		}) {
			t.Errorf("missing report diagnostic must identify beta and report cause: %q", messages)
		}
		assertManualDoneEvidence(t, messages, false)
		manualDoneBudget(t, root, started.Run, "impl", stderr+out, diagnostics)
		if got := manualDoneGitOutput(t, root, "rev-parse", "HEAD"); got != head {
			t.Errorf("missing report committed: HEAD=%s, want %s", got, head)
		}
		cliPhase(t, root, "impl")
	}
}
