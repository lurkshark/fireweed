package evals_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/lurkshark/fireweed/packages/runner"
)

const workerModeEnv = "FIREWEED_WORKER_MODE"

func requireWorkerMode(t *testing.T, dir, mode, source, audit string) {
	t.Helper()
	status, plain, stderr := runSavedAttemptApp(t, dir, "worker-mode")
	if status != 0 || stderr != "" {
		t.Fatalf("worker-mode exit %d, stdout=%q stderr=%q", status, plain, stderr)
	}
	status, out, stderr := runSavedAttemptApp(t, dir, "worker-mode", "--json")
	if status != 0 || stderr != "" || string(decodeEnvelope(t, out)["diagnostics"]) != "[]" {
		t.Fatalf("worker-mode --json exit %d, stdout=%q stderr=%q", status, out, stderr)
	}
	data := cliJSONResult(t, out)
	for key, value := range map[string]string{"mode": mode, "source": source, "audit": audit} {
		statusEqualField(t, data, key, value)
		if !regexp.MustCompile(`(?i)\b` + key + `\b[\s:=]+` + value + `\b`).MatchString(plain) {
			t.Errorf("plain worker-mode %q lacks %s %s", plain, key, value)
		}
	}
}

func requireModeError(t *testing.T, dir, code string, args ...string) string {
	t.Helper()
	status, out, stderr := runSavedAttemptApp(t, dir, args...)
	if status != 2 {
		t.Fatalf("%v exit %d, stdout=%q stderr=%q", args, status, out, stderr)
	}
	if args[len(args)-1] == "--json" {
		if stderr != "" {
			t.Errorf("JSON stderr=%q", stderr)
		}
		return assertFailedJSON(t, out, code)
	}
	if out != "" || !strings.HasPrefix(stderr, code+":") {
		t.Errorf("expected %s diagnostic, stdout=%q stderr=%q", code, out, stderr)
	}
	return stderr
}

func Test_APP_201_WorkerModePerInvocation(t *testing.T) {
	f := newDelegateFixture(t, buildAppBinary(t), true, false)
	t.Setenv("CODEX_CLOUD", "1")
	requireWorkerMode(t, f.dir, "command", "default", "command")
	// Losing the configured executable does not switch a command project.
	doctorCLIConfig(t, f.root, func(c map[string]any) {
		c["agent"].(map[string]any)["commands"].(map[string]any)["writer"] = []string{"absent-writer", "{prompt}"}
	})
	requireWorkerMode(t, f.dir, "command", "default", "command")
	t.Setenv("CODEX_CLOUD", "")
	t.Setenv(workerModeEnv, "delegate")
	requireWorkerMode(t, f.dir, "delegate", "environment", "strict")
	t.Setenv(workerModeEnv, "command")
	requireWorkerMode(t, f.dir, "command", "environment", "command")
	f.calls(t)
}

func Test_APP_202_InvalidWorkerMode(t *testing.T) {
	for _, cmd := range []string{"worker-mode", "next", "run"} {
		t.Run(cmd, func(t *testing.T) {
			root, calls := compatibilityProject(t, "unused")
			before := migrateCapture(t, root)
			defer assertCompatibilityState(t, root, before, calls)
			for _, value := range []string{"", "Delegate", " command", "delegate ", "private-mode-value"} {
				t.Setenv(workerModeEnv, value)
				msg := requireModeError(t, root, "C01", cmd)
				if !strings.Contains(msg, workerModeEnv) || !strings.Contains(msg, "command") || !strings.Contains(msg, "delegate") ||
					strings.Contains(msg, "private-mode-value") {
					t.Errorf("expected allowed choices and no private value in %q", msg)
				}
			}
		})
	}
}

func Test_APP_203_WorkerModeReadOnly(t *testing.T) {
	root, calls := compatibilityProject(t, "unused")
	doctorCLIConfig(t, root, func(config map[string]any) {
		config["agent"].(map[string]any)["host"] = map[string]any{"worker": map[string]any{}}
	})
	cliCommit(t, root, "enable hosted worker")
	before := migrateCapture(t, root)
	defer assertCompatibilityState(t, root, before, calls)
	requireWorkerMode(t, root, "command", "default", "disabled")
	t.Setenv(workerModeEnv, "delegate")
	requireWorkerMode(t, root, "delegate", "environment", "disabled")
}

func Test_APP_204_WorkerModeConfiguration(t *testing.T) {
	bin := buildAppBinary(t)
	root := lifecycleCLIProject(t, bin, false)
	dir := appNestedDir(t, root)
	config := readInitFile(t, root, "fireweed.yaml")
	appPut(t, root, "fireweed.yaml", incompatibleConfig(config))
	assertCompatibilityRejection(t, bin, dir, incompatiblePin(), "worker-mode", "--json")
	appPut(t, root, "fireweed.yaml", config)
	appPut(t, dir, "fireweed.yaml", appFixtureConfig)
	requireWorkerMode(t, dir, "command", "default", "command")
	if err := os.Remove(filepath.Join(dir, "fireweed.yaml")); err != nil {
		t.Fatal(err)
	}
	requireWorkerMode(t, dir, "command", "default", "disabled")
	cliHold(t, root)
	for _, live := range []string{appFixtureConfig, "modules: [broken", incompatibleConfig(config), ""} {
		if live == "" {
			if err := os.Remove(filepath.Join(root, "fireweed.yaml")); err != nil {
				t.Fatal(err)
			}
		} else {
			appPut(t, root, "fireweed.yaml", live)
		}
		requireWorkerMode(t, dir, "command", "default", "disabled")
	}
	if msg := requireModeError(t, t.TempDir(), "C01", "worker-mode"); !corrective(msg) {
		t.Errorf("missing project remedy: %q", msg)
	}
}

func Test_APP_204_WorkerModeHeldCompatibility(t *testing.T) {
	bin := buildAppBinary(t)
	alternate, pin := alternateCompatibilityBinary(t)
	_, dir, _ := holdAlternateCompatibilityProject(t, bin, alternate, pin)
	assertCompatibilityRejection(t, bin, dir, pin, "worker-mode", "--json")
}

func Test_APP_205_WorkerModeAuditDelivery(t *testing.T) {
	root := appProjectFixture(t)
	requireWorkerMode(t, root, "command", "default", "command")
	t.Setenv(workerModeEnv, "delegate")
	for _, tc := range []struct{ host, audit, want string }{
		{"", "enabled: false", "disabled"},
		{"", "agent: critic", "command"},
		{", audit: {}", "agent: critic", "strict"},
		{", audit: {mode: strict}", "agent: critic", "strict"},
		{", audit: {mode: trusted}", "agent: critic", "trusted"},
	} {
		appPut(t, root, "fireweed.yaml", appFixtureConfig+`agent:
  default: writer
  commands:
    writer: [missing-writer, "{prompt}"]
    critic: [missing-critic, "{prompt}"]
  host: {worker: {}`+tc.host+"}\naudit: {"+tc.audit+"}\n")
		requireWorkerMode(t, root, "delegate", "environment", tc.want)
	}
	t.Setenv(workerModeEnv, "command")
	requireWorkerMode(t, root, "command", "environment", "command")
}

func Test_APP_206_WorkerModeUnavailable(t *testing.T) {
	f := newDelegateFixture(t, buildAppBinary(t), true, false)
	t.Setenv(workerModeEnv, "delegate")
	for _, setting := range []string{"audit.agent", "agent.host.worker"} {
		doctorCLIConfig(t, f.root, func(c map[string]any) {
			if setting == "audit.agent" {
				c["audit"].(map[string]any)["agent"] = "private-unknown-alias"
			} else {
				delete(c["agent"].(map[string]any), "host")
			}
		})
		before := migrateCapture(t, f.root)
		for _, args := range [][]string{{"worker-mode"}, {"worker-mode", "--json"}} {
			msg := requireModeError(t, f.dir, "C01", args...)
			if !strings.Contains(msg, setting) || strings.Contains(msg, "private-unknown-alias") {
				t.Errorf("expected safe setting diagnostic for %s: %q", setting, msg)
			}
		}
		migrateUnchanged(t, f.root, before)
		f.calls(t)
	}
}

func Test_APP_207_WorkerModeErrors(t *testing.T) {
	root := appProjectFixture(t)
	t.Setenv(workerModeEnv, "bad")
	for _, arg := range []string{"extra", "--unknown", "--json"} {
		msg := requireModeError(t, root, "U01", "worker-mode", arg, "--json")
		if !corrective(msg) || !strings.Contains(msg, "worker-mode") {
			t.Errorf("missing usage guidance in %q", msg)
		}
	}
	for _, cmd := range []string{"worker-mode", "next", "run"} {
		msg := requireModeError(t, root, "C01", cmd, "--json")
		if !strings.Contains(msg, workerModeEnv) {
			t.Errorf("missing setting in %q", msg)
		}
	}
}

func Test_APP_208_ExplicitDelegateAcrossModeChanges(t *testing.T) {
	f := newDelegateFixture(t, buildAppBinary(t), true, false)
	t.Setenv(workerModeEnv, "command")
	f.failure(t, f.dir, delegateCapabilities(""), []int{1}, "request", delegateSlug)
	f.hold(t)
	f.failure(t, f.dir, "{}", []int{1}, "request", delegateSlug)
	id, payload := f.request(t, "", "evals", "worker", 1)
	t.Setenv(workerModeEnv, "invalid")
	f.status(t, delegateSlug, id, "evals", 2)
	f.work(t, payload, delegateFirst, delegateInitialEval)
	result, _ := f.result(t, 0, delegateReport("worker", "mode-change", runner.OutcomeSuccess, ""), "complete", id)
	assertDelegateAction(t, result, "advance", "audit", "request")
	f.calls(t, "evals")
}

func Test_APP_208_CommandsOutsideWorkerSelection(t *testing.T) {
	bin := buildAppBinary(t)
	review := reviewCLIProject(t, bin, "reviewer", false)
	review.block(t)
	t.Setenv(workerModeEnv, "delegate")
	review.resolve(t, "eval", evalRationale, true)
	drill := drillCLIProject(t, bin)
	status, out, stderr := runNextCLI(t, bin, drill.nested, "drill", "alpha", "--json")
	if status != 0 || stderr != "" || drillCLIJSONData(t, out, false)["result"] != "pass" {
		t.Fatalf("drill: %d %s %s", status, out, stderr)
	}
	_, dir, log := doctorCLIFixture(t, bin)
	status, out, stderr = runAppBinary(t, bin, dir, "doctor")
	if probes := doctorCLIFile(t, log); status != 0 || !strings.Contains(probes, "worker:") || !strings.Contains(probes, "audit:") {
		t.Errorf("doctor: %d %s %s probes=%q", status, out, stderr, probes)
	}
	t.Setenv(workerModeEnv, "invalid")
	root := lifecycleCLIProject(t, bin, false)
	for _, args := range [][]string{{"next", "--help"}, {"run", "-h"}, {"start", "manual"}, {"context", "manual"}} {
		if s, o, e := runLifecycleBinary(t, bin, root, args...); s != 0 || o == "" || e != "" {
			t.Errorf("%v: %d %q %q", args, s, o, e)
		}
	}
	cliPhase(t, root, "evals")
}

func checkCommandLoopMode(t *testing.T, cmd string) {
	t.Helper()
	bin := buildAppBinary(t)
	for _, held := range []bool{false, true} {
		root, calls := compatibilityProject(t, bin)
		if held {
			cliHold(t, root)
		}
		dir := appNestedDir(t, root)
		t.Setenv(workerModeEnv, "delegate")
		before := migrateCapture(t, root)
		for _, args := range [][]string{{cmd}, {cmd, "--allow-unmerged", "--json"}} {
			msg := requireModeError(t, dir, "U01", args...)
			for _, want := range []string{"fireweed worker-mode", "fireweed help delegate"} {
				if !strings.Contains(msg, want) {
					t.Errorf("missing %s: %q", want, msg)
				}
			}
			assertCompatibilityState(t, root, before, calls)
		}
		t.Setenv(workerModeEnv, "command")
		if s, o, e := runLifecycleBinary(t, bin, dir, cmd, "--json"); s != 3 || e != "" || doctorCLIFile(t, calls) != "agent\n" {
			t.Fatalf("explicit command should reach the bounded worker once: %d %s %s", s, o, e)
		}
	}
	f := newDelegateFixture(t, bin, true, false)
	f.hold(t)
	t.Setenv(workerModeEnv, "delegate")
	requireModeError(t, f.dir, "U01", cmd, "--json")
	f.status(t, delegateSlug, "", "evals", 3)
	f.calls(t)
	empty := appProjectFixture(t)
	cliGit(t, empty, "init", "-b", "main")
	cliCommit(t, empty, "empty queue")
	requireModeError(t, empty, "U01", cmd)
}

func Test_APP_074_NextWorkerMode(t *testing.T) { checkCommandLoopMode(t, "next") }
func Test_APP_080_RunWorkerMode(t *testing.T)  { checkCommandLoopMode(t, "run") }
