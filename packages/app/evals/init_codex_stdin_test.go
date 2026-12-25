package evals_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/lurkshark/fireweed/packages/assets"
	"github.com/lurkshark/fireweed/packages/checks"
	"github.com/lurkshark/fireweed/packages/contracts"
)

func Test_APP_171_InitRegistersOnlyCodexForStdin(t *testing.T) {
	bin := buildAppBinary(t)
	const inline = "printf '%s' {prompt}"
	const file = "cat {prompt_file}"
	for _, tc := range []struct{ name, worker, auditor string }{
		{"inherited-codex", "codex", ""},
		{"both-codex", "codex", "codex"},
		{"codex-and-file-template", "codex", file},
		{"inline-template-and-codex", inline, "codex"},
		{"claude-and-codex", "claude", "codex"},
		{"codex-and-claude", "codex", "claude"},
		{"no-codex", "claude", file},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			args := []string{"init", "--recipe", "none", "--agent", tc.worker}
			if tc.auditor != "" {
				args = append(args, "--audit-agent", tc.auditor)
			}
			if status, out, stderr := runAppBinary(t, bin, root, args...); status != 0 || stderr != "" {
				t.Fatalf("init exit=%d stdout=%q stderr=%q", status, out, stderr)
			}
			config := readInitConfig(t, root)
			if config.Audit["enabled"] != true {
				t.Errorf("audit.enabled=%v; want true", config.Audit["enabled"])
			}
			audit, explicit := config.Audit["agent"]
			if explicit != (tc.auditor != "") {
				t.Errorf("audit.agent=%v (present=%v) for --audit-agent %q", audit, explicit, tc.auditor)
			}
			codexAliases := make(map[string]bool)
			for _, role := range []struct {
				field, preset string
				selector      any
			}{{"agent.default", tc.worker, config.Agent.Default}, {"audit.agent", tc.auditor, audit}} {
				switch role.preset {
				case "":
				case "codex":
					alias, _ := role.selector.(string)
					want := []any{"codex", "exec", "-"}
					if command := config.Agent.Commands[alias]; alias == "" || !reflect.DeepEqual(command, want) {
						t.Errorf("%s selects %q with command %#v; want a registered alias for %v", role.field, alias, command, want)
					}
					if !slices.Contains(config.Agent.Stdin, alias) {
						t.Errorf("%s selects %q, missing from agent.stdin=%v", role.field, alias, config.Agent.Stdin)
					}
					codexAliases[alias] = true
				case "claude":
					assertInitSelectedCommand(t, config, role.field, role.selector, initClaudeCommand)
				default:
					assertInitSelectedCommand(t, config, role.field, role.selector, role.preset)
				}
			}
			for _, alias := range config.Agent.Stdin {
				if !codexAliases[alias] {
					t.Errorf("agent.stdin includes %q, which is not a selected Codex preset", alias)
				}
			}
		})
	}
}

const codexFixturePromptSize = 2 * 1024 * 1024

func Test_APP_172_NextStreamsFullPromptsFromInitializedCodexProject(t *testing.T) {
	bin := buildAppBinary(t)
	for _, mode := range []string{"inherited", "explicit"} {
		t.Run(mode, func(t *testing.T) {
			root, observations, padding := initCodexLifecycleProject(t, bin, mode == "explicit")
			status, out, stderr := runNextCLI(t, bin, root, "next", "--json")
			if status != 0 || stderr != "" {
				t.Fatalf("next exit=%d stdout=%q stderr=%q", status, out, stderr)
			}
			data := cliJSONResult(t, out)
			if string(data["change"]) != `"stream"` || string(data["phase"]) != `"applied"` {
				t.Errorf("next result=%s; want applied stream", out)
			}
			if got := readInitFile(t, observations, "phases"); got != "evals\naudit\nimpl\n" {
				t.Errorf("agent invocations=%q; want evals, audit, impl once in order", got)
			}
			for _, phase := range []string{"evals", "audit", "impl"} {
				checkCodexPhasePrompt(t, observations, phase, padding)
			}
			if got := readInitFile(t, observations, "audit-files"); got != "./changes/0001-stream.md\n./packages/app/SPEC.md\n./packages/app/evals/APP-001.txt\n./packages/app/evals/prompt-padding.txt\n" {
				t.Errorf("restricted audit files=%q", got)
			}
			archive, err := contracts.ParseDocument(readInitFile(t, root, "changes/archive/0001-stream.md"))
			if err != nil || archive.Frontmatter["phase"] != "applied" {
				t.Fatalf("archive phase=%v: %v", archive.Frontmatter["phase"], err)
			}
			audit, _ := contracts.Section(archive.Body, "Audit")
			if !strings.Contains(audit, "No findings") || !strings.Contains(audit, "APP-001") {
				t.Errorf("archive lost the auditor result: %q", audit)
			}
			if _, err := os.Stat(filepath.Join(root, "changes/0001-stream.md")); !os.IsNotExist(err) {
				t.Errorf("pending change remains: %v", err)
			}
			var run string
			if err := json.Unmarshal(data["run"], &run); err != nil || run == "" {
				t.Fatalf("next run=%s: %v", data["run"], err)
			}
			for _, check := range []struct{ phase, result string }{{"evals", "fail"}, {"impl", "pass"}} {
				path := filepath.Join(root, ".fireweed/runs", run, check.phase, "app.json")
				var report checks.Report
				if err := json.Unmarshal(mustReadNextCLI(t, path), &report); err != nil {
					t.Fatal(err)
				}
				if !slices.ContainsFunc(report.Cases, func(c checks.Case) bool {
					return c.Result == check.result && slices.Contains(c.IDs, "APP-001")
				}) {
					t.Errorf("%s report lacks APP-001 result %q: %+v", check.phase, check.result, report.Cases)
				}
			}
		})
	}
}

func checkCodexPhasePrompt(t *testing.T, observations, phase, padding string) {
	t.Helper()
	got := mustReadNextCLI(t, filepath.Join(observations, phase+".stdin"))
	want := mustReadNextCLI(t, filepath.Join(observations, phase+".expected"))
	// During the RUN-082 transition both complete audit layouts must work.
	// Derive the second expectation solely from the restricted fixture inputs.
	matches := bytes.Equal(got, want)
	if phase == "audit" {
		const scope = "# Audit scope\nRequired pass IDs: APP-001\nIDs open for reconsideration: APP-001\n" +
			"For a pass, list every required pass ID in Checked IDs. Limit findings to the IDs open for reconsideration.\n\n"
		scoped := bytes.Replace(want, []byte("# Evals\n"), []byte(scope+"# Evals\n"), 1)
		matches = matches || bytes.Equal(got, scoped)
	}
	if len(got) < codexFixturePromptSize || !matches {
		t.Errorf("%s stdin (%d bytes) differs from the complete expected prompt (%d bytes, minimum %d)", phase, len(got), len(want), codexFixturePromptSize)
	}
	if !bytes.Contains(got, []byte(padding)) {
		t.Errorf("%s stdin lost the literal eval padding", phase)
	}
	for _, marker := range []string{"worker-only-system", "worker-only-interface", "worker-only-implementation"} {
		if bytes.Contains(got, []byte(marker)) != (phase != "audit") {
			t.Errorf("%s stdin has incorrect visibility of %q", phase, marker)
		}
	}
	// A bound on the whole environment also bounds every individual entry.
	envBytes, err := strconv.Atoi(strings.TrimSpace(readInitFile(t, observations, phase+".env-bytes")))
	if err != nil || envBytes <= 0 || envBytes >= codexFixturePromptSize {
		t.Errorf("%s environment size=%d bytes; want less than %d: %v", phase, envBytes, codexFixturePromptSize, err)
	}
}

func initCodexLifecycleProject(t *testing.T, bin string, explicitAudit bool) (root, observations, padding string) {
	t.Helper()
	root = t.TempDir()
	recipe := t.TempDir()
	observations = t.TempDir()
	appPut(t, recipe, "recipe.md", "Local prompt delivery fixture.\n")
	appPut(t, recipe, "recipe.yaml", `module_defaults:
  interface: [api.txt]
  evals: [evals/**]
  disposable: [internal/**]
hooks:
  eval: [sh, .fireweed/eval.sh, "{module}", "{report}"]
  boundaries: [sh, .fireweed/boundaries.sh]
`)
	appPut(t, recipe, "files/.fireweed/eval.sh", `#!/bin/sh
set -eu
test "$1" = app
test -f packages/app/evals/APP-001.txt
if grep -Fxq new packages/app/internal/value.txt; then
  printf '<testsuite><testcase name="APP-001"/></testsuite>' > "$2"
else
  printf '<testsuite><testcase name="APP-001"><failure message="value is still old"/></testcase></testsuite>' > "$2"
  exit 1
fi
`)
	appPut(t, recipe, "files/.fireweed/boundaries.sh", "#!/bin/sh\ntest -f packages/app/api.txt\n")
	args := []string{"init", "--recipe", recipe, "--agent", "codex"}
	if explicitAudit {
		args = append(args, "--audit-agent", "codex")
	}
	if status, out, stderr := runAppBinary(t, bin, root, args...); status != 0 || stderr != "" {
		t.Fatalf("init exit=%d stdout=%q stderr=%q", status, out, stderr)
	}
	appPut(t, root, "SYSTEM.md", "# Fixture\nworker-only-system\n")
	appPut(t, root, "packages/app/api.txt", "worker-only-interface\n")
	appPut(t, root, "packages/app/internal/value.txt", "old\nworker-only-implementation\n")
	const line = "Quoted 'single' and \"double\" text, café 日本語, and {prompt} {prompt_file}.  \nSecond line.\n"
	padding = strings.Repeat(line, codexFixturePromptSize/len(line)+1) + "End of padding.\n\n"
	appPut(t, root, "packages/app/evals/prompt-padding.txt", padding)
	appPut(t, root, "changes/0001-stream.md", `---
module: app
---

## Motivation
Users need a new value.

## Interface

## Added
### new:value
The app MUST return the new value.

## Modified

## Removed

## Decisions
`)
	book, err := assets.Playbook("audit")
	if err != nil {
		t.Fatal(err)
	}
	appPut(t, observations, "audit-playbook", book)
	appPut(t, observations, "codex", fakeCodexForInitLifecycle)
	if err := os.Chmod(filepath.Join(observations, "codex"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FIREWEED_CODEX_FIXTURE_LOGS", observations)
	t.Setenv("PATH", observations+string(os.PathListSeparator)+os.Getenv("PATH"))
	cliGit(t, root, "init", "-q", "-b", "main")
	cliGit(t, root, "config", "user.name", "Codex Stdin Fixture")
	cliGit(t, root, "config", "user.email", "codex-stdin@example.invalid")
	cliCommit(t, root, "approve initialized Codex fixture")
	return root, observations, padding
}

// Capture stdin through EOF. Workers can query the public context command, while
// the audit prompt is reconstructed from the restricted inputs before any edit.
const fakeCodexForInitLifecycle = `#!/bin/sh
set -eu
export LC_ALL=C
logs=$FIREWEED_CODEX_FIXTURE_LOGS
change=changes/0001-stream.md
spec=packages/app/SPEC.md
phase=$(sed -n 's/^phase: //p' "$change")
if [ "$#" -ne 2 ] || [ "$1" != exec ] || [ "$2" != - ]; then
  printf 'expected codex exec -\n' >&2
  exit 13
fi
printf '%s\n' "$phase" >> "$logs/phases"
env | wc -c > "$logs/$phase.env-bytes"
cat > "$logs/$phase.stdin"
case "$phase" in
  evals|impl)
    "$FIREWEED_BIN" context stream --full > "$logs/$phase.expected"
    ;;
  audit)
    find . -path './.git' -prune -o -type f -print | sort > "$logs/audit-files"
    {
      printf '# Change (%s)\n' "$change"
      cat "$change"
      printf '\n\n# Projected spec (%s)\n' "$spec"
      cat "$spec"
      printf '\n\n# Playbook\n'
      cat "$logs/audit-playbook"
      printf '\n\n# Evals\n'
      for file in packages/app/evals/APP-001.txt packages/app/evals/prompt-padding.txt; do
        printf '\n## %s\n' "$file"
        cat "$file"
        printf '\n'
      done
    } > "$logs/audit.expected"
    ;;
  *) printf 'unexpected phase: %s\n' "$phase" >&2; exit 14 ;;
esac
case "$phase" in
  evals) printf 'expect the new value\n' > packages/app/evals/APP-001.txt ;;
  audit) printf '\n## Audit\nNo findings\nChecked IDs: APP-001\n' >> "$change" ;;
  impl) printf 'new\n' > packages/app/internal/value.txt ;;
esac
`
