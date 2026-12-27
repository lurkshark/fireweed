package evals_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lurkshark/fireweed/packages/assets"
	"github.com/lurkshark/fireweed/packages/project"
	"gopkg.in/yaml.v3"
)

const (
	cacheCLIKey      = "fixture-go"
	cacheCLIVariable = "FIREWEED_CACHE_CLI_DIR"
	cacheCLISecret   = "synthetic-recipe-build-value"
	cacheCLIParent   = "synthetic-inherited-build-value"
	cacheCLIBuild    = `build:
  tools: [go]
  env:
    FIREWEED_CACHE_CLI_VALUE: "synthetic-recipe-build-value"
    FIREWEED_CACHE_CLI_REMOVE: null
    FIREWEED_CACHE_CLI_EMPTY: ""
    FIREWEED_CACHE_CLI_NUMBER: "007"
    FIREWEED_CACHE_CLI_SWITCH: "false"
  cache:
    key: fixture-go
    variable: FIREWEED_CACHE_CLI_DIR
    min_free_bytes: 1
`
)

func Test_APP_187_LocalGoRecipeBuildPolicyAndDoctor(t *testing.T) {
	bin := buildAppBinary(t)
	root, recipe, logs := t.TempDir(), t.TempDir(), t.TempDir()
	goRecipe, err := assets.BuiltinRecipe("go")
	if err != nil {
		t.Fatal(err)
	}
	goRecipe.Hooks["setup"] = "sh .fireweed/cache-setup.sh"
	metadata, err := yaml.Marshal(map[string]any{
		"module_defaults": map[string]any{
			"interface": goRecipe.ModuleDefaults.Interface, "evals": goRecipe.ModuleDefaults.Evals,
			"disposable": goRecipe.ModuleDefaults.Disposable,
		},
		"hooks": goRecipe.Hooks, "protected": goRecipe.Protected, "worker_writable": goRecipe.WorkerWritable,
	})
	if err != nil {
		t.Fatal(err)
	}
	appPut(t, recipe, "recipe.yaml", string(metadata)+cacheCLIBuild)
	const instructions = "# Local Go setup\nRun doctor to check the configured Go recipe.\n"
	appPut(t, recipe, "recipe.md", instructions)
	for path, body := range goRecipe.Files {
		appPut(t, recipe, "files/"+path, body)
	}
	// The Go canaries keep their normal compiler cache. Setup and the worker
	// probe use the separately named managed cache declared by the recipe.
	callLog := filepath.Join(logs, "calls")
	appPut(t, recipe, "files/.fireweed/cache-setup.sh", fmt.Sprintf(`set -eu
test "$FIREWEED_CACHE_CLI_VALUE" = %q
test "${FIREWEED_CACHE_CLI_REMOVE+present}" = ""
test "${FIREWEED_CACHE_CLI_EMPTY-unset}" = ""
test "$FIREWEED_CACHE_CLI_NUMBER" = 007
test "$FIREWEED_CACHE_CLI_SWITCH" = false
test -d "$FIREWEED_CACHE_CLI_DIR"
"$FIREWEED_BIN" modules --json >/dev/null
printf 'setup\n' >> %q
`, cacheCLISecret, callLog))
	appPut(t, recipe, "files/.fireweed/cache-worker.sh", fmt.Sprintf(`set -eu
prompt=$(cat "$1")
prefix='$FIREWEED_CACHE_CLI_DIR/'
case "$prompt" in
  *"$prefix"*)
    suffix=${prompt#*"$prefix"}
    if [[ $suffix =~ ^([[:alnum:]_.-]+) ]]; then
      marker=${BASH_REMATCH[1]%%.}
      test -n "$marker" && test "$marker" != . && test "$marker" != ..
      (set -C; printf 'worker cache probe\n' > "${FIREWEED_CACHE_CLI_DIR:?}/$marker")
    fi
    ;;
esac
printf 'worker\n' >> %q
printf 'FIREWEED_DOCTOR_OK\n'
`, callLog))
	appPut(t, recipe, "files/.fireweed/cache-auditor.sh", fmt.Sprintf(`set -eu
test "${FIREWEED_CACHE_CLI_DIR+present}" = ""
printf 'audit\n' >> %q
printf 'FIREWEED_DOCTOR_OK\n'
`, callLog))
	for _, key := range []string{"VALUE", "REMOVE", "EMPTY"} {
		t.Setenv("FIREWEED_CACHE_CLI_"+key, cacheCLIParent)
	}
	t.Setenv(cacheCLIVariable, t.TempDir())
	appPut(t, root, "go.mod", "module example.test/cache-cli\n\ngo 1.23\n")
	status, out, stderr := runNextCLI(t, bin, root, "init", "--recipe", recipe,
		"--agent", "bash .fireweed/cache-worker.sh {prompt_file}", "--audit-agent", "bash .fireweed/cache-auditor.sh {prompt_file}")
	assertInitOutput(t, status, out, stderr, instructions)
	if status != 0 {
		return
	}
	newModuleAbsent(t, logs, "calls")
	assertInitQueueDirs(t, root)
	if got := readInitFile(t, root, ".fireweed/recipes/local.md"); got != instructions {
		t.Errorf("copied local Go instructions = %q", got)
	}
	snapshot, err := project.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	policy, err := project.ResolveBuildPolicy(snapshot.Config)
	wantCache := project.BuildCachePolicy{Key: cacheCLIKey, Variable: cacheCLIVariable, MinFreeBytes: 1}
	if err != nil || !slices.Equal(policy.Tools, []string{"go"}) || policy.Cache == nil || *policy.Cache != wantCache {
		t.Errorf("generated build policy tools=%v cache=%+v err=%v, want go and %+v", policy.Tools, policy.Cache, err, wantCache)
	}
	for name, want := range map[string]string{
		"FIREWEED_CACHE_CLI_VALUE": cacheCLISecret, "FIREWEED_CACHE_CLI_EMPTY": "",
		"FIREWEED_CACHE_CLI_NUMBER": "007", "FIREWEED_CACHE_CLI_SWITCH": "false",
	} {
		if value := policy.Env[name]; value == nil || *value != want {
			t.Errorf("generated build.env.%s must retain its explicit string value", name)
		}
	}
	if value, present := policy.Env["FIREWEED_CACHE_CLI_REMOVE"]; !present || value != nil {
		t.Error("generated build.env lost the explicit null removal")
	}
	if t.Failed() {
		return
	}

	cliGit(t, root, "init", "-q", "-b", "main")
	cliCommit(t, root, "local Go build policy fixture")
	dir := filepath.Join(root, "changes", "archive")
	status, out, stderr = runNextCLI(t, bin, dir, "doctor", "--no-agent", "--json")
	cacheCLIPrivateOutput(t, out, stderr)
	if status != 0 || stderr != "" {
		t.Fatalf("doctor --no-agent: exit=%d stdout=%q stderr=%q", status, out, stderr)
	}
	type check struct {
		Name, Detail string
		Passed       bool
	}
	var report struct{ Checks []check }
	if err := json.Unmarshal(decodeEnvelope(t, out)["data"], &report); err != nil {
		t.Fatal(err)
	}
	for _, label := range []string{"tools", "free", "controller", "sandbox", "recovery"} {
		if !slices.ContainsFunc(report.Checks, func(probe check) bool {
			if !strings.Contains(strings.ToLower(probe.Name), label) {
				return false
			}
			if label == "sandbox" {
				detail := strings.ToLower(probe.Detail)
				return strings.Contains(detail, "untested") || strings.Contains(detail, "not tested") || strings.Contains(detail, "skipped")
			}
			return probe.Passed
		}) {
			t.Errorf("doctor --no-agent lacks the expected %s check: %s", label, out)
		}
	}
	if got := readInitFile(t, logs, "calls"); !strings.Contains(got, "setup\n") ||
		strings.Contains(got, "worker\n") || strings.Contains(got, "audit\n") {
		t.Errorf("doctor --no-agent calls = %q", got)
	}

	status, out, stderr = runNextCLI(t, bin, dir, "doctor")
	cacheCLIPrivateOutput(t, out, stderr)
	if status != 0 || stderr != "" || !doctorCLIPlainOutcome(out, "sandbox", "pass") {
		t.Errorf("doctor with agents: exit=%d stdout=%q stderr=%q, want passing worker sandbox check", status, out, stderr)
	}
	if got := readInitFile(t, logs, "calls"); strings.Count(got, "worker\n") != 1 || strings.Count(got, "audit\n") != 1 {
		t.Errorf("doctor did not run both configured agents once: %q", got)
	}
}

func Test_APP_187_InitRejectsInvalidBuildBeforeWritingAndLeavesOptOut(t *testing.T) {
	for _, tc := range []struct{ name, build, subject string }{
		{"scalar", "build: invalid\n", "build"},
		{"cache key", "build: {cache: {key: ../outside, variable: GOCACHE}}\n", "build.cache.key"},
		{"implicit boolean", "build: {env: {GOFLAGS: false}}\n", "build.env"},
		{"conflicting null", "build: {env: {GOCACHE: null}, cache: {key: go, variable: GOCACHE}}\n", "build"},
		{"omitted", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, recipe := t.TempDir(), t.TempDir()
			appPut(t, root, "keep.txt", "existing source\n")
			appPut(t, recipe, "recipe.yaml", "module_defaults: {}\n"+tc.build)
			appPut(t, recipe, "recipe.md", "Local instructions.\n")
			appPut(t, recipe, "files/payload.txt", "recipe payload\n")
			status, out, stderr := runSavedAttemptApp(t, root, "init", "--recipe", recipe, "--agent", "codex", "--json")
			if tc.subject == "" {
				if status != 0 || stderr != "" {
					t.Fatalf("init without build: exit=%d stdout=%q stderr=%q", status, out, stderr)
				}
				snapshot, err := project.Load(root)
				if err != nil {
					t.Fatal(err)
				}
				policy, err := project.ResolveBuildPolicy(snapshot.Config)
				if err != nil || policy.Cache != nil || len(policy.Tools) != 0 || len(policy.Env) != 0 {
					t.Errorf("unconfigured project acquired build settings: %+v, %v", policy, err)
				}
				return
			}
			files, err := os.ReadDir(root)
			if err != nil || len(files) != 1 || files[0].Name() != "keep.txt" ||
				readInitFile(t, root, "keep.txt") != "existing source\n" {
				t.Errorf("rejected init modified setup directory: %v, %v", files, err)
			}
			assertAppHistoryFailure(t, status, 2, out, stderr, true, "C01", tc.subject)
		})
	}
}

func cacheCLIPrivateOutput(t *testing.T, streams ...string) {
	t.Helper()
	for _, stream := range streams {
		if strings.Contains(stream, cacheCLISecret) || strings.Contains(stream, cacheCLIParent) {
			t.Error("command exposed a build environment value")
		}
	}
}
