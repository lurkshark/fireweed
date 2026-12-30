package evals_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lurkshark/fireweed/packages/assets"
	"github.com/lurkshark/fireweed/packages/contracts"
	"github.com/lurkshark/fireweed/packages/project"
	"github.com/lurkshark/fireweed/packages/runner"
	"github.com/lurkshark/fireweed/packages/workflow"
)

const (
	nextChange    = "changes/0001-next.md"
	nextValueCase = "ALP-002_fixture_value"
)

func nextWrite(t *testing.T, root, name, body string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
}

func nextGit(t *testing.T, root string, args ...string) string {
	t.Helper()
	c := exec.Command("git", args...)
	c.Dir = root
	c.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_AUTHOR_NAME=Fixture", "GIT_AUTHOR_EMAIL=fixture@example.invalid", "GIT_COMMITTER_NAME=Fixture", "GIT_COMMITTER_EMAIL=fixture@example.invalid")
	out, err := c.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func nextCommit(t *testing.T, root, message string) {
	t.Helper()
	nextGit(t, root, "add", "-A")
	nextGit(t, root, "commit", "-q", "-m", message)
}

func nextRead(t *testing.T, root, path string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

type nextFixture struct{ root, logDir string }

func newNextFixture(t *testing.T, queued, approved bool, workerMode string) nextFixture {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	logDir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	worker := filepath.Join(logDir, "worker.sh")
	auditor := filepath.Join(logDir, "auditor.sh")
	// The scripts are fixture agents. Only the runner may call workflow transitions.
	nextWrite(t, logDir, "worker.sh", `#!/bin/bash
phase=$(sed -n 's/^phase: //p' changes/0001-next.md | head -1)
attempt_file="$1/$phase-attempts"
attempt=0
[ ! -f "$attempt_file" ] || attempt=$(cat "$attempt_file")
attempt=$((attempt + 1))
printf '%s' "$attempt" > "$attempt_file"
printf '%s' "$3" > "$1/worker-$phase.prompt"
printf '%s' "$3" > "$1/worker-$phase-$attempt.prompt"
printf '%s|%s|%s\n' "$phase" "$PWD" "$FIREWEED_BIN" >> "$1/invocations"
case "$2/$phase" in
  noedit/evals|exhaust-impl/impl)
    if [ "$attempt" -eq 1 ]; then
      git rev-parse HEAD > "$1/$phase-phase-head"
      git for-each-ref --format='%(refname)' refs/fireweed/claims > "$1/$phase-claim"
      cp changes/0001-next.md "$1/$phase-held-change"
    else
      git rev-parse HEAD > "$1/$phase-final-head"
    fi
    ;;
esac
if [ "$2" = exit ]; then printf 'partial worker output'; printf 'worker failure' >&2; exit 9; fi
if [ "$2" = commit-exit ]; then
  cat > packages/alpha/evals/next_test.go <<'GO'
package evals
import (
    "testing"
    "example.invalid/next-fixture/packages/alpha"
)
func Test_ALP_002_NewValue(t *testing.T) {
    if alpha.Value() != "new" { t.Fatalf("ALP-002: got %q", alpha.Value()) }
}
GO
  git add packages/alpha/evals/next_test.go
  git commit -q -m 'fixture agent evals commit'
  printf 'package evals\n// STAGED_FAILURE_WORK\n' > packages/alpha/evals/staged_test.go
  git add packages/alpha/evals/staged_test.go
  printf '// TRACKED_FAILURE_WORK\n' >> packages/alpha/evals/next_test.go
  printf 'package evals\n// UNTRACKED_FAILURE_WORK\n' > packages/alpha/evals/untracked_test.go
  printf 'partial worker output'; printf 'worker failure' >&2; exit 9
fi
if [ "$2" = noedit ]; then printf 'no edit'; exit 0; fi
if [ "$2" = retry-both ] && [ "$phase" = evals ] && [ "$attempt" -eq 1 ]; then
  cat > packages/alpha/evals/next_test.go <<'GO'
package evals
import (
    "testing"
    "example.invalid/next-fixture/packages/alpha"
)
func Test_ALP_002_NewValue(t *testing.T) {
    if alpha.Value() != "old" { t.Fatalf("ALP-002: got %q", alpha.Value()) }
}
GO
  printf 'package evals\n// RETAINED_EVAL_WORK\n' > packages/alpha/evals/retained_test.go
  printf 'worker-evals-1'
  exit 0
fi
if [ "$2" = retry-both ] && [ "$phase" = evals ] && [ "$attempt" -eq 2 ]; then
  if [ -f packages/alpha/evals/retained_test.go ]; then printf 'retained\n' > "$1/evals-retention"; else printf 'lost\n' > "$1/evals-retention"; fi
fi
if [ "$phase" = impl ]; then
  wrong=0
  case "$2" in
    retry-impl|retry-both) [ "$attempt" -ne 1 ] || wrong=1 ;;
    retry-third) [ "$attempt" -ge 3 ] || wrong=1 ;;
    exhaust-impl) wrong=1 ;;
  esac
  if [ "$wrong" -eq 1 ]; then
    wrong_value=wrong
    [ "$2" != retry-third ] || wrong_value="wrong-$attempt"
    printf 'package internal\nfunc Value() string { return "%s" }\n' "$wrong_value" > packages/alpha/internal/value.go
    printf 'package internal\nconst RetainedWork = "RETAINED_IMPL_WORK"\n' > packages/alpha/internal/retained.go
    printf 'worker-impl-%s' "$attempt"
    exit 0
  fi
  if [ "$attempt" -gt 1 ]; then
    if [ -f packages/alpha/internal/retained.go ]; then printf 'retained\n' > "$1/impl-retention"; else printf 'lost\n' > "$1/impl-retention"; fi
  fi
fi
sleep 0.15
case "$phase" in
  evals)
    cat > packages/alpha/evals/next_test.go <<'GO'
package evals
import (
    "testing"
    "example.invalid/next-fixture/packages/alpha"
)
func Test_ALP_002_NewValue(t *testing.T) { // EVAL_CONTENT_MARKER
    if alpha.Value() != "new" { t.Fatalf("ALP-002: got %q", alpha.Value()) }
}
GO
    ;;
  impl)
    cat > packages/alpha/internal/value.go <<'GO'
package internal
func Value() string { return "new" }
GO
    ;;
  *) exit 8 ;;
esac
if [ "$2" = commit-success ]; then
  git add -A
  git commit -q -m "fixture agent $phase first commit"
  printf '%s %s\n' "$phase-first" "$(git rev-parse HEAD)" >> "$1/fixture-commits"
  case "$phase" in
    evals)
      printf 'package evals\n// SECOND_AGENT_COMMIT\n' > packages/alpha/evals/second_test.go
      git add packages/alpha/evals/second_test.go
      git commit -q -m 'fixture agent evals second commit'
      printf '%s %s\n' 'evals-second' "$(git rev-parse HEAD)" >> "$1/fixture-commits"
      printf 'package evals\n// STAGED_EVAL_WORK\n' > packages/alpha/evals/staged_test.go
      git add packages/alpha/evals/staged_test.go
      printf '// TRACKED_EVAL_WORK\n' >> packages/alpha/evals/next_test.go
      printf 'package evals\n// UNTRACKED_EVAL_WORK\n' > packages/alpha/evals/untracked_test.go
      ;;
  esac
fi
printf 'worker-%s' "$phase"
`)
	nextWrite(t, logDir, "auditor.sh", `#!/bin/bash
printf '%s' "$2" > "$1/audit.prompt"
printf 'audit|%s|%s\n' "$PWD" "$FIREWEED_BIN" >> "$1/invocations"
printf '%s' "$PWD" > "$1/audit.cwd"
cat >> changes/0001-next.md <<'AUDIT'

## Audit
No findings
Checked IDs: ALP-002
AUDIT
if [ -f "$1/commit-success" ]; then
  git add changes/0001-next.md
  git -c user.name=Fixture -c user.email=fixture@example.invalid commit -q -m 'fixture agent audit commit'
  printf '%s %s\n' 'audit' "$(git rev-parse HEAD)" >> "$1/fixture-commits"
fi
printf 'auditor'
`)
	if workerMode == "commit-success" {
		nextWrite(t, logDir, "commit-success", "enabled\n")
	}
	nextWrite(t, root, ".gitignore", ".fireweed/runs/\n.fireweed/go-test.log\n")
	nextWrite(t, root, "go.mod", "module example.invalid/next-fixture\n\ngo 1.22\n")
	nextWrite(t, root, "SYSTEM.md", "# Fixture\nSYSTEM_CONTEXT_MARKER\n")
	nextWrite(t, root, "fireweed.yaml", fmt.Sprintf(`fireweed: %q
version: 1
base: main
modules: ["packages/*"]
module_defaults:
  interface: [api.go]
  evals: [evals/**]
  disposable: [internal/**]
hooks:
  eval: [sh, .fireweed/eval.sh, "{module}", "{report}", %q]
  boundaries: [sh, .fireweed/boundaries.sh]
agent:
  default: fixture-worker
  commands:
    fixture-worker: [bash, %q, %q, %q, "{prompt}"]
    fixture-auditor: [bash, %q, %q, "{prompt}"]
audit:
  agent: fixture-auditor
timeout: 50ms
`, "="+assets.Version(), logDir, worker, logDir, workerMode, auditor, logDir))
	nextWrite(t, root, ".fireweed/eval.sh", `#!/bin/sh
if [ -f packages/alpha/evals/staged_test.go ] && [ ! -f "$3/evals-observed" ]; then
  git rev-parse HEAD > "$3/evals-reset-head"
  git diff --cached --name-only > "$3/evals-staged"
  git diff --name-only > "$3/evals-unstaged"
  git ls-files --others --exclude-standard > "$3/evals-untracked"
  touch "$3/evals-observed"
fi
go test ./packages/alpha/evals > .fireweed/go-test.log 2>&1
code=$?
case_name='`+nextValueCase+`'
if [ "$code" -eq 0 ]; then
  result=''
  printf 'fixture testcase %s passed\n' "$case_name"
else
  result='<failure message="Go eval failed"/>'
  cat .fireweed/go-test.log
fi
printf '<testsuite><testcase name="ALP-001" classname="fixture"/><testcase name="%s" classname="fixture">%s</testcase></testsuite>' "$case_name" "$result" > "$2"
exit "$code"
`)
	nextWrite(t, root, ".fireweed/boundaries.sh", "#!/bin/sh\nexit 0\n")
	nextWrite(t, root, "packages/alpha/SPEC.md", "---\nname: alpha\nid_prefix: ALP\ndepends_on: []\n---\n# Alpha\n\n## Specs\n\n### ALP-001\nAlpha MUST return its value.\n\n## Decisions\n")
	nextWrite(t, root, "packages/alpha/api.go", "package alpha\nimport \"example.invalid/next-fixture/packages/alpha/internal\"\nfunc Value() string { return internal.Value() }\n")
	nextWrite(t, root, "packages/alpha/internal/value.go", "package internal\n// FULL_INTERNAL_SECRET\nfunc Value() string { return \"old\" }\n")
	nextWrite(t, root, "packages/alpha/evals/existing_test.go", "package evals\nimport (\"testing\"; \"example.invalid/next-fixture/packages/alpha\")\nfunc Test_ALP_001_Value(t *testing.T) { if alpha.Value() == \"\" { t.Fatal(\"empty\") } }\n")
	nextGit(t, root, "init", "-q")
	nextGit(t, root, "checkout", "-q", "-b", "main")
	nextGit(t, root, "config", "user.name", "Fixture")
	nextGit(t, root, "config", "user.email", "fixture@example.invalid")
	if queued && !approved {
		nextCommit(t, root, "base fixture")
		nextGit(t, root, "checkout", "-q", "-b", "feature")
	}
	if queued {
		nextWrite(t, root, nextChange, "---\nmodule: alpha\nbases: {}\n---\n\n## Motivation\nOne new value is needed.\n\n## Interface\nExisting Value function.\n\n## Added\n\n### new:value\nAlpha MUST return the new value.\n\n## Modified\n\n## Removed\n\n## Decisions\n")
	}
	nextCommit(t, root, "approved fixture")
	for _, d := range project.Check(root) {
		if !d.Warning {
			t.Fatalf("bad fixture: %#v", d)
		}
	}
	return nextFixture{root, logDir}
}

func (f nextFixture) run(allow bool) (runner.NextResult, error) {
	return runner.Next(context.Background(), runner.NextRequest{Root: f.root, Bin: "/fixture/next-bin", AllowUnmerged: allow, Timeout: 20 * time.Second})
}

func (f nextFixture) noAgent(t *testing.T) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(f.logDir, "invocations")); !os.IsNotExist(err) {
		t.Errorf("agent invoked: %v", err)
	}
}

func nextAttempts(t *testing.T, f nextFixture, attempts int) {
	t.Helper()
	nextWrite(t, f.root, "fireweed.yaml", nextRead(t, f.root, "fireweed.yaml")+fmt.Sprintf("attempts: %d\n", attempts))
	nextCommit(t, f.root, "configure attempts")
	for _, d := range project.Check(f.root) {
		if !d.Warning {
			t.Fatalf("invalid attempts fixture: %#v", d)
		}
	}
}

func nextInvocations(t *testing.T, f nextFixture) []string {
	t.Helper()
	return strings.Split(strings.TrimSpace(nextRead(t, f.logDir, "invocations")), "\n")
}

func Test_RUN_010_EmptyQueue(t *testing.T) {
	f := newNextFixture(t, false, true, "normal")
	before := nextGit(t, f.root, "rev-parse", "HEAD")
	r, err := f.run(false)
	if err != nil || !r.Empty || len(r.Steps) != 0 || nextGit(t, f.root, "rev-parse", "HEAD") != before {
		t.Errorf("empty Next = %#v, %v", r, err)
	}
	f.noAgent(t)
}

func Test_RUN_010_AllBlockedQueue(t *testing.T) {
	f := newNextFixture(t, true, true, "normal")
	change := nextRead(t, f.root, nextChange)
	nextWrite(t, f.root, nextChange, strings.Replace(change, "module: alpha\n", "module: alpha\nblocked: human review\n", 1))
	nextCommit(t, f.root, "block queue")
	r, err := f.run(false)
	if err != nil || !r.Empty || len(r.Steps) != 0 {
		t.Errorf("all-blocked Next = %#v, %v", r, err)
	}
	if refs := nextGit(t, f.root, "for-each-ref", "refs/fireweed/claims"); refs != "" {
		t.Errorf("all-blocked queue claimed change: %s", refs)
	}
	f.noAgent(t)
}

func Test_RUN_011_RUN_012_StartAndApprovalPrecedeAgents(t *testing.T) {
	t.Run("unmerged", func(t *testing.T) {
		f := newNextFixture(t, true, false, "normal")
		before := nextGit(t, f.root, "rev-parse", "HEAD")
		_, err := f.run(false)
		if err == nil || !strings.Contains(strings.ToLower(err.Error()), "approv") {
			t.Errorf("unapproved Next error = %v", err)
		}
		if nextGit(t, f.root, "rev-parse", "HEAD") != before || strings.Contains(nextRead(t, f.root, nextChange), "run:") {
			t.Error("unapproved change was claimed or assigned")
		}
		if out := nextGit(t, f.root, "for-each-ref", "refs/fireweed/claims"); out != "" {
			t.Errorf("unapproved claim = %s", out)
		}
		f.noAgent(t)
	})
	t.Run("start_failure", func(t *testing.T) {
		f := newNextFixture(t, true, true, "normal")
		nextWrite(t, f.root, "stray.txt", "dirty\n")
		_, err := f.run(false)
		if code, _, ok := contracts.ErrorCode(err); !ok || code != "P01" {
			t.Errorf("dirty start error code = %q (present: %t), want P01 (error: %v)", code, ok, err)
		}
		f.noAgent(t)
	})
	t.Run("first_unblocked", func(t *testing.T) {
		f := newNextFixture(t, true, true, "exit")
		nextWrite(t, f.root, "packages/beta/SPEC.md", "---\nname: beta\nid_prefix: BET\ndepends_on: []\n---\n# Beta\n\n## Specs\n\n### BET-001\nBeta MUST work.\n")
		nextWrite(t, f.root, "changes/0000-blocked.md", "---\nmodule: beta\nblocked: human review\n---\n\n## Motivation\nBlocked work.\n\n## Interface\n\n## Added\n\n## Modified\n\n## Removed\n\n## Decisions\n")
		nextCommit(t, f.root, "blocked first change")
		_, err := f.run(false)
		if err == nil {
			t.Error("expected worker failure after eligible start")
		}
		state, currentErr := workflow.Current(f.root, "next")
		if currentErr != nil || state.Change.Slug != "next" || state.Phase != "evals" {
			t.Errorf("selected change = %#v, %v", state, currentErr)
		}
	})
	t.Run("unapproved_archive_bound", func(t *testing.T) {
		f := newNextFixture(t, true, true, "normal")
		nextGit(t, f.root, "update-ref", "refs/remotes/origin/main", "HEAD")
		nextWrite(t, f.root, "changes/archive/0000-prior.md", "---\nmodule: alpha\nphase: applied\nrun: prior\nbases: {}\n---\n\n## Motivation\nPrior work.\n\n## Interface\n\n## Added\n\n## Modified\n\n## Removed\n\n## Decisions\n")
		nextWrite(t, f.root, "fireweed.yaml", nextRead(t, f.root, "fireweed.yaml")+"authoring:\n  max_unapproved: 1\n")
		nextCommit(t, f.root, "unapproved prior archive")
		for _, d := range project.Check(f.root) {
			if !d.Warning {
				t.Fatalf("bad bound fixture: %#v", d)
			}
		}
		_, err := f.run(false)
		if code, _, ok := contracts.ErrorCode(err); !ok || code != "P07" {
			t.Errorf("unapproved archive bound error code = %q (present: %t), want P07 (error: %v)", code, ok, err)
		}
		if refs := nextGit(t, f.root, "for-each-ref", "refs/fireweed/claims"); refs != "" {
			t.Errorf("P07 claimed change: %s", refs)
		}
		f.noAgent(t)
	})
	t.Run("shared_base_approval", func(t *testing.T) {
		f := newNextFixture(t, true, false, "exit")
		nextGit(t, f.root, "update-ref", "refs/remotes/origin/main", "HEAD")
		_, err := f.run(false)
		if err == nil {
			t.Error("expected worker failure after shared-base approval")
		}
		state, currentErr := workflow.Current(f.root, "next")
		if currentErr != nil || state.Phase != "evals" {
			t.Errorf("shared-base approval = %#v, %v", state, currentErr)
		}
	})
	t.Run("allow_unmerged", func(t *testing.T) {
		f := newNextFixture(t, true, false, "exit")
		_, err := f.run(true)
		if err == nil {
			t.Error("expected worker failure after allowed start")
		}
		state, currentErr := workflow.Current(f.root, "next")
		if currentErr != nil || state.Phase != "evals" || state.Run == "" || !strings.Contains(nextRead(t, f.root, nextChange), "ALP-002") {
			t.Errorf("allowed start = %#v, %v", state, currentErr)
		}
	})
}

func Test_RUN_011_WaitingHeadSelectsIndependent(t *testing.T) {
	f := runBlockedDependencyFixture(t)
	request := runner.NextRequest{Root: f.root, Bin: "/fixture/run-bin", Timeout: 20 * time.Second}
	blocked, blockErr := runner.Next(context.Background(), request)
	if code, _, ok := contracts.ErrorCode(blockErr); !ok || code != "P2-01" {
		t.Errorf("Next blocking error code = %q (present: %t), want P2-01 (error: %v)", code, ok, blockErr)
	}
	if blockErr == nil || !strings.Contains(blockErr.Error(), "no fail-first case for ALP-002") || blocked.State.Change.Slug != "alpha" || blocked.State.Phase != "evals" {
		t.Fatalf("fixture alpha did not block: %#v, %v", blocked, blockErr)
	}
	eligible, err := workflow.Eligible(f.root)
	if err != nil || len(eligible) != 1 || eligible[0].Slug != "gamma" {
		t.Fatalf("fixture eligible queue = %#v, %v", eligible, err)
	}
	result, err := runner.Next(context.Background(), request)
	if err != nil || result.Empty || result.State.Change.Slug != "gamma" || result.State.Phase != "applied" {
		t.Errorf("Next past waiting beta = %#v, %v", result, err)
	}
	assertRunBetaWaiting(t, f)
}

func Test_RUN_010_EntirelyWaitingQueue(t *testing.T) {
	f := runBlockedDependencyFixture(t)
	request := runner.NextRequest{Root: f.root, Bin: "/fixture/run-bin", Timeout: 20 * time.Second}
	blocked, blockErr := runner.Next(context.Background(), request)
	if code, _, ok := contracts.ErrorCode(blockErr); !ok || code != "P2-01" {
		t.Errorf("Next blocking error code = %q (present: %t), want P2-01 (error: %v)", code, ok, blockErr)
	}
	if blockErr == nil || !strings.Contains(blockErr.Error(), "no fail-first case for ALP-002") || blocked.State.Change.Slug != "alpha" || blocked.State.Phase != "evals" {
		t.Fatalf("fixture alpha did not block: %#v, %v", blocked, blockErr)
	}
	if err := os.Remove(filepath.Join(f.root, "changes/0003-gamma.md")); err != nil {
		t.Fatal(err)
	}
	nextCommit(t, f.root, "leave only waiting beta")
	before := nextGit(t, f.root, "rev-parse", "HEAD")
	invocations := runInvocations(t, f)
	eligible, err := workflow.Eligible(f.root)
	if err != nil || len(eligible) != 0 {
		t.Fatalf("fixture entirely waiting queue = %#v, %v", eligible, err)
	}
	empty, err := runner.Next(context.Background(), request)
	if err != nil || !empty.Empty || len(empty.Steps) != 0 {
		t.Errorf("Next with entirely waiting queue = %#v, %v", empty, err)
	}
	if nextGit(t, f.root, "rev-parse", "HEAD") != before || strings.Join(runInvocations(t, f), "\n") != strings.Join(invocations, "\n") {
		t.Error("entirely waiting Next changed HEAD or invoked an agent")
	}
}

func Test_RUN_013_RUN_014_CompleteSpecChange(t *testing.T) {
	f := newNextFixture(t, true, true, "normal")
	before := nextGit(t, f.root, "rev-parse", "HEAD")
	r, err := f.run(false)
	if err != nil {
		t.Fatalf("Next: %#v, %v", r, err)
	}
	if r.Empty || r.State.Phase != "applied" || r.State.Change.Slug != "next" || r.State.Run == "" || r.State.ClaimOID != "" || r.State.Snapshot.Root != f.root {
		t.Errorf("applied result = %#v", r)
	}
	if len(r.Steps) != 3 {
		t.Fatalf("steps = %#v", r.Steps)
	}
	for i, want := range []struct{ phase, role, stdout string }{{"evals", "worker", "worker-evals"}, {"audit", "audit", "auditor"}, {"impl", "worker", "worker-impl"}} {
		got := r.Steps[i]
		if got.Phase != want.phase || got.Role != want.role || got.Agent.Stdout != want.stdout || got.Agent.ExitCode != 0 {
			t.Errorf("step %d = %#v", i, got)
		}
	}
	lines := strings.Split(strings.TrimSpace(nextRead(t, f.logDir, "invocations")), "\n")
	if len(lines) != 3 || lines[0] != "evals|"+f.root+"|/fixture/next-bin" || !strings.HasPrefix(lines[1], "audit|") || !strings.HasSuffix(lines[1], "|/fixture/next-bin") || lines[2] != "impl|"+f.root+"|/fixture/next-bin" {
		t.Errorf("invocations = %#v", lines)
	}
	assertContent := func(prompt, category, content string) {
		t.Helper()
		if !strings.Contains(strings.Join(strings.Fields(prompt), " "), strings.Join(strings.Fields(content), " ")) {
			t.Errorf("%s omitted content %q", category, content)
		}
	}
	assertPlaybook := func(prompt, phase string) {
		t.Helper()
		playbook, err := assets.Playbook(phase)
		if err != nil {
			t.Fatalf("load %s playbook: %v", phase, err)
		}
		// Check the public playbook's instructions without requiring its headings
		// or the context command's presentation and whitespace.
		for _, line := range strings.Split(playbook, "\n") {
			line = strings.TrimSpace(line)
			if line != "" && !strings.HasPrefix(line, "#") {
				assertContent(prompt, phase+" playbook", line)
			}
		}
	}
	for _, phase := range []string{"evals", "impl"} {
		prompt := nextRead(t, f.logDir, "worker-"+phase+".prompt")
		for _, want := range []struct{ category, content string }{
			{"change", "One new value is needed."},
			{"change interface description", "Existing Value function."},
			{"added spec", "Alpha MUST return the new value."},
			// This retained spec occurs only in the projected spec, not the change.
			{"projected spec", "Alpha MUST return its value."},
			{"interface contents", "func Value() string { return internal.Value() }"},
			{"SYSTEM", "SYSTEM_CONTEXT_MARKER"},
			{"other implementation contents", "FULL_INTERNAL_SECRET"},
			{"other eval contents", "func Test_ALP_001_Value"},
		} {
			assertContent(prompt, phase+" worker "+want.category, want.content)
		}
		assertPlaybook(prompt, phase)
		if phase == "impl" {
			assertContent(prompt, "impl worker added eval contents", "EVAL_CONTENT_MARKER")
		}
	}
	audit := nextRead(t, f.logDir, "audit.prompt")
	for _, marker := range []string{nextChange, "One new value is needed.", "Alpha MUST return the new value.", "Alpha MUST return its value.", "ALP-002", "EVAL_CONTENT_MARKER", "func Test_ALP_001_Value"} {
		assertContent(audit, "audit context", marker)
	}
	assertPlaybook(audit, "audit")
	for _, secret := range []string{"FULL_INTERNAL_SECRET", "SYSTEM_CONTEXT_MARKER"} {
		if strings.Contains(audit, secret) {
			t.Errorf("audit context exposed %q", secret)
		}
	}
	if _, err := os.Stat(filepath.Join(f.root, nextChange)); !os.IsNotExist(err) {
		t.Errorf("pending change remains: %v", err)
	}
	archived := nextRead(t, f.root, "changes/archive/0001-next.md")
	for _, marker := range []string{"phase: applied", "### ALP-002", "No findings", "- evals ", "- audit ", "- impl ", "agent=bash"} {
		if !strings.Contains(archived, marker) {
			t.Errorf("archive omitted %q", marker)
		}
	}
	if !strings.Contains(nextRead(t, f.root, "packages/alpha/SPEC.md"), "Alpha MUST return the new value.") {
		t.Error("SPEC not applied")
	}
	if refs := nextGit(t, f.root, "for-each-ref", "refs/fireweed/claims"); refs != "" {
		t.Errorf("claim retained: %s", refs)
	}
	if count := nextGit(t, f.root, "rev-list", "--count", before+"..HEAD"); count != "3" {
		t.Errorf("phase commit count = %s", count)
	}
	if old := nextGit(t, f.root, "show", "HEAD~2:packages/alpha/internal/value.go"); !strings.Contains(old, `return "old"`) {
		t.Errorf("evals commit changed implementation: %q", old)
	}
	if first := nextGit(t, f.root, "show", "--format=%s", "--no-patch", "HEAD~2"); !strings.Contains(first, "evals") {
		t.Errorf("first phase commit = %q", first)
	}
	if second := nextGit(t, f.root, "show", "--format=%s", "--no-patch", "HEAD~1"); !strings.Contains(second, "audit") {
		t.Errorf("second phase commit = %q", second)
	}
	if applied := nextGit(t, f.root, "show", "HEAD:changes/archive/0001-next.md"); !strings.Contains(applied, "phase: applied") {
		t.Errorf("third commit did not archive applied state: %q", applied)
	}
	failReport := nextRead(t, f.root, ".fireweed/runs/"+r.State.Run+"/evals/alpha.json")
	passReport := nextRead(t, f.root, ".fireweed/runs/"+r.State.Run+"/impl/alpha.json")
	if !strings.Contains(failReport, "ALP-002") || !strings.Contains(failReport, "fail") || !strings.Contains(passReport, "ALP-002") || !strings.Contains(passReport, "pass") {
		t.Errorf("phase reports omitted genuine fail-first/pass: evals=%q impl=%q", failReport, passReport)
	}
	if _, err := workflow.Current(f.root, "next"); err == nil {
		t.Error("applied change remains current")
	}
}

func Test_RUN_015_InvocationFailureRetainsHeldPhase(t *testing.T) {
	f := newNextFixture(t, true, true, "exit")
	before := nextGit(t, f.root, "rev-parse", "HEAD")
	r, err := f.run(false)
	if err == nil || len(r.Steps) != 1 {
		t.Errorf("invocation failure: error=%v steps=%d, want 1", err, len(r.Steps))
	}
	for i, step := range r.Steps {
		if step.Phase != "evals" || step.Role != "worker" || step.Agent.Stdout != "partial worker output" || step.Agent.ExitCode != 9 || step.Agent.Stderr != "worker failure" {
			t.Errorf("captured invocation %d = %#v", i, step)
		}
	}
	if got := len(nextInvocations(t, f)); got != 1 {
		t.Errorf("agent calls = %d, want 1", got)
	}
	state, currentErr := workflow.Current(f.root, "next")
	if currentErr != nil || state.Phase != "evals" || state.Run == "" || r.State.Phase != "evals" || r.State.Run != state.Run || nextGit(t, f.root, "rev-parse", "HEAD") != before {
		t.Errorf("invocation failure advanced phase: currentErr=%v currentPhase=%q resultPhase=%q runPreserved=%t", currentErr, state.Phase, r.State.Phase, r.State.Run == state.Run)
	}
	if claim := nextGit(t, f.root, "for-each-ref", "--format=%(refname)", "refs/fireweed/claims"); claim != "refs/fireweed/claims/next" || state.ClaimOID == "" {
		t.Errorf("invocation failure lost claim: ref=%q claimOIDPresent=%t", claim, state.ClaimOID != "")
	}
}

func nextAssertExhaustedBlock(t *testing.T, f nextFixture, r runner.NextResult, err error, phase, before string, wantPhaseCommits int) string {
	t.Helper()
	phaseHead := strings.TrimSpace(nextRead(t, f.logDir, phase+"-phase-head"))
	if finalHead := strings.TrimSpace(nextRead(t, f.logDir, phase+"-final-head")); finalHead != phaseHead {
		t.Errorf("fixture %s HEAD changed across attempts: first=%s final=%s", phase, phaseHead, finalHead)
	}
	if claim := strings.TrimSpace(nextRead(t, f.logDir, phase+"-claim")); claim != "refs/fireweed/claims/next" {
		t.Errorf("fixture lacked held claim at %s: %q", phase, claim)
	}
	if got := nextGit(t, f.root, "rev-list", "--count", before+".."+phaseHead); got != fmt.Sprint(wantPhaseCommits) {
		t.Errorf("fixture %s phase commits = %s, want %d", phase, got, wantPhaseCommits)
	}
	held := nextRead(t, f.logDir, phase+"-held-change")
	if !strings.Contains(held, "phase: "+phase) || !strings.Contains(held, "run: "+r.State.Run) || !strings.Contains(held, "### ALP-002") {
		t.Error("fixture held phase lacked expected phase, run or assigned ID")
	}
	blocked := nextRead(t, f.root, nextChange)
	if !strings.Contains(blocked, "phase: "+phase) || !strings.Contains(blocked, "run: "+r.State.Run) || !strings.Contains(blocked, "### ALP-002") || !strings.Contains(blocked, "blocked:") {
		t.Error("block document lost phase, run, assigned ID or reason")
	}
	reason, _ := r.State.Change.Document.Frontmatter["blocked"].(string)
	if r.State.Phase != phase || r.State.Run == "" || len(r.State.Change.Added) != 1 || r.State.Change.Added[0].ID != "ALP-002" || r.State.ClaimOID != "" || r.State.Head != nextGit(t, f.root, "rev-parse", "HEAD") || r.State.Snapshot.Root != f.root || strings.TrimSpace(reason) == "" {
		t.Errorf("returned block state: phase=%q runPresent=%t assignedID=%t claimReleased=%t headMatches=%t snapshotMatches=%t blocked=%q", r.State.Phase, r.State.Run != "", len(r.State.Change.Added) == 1 && r.State.Change.Added[0].ID == "ALP-002", r.State.ClaimOID == "", r.State.Head == nextGit(t, f.root, "rev-parse", "HEAD"), r.State.Snapshot.Root == f.root, reason)
	}
	return assertSavedBlock(t, f.root, "next", nextChange, phaseHead, err)
}

func assertSavedBlock(t *testing.T, root, slug, path, phaseHead string, err error) string {
	t.Helper()
	assertBlockCommit(t, root, slug, path, phaseHead)
	return assertSavedAttempt(t, root, slug, err)
}

func assertBlockCommit(t *testing.T, root, slug, path, phaseHead string) {
	t.Helper()
	if parents := strings.Fields(nextGit(t, root, "rev-list", "--parents", "-n", "1", "HEAD")); len(parents) != 2 || parents[1] != phaseHead {
		t.Errorf("block commit parents = %v, want held phase HEAD %s", parents[1:], phaseHead)
	}
	if paths := nextGit(t, root, "diff-tree", "--no-commit-id", "--name-only", "-r", "HEAD"); paths != path {
		t.Errorf("block commit paths = %q, want only %s", paths, path)
	}
	if status := nextGit(t, root, "--no-optional-locks", "status", "--porcelain", "-uall"); status != "" {
		t.Errorf("blocked checkout dirty: %q", status)
	}
	if claim := nextGit(t, root, "for-each-ref", "--format=%(refname)", "refs/fireweed/claims"); claim != "" {
		t.Errorf("blocked claim retained: %q", claim)
	}
	if _, currentErr := workflow.Current(root, slug); currentErr == nil {
		t.Error("blocked change still held")
	}
}

func assertSavedAttempt(t *testing.T, root, slug string, err error) string {
	t.Helper()
	ref := "refs/fireweed/attempts/" + slug + "/1"
	if err == nil || !strings.Contains(err.Error(), ref) {
		t.Errorf("exhaustion error does not identify %s: %v", ref, err)
	}
	if oid := nextGit(t, root, "for-each-ref", "--format=%(objectname)", ref); oid == "" {
		t.Errorf("saved attempt ref absent: %s", ref)
		return ""
	} else if kind := nextGit(t, root, "cat-file", "-t", oid); kind != "commit" {
		t.Errorf("attempt ref kind = %q, want commit", kind)
	}
	return ref
}

func Test_RUN_023_RUN_024_DefaultEvalsExhaustionBlocks(t *testing.T) {
	f := newNextFixture(t, true, true, "noedit")
	before := nextGit(t, f.root, "rev-parse", "HEAD")
	r, err := f.run(false)
	if code, _, ok := contracts.ErrorCode(err); !ok || code != "P2-01" {
		t.Errorf("Next error code = %q (present: %t), want P2-01 (error: %v)", code, ok, err)
	}
	if err == nil || !strings.Contains(err.Error(), "no fail-first case for ALP-002") {
		t.Errorf("evals exhaustion cause = %v", err)
	}
	if len(r.Steps) != 2 {
		t.Errorf("evals exhaustion steps = %d, want 2", len(r.Steps))
	}
	for i, step := range r.Steps {
		if step.Phase != "evals" || step.Role != "worker" || step.Agent.Stdout != "no edit" || step.Agent.ExitCode != 0 || step.Agent.Stderr != "" {
			t.Errorf("captured invocation %d = %#v", i, step)
		}
	}
	if got := len(nextInvocations(t, f)); got != 2 {
		t.Errorf("agent calls = %d, want 2", got)
	}
	ref := nextAssertExhaustedBlock(t, f, r, err, "evals", before, 0)
	if ref != "" {
		if saved := nextGit(t, f.root, "show", ref+":"+nextChange); !strings.Contains(saved, "phase: evals") || !strings.Contains(saved, "### ALP-002") || strings.Contains(saved, "blocked:") {
			t.Error("saved evals attempt lost held unblocked change")
		}
	}
}

func Test_RUN_021_RUN_022_DefaultRetriesRetainWorkAndFeedbackPerPhase(t *testing.T) {
	f := newNextFixture(t, true, true, "retry-both")
	r, err := f.run(false)
	if err != nil {
		t.Fatalf("Next after retry = %#v, %v", r, err)
	}
	if r.State.Phase != "applied" || len(r.Steps) != 5 {
		t.Fatalf("retry result = %#v", r)
	}
	for i, want := range []struct{ phase, role, output string }{
		{"evals", "worker", "worker-evals-1"},
		{"evals", "worker", "worker-evals"},
		{"audit", "audit", "auditor"},
		{"impl", "worker", "worker-impl-1"},
		{"impl", "worker", "worker-impl"},
	} {
		step := r.Steps[i]
		if step.Phase != want.phase || step.Role != want.role || step.Agent.Stdout != want.output || step.Agent.ExitCode != 0 {
			t.Errorf("step %d = %#v", i, step)
		}
	}
	if got := len(nextInvocations(t, f)); got != 5 {
		t.Errorf("agent calls = %d, want 5", got)
	}
	if got := nextRead(t, f.logDir, "impl-retention"); got != "retained\n" {
		t.Errorf("work seen by second impl agent = %q", got)
	}
	if got := nextRead(t, f.logDir, "evals-retention"); got != "retained\n" {
		t.Errorf("work seen by second evals agent = %q", got)
	}
	for path, marker := range map[string]string{
		"packages/alpha/evals/retained_test.go": "RETAINED_EVAL_WORK",
		"packages/alpha/internal/retained.go":   "RETAINED_IMPL_WORK",
	} {
		if !strings.Contains(nextRead(t, f.root, path), marker) {
			t.Errorf("retained work missing from %s", path)
		}
	}
	for _, phase := range []string{"evals", "impl"} {
		prompt := nextRead(t, f.logDir, "worker-"+phase+"-2.prompt")
		if !strings.Contains(prompt, nextValueCase) {
			t.Errorf("%s retry prompt lacks verification feedback naming testcase %q", phase, nextValueCase)
		}
	}
	if prompt := nextRead(t, f.logDir, "worker-impl-2.prompt"); !strings.Contains(prompt, "--- FAIL: Test_ALP_002_NewValue") {
		t.Error("impl retry prompt lacks the Go test failure output")
	}
}

func Test_RUN_021_ConfiguredThreeAttempts(t *testing.T) {
	f := newNextFixture(t, true, true, "retry-third")
	nextAttempts(t, f, 3)
	r, err := f.run(false)
	if err != nil {
		t.Fatalf("Next with three attempts = %#v, %v", r, err)
	}
	if r.State.Phase != "applied" || len(r.Steps) != 5 {
		t.Fatalf("configured retry result = %#v", r)
	}
	for i, want := range []struct{ phase, output string }{
		{"evals", "worker-evals"}, {"audit", "auditor"},
		{"impl", "worker-impl-1"}, {"impl", "worker-impl-2"}, {"impl", "worker-impl"},
	} {
		if r.Steps[i].Phase != want.phase || r.Steps[i].Agent.Stdout != want.output {
			t.Errorf("step %d = %#v", i, r.Steps[i])
		}
	}
	if got := len(nextInvocations(t, f)); got != 5 {
		t.Errorf("agent calls = %d, want 5", got)
	}
	if prompt := nextRead(t, f.logDir, "worker-impl-3.prompt"); !strings.Contains(prompt, `got "wrong-2"`) {
		t.Error("third attempt lacks the second verification's actual Go output")
	}
}

func Test_RUN_023_RUN_024_ImplExhaustionSavesWorkAndBlocks(t *testing.T) {
	f := newNextFixture(t, true, true, "exhaust-impl")
	before := nextGit(t, f.root, "rev-parse", "HEAD")
	r, err := f.run(false)
	if code, _, ok := contracts.ErrorCode(err); !ok || code != "E01" {
		t.Errorf("Next error code = %q (present: %t), want E01 (error: %v)", code, ok, err)
	}
	if err == nil || !strings.Contains(err.Error(), nextValueCase) {
		t.Errorf("exhaustion cause = %v, want testcase %q", err, nextValueCase)
	}
	if len(r.Steps) != 4 {
		t.Fatalf("exhaustion steps = %d, want 4", len(r.Steps))
	}
	for i, want := range []struct{ phase, role, output string }{
		{"evals", "worker", "worker-evals"}, {"audit", "audit", "auditor"},
		{"impl", "worker", "worker-impl-1"}, {"impl", "worker", "worker-impl-2"},
	} {
		step := r.Steps[i]
		if step.Phase != want.phase || step.Role != want.role || step.Agent.Stdout != want.output || step.Agent.Stderr != "" || step.Agent.ExitCode != 0 {
			t.Errorf("captured step %d = %#v", i, step)
		}
	}
	if got := len(nextInvocations(t, f)); got != 4 {
		t.Errorf("agent calls = %d, want 4", got)
	}
	ref := nextAssertExhaustedBlock(t, f, r, err, "impl", before, 2)
	if ref != "" {
		if got := nextGit(t, f.root, "show", ref+":packages/alpha/internal/value.go"); !strings.Contains(got, `return "wrong"`) {
			t.Errorf("saved implementation value = %q", got)
		}
		if got := nextGit(t, f.root, "show", ref+":packages/alpha/internal/retained.go"); !strings.Contains(got, "RETAINED_IMPL_WORK") {
			t.Errorf("saved retained work = %q", got)
		}
	}
	if got := nextRead(t, f.root, "packages/alpha/internal/value.go"); !strings.Contains(got, `return "old"`) {
		t.Errorf("restored implementation value = %q", got)
	}
	if _, statErr := os.Stat(filepath.Join(f.root, "packages/alpha/internal/retained.go")); !os.IsNotExist(statErr) {
		t.Errorf("retained work remains in checkout: %v", statErr)
	}
}
