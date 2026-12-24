package evals_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/lurkshark/fireweed/packages/gitstore"
	"github.com/lurkshark/fireweed/packages/project"
	"github.com/lurkshark/fireweed/packages/runner"
	"github.com/lurkshark/fireweed/packages/workflow"
)

const streamPromptMarker = "RUN_PROMPT_BYTE_SENTINEL"

func largeAgentPrompt() string {
	const size = 2 * 1024 * 1024
	const block = "Quotes ' \" and Ω 界\n\n{prompt} {prompt_file} {git_common_dir}\n"
	prefix := streamPromptMarker + "\n"
	repeats, padding := (size-len(prefix)-2)/len(block), (size-len(prefix)-2)%len(block)
	return prefix + strings.Repeat(block, repeats) + strings.Repeat("x", padding) + "\n\n"
}

func assertPromptMetadata(t *testing.T, result runner.AgentResult, transport project.PromptTransport, prompt string) {
	t.Helper()
	if result.Transport != transport || result.PromptBytes != len(prompt) {
		t.Errorf("result transport=%q and bytes=%d, want %q and %d", result.Transport, result.PromptBytes, transport, len(prompt))
	}
}

func assertPromptTempDirEmpty(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		// macOS tooling may populate its own cache in TMPDIR.
		if !strings.Contains(entry.Name(), "xcrun_db") {
			t.Errorf("unexpected temporary entry %q after agent invocation", entry.Name())
		}
	}
}

func Test_RUN_079_InvokeAgentStreamsExactPromptThroughWrapper(t *testing.T) {
	for _, role := range []string{"worker", "audit"} {
		t.Run(role, func(t *testing.T) {
			snap := agentFixture(t)
			repo, err := gitstore.Inspect(snap.Root)
			if err != nil {
				t.Fatal(err)
			}
			tempDir := promptFileTempDir(t)
			prompt := largeAgentPrompt()
			prompt = prompt[:len(prompt)-3] + "\x00\n\n"
			expected := filepath.Join(t.TempDir(), "expected")
			if err := os.WriteFile(expected, []byte(prompt), 0600); err != nil {
				t.Fatal(err)
			}
			wrap := agentScript(t, snap.Root, "stream-wrap.sh", `[ "$1" = `+shellQuote(repo.CommonDir)+` ] || exit 11
shift
if env | grep -Fq `+shellQuote(streamPromptMarker)+`; then exit 12; fi
printf 'wrapped:'
exec "$@"`)
			reader := agentScript(t, snap.Root, "stream-reader.sh", `[ "$#" -eq 1 ] || exit 13
[ "$1" = `+shellQuote(expected)+` ] || exit 14
if env | grep -Fq `+shellQuote(streamPromptMarker)+`; then exit 15; fi
shopt -s dotglob nullglob
for path in "$TMPDIR"/*; do
  case "$path" in *xcrun_db*) ;; *) printf 'unexpected temporary file during stdin invocation' >&2; exit 16 ;; esac
done
cmp -s "$1" - || { printf 'stdin differs from expected bytes' >&2; exit 17; }
printf '%s' 'matched stdin through EOF'`)
			switch role {
			case "worker":
				configureFixtureAgents(snap, []any{reader, expected}, nil, wrap, "{git_common_dir}")
				snap.Config["agent"].(map[string]any)["stdin"] = []any{"fixture-worker"}
			case "audit":
				configureFixtureAgents(snap, []any{"/bin/false", "{prompt}"},
					shellQuote(reader)+" "+shellQuote(expected), wrap, "{git_common_dir}")
				snap.Config["agent"].(map[string]any)["stdin"] = []any{"fixture-auditor"}
			}
			req := request(snap, role, prompt)
			req.Timeout = 5 * time.Second
			result, err := runner.InvokeAgent(context.Background(), req)
			if err != nil || result.ExitCode != 0 || result.Stdout != "wrapped:matched stdin through EOF" || result.Stderr != "" {
				t.Errorf("wrapped reader exit=%d stdout=%q stderr=%q error=%v", result.ExitCode, result.Stdout, result.Stderr, err)
			}
			assertPromptMetadata(t, result, project.PromptStdin, prompt)
			assertPromptTempDirEmpty(t, tempDir)
		})
	}
}

func Test_RUN_079_DrillStreamsToExplicitAlias(t *testing.T) {
	f := newDrillFixture(t)
	tempDir := promptFileTempDir(t)
	marker := streamPromptMarker + " 'quoted' Ω\n\n{prompt} {prompt_file} {git_common_dir}\n"
	const specPath = "packages/alpha/SPEC.md"
	nextWrite(t, f.root, specPath, nextRead(t, f.root, specPath)+"\n"+marker)
	reader := agentScript(t, f.observations, "drill-stream-reader", `[ "$#" -eq 2 ] && [ "$2" = "--model=stream-model" ] || exit 13
if env | grep -Fq `+shellQuote(streamPromptMarker)+`; then exit 14; fi
printf '%s' "$PWD" > "$1/agent.cwd" || exit 15
cat > "$1/streamed-prompt" || exit 15
[ -s "$1/streamed-prompt" ] || { printf 'missing drill stdin' >&2; exit 16; }
mkdir -p packages/alpha/internal || exit 17
printf new > packages/alpha/internal/value.go || exit 17
printf 'explicit stdin reader'`)
	config := nextRead(t, f.root, "fireweed.yaml")
	config = strings.Replace(config, "  wrap:", "    streamed: ["+strconv.Quote(reader)+", "+strconv.Quote(f.observations)+", --model=stream-model]\n  stdin: [streamed]\n  wrap:", 1)
	nextWrite(t, f.root, "fireweed.yaml", config)
	nextCommit(t, f.root, "configure explicit stdin drill alias")

	req := f.request(5 * time.Second)
	req.AgentAlias = "streamed"
	result, err := runner.Drill(context.Background(), req)
	drillCleaned(t, f)
	assertPromptTempDirEmpty(t, tempDir)
	if err != nil || result.Result != "pass" || len(result.Steps) != 1 {
		t.Fatalf("explicit stdin drill result=%q steps=%#v error=%v", result.Result, result.Steps, err)
	}
	step := result.Steps[0]
	if step.Stdout != "explicit stdin reader" || result.Agent != filepath.Base(reader) || result.Model != "stream-model" {
		t.Errorf("explicit drill command reported agent=%q model=%q stdout=%q", result.Agent, result.Model, step.Stdout)
	}
	if got := drillObserved(t, f, "wrapper.bin"); got != req.Bin+"\n" {
		t.Errorf("wrapper observation = %q, want %q", got, req.Bin+"\n")
	}
	prompt := drillObserved(t, f, "streamed-prompt")
	for _, want := range []string{marker, "packages/alpha/api.go", "packages/alpha/evals/alpha_test.go", "DRILL_NOTES.md"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("streamed drill prompt lacks %q", want)
		}
	}
	assertPromptMetadata(t, step, project.PromptStdin, prompt)
}

func Test_RUN_080_StdinStopsWithPromptBytesStillPending(t *testing.T) {
	snap := agentFixture(t)
	tempDir := promptFileTempDir(t)
	prompt := largeAgentPrompt()
	reader := agentScript(t, snap.Root, "partial-reader.sh", `IFS= read -r prefix || { printf 'missing stdin prefix' >&2; exit 10; }
[ "$prefix" = `+shellQuote(streamPromptMarker)+` ] || exit 11
printf 'prefix verified'
printf 'reader warning' >&2
case "$1" in
  early-close) exec 0<&-; exit 0 ;;
  nonzero) exec 0<&-; exit 9 ;;
  *) printf ready > "$2"; exec sleep 8 ;;
esac`)

	for _, tc := range []struct {
		name  string
		exit  int
		cause error
	}{
		{"early-close", 0, nil},
		{"nonzero", 9, nil},
		{"cancel", -1, context.Canceled},
		{"timeout", -1, context.DeadlineExceeded},
	} {
		t.Run(tc.name, func(t *testing.T) {
			snap := project.Snapshot{Root: snap.Root, Config: map[string]any{}}
			ready := filepath.Join(snap.Root, tc.name+"-ready")
			configureFixtureAgents(snap, []any{reader, tc.name, ready}, nil)
			snap.Config["agent"].(map[string]any)["stdin"] = []any{"fixture-worker"}
			req := request(snap, "worker", prompt)
			req.Timeout = 4 * time.Second
			if tc.name == "timeout" {
				req.Timeout = time.Second
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			type outcome struct {
				result runner.AgentResult
				err    error
			}
			done := make(chan outcome, 1)
			go func() {
				result, err := runner.InvokeAgent(ctx, req)
				done <- outcome{result, err}
			}()
			if tc.name == "cancel" {
				// Wait until the reader has consumed the prefix and left the
				// rest of the prompt unread before sending cancellation.
				ticker := time.NewTicker(10 * time.Millisecond)
				defer ticker.Stop()
				deadline := time.NewTimer(3 * time.Second)
				defer deadline.Stop()
				for {
					if _, err := os.Stat(ready); err == nil {
						cancel()
						break
					}
					select {
					case got := <-done:
						t.Fatalf("reader returned before cancellation: exit=%d error=%v stderr=%q", got.result.ExitCode, got.err, got.result.Stderr)
					case <-deadline.C:
						t.Fatal("reader never confirmed the prompt prefix")
					case <-ticker.C:
					}
				}
			}
			select {
			case got := <-done:
				if got.result.ExitCode != tc.exit || got.result.Stdout != "prefix verified" || got.result.Stderr != "reader warning" {
					t.Errorf("reader exit=%d stdout=%q stderr=%q, want exit=%d and both captured streams", got.result.ExitCode, got.result.Stdout, got.result.Stderr, tc.exit)
				}
				if tc.name == "nonzero" {
					var exitErr *exec.ExitError
					if !errors.As(got.err, &exitErr) || exitErr.ExitCode() != tc.exit {
						t.Errorf("error did not preserve reader exit %d", tc.exit)
					}
				} else if !errors.Is(got.err, tc.cause) {
					t.Errorf("error = %v, want cause %v", got.err, tc.cause)
				}
				if got.err != nil && strings.Contains(got.err.Error(), streamPromptMarker) {
					t.Error("error exposed prompt text")
				}
				assertPromptMetadata(t, got.result, project.PromptStdin, prompt)
				assertPromptTempDirEmpty(t, tempDir)
			case <-time.After(3 * time.Second):
				t.Fatal("invocation stalled while prompt bytes remained unread")
			}
		})
	}
}

func Test_RUN_081_ResultReportsProfileTransportAndByteCount(t *testing.T) {
	for _, tc := range []struct {
		transport project.PromptTransport
		args      []any
		missing   bool
	}{
		{project.PromptNone, nil, false},
		{project.PromptInline, []any{"{prompt}"}, false},
		{project.PromptFile, []any{"{prompt_file}"}, false},
		{project.PromptBoth, []any{"{prompt}", "{prompt_file}"}, false},
		{project.PromptStdin, nil, true},
	} {
		t.Run(string(tc.transport), func(t *testing.T) {
			snap := agentFixture(t)
			command := "/bin/true"
			if tc.missing {
				command = filepath.Join(snap.Root, "missing-agent")
			}
			configureFixtureAgents(snap, append([]any{command}, tc.args...), nil)
			if tc.transport == project.PromptStdin {
				snap.Config["agent"].(map[string]any)["stdin"] = []any{"fixture-worker"}
			}
			prompt := "Unicode Ω and 界\n"
			req := request(snap, "worker", prompt)
			req.Timeout = 3 * time.Second
			result, err := runner.InvokeAgent(context.Background(), req)
			if (tc.missing && !errors.Is(err, os.ErrNotExist)) || (!tc.missing && err != nil) {
				t.Errorf("InvokeAgent error = %v, missing executable=%t", err, tc.missing)
			}
			assertPromptMetadata(t, result, tc.transport, prompt)
		})
	}
}

const recoveryDirective = `(?i)(?:^|[.!?;:(\n]|\b(?:and|or)\b)\s*`

var (
	promptFileRecovery = regexp.MustCompile(recoveryDirective + `(?:replace\s+\{prompt\}\s+with\s+\{prompt_file\}|` +
		`use\s+\{prompt_file\}\s+(?:instead of|in place of)\s+\{prompt\}|switch\s+from\s+\{prompt\}\s+to\s+\{prompt_file\})`)
	removeInlinePrompt = regexp.MustCompile(recoveryDirective + `(?:remove|drop|omit)\s+(?:the\s+)?\{prompt\}`)
	enableAgentStdin   = regexp.MustCompile(recoveryDirective + `(?:add|list|include|register)\s+[^.!?;\n]+?\s+(?:in|to|under)\s+agent\.stdin\b`)
)

func suggestsPromptRecovery(message string) bool {
	message = strings.ReplaceAll(message, "`", "")
	// A stdin profile conflicts with an inline prompt placeholder under PRJ-092.
	return promptFileRecovery.MatchString(message) ||
		(removeInlinePrompt.MatchString(message) && enableAgentStdin.MatchString(message))
}

func assertArgumentSizeFailure(t *testing.T, err error, phase, prompt string) {
	t.Helper()
	if !errors.Is(err, syscall.E2BIG) {
		t.Error("invocation error did not preserve the OS argument-size failure")
	}
	if err == nil {
		return
	}
	message := err.Error()
	if !strings.Contains(message, phase) || !strings.Contains(message, string(project.PromptInline)) ||
		!strings.Contains(message, strconv.Itoa(len(prompt))) {
		t.Errorf("launch diagnostic did not identify %s, inline transport and %d prompt bytes", phase, len(prompt))
	}
	if !suggestsPromptRecovery(message) {
		t.Error("launch diagnostic did not recommend replacing {prompt} with {prompt_file} or removing {prompt} and listing the alias in agent.stdin")
	}
	if strings.Contains(message, streamPromptMarker) || strings.Contains(message, "fixture-inline-tail") {
		t.Error("launch diagnostic exposed prompt text or the expanded command")
	}
}

func Test_RUN_081_OversizedInlineArgumentReportsSafeRecovery(t *testing.T) {
	snap := agentFixture(t)
	configureFixtureAgents(snap, []any{"/bin/true", "{prompt}", "fixture-inline-tail"}, nil)
	req := request(snap, "worker", largeAgentPrompt())
	req.Phase = "sized-launch-phase"
	req.Timeout = 3 * time.Second
	result, err := runner.InvokeAgent(context.Background(), req)
	assertArgumentSizeFailure(t, err, req.Phase, req.Prompt)
	assertPromptMetadata(t, result, project.PromptInline, req.Prompt)
}

func Test_RUN_015_RUN_081_NextRetainsHeldWorkOnArgumentSizeFailure(t *testing.T) {
	f := newNextFixture(t, true, true, "normal")
	original, err := workflow.Start(f.root, nextChange)
	if err != nil {
		t.Fatal(err)
	}
	const workPath = "packages/alpha/evals/held-work.txt"
	work := largeAgentPrompt()
	nextWrite(t, f.root, workPath, work)
	nextGit(t, f.root, "add", "--", workPath)
	prompt, err := workflow.Context(f.root, nextChange, true)
	if err != nil {
		t.Fatal(err)
	}
	result, err := runner.Next(context.Background(), runner.NextRequest{Root: f.root, Timeout: 5 * time.Second})
	assertArgumentSizeFailure(t, err, original.Phase, prompt)
	if len(result.Steps) != 1 {
		t.Fatalf("Next returned %d invocations, want the single failed launch", len(result.Steps))
	}
	step := result.Steps[0]
	if step.Phase != original.Phase || step.Role != "worker" || step.Agent.UsageLimit {
		t.Errorf("Next returned the wrong step for the failed worker launch: %#v", step)
	}
	assertPromptMetadata(t, step.Agent, project.PromptInline, prompt)
	held := usageHeld(t, f.root, "next", original.Phase, original.Run, original.Head, original.ClaimOID)
	if result.State.Phase != original.Phase || result.State.Run != original.Run || result.State.ClaimOID != original.ClaimOID ||
		!reflect.DeepEqual(result.State.Change.Added, original.Change.Added) || !reflect.DeepEqual(held.Change.Added, original.Change.Added) {
		t.Error("launch failure changed the phase, run, claim or assigned IDs")
	}
	if nextRead(t, f.root, workPath) != work ||
		nextGit(t, f.root, "diff", "--cached", "--name-only", "--", workPath) != workPath ||
		nextGit(t, f.root, "diff", "--name-only", "--", workPath) != "" {
		t.Error("launch failure lost the held work or changed its staged state")
	}
	f.noAgent(t)
}
