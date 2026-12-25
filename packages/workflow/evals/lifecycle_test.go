package evals_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lurkshark/fireweed/packages/assets"
	"github.com/lurkshark/fireweed/packages/checks"
	"github.com/lurkshark/fireweed/packages/contracts"
	"github.com/lurkshark/fireweed/packages/gitstore"
	"github.com/lurkshark/fireweed/packages/project"
	"github.com/lurkshark/fireweed/packages/workflow"
)

const oldClause = "Alpha MUST return the old value."
const newClause = "Alpha MUST return the revised value."

func write(t *testing.T, root, name, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

func git(t *testing.T, root string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_AUTHOR_NAME=Fixture", "GIT_AUTHOR_EMAIL=fixture@example.invalid", "GIT_COMMITTER_NAME=Fixture", "GIT_COMMITTER_EMAIL=fixture@example.invalid")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, stderr.String())
	}
	return strings.TrimSpace(string(out))
}

func head(t *testing.T, root string) string { t.Helper(); return git(t, root, "rev-parse", "HEAD") }
func commit(t *testing.T, root, message string) {
	t.Helper()
	git(t, root, "add", "-A")
	git(t, root, "commit", "-m", message)
}

func fixture(t *testing.T, configExtra, changeFront, added, modified, removed string) string {
	t.Helper()
	root := t.TempDir()
	var err error
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	write(t, root, "SYSTEM.md", "# Fixture system\nLocal lifecycle fixture.\n")
	write(t, root, ".gitignore", ".fireweed/runs/\n")
	write(t, root, "fireweed.yaml", `fireweed: "=`+assets.Version()+`"
version: 1
base: main
modules: ["packages/*"]
module_defaults:
  interface: [api.go]
  evals: [evals/**]
  disposable: [internal/**]
hooks:
  eval: [sh, .fireweed/eval.sh, "{module}", "{report}"]
  boundaries: [sh, .fireweed/boundaries.sh]
`+configExtra)
	write(t, root, ".fireweed/eval.sh", `#!/bin/sh
printf 'fixture-hook-output\n'
module="$1"
printf 'fixture-hook-stderr for %s\n' "$module" >&2
report="$2"
if [ "$module" = alpha ]; then
  if [ -f packages/alpha/internal/ready ]; then result=''; exitcode=0
  else result='<failure message="expected before implementation"/>'; exitcode=1; fi
  if [ -f .fireweed/unrelated ]; then other='<failure message="known unrelated"/>'; exitcode=1
  else other=''; fi
  printf '<testsuite><testcase name="ALP-001" classname="fixture">%s</testcase><testcase name="ALP-002" classname="fixture">%s</testcase></testsuite>' "$result" "$other" > "$report"
  exit "$exitcode"
fi
if [ "$module" = beta ] && [ -f .fireweed/beta-fail ]; then result='<failure/>'; exitcode=1
elif [ "$module" = gamma ] && [ -f .fireweed/gamma-fail ]; then result='<failure/>'; exitcode=1
else result=''; exitcode=0; fi
case "$module" in beta) id=BET-001;; gamma) id=GAM-001;; *) exit 2;; esac
printf '<testsuite><testcase name="%s" classname="fixture">%s</testcase></testsuite>' "$id" "$result" > "$report"
exit "$exitcode"
`)
	write(t, root, ".fireweed/boundaries.sh", `#!/bin/sh
if [ -f .fireweed/boundary-fail ] && [ -f packages/alpha/internal/ready ]; then printf 'alpha: forbidden dependency\n'; exit 1; fi
`)
	write(t, root, "packages/alpha/SPEC.md", "---\nname: alpha\nid_prefix: ALP\ndepends_on: []\n---\n# Alpha\n\n## Specs\n\n### ALP-001\n"+oldClause+"\n\n### ALP-002\nAlpha MUST retain the second behavior.\n\n## Decisions\nRetain old policy.\n")
	write(t, root, "packages/alpha/api.go", "package alpha\n")
	write(t, root, "packages/beta/SPEC.md", "---\nname: beta\nid_prefix: BET\ndepends_on: [alpha]\n---\n# Beta\n\n## Specs\n\n### BET-001\nBeta MUST follow alpha.\n")
	write(t, root, "packages/gamma/SPEC.md", "---\nname: gamma\nid_prefix: GAM\ndepends_on: [beta]\n---\n# Gamma\n\n## Specs\n\n### GAM-001\nGamma MUST follow beta.\n")
	if modified == "" {
		modified = "### ALP-001\n" + newClause + "\n"
	}
	base := contracts.SpecHash(contracts.Item{ID: "ALP-001", Body: oldClause + "\n"})
	if removed != "" {
		base += "\n  ALP-002: " + contracts.SpecHash(contracts.Item{ID: "ALP-002", Body: "Alpha MUST retain the second behavior.\n"})
	}
	write(t, root, "changes/0001-manual.md", "---\nmodule: alpha\nbases:\n  ALP-001: "+base+"\n"+changeFront+"---\n\n## Motivation\nUsers need a revised alpha value.\n\n## Interface\nAlpha public value is revised.\n\n## Added\n"+added+"\n## Modified\n"+modified+"\n## Removed\n"+removed+"\n## Decisions\nUse the revised policy.\n\n## Removed decisions\nRetain old policy.\n")
	git(t, root, "init")
	git(t, root, "checkout", "-b", "main")
	commit(t, root, "approved fixture")
	for _, d := range project.Check(root) {
		if !d.Warning {
			t.Fatalf("invalid lifecycle fixture: %#v", d)
		}
	}
	return root
}

func exposeRunArtifacts(t *testing.T, root string) {
	t.Helper()
	git(t, root, "config", "core.excludesFile", os.DevNull)
	git(t, root, "rm", "--", ".gitignore")
	commit(t, root, "fixture without a run artifact ignore rule")
}

func start(t *testing.T, root string) workflow.State {
	t.Helper()
	s, err := workflow.Start(root, "manual")
	if err != nil {
		t.Fatalf("Start: %v, diagnostics: %#v", err, s.Diagnostics)
	}
	return s
}

func request(root string) workflow.Request {
	return workflow.Request{Root: root, Change: "manual", Bin: "/tmp/fireweed-fixture", Timeout: 2 * time.Second}
}
func verify(root string, quick bool) (workflow.Result, error) {
	r := request(root)
	r.Quick = quick
	return workflow.Verify(context.Background(), r)
}
func done(root string) (workflow.Result, error) {
	return workflow.Done(context.Background(), request(root))
}

func containsCode(ds []project.Diagnostic, code string) bool {
	for _, d := range ds {
		if d.Code == code {
			return true
		}
	}
	return false
}

func assertErrorCode(t *testing.T, operation string, err error, want string) {
	t.Helper()
	if code, _, ok := contracts.ErrorCode(err); !ok || code != want {
		t.Errorf("%s ErrorCode(%v) = %q (found %t), want %s", operation, err, code, ok, want)
	}
}

func Test_FLOW_001_FLOW_006_FLOW_007_FLOW_008_FLOW_012_FLOW_013_FLOW_014_FLOW_017_FLOW_018_FLOW_019_FLOW_053_StartAssignsLateIDsAndRetainsSnapshotWithoutCommit(t *testing.T) {
	root := fixture(t, "", "", "### new:first\nFirst MUST work.\n\n### new:second\nSecond MUST use new:first.\n", "", "")
	before := head(t, root)
	s := start(t, root+"/.")
	if s.Phase != "evals" || s.Run == "" || s.ClaimOID == "" || s.PhaseBase != before || head(t, root) != before {
		t.Errorf("start state = %#v; head before %s after %s", s, before, head(t, root))
	}
	b, _ := os.ReadFile(filepath.Join(root, "changes/0001-manual.md"))
	if strings.Contains(string(b), "new:first") || strings.Contains(string(b), "new:second") || !strings.Contains(string(b), "### ALP-003") || !strings.Contains(string(b), "### ALP-004") || !strings.Contains(string(b), "use ALP-003") {
		t.Errorf("late IDs not assigned throughout change: %s", b)
	}
	if len(s.Change.Added) != 2 || s.Change.Added[0].ID != "ALP-003" || s.Change.Added[1].ID != "ALP-004" {
		t.Errorf("returned Added IDs = %#v", s.Change.Added)
	}
	alphaProjected := ""
	for _, module := range s.Snapshot.Modules {
		if module.Name == "alpha" {
			alphaProjected = module.Document.Body
		}
	}
	if !strings.Contains(alphaProjected, newClause) || !strings.Contains(alphaProjected, "First MUST work.") || !strings.Contains(alphaProjected, "### ALP-003") || !strings.Contains(alphaProjected, "### ALP-004") {
		t.Errorf("returned snapshot does not project the approved change: %q", alphaProjected)
	}
	edited := strings.Replace(string(b), "First MUST work.", "First MUST change after approval.", 1)
	if edited == string(b) {
		t.Fatal("fixture change has no approved Added body to edit")
	}
	write(t, root, "changes/0001-manual.md", edited)
	current, err := workflow.Current(root, "")
	if err != nil || current.Run != s.Run || current.Change.Slug != "manual" || current.Snapshot.Root != root {
		t.Errorf("Current = %#v, %v", current, err)
	}
	currentAlpha := ""
	for _, module := range current.Snapshot.Modules {
		if module.Name == "alpha" {
			currentAlpha = module.Document.Body
		}
	}
	if currentAlpha != alphaProjected {
		t.Errorf("Current snapshot changed after editing the held change: got %q, approved %q", currentAlpha, alphaProjected)
	}
	if s.Snapshot.Root != root || len(s.Snapshot.Modules) != 3 {
		t.Errorf("returned projected snapshot = %#v", s.Snapshot)
	}
	second := fixture(t, "", "", "", "", "")
	if another := start(t, second); another.Run == "" || another.Run == s.Run {
		t.Errorf("separate starts returned runs %q and %q", s.Run, another.Run)
	}
}

func Test_FLOW_007_StartReservesCurrentAndPreviouslyRemovedIDs(t *testing.T) {
	root := fixture(t, "", "", "### new:reserved\nNew new:reserved behavior MUST work.\n", "", "### ALP-002\n")
	write(t, root, "changes/archive/0000-prior.md", `---
module: alpha
phase: applied
---

## Motivation
Retire the earlier third behavior.

## Interface

## Added

## Modified

## Removed
### ALP-003

## Decisions

`)
	change := readFile(t, root, "changes/0001-manual.md")
	write(t, root, "changes/0001-manual.md", strings.Replace(change, "Alpha public value is revised.", "Alpha public value is revised for new:reserved.", 1))
	commit(t, root, "approved reserved-ID fixture")

	s := start(t, root)
	if len(s.Change.Added) != 1 || s.Change.Added[0].ID != "ALP-004" {
		t.Fatalf("Start assigned Added = %#v; want ALP-004 after current ALP-001/002 and archived removal ALP-003", s.Change.Added)
	}
	if len(s.Change.Removed) != 1 || s.Change.Removed[0].ID != "ALP-002" {
		t.Fatalf("Start lost the removal of current ALP-002: %#v", s.Change.Removed)
	}
	recorded := readFile(t, root, "changes/0001-manual.md")
	for _, want := range []string{"### ALP-004", "New ALP-004 behavior MUST work.", "revised for ALP-004.", "### ALP-002"} {
		if !strings.Contains(recorded, want) {
			t.Errorf("recorded change lacks %q: %s", want, recorded)
		}
	}
	if strings.Contains(recorded, "new:reserved") {
		t.Errorf("Start left an Added handle in the recorded change: %s", recorded)
	}
}

func Test_FLOW_010_FLOW_011_RequiresCleanEligibleQueueHead(t *testing.T) {
	clean := fixture(t, "", "", "", "", "")
	if _, err := workflow.Start(clean, "manual"); err != nil {
		t.Errorf("clean eligible queue head rejected: %v", err)
	}
	for _, dirty := range []string{"tracked", "untracked"} {
		t.Run(dirty, func(t *testing.T) {
			root := fixture(t, "", "", "", "", "")
			if dirty == "tracked" {
				write(t, root, "SYSTEM.md", "edited\n")
			} else {
				write(t, root, "stray.txt", "untracked\n")
			}
			if _, err := workflow.Start(root, "manual"); err == nil {
				t.Error("dirty repository claimed")
			}
		})
	}
	root := fixture(t, "", "", "", "", "")
	write(t, root, "changes/0000-first.md", "---\nmodule: alpha\n---\n## Motivation\nFirst request.\n\n## Interface\n\n## Added\n\n## Modified\n\n## Removed\n\n## Decisions\n")
	commit(t, root, "earlier queued change")
	if _, err := workflow.Start(root, "manual"); err == nil {
		t.Error("later queued change claimed")
	}
}

func Test_FLOW_001_FLOW_016_FLOW_017_LinkedWorktreeExcludesCompetingOwner(t *testing.T) {
	root := fixture(t, "", "", "", "", "")
	other := filepath.Join(t.TempDir(), "linked")
	git(t, root, "worktree", "add", "-b", "linked", other, "HEAD")
	type attempt struct {
		root  string
		state workflow.State
		err   error
	}
	gate := make(chan struct{})
	results := make(chan attempt, 2)
	for _, dir := range []string{root, other} {
		go func(dir string) {
			<-gate
			s, err := workflow.Start(dir, "manual")
			results <- attempt{dir, s, err}
		}(dir)
	}
	close(gate)
	timer := time.NewTimer(10 * time.Second)
	defer timer.Stop()
	var attempts [2]attempt
	for i := range attempts {
		select {
		case attempts[i] = <-results:
		case <-timer.C:
			t.Fatal("simultaneous claim attempts did not finish")
		}
	}
	winners := 0
	for _, result := range attempts {
		if result.err == nil {
			winners++
			if got, err := workflow.Current(result.root, "manual"); err != nil || got.ClaimOID != result.state.ClaimOID {
				t.Errorf("winner lost claim: %#v, %v", got, err)
			}
		} else if _, err := workflow.Current(result.root, "manual"); err == nil {
			t.Errorf("losing worktree %s resolved foreign claim", result.root)
		}
	}
	if winners != 1 {
		t.Errorf("simultaneous claims had %d winners: %#v", winners, attempts)
	}
}

func Test_FLOW_009_FLOW_015_ApprovalWarningAndSharedUnapprovedLimit(t *testing.T) {
	approved := fixture(t, "", "", "", "", "")
	if s := start(t, approved); containsCode(s.Diagnostics, "P04") {
		t.Error("local-base approval warned")
	}
	shared := fixture(t, "", "", "", "", "")
	sharedBase := head(t, shared)
	git(t, shared, "checkout", "-b", "feature")
	git(t, shared, "checkout", "main")
	git(t, shared, "rm", "changes/0001-manual.md")
	commit(t, shared, "local base lacks pending change")
	git(t, shared, "update-ref", "refs/remotes/origin/main", sharedBase)
	git(t, shared, "checkout", "feature")
	if s := start(t, shared); containsCode(s.Diagnostics, "P04") {
		t.Error("shared-base approval warned")
	}
	for _, tc := range []struct {
		name   string
		limit  int
		config string
		reject bool
	}{
		{name: "default-below", limit: 4},
		{name: "default-at", limit: 5, reject: true},
		{name: "configured-at", limit: 2, config: "authoring:\n  max_unapproved: 2\n", reject: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := fixture(t, tc.config, "", "", "", "")
			git(t, root, "checkout", "-b", "feature")
			git(t, root, "checkout", "main")
			git(t, root, "rm", "changes/0001-manual.md")
			commit(t, root, "base without pending change")
			git(t, root, "update-ref", "refs/remotes/origin/main", head(t, root))
			git(t, root, "checkout", "feature")
			for i := 0; i < tc.limit; i++ {
				write(t, root, fmt.Sprintf("changes/archive/%04d-prior.md", i+1), fmt.Sprintf("---\nmodule: alpha\nphase: applied\n---\n## Motivation\nPrior %d.\n", i))
				commit(t, root, "archived prior")
			}
			before := head(t, root)
			s, err := workflow.Start(root, "manual")
			if tc.reject {
				if err == nil || !containsCode(s.Diagnostics, "P07") || head(t, root) != before {
					t.Errorf("shared max bound = %#v, %v", s, err)
				}
			}
			if !tc.reject {
				if err != nil || !containsCode(s.Diagnostics, "P04") {
					t.Errorf("unapproved below bound = %#v, %v", s, err)
				}
				for _, d := range s.Diagnostics {
					if d.Code == "P04" && !d.Warning {
						t.Errorf("P04 diagnostic is not a warning: %#v", d)
					}
				}
			}
		})
	}
}

func Test_FLOW_055_VerifyAndDoneRejectUnsupportedHeldPhase(t *testing.T) {
	root := fixture(t, "", "phase: review\n", "", "", "")
	start(t, root)
	before := head(t, root)
	_, err := verify(root, true)
	assertErrorCode(t, "Verify", err, "P01")
	if err == nil || !strings.HasPrefix(err.Error(), "unsupported phase review") {
		t.Errorf("unsupported Verify phase = %v", err)
	}
	_, err = done(root)
	assertErrorCode(t, "Done", err, "P01")
	if err == nil || !strings.HasPrefix(err.Error(), "unsupported phase review") || head(t, root) != before {
		t.Errorf("unsupported Done phase = %v", err)
	}
}

func Test_FLOW_055_UnsupportedPhasePrecedesProtectedEdit(t *testing.T) {
	root := fixture(t, "protected: [packages/alpha/internal/protected.txt]\n", "phase: review\n", "", "", "")
	started := start(t, root)
	if started.Phase != "review" {
		t.Fatalf("held phase = %q, want review", started.Phase)
	}
	before := head(t, root)
	write(t, root, "packages/alpha/internal/protected.txt", "protected worktree edit\n")
	for _, operation := range []struct {
		name string
		call func() (workflow.Result, error)
	}{
		{"Verify", func() (workflow.Result, error) { return verify(root, true) }},
		{"Done", func() (workflow.Result, error) { return done(root) }},
	} {
		_, err := operation.call()
		assertErrorCode(t, operation.name, err, "P01")
		if err == nil || !strings.HasPrefix(err.Error(), "unsupported phase review") {
			t.Errorf("%s with protected edit = %v, want P01 unsupported phase", operation.name, err)
		}
		if got := head(t, root); got != before {
			t.Errorf("rejected %s moved HEAD: %s -> %s", operation.name, before, got)
		}
		current, err := workflow.Current(root, "manual")
		if err != nil || current.Phase != "review" || current.PhaseBase != before || current.ClaimOID != started.ClaimOID {
			t.Errorf("rejected %s changed held phase or claim: %#v, %v", operation.name, current, err)
		}
	}
}

func Test_FLOW_056_FLOW_061_CurrentAndContextIdentifyMissingClaimsAndChanges(t *testing.T) {
	root := fixture(t, "", "", "", "", "")
	_, err := workflow.Current(root, "manual")
	assertErrorCode(t, "unclaimed Current", err, "P02")
	if err == nil || !strings.HasPrefix(err.Error(), "change has no claim") {
		t.Errorf("unclaimed Current = %v", err)
	}
	_, err = workflow.Current(root, "absent")
	assertErrorCode(t, "unknown Current change", err, "U02")
	if err == nil || !strings.HasPrefix(err.Error(), `change "absent" not found`) {
		t.Errorf("unknown Current change = %v", err)
	}
	_, err = workflow.Context(root, "absent", false)
	assertErrorCode(t, "unknown Context change", err, "U02")
	if err == nil || !strings.HasPrefix(err.Error(), `change "absent" not found`) {
		t.Errorf("unknown Context change = %v", err)
	}
}

func Test_FLOW_058_StaleLifecycleBaseKeepsCodedCause(t *testing.T) {
	assertStaleBase := func(operation string, err error) {
		t.Helper()
		assertErrorCode(t, operation, err, "P05")
		if err == nil || !strings.Contains(err.Error(), "ALP-001") {
			t.Errorf("stale %s = %v", operation, err)
		}
		for cause := errors.Unwrap(err); cause != nil; cause = errors.Unwrap(cause) {
			if code, _, ok := contracts.ErrorCode(cause); ok && code == "C08" && strings.Contains(cause.Error(), "ALP-001") {
				return
			}
		}
		t.Errorf("stale %s error %v has no C08 stale-base cause in its chain", operation, err)
	}
	staleStart := fixture(t, "", "", "", "", "")
	change := readFile(t, staleStart, pendingCommitChange)
	write(t, staleStart, pendingCommitChange, regexp.MustCompile(`(?m)^  ALP-001: [0-9a-f]+$`).ReplaceAllString(change, "  ALP-001: deadbeef"))
	commit(t, staleStart, "stale approved base")
	before := head(t, staleStart)
	_, err := workflow.Start(staleStart, "manual")
	assertStaleBase("Start", err)
	if head(t, staleStart) != before {
		t.Error("stale Start moved HEAD")
	}

	root := fixture(t, "", "", "", "", "")
	marker := hookMarker(t, root)
	start(t, root)
	write(t, root, "packages/alpha/SPEC.md", strings.Replace(git(t, root, "show", "HEAD:packages/alpha/SPEC.md"), oldClause, "Alpha MUST return a changed base value.", 1)+"\n")
	before = head(t, root)
	_, err = verify(root, true)
	assertStaleBase("Verify", err)
	_, err = done(root)
	assertStaleBase("Done", err)
	if head(t, root) != before {
		t.Error("stale Verify or Done moved HEAD")
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Errorf("hook ran before stale-base rejection: %v", err)
	}
}

func Test_FLOW_062_MissingLifecycleBaseKeepsC08(t *testing.T) {
	root := fixture(t, "", "", "", "", "")
	change := readFile(t, root, pendingCommitChange)
	write(t, root, pendingCommitChange, regexp.MustCompile(`(?m)^  ALP-001: [0-9a-f]+$`).ReplaceAllString(change, "  ALP-001: "))
	commit(t, root, "missing approved base")
	_, err := workflow.Start(root, "manual")
	assertErrorCode(t, "Start with missing base", err, "C08")
	if err == nil || !strings.Contains(err.Error(), "ALP-001") {
		t.Errorf("missing-base static cause = %v, want ALP-001", err)
	}
}

func hookMarker(t *testing.T, root string) string {
	t.Helper()
	marker := filepath.Join(t.TempDir(), "hook-ran")
	p := filepath.Join(root, ".fireweed/eval.sh")
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	write(t, root, ".fireweed/eval.sh", "printf run > "+fmt.Sprintf("%q", marker)+"\n"+string(b))
	commit(t, root, "track hook observer")
	return marker
}

func Test_FLOW_002_FLOW_020_FLOW_021_RejectsAuthorMetadataAndZonesBeforeHooks(t *testing.T) {
	for _, edit := range []string{"author", "eval-zone"} {
		t.Run(edit, func(t *testing.T) {
			root := fixture(t, "", "", "", "", "")
			write(t, root, "packages/alpha/internal/existing.go", "package internal\n")
			commit(t, root, "existing implementation")
			marker := hookMarker(t, root)
			start(t, root)
			if edit == "author" {
				p := filepath.Join(root, "changes/0001-manual.md")
				b, _ := os.ReadFile(p)
				write(t, root, "changes/0001-manual.md", strings.Replace(string(b), "Users need a revised alpha value.", "Unapproved changed purpose.", 1))
			} else {
				write(t, root, "packages/alpha/internal/existing.go", "package internal // changed in evals\n")
			}
			if r, err := verify(root, true); err == nil {
				t.Errorf("%s accepted: %#v", edit, r)
			}
			if _, err := os.Stat(marker); !os.IsNotExist(err) {
				t.Errorf("hook ran before %s rejection: %v", edit, err)
			}
			if edit == "author" {
				p := filepath.Join(root, "changes/0001-manual.md")
				b, _ := os.ReadFile(p)
				write(t, root, "changes/0001-manual.md", strings.Replace(strings.Replace(string(b), "Unapproved changed purpose.", "Users need a revised alpha value.", 1), "phase: evals", "phase: impl", 1))
				if r, err := verify(root, true); err == nil {
					t.Errorf("approved phase state alteration accepted: %#v", r)
				}
				if _, err := os.Stat(marker); !os.IsNotExist(err) {
					t.Errorf("hook ran before phase-state rejection: %v", err)
				}
			}
		})
	}
}

func Test_FLOW_002_HeldConfigZoneViolationPrecedesLiveConfigError(t *testing.T) {
	const configPath = "fireweed.yaml"
	for _, operation := range []struct {
		name string
		call func(string) (workflow.Result, error)
	}{
		{"Verify", func(root string) (workflow.Result, error) { return verify(root, false) }},
		{"Done", done},
	} {
		t.Run(operation.name, func(t *testing.T) {
			root := fixture(t, "", "", "", "", "")
			marker := hookMarker(t, root)
			start(t, root)
			write(t, root, configPath, "modules: [\n")

			_, loadErr := project.Load(root)
			assertErrorCode(t, "Load malformed live config", loadErr, "C01")

			result, err := operation.call(root)
			if code, subject, ok := contracts.ErrorCode(err); !ok || code != "Z01" || subject != configPath {
				t.Errorf("%s error = %v (code %q, subject %q); want Z01 for %s", operation.name, err, code, subject, configPath)
			}
			if !slices.ContainsFunc(result.Diagnostics, func(d project.Diagnostic) bool {
				return d.Code == "Z01" && d.Path == configPath && !d.Warning
			}) {
				t.Errorf("%s diagnostics = %v; want a Z01 error for %s", operation.name, result.Diagnostics, configPath)
			}
			if _, err := os.Stat(marker); !os.IsNotExist(err) {
				t.Errorf("eval hook marker should be absent after %s: %v", operation.name, err)
			}
		})
	}
}

func Test_FLOW_022_FLOW_023_FLOW_031_EvalsRequireCoverageAndPerIDFailFirst(t *testing.T) {
	for _, scenario := range []string{"missing-coverage", "passing-target-unrelated-failure", "already-satisfied", "fixes"} {
		t.Run(scenario, func(t *testing.T) {
			front := ""
			if scenario == "already-satisfied" {
				front = "already_satisfied: [ALP-001]\n"
			}
			if scenario == "fixes" {
				front = "fixes: [ALP-002]\n"
			}
			root := fixture(t, "", front, "", "", "")
			if scenario == "missing-coverage" {
				p := filepath.Join(root, ".fireweed/eval.sh")
				b, _ := os.ReadFile(p)
				write(t, root, ".fireweed/eval.sh", strings.ReplaceAll(string(b), `name="ALP-001"`, `name="ALP-002"`))
				commit(t, root, "hook omits target")
			}
			if scenario == "already-satisfied" {
				p := filepath.Join(root, ".fireweed/eval.sh")
				b, _ := os.ReadFile(p)
				script := strings.Replace(string(b), `  exit "$exitcode"`, `  if [ -f packages/alpha/evals/no-coverage ]; then sed 's/name="ALP-002"/name="ALP-001"/g' "$report" > "$report.tmp"; mv "$report.tmp" "$report"; fi
  exit "$exitcode"`, 1)
				if script == string(b) {
					t.Fatal("fixture coverage switch was not installed")
				}
				write(t, root, ".fireweed/eval.sh", script)
				commit(t, root, "hook can omit unrelated current spec")
			}
			if scenario == "passing-target-unrelated-failure" || scenario == "already-satisfied" {
				write(t, root, ".fireweed/unrelated", "yes\n")
				commit(t, root, "known unrelated failing case")
			}
			start(t, root)
			if scenario == "passing-target-unrelated-failure" || scenario == "already-satisfied" {
				write(t, root, "packages/alpha/internal/ready", "ready\n")
			}
			before := head(t, root)
			r, err := verify(root, true)
			wantPass := scenario == "already-satisfied"
			if (err == nil) != wantPass {
				t.Errorf("Verify = %#v, %v; want pass %v", r, err, wantPass)
			}
			if head(t, root) != before {
				t.Error("Verify committed")
			}
			if wantPass && (len(r.Reports["alpha"].Cases) == 0 || r.State.Snapshot.Root != root) {
				t.Errorf("reports or held snapshot absent: %#v", r)
			}
			if scenario == "already-satisfied" {
				write(t, root, "packages/alpha/evals/no-coverage", "omit ALP-002\n")
				missing, err := verify(root, true)
				if len(missing.Reports["alpha"].Cases) == 0 {
					t.Errorf("target module evals did not run: %#v, %v", missing, err)
				}
				if err == nil {
					t.Errorf("evals accepted report without unrelated current spec ALP-002: %#v", missing)
				}
			}
		})
	}
}

func Test_FLOW_023_AddedIDRequiresMappedFailingCase(t *testing.T) {
	root := fixture(t, "", "set:\n  interface: [api.go, extra.go]\n", "### new:third\nThird MUST return a value.\n", "", "")
	p := filepath.Join(root, ".fireweed/eval.sh")
	b, _ := os.ReadFile(p)
	script := strings.Replace(string(b), `</testsuite>' "$result" "$other"`, `<testcase name="ALP-003" classname="fixture">%s</testcase></testsuite>' "$result" "$other" "$result"`, 1)
	if script == string(b) {
		t.Fatal("fixture report extension was not installed")
	}
	write(t, root, ".fireweed/eval.sh", script)
	commit(t, root, "report projected added ID")
	s := start(t, root)
	if len(s.Change.Added) != 1 || s.Change.Added[0].ID != "ALP-003" {
		t.Fatalf("assigned Added ID = %#v", s.Change.Added)
	}
	write(t, root, "packages/alpha/extra.go", "package alpha\n")
	r, err := verify(root, true)
	if err != nil {
		t.Fatalf("mapped failing Added case rejected: %#v, %v", r, err)
	}
	if len(r.Reports["alpha"].Cases) != 3 {
		t.Errorf("added ID was not reported: %#v", r.Reports["alpha"])
	}
}

func Test_FLOW_023_ReviewTaggedAdditionNeedsNoFailFirstCase(t *testing.T) {
	root := fixture(t, "", "", "### new:review [review]\nReview judgment MUST be recorded.\n", "", "")
	s := start(t, root)
	if s.Phase != "evals" || len(s.Change.Added) != 1 || s.Change.Added[0].ID != "ALP-003" || s.Change.Added[0].Tag != "review" {
		t.Fatalf("fixture lacks an assigned review-tagged change in evals: %#v", s)
	}
	before := head(t, root)
	r, err := verify(root, true)
	if err != nil {
		t.Fatalf("evals Verify rejected review item without a failing case: %#v, %v", r.Reports["alpha"], err)
	}
	if head(t, root) != before {
		t.Error("Verify committed the review fixture")
	}
	cases := r.Reports["alpha"].Cases
	if len(cases) != 2 || cases[0].Result != "fail" || !reflect.DeepEqual(cases[0].IDs, []string{"ALP-001"}) || cases[1].Result != "pass" || !reflect.DeepEqual(cases[1].IDs, []string{"ALP-002"}) {
		t.Errorf("fixture needs genuine fail-first for enforced ALP-001 and no fabricated review case: %#v", cases)
	}
}

func Test_FLOW_002_FLOW_003_FLOW_022_FLOW_025_FLOW_026_FLOW_027_FLOW_029_FLOW_030_FLOW_031_ImplFreezesEvalsAndRunsDependentsAndBoundaries(t *testing.T) {
	for _, scenario := range []string{"frozen-eval", "direct", "all", "none", "quick-boundary"} {
		t.Run(scenario, func(t *testing.T) {
			config := "audit:\n  enabled: false\n"
			if scenario == "all" {
				config += "verify_dependents: all\n"
			}
			if scenario == "none" {
				config += "verify_dependents: none\n"
			}
			root := fixture(t, config, "", "", "", "")
			if scenario == "frozen-eval" {
				p := filepath.Join(root, ".fireweed/eval.sh")
				b, _ := os.ReadFile(p)
				script := strings.Replace(string(b), `  exit "$exitcode"`, `  if [ -f packages/alpha/internal/no-coverage ]; then sed 's/name="ALP-001"/name="ALP-002"/g' "$report" > "$report.tmp"; mv "$report.tmp" "$report"; fi
  exit "$exitcode"`, 1)
				write(t, root, ".fireweed/eval.sh", script)
				commit(t, root, "coverage switch fixture")
			}
			switch scenario {
			case "direct":
				write(t, root, ".fireweed/beta-fail", "yes\n")
			case "none":
				write(t, root, ".fireweed/beta-fail", "yes\n")
			case "all":
				write(t, root, ".fireweed/gamma-fail", "yes\n")
			case "quick-boundary":
				write(t, root, ".fireweed/boundary-fail", "yes\n")
			}
			if scenario != "frozen-eval" {
				commit(t, root, "configured failing hook")
			}
			start(t, root)
			if _, err := done(root); err != nil {
				t.Fatalf("evals Done: %v", err)
			}
			current, err := workflow.Current(root, "manual")
			if err != nil || current.Phase != "impl" {
				t.Fatalf("impl state = %#v, %v", current, err)
			}
			write(t, root, "packages/alpha/internal/ready", "ready\n")
			if scenario == "frozen-eval" {
				write(t, root, "packages/alpha/evals/new_test.go", "package evals\n")
			}
			before := head(t, root)
			quick, quickErr := verify(root, true)
			full, fullErr := verify(root, false)
			if head(t, root) != before {
				t.Error("Verify committed")
			}
			if scenario == "frozen-eval" {
				if quickErr == nil || fullErr == nil {
					t.Errorf("frozen eval edit accepted: %#v %v; %#v %v", quick, quickErr, full, fullErr)
				}
				if err := os.Remove(filepath.Join(root, "packages/alpha/evals/new_test.go")); err != nil {
					t.Fatal(err)
				}
				write(t, root, "packages/alpha/internal/no-coverage", "yes\n")
				if r, err := verify(root, true); err == nil {
					t.Errorf("impl accepted missing current coverage: %#v", r)
				}
			} else {
				if quickErr != nil {
					t.Errorf("quick rejected own passing evals: %v", quickErr)
				}
				wantFullPass := scenario == "none"
				if (fullErr == nil) != wantFullPass {
					t.Errorf("full Verify = %#v, %v; want pass %v", full, fullErr, wantFullPass)
				}
				if scenario == "direct" && len(full.Reports["beta"].Cases) == 0 {
					t.Error("direct dependent report absent")
				}
				if scenario == "direct" && len(full.Reports["gamma"].Cases) != 0 {
					t.Error("default direct verification ran a transitive dependent")
				}
				if scenario == "all" && len(full.Reports["gamma"].Cases) == 0 {
					t.Error("transitive dependent report absent")
				}
				if scenario == "none" && (len(full.Reports["beta"].Cases) != 0 || len(full.Reports["gamma"].Cases) != 0) {
					t.Error("dependent verification ran with verify_dependents: none")
				}
				if scenario == "direct" && len(full.Reports["beta"].Cases) > 0 && full.Reports["beta"].Cases[0].Result != "fail" {
					t.Errorf("selected direct dependent did not report its failing testcase: %#v", full.Reports["beta"])
				}
				if scenario == "all" && len(full.Reports["gamma"].Cases) > 0 && full.Reports["gamma"].Cases[0].Result != "fail" {
					t.Errorf("selected transitive dependent did not report its failing testcase: %#v", full.Reports["gamma"])
				}
				if scenario == "direct" || scenario == "all" || scenario == "quick-boundary" {
					r, err := done(root)
					if err == nil || head(t, root) != before {
						t.Errorf("Done accepted failed full verification or committed: %#v, %v", r, err)
					}
					current, currentErr := workflow.Current(root, "manual")
					if currentErr != nil || current.Phase != "impl" || current.PhaseBase != before {
						t.Errorf("failed full verification advanced phase: %#v, %v", current, currentErr)
					}
				}
			}
		})
	}
}

func Test_FLOW_134_FullImplVerifyReturnsAllSelectedReportsAfterMappedFailures(t *testing.T) {
	for _, tc := range []struct {
		name, mode string
		ownPass    bool
		selected   []string
	}{
		{"own fail/direct", "direct", false, []string{"alpha", "beta"}},
		{"own fail/all", "all", false, []string{"alpha", "beta", "gamma"}},
		{"own fail/none", "none", false, []string{"alpha"}},
		{"own pass/all", "all", true, []string{"alpha", "beta", "gamma"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := fixture(t, "audit:\n  enabled: false\nverify_dependents: "+tc.mode+"\n", "", "", "", "")
			invocations := filepath.Join(t.TempDir(), "invocations")
			write(t, root, ".fireweed/eval.sh", fmt.Sprintf("#!/bin/sh\nprintf '%%s\\n' \"$1\" >> %q\n", invocations)+`case "$1" in
  alpha)
    if [ -f packages/alpha/internal/ready ]; then failure=''; code=0
    else failure='<failure message="alpha-failure-sentinel">alpha-failure-sentinel</failure>'; code=1; fi
    printf '<testsuite><testcase name="ALP-001 own" classname="fixture">%s</testcase><testcase name="ALP-002 retained" classname="fixture"/></testsuite>' "$failure" > "$2"
    exit "$code"
    ;;
  beta) id=BET-001; sentinel=beta-failure-sentinel ;;
  gamma) id=GAM-001; sentinel=gamma-failure-sentinel ;;
  *) exit 2 ;;
esac
printf '<testsuite><testcase name="%s dependent" classname="fixture"><failure message="%s">%s</failure></testcase></testsuite>' "$id" "$sentinel" "$sentinel" > "$2"
exit 1
`)
			commit(t, root, "approved mapped-failure reports and invocation observer")
			start(t, root)
			if _, err := done(root); err != nil {
				t.Fatalf("fixture evals Done: %v", err)
			}
			held, err := workflow.Current(root, "manual")
			if err != nil || held.Phase != "impl" {
				t.Fatalf("fixture held impl state = %#v, %v", held, err)
			}
			if tc.ownPass {
				write(t, root, "packages/alpha/internal/ready", "ready\n")
			}
			if err := os.WriteFile(invocations, nil, 0644); err != nil {
				t.Fatal(err)
			}
			before := head(t, root)
			result, err := verify(root, false)
			if err == nil {
				t.Error("full impl Verify accepted mapped testcase failures")
			}
			if len(result.Reports) != len(tc.selected) {
				t.Errorf("returned reports = %#v; want exactly %v", result.Reports, tc.selected)
			}
			wantInvocations := map[string]int{}
			for _, name := range tc.selected {
				wantInvocations[name] = 1
				report, ok := result.Reports[name]
				count, id, caseName := 1, "BET-001", "BET-001 dependent"
				if name == "alpha" {
					count, id, caseName = 2, "ALP-001", "ALP-001 own"
				} else if name == "gamma" {
					id, caseName = "GAM-001", "GAM-001 dependent"
				}
				if !ok || len(report.Cases) != count {
					t.Errorf("%s report = %#v, present %t; want %d mapped cases", name, report, ok, count)
					continue
				}
				c := report.Cases[0]
				wantResult, wantExit := "fail", 1
				if name == "alpha" && tc.ownPass {
					wantResult, wantExit = "pass", 0
				}
				if c.Name != caseName || c.Classname != "fixture" || !reflect.DeepEqual(c.IDs, []string{id}) || c.Result != wantResult || report.HookExit != wantExit {
					t.Errorf("%s mapped case/ordinary hook exit = %#v / %d; want %s %s / %d", name, c, report.HookExit, id, wantResult, wantExit)
				}
				if wantResult == "fail" && !strings.Contains(c.Failure, name+"-failure-sentinel") {
					t.Errorf("%s report lost failure text: %#v", name, c)
				}
				if name == "alpha" {
					retained := report.Cases[1]
					if retained.Name != "ALP-002 retained" || !reflect.DeepEqual(retained.IDs, []string{"ALP-002"}) || retained.Result != "pass" {
						t.Errorf("alpha retained mapped passing case = %#v", retained)
					}
				}
			}
			gotInvocations := map[string]int{}
			for _, name := range strings.Fields(readFile(t, "", invocations)) {
				gotInvocations[name]++
			}
			if !reflect.DeepEqual(gotInvocations, wantInvocations) {
				t.Errorf("hook invocations = %v; want only selected modules %v", gotInvocations, wantInvocations)
			}
			current, currentErr := workflow.Current(root, "manual")
			if head(t, root) != before || currentErr != nil || current.Phase != "impl" || current.PhaseBase != held.PhaseBase || current.ClaimOID != held.ClaimOID || current.Run != held.Run {
				t.Errorf("failed Verify changed HEAD or held impl state: before %#v, after %#v, error %v", held, current, currentErr)
			}
		})
	}
}

func audit(t *testing.T, root, body string) {
	t.Helper()
	p := filepath.Join(root, "changes/0001-manual.md")
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	text := contracts.ReplaceSection(string(b), "Audit", body)
	write(t, root, "changes/0001-manual.md", text)
}

func toAudit(t *testing.T, root string) workflow.State {
	t.Helper()
	start(t, root)
	r, err := done(root)
	if err != nil || r.State.Phase != "audit" {
		t.Fatalf("evals Done = %#v, %v", r, err)
	}
	return r.State
}

func Test_FLOW_032_FLOW_033_FLOW_046_FLOW_135_EvalsDoneAdvancesAndKeepsRunArtifactsLocal(t *testing.T) {
	for _, tc := range []struct {
		name, config, next string
		ignored            bool
	}{
		{"default audit/ignored", "", "audit", true},
		{"default audit/unignored", "", "audit", false},
		{"disabled audit/ignored", "audit:\n  enabled: false\n", "impl", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := fixture(t, tc.config, "", "", "", "")
			if !tc.ignored {
				exposeRunArtifacts(t, root)
			}
			started := start(t, root)
			staged := "packages/alpha/evals/staged_test.go"
			unstaged := "packages/alpha/evals/unstaged_test.go"
			write(t, root, staged, "staged eval\n")
			git(t, root, "add", "--", staged)
			write(t, root, unstaged, "unstaged eval\n")
			before := head(t, root)
			r, err := done(root)
			if err != nil {
				t.Fatalf("Done with generated run artifacts: %v", err)
			}
			after := head(t, root)
			if r.State.Phase != tc.next || after == before || r.State.PhaseBase != after {
				t.Errorf("Done phase = %q and phase base = %s; want %s at new HEAD %s", r.State.Phase, r.State.PhaseBase, tc.next, after)
			}
			current, err := workflow.Current(root, "manual")
			if err != nil || current.Phase != tc.next || current.PhaseBase != after {
				t.Errorf("phase base not advanced: %#v, %v", current, err)
			}
			for path, want := range map[string]string{staged: "staged eval", unstaged: "unstaged eval"} {
				if got := git(t, root, "show", after+":"+path); got != want {
					t.Errorf("phase commit contains %q at %s, want %q", got, path, want)
				}
			}
			if got := git(t, root, "ls-tree", "-r", "--name-only", after, "--", ".fireweed/runs"); got != "" {
				t.Errorf("phase commit contains run artifacts: %s", got)
			}
			report := filepath.Join(".fireweed", "runs", started.Run, "evals", "alpha.json")
			retained := readRetainedReport(t, filepath.Join(root, report))
			if !strings.Contains(retained.Stdout, "fixture-hook-output") || !reflect.DeepEqual(retained.Cases, r.Reports["alpha"].Cases) {
				t.Errorf("retained report lost verification output or cases: %#v", retained)
			}
			untracked := git(t, root, "ls-files", "--others", "--exclude-standard", "--", report)
			if tc.ignored && untracked != "" || !tc.ignored && untracked != filepath.ToSlash(report) {
				t.Errorf("retained report's Git visibility = %q with ignored=%t", untracked, tc.ignored)
			}
		})
	}
}

func Test_FLOW_034_FLOW_036_FLOW_041_FLOW_046_AuditAcceptsOnlyExactClauseFindingsAndCheckedNoFindings(t *testing.T) {
	completeAudit := func(t *testing.T, root, submission, wantPhase string) string {
		t.Helper()
		before := head(t, root)
		audit(t, root, submission)
		result, err := done(root)
		if err != nil {
			t.Fatalf("audit Done: %v", err)
		}
		after := head(t, root)
		if result.State.Phase != wantPhase || after == before || result.State.PhaseBase != after {
			t.Fatalf("audit Done = phase %q, phase base %s, HEAD %s; want %s at a new commit after %s",
				result.State.Phase, result.State.PhaseBase, after, wantPhase, before)
		}
		current, err := workflow.Current(root, "manual")
		if err != nil || current.PhaseBase != after {
			t.Errorf("held phase base = %s, error %v; want %s", current.PhaseBase, err, after)
		}
		committed, err := contracts.ParseDocument(git(t, root, "show", after+":"+pendingCommitChange))
		if err != nil {
			t.Fatalf("parse committed change: %v", err)
		}
		if phase := committed.Frontmatter["phase"]; phase != wantPhase {
			t.Errorf("committed phase = %q, want %q", phase, wantPhase)
		}
		body, _ := contracts.Section(committed.Body, "Audit")
		return strings.TrimSpace(body)
	}

	t.Run("discard invalid findings", func(t *testing.T) {
		root := fixture(t, "", "", "", "", "")
		toAudit(t, root)
		const valid = "- ALP-001: \"" + newClause + "\" — missing assertion for the revised value"
		const submission = "- ALP-999: \"" + newClause + "\" — invalid ID\n" +
			"- ALP-001: \"Alpha MUST do something else.\" — invalid quote\n" + valid + "\n"
		if got := completeAudit(t, root, submission, "evals"); got != valid {
			t.Errorf("committed Audit = %q, want only %q", got, valid)
		}
	})

	t.Run("require a complete pass", func(t *testing.T) {
		root := fixture(t, "", "", "", "", "")
		toAudit(t, root)
		before := head(t, root)
		for _, submission := range []string{"No findings\n", "Checked IDs: ALP-002\nNo findings\n"} {
			audit(t, root, submission)
			_, err := done(root)
			assertErrorCode(t, fmt.Sprintf("audit Done with %q", submission), err, "P09")
			if head(t, root) != before {
				t.Fatalf("rejected audit submission %q moved HEAD", submission)
			}
		}
		got := completeAudit(t, root, "Checked IDs: ALP-001\nNo findings\n", "impl")
		if !strings.Contains(got, "No findings") || !strings.Contains(got, "ALP-001") {
			t.Errorf("committed Audit = %q, want a No findings verdict checking ALP-001", got)
		}
	})
}

func Test_FLOW_035_FLOW_037_FLOW_038_FLOW_039_FLOW_042_FLOW_043_FLOW_046_FLOW_146_AuditFindingsConvergeAndPersistTwoRoundBound(t *testing.T) {
	root := fixture(t, "", "", "### new:extra [review]\nExtra MUST be visible.\n", "", "")
	toAudit(t, root)
	const finding = "- ALP-001: \"" + newClause + "\" — missing assertion  for the revised value"
	const submission = "  " + finding + " \t\n"
	assertFinding := func(change, sectionName string) {
		t.Helper()
		body, _ := contracts.Section(change, sectionName)
		if !slices.ContainsFunc(strings.Split(body, "\n"), func(line string) bool {
			return strings.TrimSpace(line) == finding
		}) {
			t.Errorf("committed %s = %q, want finding line %q", sectionName, body, finding)
		}
	}
	for round := 1; round <= 2; round++ {
		body := submission
		if round == 2 {
			body += "- ALP-003: \"Extra MUST be visible.\" — new finding on re-audit\n"
		}
		audit(t, root, body)
		r, err := done(root)
		if err != nil || r.State.Phase != "evals" || r.State.PhaseBase != head(t, root) {
			t.Fatalf("finding round %d = %#v, %v", round, r, err)
		}
		current, err := workflow.Current(root, "manual")
		if err != nil || current.Change.Document.Frontmatter["audit_rounds"] != round {
			t.Errorf("persistent rounds %d = %#v, %v", round, current, err)
		}
		committed := git(t, root, "show", r.State.PhaseBase+":"+pendingCommitChange)
		assertFinding(committed, "Audit")
		if round == 2 && strings.Contains(committed, "new finding on re-audit") {
			t.Error("new re-audit ID retained")
		}
		if _, err := done(root); err != nil {
			t.Fatalf("revised evals Done round %d: %v", round, err)
		}
	}
	audit(t, root, submission)
	beforeBlock := head(t, root)
	blocked, err := done(root)
	assertErrorCode(t, "Done beyond the audit round limit", err, "P06")
	if blocked.State.Phase != "audit" {
		t.Errorf("blocked phase = %q, want audit", blocked.State.Phase)
	}
	committed := git(t, root, "show", "HEAD:"+pendingCommitChange)
	if !strings.Contains(committed, "blocked:") {
		t.Errorf("third finding did not block: %s", committed)
	}
	assertFinding(committed, "Audit")
	assertFinding(committed, "Questions")
	if head(t, root) == beforeBlock || !strings.Contains(committed, "audit_rounds: 2") {
		t.Error("two-round bound was not committed with persistent count")
	}
	if _, err := workflow.Current(root, "manual"); err == nil {
		t.Error("blocked claim remained held")
	}
	configured := fixture(t, "audit:\n  max_rounds: 1\n", "", "", "", "")
	toAudit(t, configured)
	audit(t, configured, submission)
	first, err := done(configured)
	if err != nil || first.State.Phase != "evals" || first.State.PhaseBase != head(t, configured) {
		t.Fatalf("configured first finding = %#v, %v", first, err)
	}
	firstCurrent, err := workflow.Current(configured, "manual")
	if err != nil || firstCurrent.Change.Document.Frontmatter["audit_rounds"] != 1 {
		t.Errorf("configured round count = %#v, %v", firstCurrent, err)
	}
	if _, err := done(configured); err != nil {
		t.Fatalf("configured revised evals Done: %v", err)
	}
	audit(t, configured, submission)
	_, _ = done(configured)
	change, err := os.ReadFile(filepath.Join(configured, "changes/0001-manual.md"))
	configuredQuestions, configuredHasQuestions := contracts.Section(string(change), "Questions")
	if err != nil || !strings.Contains(string(change), "blocked:") || !strings.Contains(string(change), "audit_rounds: 1") || !configuredHasQuestions || !strings.Contains(configuredQuestions, newClause) {
		t.Errorf("configured max_rounds did not block after one return: %s, %v", change, err)
	}
	if _, err := workflow.Current(configured, "manual"); err == nil {
		t.Error("configured bound retained claim")
	}
}

func Test_FLOW_040_FLOW_042_FLOW_043_UntestableFindingBlocksWithQuestion(t *testing.T) {
	root := fixture(t, "", "", "", "", "")
	toAudit(t, root)
	audit(t, root, "- [untestable] ALP-001: \""+newClause+"\" — cannot observe the value\n")
	_, _ = done(root)
	b, _ := os.ReadFile(filepath.Join(root, "changes/0001-manual.md"))
	questions, hasQuestions := contracts.Section(string(b), "Questions")
	if !strings.Contains(string(b), "blocked:") || !hasQuestions || !strings.Contains(questions, newClause) {
		t.Errorf("untestable finding did not block: %s", b)
	}
	if _, err := workflow.Current(root, "manual"); err == nil {
		t.Error("blocked claim remained held")
	}
}

func Test_FLOW_004_FLOW_028_FLOW_044_FLOW_045_FLOW_046_FLOW_047_FLOW_050_ImplDoneAppliesSpecsSetAndDecisionsAndArchives(t *testing.T) {
	root := fixture(t, "audit:\n  enabled: false\nverify_dependents: none\n", "set:\n  interface: [api.go, extra.go]\n  hooks:\n    eval: [sh, .fireweed/eval.sh, \"{module}\", \"{report}\"]\n", "### new:extra [review]\nExtra MUST be visible.\n", "", "### ALP-002\n")
	p := filepath.Join(root, ".fireweed/eval.sh")
	b, _ := os.ReadFile(p)
	script := strings.Replace(string(b), `<testcase name="ALP-002" classname="fixture">%s</testcase>`, "", 1)
	script = strings.Replace(script, `"$result" "$other" > "$report"`, `"$result" > "$report"`, 1)
	write(t, root, ".fireweed/eval.sh", script)
	write(t, root, ".fireweed/global-eval.sh", "#!/bin/sh\nexit 1\n")
	configPath := filepath.Join(root, "fireweed.yaml")
	config, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	write(t, root, "fireweed.yaml", strings.Replace(string(config), "eval: [sh, .fireweed/eval.sh,", "eval: [sh, .fireweed/global-eval.sh,", 1))
	commit(t, root, "report only projected spec IDs")
	start(t, root)
	evalsHead := head(t, root)
	r, err := done(root)
	if err != nil || r.State.Phase != "impl" || head(t, root) == evalsHead || r.State.PhaseBase != head(t, root) {
		t.Fatalf("evals transition = %#v, %v", r, err)
	}
	implBase := head(t, root)
	otherClaim := []byte(`{"worktree":"independent","change":"other"}`)
	otherOID, err := gitstore.WriteBlob(root, otherClaim)
	if err != nil {
		t.Fatal(err)
	}
	otherRef := "refs/fireweed/claims/other"
	if err := gitstore.CASRef(root, otherRef, "", otherOID); err != nil {
		t.Fatal(err)
	}
	write(t, root, "packages/alpha/internal/ready", "ready\n")
	r, err = done(root)
	if err != nil || r.State.Phase != "applied" || head(t, root) == implBase || r.State.PhaseBase != head(t, root) {
		t.Fatalf("impl transition = %#v, %v", r, err)
	}
	if _, err := os.Stat(filepath.Join(root, "changes/0001-manual.md")); !os.IsNotExist(err) {
		t.Errorf("pending change remains: %v", err)
	}
	archive, err := os.ReadFile(filepath.Join(root, "changes/archive/0001-manual.md"))
	if err != nil {
		t.Fatal(err)
	}
	spec, err := os.ReadFile(filepath.Join(root, "packages/alpha/SPEC.md"))
	if err != nil {
		t.Fatal(err)
	}
	appliedHead := head(t, root)
	archiveAtHead, err := gitstore.ReadAt(root, appliedHead, "changes/archive/0001-manual.md")
	if err != nil || string(archiveAtHead) != string(archive) {
		t.Errorf("applied HEAD lacks archived change: %q, %v", archiveAtHead, err)
	}
	specAtHead, err := gitstore.ReadAt(root, appliedHead, "packages/alpha/SPEC.md")
	if err != nil || string(specAtHead) != string(spec) {
		t.Errorf("applied HEAD lacks applied spec: %q, %v", specAtHead, err)
	}
	moduleDoc, err := contracts.ParseDocument(string(spec))
	if err != nil {
		t.Fatal(err)
	}
	wantInterface := []any{"api.go", "extra.go"}
	wantHooks := map[string]any{"eval": []any{"sh", ".fireweed/eval.sh", "{module}", "{report}"}}
	if !reflect.DeepEqual(moduleDoc.Frontmatter["interface"], wantInterface) || !reflect.DeepEqual(moduleDoc.Frontmatter["hooks"], wantHooks) {
		t.Errorf("set values missing from module metadata: %#v", moduleDoc.Frontmatter)
	}
	for _, want := range []string{"phase: applied", "## Provenance"} {
		if !strings.Contains(string(archive), want) {
			t.Errorf("archive misses %q", want)
		}
	}
	for _, want := range []string{newClause, "### ALP-003", "extra.go", "Use the revised policy."} {
		if !strings.Contains(string(spec), want) {
			t.Errorf("applied spec misses %q: %s", want, spec)
		}
	}
	if strings.Contains(string(spec), "### ALP-002") || strings.Contains(string(spec), "Retain old policy.") {
		t.Errorf("removed spec/decision remains: %s", spec)
	}
	if !strings.Contains(string(spec), "- manual: Use the revised policy.") {
		t.Errorf("decision attribution missing: %s", spec)
	}
	if _, err := workflow.Current(root, "manual"); err == nil {
		t.Error("applied claim remained held")
	}
	if got, exists, err := gitstore.Ref(root, otherRef); err != nil || !exists || got != otherOID {
		t.Errorf("application changed independent claim ref: %q, %v, %v", got, exists, err)
	}
	if got, err := gitstore.ReadBlob(root, otherOID); err != nil || string(got) != string(otherClaim) {
		t.Errorf("application changed independent claim blob: %q, %v", got, err)
	}
}

func Test_FLOW_003_FLOW_024_FLOW_048_FLOW_049_FailedDoneKeepsPhaseAndHead(t *testing.T) {
	root := fixture(t, "audit:\n  enabled: false\n", "", "", "", "")
	hookPath := filepath.Join(root, ".fireweed/eval.sh")
	hook, err := os.ReadFile(hookPath)
	if err != nil {
		t.Fatal(err)
	}
	inject := `  if [ -f packages/alpha/internal/ready ]; then printf 'invalid spec fixture\n' > packages/alpha/SPEC.md; fi
  exit "$exitcode"`
	patched := strings.Replace(string(hook), `  exit "$exitcode"`, inject, 1)
	if patched == string(hook) {
		t.Fatal("fixture hook injection was not installed")
	}
	write(t, root, ".fireweed/eval.sh", patched)
	commit(t, root, "tracked invalid-spec hook fixture")
	start(t, root)
	if _, err := done(root); err != nil {
		t.Fatalf("evals Done: %v", err)
	}
	base := head(t, root)
	own, ownErr := verify(root, false)
	if ownErr == nil {
		t.Errorf("impl Verify accepted failing current-module testcase: %#v", own)
	}
	if cases := own.Reports["alpha"].Cases; len(cases) == 0 || cases[0].Result != "fail" || len(cases[0].IDs) == 0 || cases[0].IDs[0] != "ALP-001" {
		t.Errorf("failing current-module testcase absent from Verify report: %#v", own.Reports["alpha"])
	}
	r, err := done(root)
	if err == nil || head(t, root) != base {
		t.Errorf("passing current evals required: %#v, %v", r, err)
	}
	current, currentErr := workflow.Current(root, "manual")
	if currentErr != nil || current.Phase != "impl" || current.PhaseBase != base {
		t.Errorf("failed Done advanced phase: %#v, %v", current, currentErr)
	}
	write(t, root, "packages/alpha/internal/ready", "ready\n")
	write(t, root, "packages/alpha/api.go", "package alpha // edited during impl\n")
	r, err = done(root)
	if err == nil || head(t, root) != base {
		t.Errorf("frozen interface edit accepted or committed: %#v, %v", r, err)
	}
	write(t, root, "packages/alpha/api.go", "package alpha\n")
	r, err = done(root)
	if err == nil || head(t, root) != base {
		t.Errorf("failed static validation applied or committed: %#v, %v", r, err)
	}
	invalidSpec, readErr := os.ReadFile(filepath.Join(root, "packages/alpha/SPEC.md"))
	if readErr != nil || string(invalidSpec) != "invalid spec fixture\n" {
		t.Errorf("successful eval hook did not inject invalid spec: %q, %v", invalidSpec, readErr)
	}
	invalid := false
	for _, d := range project.Check(root) {
		invalid = invalid || !d.Warning
	}
	if !invalid {
		t.Error("injected spec passed static validation")
	}
	if _, err := os.Stat(filepath.Join(root, "changes/archive/0001-manual.md")); !os.IsNotExist(err) {
		t.Errorf("failed static validation created archive: %v", err)
	}
	pending, readErr := os.ReadFile(filepath.Join(root, "changes/0001-manual.md"))
	if readErr != nil || !strings.Contains(string(pending), "phase: impl") || strings.Contains(string(pending), "phase: applied") {
		t.Errorf("failed static validation advanced pending phase: %q, %v", pending, readErr)
	}
}

func readRetainedReport(t *testing.T, path string) checks.Report {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read retained report after successful Done: %v", err)
	}
	var report checks.Report
	if err := json.Unmarshal(data, &report); err != nil {
		t.Fatalf("decode retained report %s: %v", path, err)
	}
	return report
}

func assertPlaybookHash(t *testing.T, line, playbook string) {
	t.Helper()
	want := fmt.Sprintf("playbook=%x", sha256.Sum256([]byte(playbook)))
	if !slices.Contains(strings.Fields(line), want) {
		t.Errorf("provenance line %q lacks %s", line, want)
	}
}

func Test_FLOW_005_FLOW_051_FLOW_052_FLOW_053_FLOW_143_FLOW_144_ContextAndProvenanceAndRetainedReports(t *testing.T) {
	provenanceLines := func(root, path string) []string {
		body, ok := contracts.Section(readFile(t, root, path), "Provenance")
		if !ok {
			t.Fatal("Provenance section missing")
		}
		var lines []string
		for _, line := range strings.Split(body, "\n") {
			if strings.TrimSpace(line) != "" {
				lines = append(lines, line)
			}
		}
		return lines
	}
	seedProvenance := func(root string) []string {
		playbook, err := assets.Playbook("audit")
		if err != nil {
			t.Fatal(err)
		}
		hash := sha256.Sum256([]byte(playbook))
		first := fmt.Sprintf("- audit 2026-01-01T00:00:00Z agent=manual fireweed=%s playbook=%x tests=0 failing=0 passing=0", assets.Version(), hash)
		second := fmt.Sprintf("- audit 2026-01-02T00:00:00Z agent=prior-agent  fireweed=%s playbook=%x tests=0 failing=0 passing=0", assets.Version(), hash)
		change := readFile(t, root, pendingCommitChange)
		write(t, root, pendingCommitChange, contracts.ReplaceSection(change, "Provenance", "\n"+first+"\n\n \t\n"+second+"\n\n"))
		return []string{first, second}
	}
	assertAppend := func(root, path string, previous []string) []string {
		lines := provenanceLines(root, path)
		if len(lines) != len(previous)+1 {
			t.Fatalf("Done provenance lines = %q; want unchanged prefix %q and exactly one appended entry", lines, previous)
		}
		if !reflect.DeepEqual(lines[:len(previous)], previous) {
			t.Errorf("Done changed nonblank provenance prefix: got %q, want %q", lines[:len(previous)], previous)
		}
		return lines
	}
	root := fixture(t, "audit:\n  enabled: false\n", "", "", "", "")
	previous := seedProvenance(root)
	write(t, root, "packages/alpha/internal/context-note.txt", "Full context content marker.\n")
	commit(t, root, "context file")
	state := start(t, root)
	if state.Snapshot.Root != root || len(state.Snapshot.Modules) != 3 {
		t.Errorf("held snapshot absent: %#v", state)
	}
	compact, err := workflow.Context(root, "manual", false)
	if err != nil {
		t.Fatal(err)
	}
	full, err := workflow.Context(root, "manual", true)
	if err != nil {
		t.Fatal(err)
	}
	playbook, err := assets.Playbook("evals")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Users need a revised alpha value.", "Alpha MUST retain the second behavior.", "# Fixture system", playbook, "package alpha"} {
		if !strings.Contains(compact, want) {
			t.Errorf("compact context misses %q", want)
		}
	}
	if strings.Count(compact, newClause) < 2 {
		t.Errorf("compact context misses revised clause in change and projected spec")
	}
	if !strings.Contains(compact, "packages/alpha/internal/context-note.txt") || !regexp.MustCompile(`(?m)context-note\.txt[^\n]*\b29\b`).MatchString(compact) {
		t.Errorf("compact context omitted file path/size: %q", compact)
	}
	if !strings.Contains(full, "Full context content marker.") {
		t.Error("full context omitted relevant file contents")
	}
	evalsResult, err := done(root)
	if err != nil {
		t.Fatalf("evals Done: %v", err)
	}
	previous = assertAppend(root, pendingCommitChange, previous)
	write(t, root, "packages/alpha/internal/ready", "ready\n")
	implResult, err := done(root)
	if err != nil {
		t.Fatalf("impl Done: %v", err)
	}
	assertAppend(root, archivedCommitChange, previous)
	b, err := os.ReadFile(filepath.Join(root, "changes/archive/0001-manual.md"))
	if err != nil {
		t.Fatal(err)
	}
	provenance, ok := contracts.Section(string(b), "Provenance")
	if !ok || !strings.Contains(provenance, "evals") || !strings.Contains(provenance, "impl") || !strings.Contains(provenance, "manual") || !strings.Contains(provenance, assets.Version()) || !strings.Contains(provenance, "202") {
		t.Errorf("provenance incomplete: %q", provenance)
	}
	runRoot := filepath.Join(root, ".fireweed", "runs", state.Run)
	for _, phase := range []string{"evals", "impl"} {
		line := ""
		for _, candidate := range strings.Split(provenance, "\n") {
			if strings.HasPrefix(strings.TrimSpace(candidate), "- "+phase+" ") {
				line = strings.TrimSpace(candidate)
				break
			}
		}
		fields := strings.Fields(line)
		if len(fields) < 3 {
			t.Errorf("%s provenance line misses date: %q", phase, line)
		} else if _, err := time.Parse(time.RFC3339Nano, fields[2]); err != nil {
			t.Errorf("%s provenance line has invalid date %q: %v", phase, fields[2], err)
		}
		if !strings.Contains(line, " agent=manual ") || !strings.Contains(line, " fireweed="+assets.Version()+" ") {
			t.Errorf("%s provenance line misses agent or version: %q", phase, line)
		}
		playbook, err := assets.Playbook(phase)
		if err != nil {
			t.Fatal(err)
		}
		assertPlaybookHash(t, line, playbook)
		result := evalsResult
		if phase == "impl" {
			result = implResult
		}
		total, passing, failing := 0, 0, 0
		for module, report := range result.Reports {
			path := filepath.Join(runRoot, phase, module+".json")
			retained := readRetainedReport(t, path)
			if !reflect.DeepEqual(retained.Cases, report.Cases) {
				t.Errorf("retained cases at %s = %#v, want %#v", path, retained.Cases, report.Cases)
			}
			if !strings.Contains(retained.Stdout, "fixture-hook-output") {
				t.Errorf("retained report at %s lost fixture hook output: %q", path, retained.Stdout)
			}
			if want := "fixture-hook-stderr for " + module + "\n"; retained.Stderr != want {
				t.Errorf("retained stderr at %s = %q, want %q", path, retained.Stderr, want)
			}
			for _, c := range report.Cases {
				total++
				switch c.Result {
				case "pass":
					passing++
				case "fail", "error":
					failing++
				}
			}
		}
		if total == 0 || passing == 0 || !strings.Contains(line, fmt.Sprintf("tests=%d failing=%d passing=%d", total, failing, passing)) {
			t.Errorf("%s provenance line has wrong result counts for reports %#v: %q", phase, result.Reports, line)
		}
		wantResult := "fail"
		if phase == "impl" {
			wantResult = "pass"
		}
		cases := result.Reports["alpha"].Cases
		if len(cases) == 0 || !reflect.DeepEqual(cases[0].IDs, []string{"ALP-001"}) || cases[0].Result != wantResult {
			t.Errorf("%s alpha report = %#v, want ALP-001 to %s", phase, cases, wantResult)
		}
	}
	configured := fixture(t, "audit:\n  enabled: false\n", "", "", "", "")
	configuredPrevious := seedProvenance(configured)
	// Include metadata and trailing whitespace in the fixture's exact text.
	const override = "---\nembedded_base: stale\n---\n\n# Project eval instructions\n\nUse the project's eval fixtures. \t"
	write(t, configured, ".fireweed/playbooks/evals.md", override)
	commit(t, configured, "approved eval playbook override and prior provenance")
	start(t, configured)
	for _, full := range []bool{false, true} {
		prompt, err := workflow.Context(configured, "manual", full)
		if err != nil {
			t.Fatalf("Context with override (full=%t): %v", full, err)
		}
		if !strings.Contains(prompt, override) || strings.Contains(prompt, playbook) {
			t.Errorf("Context (full=%t) did not select the complete project eval playbook", full)
		}
	}
	req := request(configured)
	req.Agent = "fixture-agent --model local"
	if _, err := workflow.Done(context.Background(), req); err != nil {
		t.Fatalf("configured-agent evals Done: %v", err)
	}
	lines := assertAppend(configured, pendingCommitChange, configuredPrevious)
	assertPlaybookHash(t, lines[len(lines)-1], override)
	change, err := os.ReadFile(filepath.Join(configured, "changes/0001-manual.md"))
	if err != nil || !strings.Contains(string(change), "fixture-agent --model local") {
		t.Errorf("configured agent omitted from provenance: %v", err)
	}
}

func Test_FLOW_052_DoneRetainsCostModuleReportBesideCostSnapshot(t *testing.T) {
	for _, module := range []string{"costs", "CoStS"} {
		t.Run(module, func(t *testing.T) {
			root := fixture(t, "audit:\n  enabled: false\n", "", "", "", "")
			write(t, root, filepath.Join("packages", module, "SPEC.md"), fmt.Sprintf(`---
name: %s
id_prefix: CST
depends_on: [alpha]
hooks:
  eval: [sh, .fireweed/cost-module.sh, "{report}"]
---
# Cost module

## Specs

### CST-001
The cost module MUST follow alpha.
`, module))
			write(t, root, ".fireweed/cost-module.sh", `#!/bin/sh
printf 'cost-module-hook-output\n'
printf 'cost-module-hook-stderr\n' >&2
printf '<testsuite><testcase name="CST-001" time="0.5"/></testsuite>' > "$1"
`)
			commit(t, root, "add cost module fixture")
			state := start(t, root)
			if _, err := done(root); err != nil {
				t.Fatalf("fixture evals Done: %v", err)
			}
			write(t, root, "packages/alpha/internal/ready", "ready\n")
			result, err := done(root)
			if err != nil || result.State.Phase != "applied" {
				t.Fatalf("fixture impl Done = phase %q, error %v", result.State.Phase, err)
			}
			if _, ok := result.Reports[module]; !ok {
				t.Fatalf("impl Done did not evaluate %q: %#v", module, result.Reports)
			}
			if snapshot, ok := costAt(t, root, state.Run, "impl"); ok {
				cost, found := costFor(snapshot.Modules, module)
				if snapshot.Run != state.Run || snapshot.Phase != "impl" || snapshot.RecordedAt.IsZero() ||
					!reflect.DeepEqual(snapshot.Modules, result.Costs) || !found || cost.Seconds != 0.5 || cost.CasesPerSpec["CST-001"] != 1 {
					t.Errorf("retained cost snapshot = %#v, want impl costs including %s with one CST-001 case at 0.5 seconds", snapshot, module)
				}
			}
			path := filepath.Join(root, ".fireweed", "runs", state.Run, "impl", "reports", module+".json")
			report := readRetainedReport(t, path)
			if len(report.Cases) != 1 || !reflect.DeepEqual(report.Cases[0].IDs, []string{"CST-001"}) || report.Cases[0].Result != "pass" ||
				!strings.Contains(report.Stdout, "cost-module-hook-output") {
				t.Errorf("retained report at %s = %#v, want passing CST-001 and cost-module hook output", path, report)
			}
			if want := "cost-module-hook-stderr\n"; report.Stderr != want {
				t.Errorf("retained stderr at %s = %q, want %q", path, report.Stderr, want)
			}
		})
	}
}

func Test_FLOW_054_StartOperationalPreconditionsHaveP01(t *testing.T) {
	dirty := fixture(t, "", "", "", "", "")
	write(t, dirty, "stray.txt", "untracked\n")
	_, err := workflow.Start(dirty, "manual")
	assertErrorCode(t, "dirty Start", err, "P01")
	if err == nil || !strings.HasPrefix(err.Error(), "start requires clean worktree") {
		t.Errorf("dirty Start = %v", err)
	}
	queued := fixture(t, "", "", "", "", "")
	write(t, queued, "changes/0000-first.md", "---\nmodule: alpha\n---\n## Motivation\nFirst request.\n\n## Interface\n\n## Added\n\n## Modified\n\n## Removed\n\n## Decisions\n")
	commit(t, queued, "earlier queued change")
	_, err = workflow.Start(queued, "manual")
	assertErrorCode(t, "ineligible Start", err, "P01")
	if err == nil || !strings.HasPrefix(err.Error(), "change is not eligible queue head") {
		t.Errorf("ineligible Start = %v", err)
	}
	git(t, queued, "rm", "--", "changes/0000-first.md", pendingCommitChange)
	git(t, queued, "commit", "-m", "empty queue")
	_, err = workflow.Start(queued, "")
	assertErrorCode(t, "Start with no eligible change", err, "P01")
}

func Test_FLOW_056_StartContentionAndCurrentForeignClaimHaveP02(t *testing.T) {
	root := fixture(t, "", "", "", "", "")
	other := filepath.Join(t.TempDir(), "linked")
	git(t, root, "worktree", "add", "-b", "linked", other, "HEAD")
	_, err := workflow.Current(root, "manual")
	assertErrorCode(t, "unclaimed Current", err, "P02")
	owner := start(t, root)
	_, err = workflow.Start(other, "manual")
	assertErrorCode(t, "contended Start", err, "P02")
	if err == nil || !strings.HasPrefix(err.Error(), "claim already held:") {
		t.Errorf("contended Start = %v", err)
	}
	if current, err := workflow.Current(root, "manual"); err != nil || owner.ClaimOID == "" || current.ClaimOID != owner.ClaimOID {
		t.Errorf("owner's claim after contended Start = %q, error %v; want original claim %q", current.ClaimOID, err, owner.ClaimOID)
	}
	_, err = workflow.Current(other, "manual")
	assertErrorCode(t, "foreign Current", err, "P02")
	if err == nil || !strings.HasPrefix(err.Error(), "claim belongs to another worktree") {
		t.Errorf("foreign Current = %v", err)
	}
}

func Test_FLOW_057_VerifyAndDoneRejectApprovedStateEditsBeforeHooks(t *testing.T) {
	for _, edit := range []string{"author", "runtime", "audit"} {
		t.Run(edit, func(t *testing.T) {
			root := fixture(t, "", "", "", "", "")
			marker := hookMarker(t, root)
			start(t, root)
			p := filepath.Join(root, "changes/0001-manual.md")
			b, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			want := ""
			switch edit {
			case "author":
				write(t, root, "changes/0001-manual.md", strings.Replace(string(b), "Users need a revised alpha value.", "Unapproved changed purpose.", 1))
				want = "approved author metadata changed"
			case "runtime":
				write(t, root, "changes/0001-manual.md", strings.Replace(string(b), "phase: evals", "phase: impl", 1))
				want = "approved run or phase changed"
			case "audit":
				write(t, root, "changes/0001-manual.md", strings.Replace(string(b), "phase: evals", "audit_rounds: 1\nphase: evals", 1))
				want = "approved audit state changed"
			}
			before := head(t, root)
			_, err = verify(root, true)
			assertErrorCode(t, "Verify", err, "P03")
			if err == nil || !strings.HasPrefix(err.Error(), want) {
				t.Errorf("%s Verify = %v", edit, err)
			}
			_, err = done(root)
			assertErrorCode(t, "Done", err, "P03")
			if err == nil || !strings.HasPrefix(err.Error(), want) || head(t, root) != before {
				t.Errorf("%s Done = %v", edit, err)
			}
			if _, err := os.Stat(marker); !os.IsNotExist(err) {
				t.Errorf("hook ran before %s rejection: %v", edit, err)
			}
		})
	}
}

func Test_FLOW_059_AuditNoFindingsErrorsHaveP09(t *testing.T) {
	root := fixture(t, "", "", "", "", "")
	toAudit(t, root)
	before := head(t, root)
	audit(t, root, "No findings\n")
	_, err := done(root)
	assertErrorCode(t, "Done with malformed submission", err, "P09")
	if err == nil || !strings.HasPrefix(err.Error(), "audit requires Checked IDs and No findings") || head(t, root) != before {
		t.Errorf("malformed No findings = %v", err)
	}
	audit(t, root, "Checked IDs: ALP-002\nNo findings\n")
	_, err = done(root)
	assertErrorCode(t, "Done with incomplete submission", err, "P09")
	if err == nil || !strings.HasPrefix(err.Error(), "audit did not check ALP-001") || head(t, root) != before {
		t.Errorf("incomplete No findings = %v", err)
	}
}

func Test_FLOW_060_BlockedDoneKeepsCommitQuestionsAndReleasesClaim(t *testing.T) {
	root := fixture(t, "", "", "", "", "")
	toAudit(t, root)
	audit(t, root, "- [untestable] ALP-001: \""+newClause+"\" — cannot observe the value\n")
	before := head(t, root)
	_, err := done(root)
	assertErrorCode(t, "blocked Done", err, "P06")
	if err == nil || !strings.HasPrefix(err.Error(), "change blocked") {
		t.Errorf("blocked Done = %v", err)
	}
	committed := git(t, root, "show", "HEAD:"+pendingCommitChange)
	questions, ok := contracts.Section(committed, "Questions")
	if head(t, root) == before || !strings.Contains(committed, "blocked:") || !ok || !strings.Contains(questions, newClause) {
		t.Errorf("blocking state missing from commit: %s", committed)
	}
	if claim := git(t, root, "for-each-ref", "--format=%(objectname)", "refs/fireweed/claims/manual"); claim != "" {
		t.Errorf("blocked claim remained held at %s", claim)
	}
}

func Test_FLOW_062_LifecyclePreservesEvalZoneAndBoundaryCauses(t *testing.T) {
	evalRoot := fixture(t, "", "", "", "", "")
	p := filepath.Join(evalRoot, ".fireweed/eval.sh")
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	write(t, evalRoot, ".fireweed/eval.sh", strings.ReplaceAll(string(b), `name="ALP-001"`, `name="ALP-002"`))
	commit(t, evalRoot, "hook omits target")
	start(t, evalRoot)
	_, err = verify(evalRoot, true)
	assertErrorCode(t, "Verify with missing coverage", err, "C10")
	if err == nil || !strings.Contains(err.Error(), "ALP-001") {
		t.Errorf("Verify coverage cause = %v, want ALP-001", err)
	}
	before := head(t, evalRoot)
	_, err = done(evalRoot)
	assertErrorCode(t, "Done with missing coverage", err, "C10")
	if err == nil || !strings.Contains(err.Error(), "ALP-001") {
		t.Errorf("Done coverage cause = %v, want ALP-001", err)
	}
	if head(t, evalRoot) != before {
		t.Error("Done with missing coverage moved HEAD")
	}
	missingReport := fixture(t, "", "", "", "", "")
	reportPathFile := filepath.Join(t.TempDir(), "report-path")
	write(t, missingReport, ".fireweed/eval.sh", fmt.Sprintf("#!/bin/sh\nprintf '%%s\\n' \"$2\" > %q\n", reportPathFile))
	commit(t, missingReport, "hook omits JUnit report")
	start(t, missingReport)
	_, err = verify(missingReport, true)
	assertErrorCode(t, "Verify with missing JUnit report", err, "C11")
	reportPath := strings.TrimSpace(readFile(t, "", reportPathFile))
	if reportPath == "" || err == nil || !strings.Contains(err.Error(), reportPath) {
		t.Errorf("missing JUnit cause = %v, want the hook's report path %q", err, reportPath)
	}
	failFirst := fixture(t, "", "", "", "", "")
	write(t, failFirst, ".fireweed/unrelated", "yes\n")
	commit(t, failFirst, "unrelated failing case")
	start(t, failFirst)
	write(t, failFirst, "packages/alpha/internal/ready", "ready\n")
	_, err = verify(failFirst, true)
	assertErrorCode(t, "Verify without fail-first evidence", err, "P2-01")
	if err == nil || !strings.Contains(err.Error(), "no fail-first case for ALP-001") {
		t.Errorf("fail-first cause = %v", err)
	}
	implFailure := fixture(t, "audit:\n  enabled: false\n", "", "", "", "")
	start(t, implFailure)
	if _, err := done(implFailure); err != nil {
		t.Fatalf("evals Done: %v", err)
	}
	_, err = verify(implFailure, true)
	assertErrorCode(t, "Verify with failing impl testcase", err, "E01")
	if err == nil || !strings.Contains(err.Error(), "ALP-001") {
		t.Errorf("impl testcase cause = %v, want ALP-001", err)
	}

	zoneRoot := fixture(t, "", "", "", "", "")
	write(t, zoneRoot, "packages/alpha/internal/existing.go", "package internal\n")
	commit(t, zoneRoot, "existing implementation")
	start(t, zoneRoot)
	write(t, zoneRoot, "packages/alpha/internal/existing.go", "package internal // changed in evals\n")
	_, err = verify(zoneRoot, true)
	assertErrorCode(t, "Verify with forbidden zone edit", err, "Z01")

	boundaryRoot := fixture(t, "audit:\n  enabled: false\n", "", "", "", "")
	write(t, boundaryRoot, ".fireweed/boundary-fail", "yes\n")
	commit(t, boundaryRoot, "failing boundary fixture")
	start(t, boundaryRoot)
	if _, err := done(boundaryRoot); err != nil {
		t.Fatalf("evals Done: %v", err)
	}
	write(t, boundaryRoot, "packages/alpha/internal/ready", "ready\n")
	_, err = verify(boundaryRoot, false)
	assertErrorCode(t, "Verify with boundary violation", err, "X01")
	if err == nil || !strings.Contains(err.Error(), "alpha: forbidden dependency") {
		t.Errorf("boundary cause = %v; want X01 with %q", err, "alpha: forbidden dependency")
	}
	boundaryHook := fixture(t, "audit:\n  enabled: false\n", "", "", "", "")
	config, err := os.ReadFile(filepath.Join(boundaryHook, "fireweed.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	write(t, boundaryHook, "fireweed.yaml", strings.Replace(string(config), "boundaries: [sh, .fireweed/boundaries.sh]", "boundaries: [/missing/fireweed-boundary-hook]", 1))
	commit(t, boundaryHook, "unlaunchable boundary hook")
	start(t, boundaryHook)
	if _, err := done(boundaryHook); err != nil {
		t.Fatalf("evals Done: %v", err)
	}
	write(t, boundaryHook, "packages/alpha/internal/ready", "ready\n")
	snapshot, err := project.Load(boundaryHook)
	if err != nil {
		t.Fatal(err)
	}
	req := request(boundaryHook)
	boundaryDiagnostics, boundaryErr := checks.Boundaries(context.Background(), checks.BoundaryRequest{
		Snapshot: snapshot, Bin: req.Bin, Timeout: req.Timeout,
	})
	if boundaryErr == nil || !strings.Contains(boundaryErr.Error(), "/missing/fireweed-boundary-hook") ||
		len(boundaryDiagnostics) != 1 || boundaryDiagnostics[0].Code != "X02" ||
		!strings.Contains(boundaryDiagnostics[0].Message, "/missing/fireweed-boundary-hook") {
		t.Fatalf("unlaunchable boundary fixture = diagnostics %#v, error %v; want X02 naming missing executable", boundaryDiagnostics, boundaryErr)
	}
	_, err = verify(boundaryHook, false)
	assertErrorCode(t, "Verify with unlaunchable boundary hook", err, "X02")
	if want := boundaryErr.Error(); err == nil || err.Error() != want {
		t.Errorf("boundary hook cause = %v, want exactly %q", err, want)
	}
}

func Test_FLOW_062_MissingRequiredBoundaryHookKeepsCauseAndAllDiagnostics(t *testing.T) {
	root := fixture(t, "audit:\n  enabled: false\n", "", "", "", "")
	config := readFile(t, root, "fireweed.yaml")
	withoutHook := strings.Replace(config, "  boundaries: [sh, .fireweed/boundaries.sh]\n", "", 1)
	if withoutHook == config {
		t.Fatal("fixture did not remove the required boundary hook")
	}
	write(t, root, "fireweed.yaml", withoutHook)
	commit(t, root, "approved fixture without boundary hook")
	start(t, root)
	if _, err := done(root); err != nil {
		t.Fatalf("evals Done: %v", err)
	}
	write(t, root, "packages/alpha/internal/ready", "ready\n")
	current, err := workflow.Current(root, "manual")
	if err != nil || current.Phase != "impl" {
		t.Fatalf("impl state = %#v, %v", current, err)
	}
	req := request(root)
	boundaryDiagnostics, boundaryErr := checks.Boundaries(context.Background(), checks.BoundaryRequest{
		Snapshot: current.Snapshot, Bin: req.Bin, Timeout: req.Timeout,
	})
	if boundaryErr == nil || strings.TrimSpace(boundaryErr.Error()) == "" {
		t.Fatalf("checks boundary cause = %v; want nonempty cause", boundaryErr)
	}
	wantModules := map[string]bool{"alpha": true, "beta": true, "gamma": true}
	if len(boundaryDiagnostics) != len(wantModules) {
		t.Fatalf("boundary diagnostics = %#v; want one per affected module", boundaryDiagnostics)
	}
	for _, d := range boundaryDiagnostics {
		message := strings.ToLower(d.Message)
		if d.Code != "X02" || d.Warning || !strings.Contains(message, "missing") ||
			!strings.Contains(message, "boundar") || !strings.Contains(message, "hook") {
			t.Fatalf("unexpected boundary diagnostic: %#v", d)
		}
		matched := false
		for module := range wantModules {
			if strings.Contains(d.Message, module) {
				delete(wantModules, module)
				matched = true
				break
			}
		}
		if !matched {
			t.Fatalf("boundary diagnostic has no remaining affected module: %#v", d)
		}
	}
	if len(wantModules) != 0 {
		t.Fatalf("boundary diagnostics omitted modules: %v", wantModules)
	}
	result, err := verify(root, false)
	assertErrorCode(t, "Verify with missing boundary hook", err, "X02")
	if want := boundaryErr.Error(); err == nil || err.Error() != want {
		t.Errorf("full Verify cause = %v; want exactly %q", err, want)
	}
	if !reflect.DeepEqual(result.Diagnostics, boundaryDiagnostics) {
		t.Errorf("full Verify diagnostics = %#v; want %#v", result.Diagnostics, boundaryDiagnostics)
	}
}
