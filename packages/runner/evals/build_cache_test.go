package evals_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lurkshark/fireweed/packages/contracts"
	"github.com/lurkshark/fireweed/packages/gitstore"
	"github.com/lurkshark/fireweed/packages/project"
	"github.com/lurkshark/fireweed/packages/runner"
	"github.com/lurkshark/fireweed/packages/workflow"
)

const (
	runnerCacheKey    = "runner-build"
	runnerCacheVar    = "FIXTURE_BUILD_CACHE"
	runnerCacheMarker = "ordinary-cache-fixture-object"
)

func runnerCachePolicy(variable string, floor uint64) string {
	return fmt.Sprintf(`build:
  env:
    FIXTURE_BUILD_REMOVE: null
  cache:
    key: %s
    variable: %s
    min_free_bytes: %d
`, runnerCacheKey, variable, floor)
}

func cacheFixtureEntries(t *testing.T, root string) []project.BuildCacheEntry {
	t.Helper()
	entries, err := project.BuildCacheUsage(root)
	if err != nil {
		t.Fatal(err)
	}
	return entries
}

func runnerCacheEntry(t *testing.T, root string, active bool) project.BuildCacheEntry {
	t.Helper()
	entries := cacheFixtureEntries(t, root)
	if len(entries) != 1 || entries[0].Key != runnerCacheKey {
		t.Fatalf("cache inventory = %+v, want only %s", entries, runnerCacheKey)
	}
	entry := entries[0]
	if entry.Active != active || !filepath.IsAbs(entry.Path) {
		t.Errorf("cache entry = %+v, want an absolute path and Active=%t", entry, active)
	}
	return entry
}

func Test_RUN_094_NextReusesColdGoCacheThroughWorkersAndHooks(t *testing.T) {
	f := newNextFixture(t, true, true, "normal")
	readonly := t.TempDir()
	if err := os.Chmod(readonly, 0555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(readonly, 0755); err != nil {
			t.Error(err)
		}
	})
	t.Setenv("GOCACHE", readonly)
	t.Setenv("FIXTURE_BUILD_REMOVE", "synthetic inherited credential")
	t.Setenv("FIXTURE_BUILD_VALUE", "inherited")
	config := nextRead(t, f.root, "fireweed.yaml")
	config = strings.Replace(config, "agent:\n", fmt.Sprintf("agent:\n  wrap: [sh, %q, %q, \"{build_cache}\"]\n",
		filepath.Join(f.logDir, "go-wrapper.sh"), f.logDir), 1)
	nextWrite(t, f.root, "fireweed.yaml", config+`build:
  tools: [go]
  env:
    GOTOOLCHAIN: local
    CGO_ENABLED: "0"
    GOENV: "off"
    GOPROXY: "off"
    GOWORK: "off"
    GOFLAGS: "-p=2"
    FIXTURE_BUILD_VALUE: "approved"
    FIXTURE_BUILD_REMOVE: null
  cache:
    key: `+runnerCacheKey+`
    variable: GOCACHE
`)
	nextWrite(t, f.root, "cacheprobe/probe.go", "package cacheprobe\nconst BuildObject = 42\n")
	nextWrite(t, f.logDir, "go-wrapper.sh", `#!/bin/sh
set -eu
phase=$(sed -n 's/^phase: //p' changes/0001-next.md)
case "$phase" in
  evals|impl) printf '%s' "$2" > "$1/$phase-wrapper-cache";;
esac
shift 2
exec "$@"
`)
	worker := nextRead(t, f.logDir, "worker.sh")
	nextWrite(t, f.logDir, "worker.sh", strings.Replace(worker, "attempt_file=", `sh "$1/go-probe.sh" "$1" worker || exit $?
attempt_file=`, 1))
	nextWrite(t, f.logDir, "go-probe.sh", `#!/bin/sh
set -eu
phase=$(sed -n 's/^phase: //p' changes/0001-next.md)
out="$1/$phase-$2"
printf '%s\n' "${GOCACHE-unset}" "${FIXTURE_BUILD_VALUE-unset}" "${FIXTURE_BUILD_REMOVE+present}" > "$out.env"
test "${FIXTURE_BUILD_VALUE-}" = approved && test -z "${FIXTURE_BUILD_REMOVE+x}" || {
  echo "the build environment did not apply the approved override and removal" >&2
  exit 21
}
test "$GOTOOLCHAIN/$CGO_ENABLED" = local/0
test -d "$GOCACHE"
if ! go list -export -x -f '{{.Export}}' ./cacheprobe > "$out.archive" 2> "$out.trace"; then
  cat "$out.trace" >&2
  exit 23
fi
test -s "$(cat "$out.archive")"
`)
	hook := nextRead(t, f.root, ".fireweed/eval.sh")
	hook = strings.Replace(hook, "#!/bin/sh\n", `#!/bin/sh
sh "$3/go-probe.sh" "$3" hook || exit 24
`, 1)
	hook = strings.Replace(hook, "code=$?\n", `code=$?
phase=$(sed -n 's/^phase: //p' changes/0001-next.md)
cp .fireweed/go-test.log "$3/$phase-test.log" || exit 25
`, 1)
	nextWrite(t, f.root, ".fireweed/eval.sh", hook)
	nextCommit(t, f.root, "approve local Go build policy")
	if entries := cacheFixtureEntries(t, f.root); len(entries) != 0 {
		t.Fatalf("fixture starts with populated cache: %+v", entries)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	result, err := runner.Next(ctx, runner.NextRequest{Root: f.root, Timeout: 90 * time.Second})
	if err != nil || result.State.Phase != "applied" || len(result.Steps) != 3 {
		if len(result.Steps) != 0 {
			t.Logf("last agent stderr: %s", result.Steps[len(result.Steps)-1].Agent.Stderr)
		}
		t.Fatalf("Go fixture phase=%q, steps=%d, error=%v", result.State.Phase, len(result.Steps), err)
	}
	cache := runnerCacheEntry(t, f.root, false)
	for _, phase := range []string{"evals", "impl"} {
		if mounted := nextRead(t, f.logDir, phase+"-wrapper-cache"); mounted != cache.Path {
			t.Errorf("%s wrapper received %q, want managed cache %q", phase, mounted, cache.Path)
		}
	}
	var archive string
	for i, call := range []string{"evals-worker", "evals-hook", "impl-worker", "impl-hook"} {
		env := nextRead(t, f.logDir, call+".env")
		if want := cache.Path + "\napproved\n\n"; env != want {
			t.Errorf("%s cache and environment = %q, want %q", call, env, want)
		}
		trace := nextRead(t, f.logDir, call+".trace")
		if compiled := strings.Contains(trace, "-p example.invalid/next-fixture/cacheprobe "); compiled != (i == 0) {
			t.Errorf("%s compiled cacheprobe=%t, want only the first worker to compile it", call, compiled)
		}
		path := strings.TrimSpace(nextRead(t, f.logDir, call+".archive"))
		if i == 0 {
			archive = path
			rel, err := filepath.Rel(cache.Path, path)
			if err != nil || !filepath.IsLocal(rel) || rel == "." {
				t.Errorf("Go export archive %q is outside %q", path, cache.Path)
			}
			data, err := os.ReadFile(path)
			if err != nil || !strings.HasPrefix(string(data), "!<arch>\n") {
				t.Errorf("Go did not leave a compiled archive at %q: %v", path, err)
			}
		} else if path != archive {
			t.Errorf("%s selected export archive %q, want reused %q", call, path, archive)
		}
	}
	if got := nextRead(t, f.logDir, "evals-test.log"); !strings.Contains(got, "--- FAIL: Test_ALP_002_NewValue") {
		t.Errorf("evals did not execute the new failing Go assertion: %q", got)
	}
	if got := nextRead(t, f.logDir, "impl-test.log"); !strings.HasPrefix(got, "ok") {
		t.Errorf("implementation did not pass the Go eval: %q", got)
	}
	if entries, err := os.ReadDir(readonly); err != nil || len(entries) != 0 {
		t.Errorf("read-only inherited cache changed: %v, %v", entries, err)
	}
}

func Test_RUN_094_InvokeAgentReleasesCacheAfterEveryProcessOutcome(t *testing.T) {
	for _, outcome := range []string{"success", "nonzero", "cancel", "timeout", "launch failure"} {
		t.Run(outcome, func(t *testing.T) {
			snap := agentFixture(t)
			observations := t.TempDir()
			t.Setenv(runnerCacheVar, t.TempDir())
			t.Setenv("FIXTURE_BUILD_REMOVE", "inherited")
			wrapper := agentScript(t, observations, "wrap.sh", `test "$1" = "$FIXTURE_BUILD_CACHE" || exit 21
shift
exec "$@"`)
			worker := agentScript(t, observations, "worker.sh", `set -eu
printf '%s\n' "$FIXTURE_BUILD_CACHE" "${FIXTURE_BUILD_REMOVE+present}" > "$1/env"
printf 'cache used' > "$FIXTURE_BUILD_CACHE/worker-output"
touch "$1/ready"
while [ ! -f "$1/finish" ]; do sleep 0.02; done
if [ "$2" = nonzero ]; then exit 19; fi`)
			configureFixtureAgents(snap, []any{worker, observations, outcome}, nil, wrapper, "{build_cache}")
			if outcome == "launch failure" {
				configureFixtureAgents(snap, []any{filepath.Join(observations, "missing-worker")}, nil)
				seedRunnerCache(t, snap.Root)
			}
			snap.Config["build"] = map[string]any{
				"env":   map[string]any{"FIXTURE_BUILD_REMOVE": nil},
				"cache": map[string]any{"key": runnerCacheKey, "variable": runnerCacheVar},
			}
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			req := request(snap, "worker", "")
			if outcome == "timeout" {
				req.Timeout = 3 * time.Second
			}
			type invocation struct {
				result runner.AgentResult
				err    error
			}
			done := make(chan invocation, 1)
			go func() {
				result, err := runner.InvokeAgent(ctx, req)
				done <- invocation{result, err}
			}()
			if outcome != "launch failure" {
				ready := filepath.Join(observations, "ready")
				ticker := time.NewTicker(10 * time.Millisecond)
				defer ticker.Stop()
				waiting := true
				for waiting {
					select {
					case early := <-done:
						t.Fatalf("worker returned before reaching its cache, exit=%d, error=%v", early.result.ExitCode, early.err)
					case <-ctx.Done():
						t.Fatal("worker never reached its cache")
					case <-ticker.C:
						_, err := os.Stat(ready)
						waiting = os.IsNotExist(err)
						if err != nil && !waiting {
							t.Fatal(err)
						}
					}
				}
				entry := runnerCacheEntry(t, snap.Root, true)
				if env := nextRead(t, observations, "env"); env != entry.Path+"\n\n" {
					t.Errorf("worker environment = %q, want active cache %q and an unset credential", env, entry.Path)
				}
				if got := nextRead(t, entry.Path, "worker-output"); got != "cache used" {
					t.Errorf("active cache lacks worker output: %q", got)
				}
				switch outcome {
				case "cancel":
					cancel()
				case "success", "nonzero":
					nextWrite(t, observations, "finish", "continue")
				}
			}
			var got invocation
			select {
			case got = <-done:
			case <-time.After(5 * time.Second):
				t.Fatal("worker return exceeded its bound")
			}
			switch outcome {
			case "success":
				if got.err != nil || got.result.ExitCode != 0 {
					t.Errorf("worker success = exit %d, %v", got.result.ExitCode, got.err)
				}
			case "nonzero":
				var exit *exec.ExitError
				if !errors.As(got.err, &exit) || got.result.ExitCode != 19 {
					t.Errorf("worker failure = exit %d, %v, want exit 19", got.result.ExitCode, got.err)
				}
			case "cancel", "timeout", "launch failure":
				want := map[string]error{"cancel": context.Canceled, "timeout": context.DeadlineExceeded, "launch failure": os.ErrNotExist}
				if !errors.Is(got.err, want[outcome]) {
					t.Errorf("worker error = %v, want %v", got.err, want[outcome])
				}
			}
			entry := runnerCacheEntry(t, snap.Root, false)
			if outcome == "cancel" {
				nextWrite(t, observations, "finish", "continue")
				if _, err := runner.InvokeAgent(context.Background(), req); err != nil {
					t.Fatalf("invoke again after cancellation: %v", err)
				}
				if resumed := runnerCacheEntry(t, snap.Root, false); resumed.Path != entry.Path {
					t.Errorf("recovery selected %q, want original cache %q", resumed.Path, entry.Path)
				}
			}
		})
	}
}

func Test_RUN_094_NextRefusesUnavailableAndLowSpaceBeforeWorkerLaunch(t *testing.T) {
	for _, scenario := range []struct {
		name  string
		floor uint64
	}{
		{name: "unavailable"},
		{name: "low space", floor: ^uint64(0)},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			f := singleVerificationFixture(t)
			config := nextRead(t, f.root, "fireweed.yaml")
			approved := config + runnerCachePolicy(runnerCacheVar, scenario.floor)
			nextWrite(t, f.root, "fireweed.yaml", approved)
			nextCommit(t, f.root, "approve cache fault fixture")
			held, err := workflow.Start(f.root, nextChange)
			if err != nil {
				t.Fatal(err)
			}
			const work = "packages/alpha/evals/cache-held.txt"
			nextWrite(t, f.root, work, "staged eval work\n")
			nextGit(t, f.root, "add", "--", work)
			repo, err := gitstore.Inspect(f.root)
			if err != nil {
				t.Fatal(err)
			}
			// A regular file is unavailable as a cache directory even for users
			// who can bypass directory permissions.
			blocker := filepath.Join(repo.CommonDir, "fireweed", "cache")
			if scenario.name == "unavailable" {
				nextWrite(t, filepath.Dir(blocker), filepath.Base(blocker), "cache path is occupied")
			}
			// The live policy is viable. A held step must still use its approved
			// cache settings.
			nextWrite(t, f.root, "fireweed.yaml", config)
			result, err := f.run(false)
			f.noAgent(t)
			code, subject, _ := contracts.ErrorCode(err)
			if code != "P01" {
				t.Errorf("cache refusal code=%q subject=%q error=%v, want P01 from cache acquisition", code, subject, err)
			}
			if err != nil {
				message := strings.ToLower(err.Error())
				problem := map[string][]string{
					"unavailable": {"directory", "file", "unavailable"},
					"low space":   {"free space", "available space", "floor"},
				}
				remedies := []string{"remove", "replace", "repair", "restore", "free space or", "free up", "lower", "clear", "fix", "make the", "choose"}
				if !strings.Contains(strings.ToLower(subject+" "+message), "cache") ||
					!slices.ContainsFunc(problem[scenario.name], func(s string) bool { return strings.Contains(message, s) }) ||
					!slices.ContainsFunc(remedies, func(s string) bool { return strings.Contains(message, s) }) {
					t.Errorf("cache refusal does not identify the %s cache and give a remedy: %v", scenario.name, err)
				}
			}
			if result.State.Phase != held.Phase || result.State.Run != held.Run ||
				result.State.ClaimOID != held.ClaimOID || !slices.Equal(result.State.Change.Added, held.Change.Added) {
				t.Errorf("cache refusal changed held identity: phase=%q run=%q claim=%q",
					result.State.Phase, result.State.Run, result.State.ClaimOID)
			}
			usageHeld(t, f.root, "next", held.Phase, held.Run, held.Head, held.ClaimOID)
			if got := nextRead(t, f.root, work); got != "staged eval work\n" ||
				nextGit(t, f.root, "diff", "--cached", "--name-only", "--", work) != work ||
				nextGit(t, f.root, "diff", "--name-only", "--", work) != "" {
				t.Error("cache refusal changed held eval work or its index state")
			}
			if scenario.name == "unavailable" {
				if got := nextRead(t, filepath.Dir(blocker), filepath.Base(blocker)); got != "cache path is occupied" {
					t.Errorf("cache refusal altered the blocking file: %q", got)
				}
				if err := os.Remove(blocker); err != nil {
					t.Fatal(err)
				}
				nextWrite(t, f.root, "fireweed.yaml", approved)
				resumed, err := f.run(false)
				if err != nil || resumed.State.Phase != "applied" || resumed.State.Run != held.Run ||
					nextRead(t, f.root, work) != "staged eval work\n" {
					t.Errorf("repair did not resume the same run and retain its work: phase=%q run=%q error=%v",
						resumed.State.Phase, resumed.State.Run, err)
				}
				runnerCacheEntry(t, f.root, false)
			}
		})
	}
}

func seedRunnerCache(t *testing.T, root string) string {
	t.Helper()
	env, release, err := project.AcquireBuildCache(root, project.BuildCachePolicy{
		Key: runnerCacheKey, Variable: runnerCacheVar,
	})
	if err != nil {
		t.Fatal(err)
	}
	cache := env[runnerCacheVar]
	nextWrite(t, cache, runnerCacheMarker, "synthetic compiled build content")
	if err := release(); err != nil {
		t.Fatal(err)
	}
	return cache
}

func configureRestrictedCacheFixture(t *testing.T, root, observations string) string {
	t.Helper()
	cache := seedRunnerCache(t, root)
	t.Setenv(runnerCacheVar, cache)
	t.Setenv("FIXTURE_BUILD_REMOVE", "synthetic inherited credential")
	nextWrite(t, observations, "cache-wrapper.sh", `#!/bin/sh
printf '%s|%s\n' "$(pwd -P)" "$2" >> "$1/cache-wrapper.args"
shift 2
exec "$@"
`)
	config := nextRead(t, root, "fireweed.yaml")
	wrap := fmt.Sprintf("  wrap: [sh, %q, %q, \"{build_cache}\"]", filepath.Join(observations, "cache-wrapper.sh"), observations)
	if start := strings.Index(config, "  wrap:"); start >= 0 {
		end := start + strings.IndexByte(config[start:], '\n')
		config = config[:start] + wrap + config[end:]
	} else {
		config = strings.Replace(config, "agent:\n", "agent:\n"+wrap+"\n", 1)
	}
	nextWrite(t, root, "fireweed.yaml", config+runnerCachePolicy(runnerCacheVar, 0))
	return cache
}

const observeRestrictedCache = `printf '%s\n' "$(pwd -P)" "${FIXTURE_BUILD_CACHE-}" "${FIXTURE_BUILD_REMOVE+present}" > "$1/restricted-cache.env"
find . -name '` + runnerCacheMarker + `' -print > "$1/restricted-cache.files"
`

func assertRestrictedCache(t *testing.T, root, observations, ordinaryCache string, wantRemoval bool) {
	t.Helper()
	lines := strings.Split(nextRead(t, observations, "restricted-cache.env"), "\n")
	if len(lines) != 4 || !filepath.IsAbs(lines[0]) || lines[0] == root {
		t.Fatalf("restricted workspace observations are invalid: %q", lines)
	}
	workspace, variable, removal := lines[0], lines[1], lines[2]
	if wantRemoval && removal != "" {
		t.Error("restricted process inherited the variable marked for removal")
	}
	if variable == ordinaryCache {
		t.Error("restricted process received the ordinary build cache through the environment")
	}
	calls := strings.Split(nextRead(t, observations, "cache-wrapper.args"), "\n")
	argPrefix := workspace + "|"
	var args []string
	for _, call := range calls {
		if value, ok := strings.CutPrefix(call, argPrefix); ok {
			args = append(args, value)
		}
	}
	if len(args) != 1 || strings.Contains(args[0], ordinaryCache) {
		t.Errorf("restricted wrapper received %q, want one invocation without the ordinary cache path", args)
	}
	if got := nextRead(t, observations, "restricted-cache.files"); got != "" {
		t.Errorf("restricted workspace contains a copy of a cached file: %q", got)
	}
	if got := nextRead(t, ordinaryCache, runnerCacheMarker); got != "synthetic compiled build content" {
		t.Errorf("ordinary cache content changed: %q", got)
	}
}

func Test_RUN_095_NextAuditorReceivesNoOrdinaryCache(t *testing.T) {
	f := singleVerificationFixture(t)
	cache := configureRestrictedCacheFixture(t, f.root, f.logDir)
	auditBeforeEdit(t, f, observeRestrictedCache)
	nextCommit(t, f.root, "approve the auditor build policy fixture")
	result, err := f.run(false)
	if err != nil || result.State.Phase != "applied" || len(result.Steps) != 3 {
		t.Fatalf("cache audit fixture phase=%q, steps=%d, error=%v", result.State.Phase, len(result.Steps), err)
	}
	assertRestrictedCache(t, f.root, f.logDir, cache, true)
	auditWorkspaceGone(t, f)
}

func Test_RUN_095_IndependentReviewerReceivesNoOrdinaryCache(t *testing.T) {
	var cache string
	f := newConfiguredChallengeFixture(t, false, "independent", "2", func(f nextFixture) {
		cache = configureRestrictedCacheFixture(t, f.root, f.logDir)
		script := nextRead(t, f.logDir, "reviewer.sh")
		nextWrite(t, f.logDir, "reviewer.sh", strings.Replace(script, "set -eu\n", "set -eu\n"+observeRestrictedCache, 1))
	})
	result, err := f.review(context.Background())
	f.assertReviewed(t, result, err, "implementation", "impl", implRationale)
	assertRestrictedCache(t, f.root, f.logDir, cache, true)
}

func Test_RUN_095_DrillReconstructionReceivesNoOrdinaryCache(t *testing.T) {
	f := newDrillFixture(t)
	cache := configureRestrictedCacheFixture(t, f.root, f.observations)
	script := nextRead(t, f.observations, "agent.sh")
	nextWrite(t, f.observations, "agent.sh", strings.Replace(script, "mode=success\n", observeRestrictedCache+"mode=success\n", 1))
	nextCommit(t, f.root, "approve the reconstruction build policy fixture")
	nextWrite(t, f.observations, "base", nextGit(t, f.root, "rev-parse", "HEAD"))
	result, err := f.run(context.Background(), 10*time.Second)
	if err != nil || result.Result != "pass" || len(result.Steps) != 1 {
		t.Fatalf("cache drill fixture result=%q, steps=%d, error=%v", result.Result, len(result.Steps), err)
	}
	assertRestrictedCache(t, f.root, f.observations, cache, false)
	drillCleaned(t, f)
}

func Test_RUN_095_OmittedBuildPolicyPreservesEnvironmentAndWrapper(t *testing.T) {
	snap := agentFixture(t)
	cache := t.TempDir()
	t.Setenv(runnerCacheVar, cache)
	t.Setenv("FIXTURE_BUILD_REMOVE", "still inherited")
	repo, err := gitstore.Inspect(snap.Root)
	if err != nil {
		t.Fatal(err)
	}
	wrapper := agentScript(t, snap.Root, "wrap.sh", `printf '%s\n' "$1" "$2" "$3"
shift 3
exec "$@"`)
	command := []any{"/bin/sh", "-c", `printf '%s\n' "$FIXTURE_BUILD_CACHE" "$FIXTURE_BUILD_REMOVE" "$FIREWEED_BIN"`}
	configureFixtureAgents(snap, command, nil, wrapper, "{git_common_dir}", "{prompt}", "{build_cache}")
	for _, role := range []string{"worker", "audit"} {
		const prompt = "legacy prompt 'literal' {build_cache}"
		req := request(snap, role, prompt)
		result, err := runner.InvokeAgent(context.Background(), req)
		want := strings.Join([]string{repo.CommonDir, prompt, "{build_cache}", cache, "still inherited", req.Bin}, "\n") + "\n"
		if err != nil || result.Stdout != want {
			t.Errorf("%s without build policy returned %q, %v, want %q", role, result.Stdout, err, want)
		}
	}
	if entries := cacheFixtureEntries(t, snap.Root); len(entries) != 0 {
		t.Errorf("unconfigured agent created managed cache entries: %+v", entries)
	}
}
