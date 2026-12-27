package invoke

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/lurkshark/fireweed/packages/gitstore"
	"github.com/lurkshark/fireweed/packages/project"
	"github.com/lurkshark/fireweed/packages/runner/internal/policy"
	"github.com/lurkshark/fireweed/packages/runner/model"
)

func NewRun() (string, error) {
	var nonce [12]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return "", err
	}
	return fmt.Sprintf("%s-%x", time.Now().UTC().Format("20060102T150405"), nonce), nil
}

func Agent(ctx context.Context, request model.AgentRequest) (model.AgentResult, error) {
	attempt, err := Attempt(ctx, request)
	return attempt.AgentResult, err
}

// AttemptResult includes process status that cannot be inferred from the
// captured result alone, since its zero exit code can also mean no launch.
type AttemptResult struct {
	model.AgentResult
	Alias      string
	Kind       model.OutcomeKind
	ExitStatus *int
}

func Attempt(ctx context.Context, request model.AgentRequest) (AttemptResult, error) {
	profile, err := project.ResolveAgentProfile(request.Snapshot.Config, request.Role, "")
	if err != nil {
		return AttemptResult{
			AgentResult: model.AgentResult{PromptBytes: len(request.Prompt)},
			Kind:        model.OutcomeLaunchFailure,
		}, err
	}
	return attemptWithProfile(ctx, request, profile, request.Role == "worker")
}

// RestrictedAgent invokes a selected profile in an isolated input workspace.
func RestrictedAgent(ctx context.Context, request model.AgentRequest, profile project.AgentProfile) (model.AgentResult, error) {
	attempt, err := attemptWithProfile(ctx, request, profile, false)
	return attempt.AgentResult, err
}

func attemptWithProfile(ctx context.Context, request model.AgentRequest, profile project.AgentProfile, ordinaryWorker bool) (result AttemptResult, err error) {
	result.Alias = profile.Alias
	result.Kind = model.OutcomeLaunchFailure
	result.Transport = profile.Transport
	result.PromptBytes = len(request.Prompt)
	if request.Phase == "" {
		request.Phase = request.Role
	}
	path, err := logPath(request)
	if err != nil {
		return result, err
	}
	config := request.Snapshot.Config
	build, err := project.ResolveBuildPolicy(config)
	if err != nil {
		return result, err
	}
	command := gitstore.Request{Dir: request.Snapshot.Root, Env: map[string]string{"FIREWEED_BIN": request.Bin}}
	var cachePath string
	if ordinaryWorker {
		command.UnsetEnv = buildRemovals(build)
		for name, value := range build.Env {
			if value != nil {
				command.Env[name] = *value
			}
		}
		if build.Cache != nil {
			cacheEnv, release, acquireErr := project.AcquireBuildCache(request.Snapshot.Root, *build.Cache)
			if acquireErr != nil {
				return result, BuildCacheUnavailable{acquireErr}
			}
			defer func() {
				if releaseErr := release(); releaseErr != nil {
					err = policy.WithSecondary(err, releaseErr)
				}
			}()
			cachePath = cacheEnv[build.Cache.Variable]
			command.Env[build.Cache.Variable] = cachePath
		}
	} else {
		command.UnsetEnv = RestrictedBuildRemovals(build)
	}
	defer func() {
		if logErr := appendLog(path, &result.AgentResult); logErr != nil {
			err = errors.Join(err, fmt.Errorf("write agent log: %w", logErr))
		}
	}()

	wrap, err := Strings(Mapping(config["agent"])["wrap"])
	if err != nil {
		return result, fmt.Errorf("agent.wrap: %w", err)
	}
	timeout, err := policy.Timeout(config, request.Timeout)
	if err != nil {
		return result, err
	}
	templates, _ := Strings(profile.Command)
	executable := "sh"
	if shell, ok := profile.Command.(string); ok {
		templates = []string{shell}
	} else {
		executable = templates[0]
	}
	if len(wrap) > 0 {
		executable = wrap[0]
	}

	var common, promptFile string
	if usesGitCommonDir(templates) || usesGitCommonDir(wrap) {
		repo, err := gitstore.Inspect(request.Snapshot.Root)
		if err != nil {
			return result, err
		}
		common = repo.CommonDir
	}
	if profile.Transport == project.PromptFile || profile.Transport == project.PromptBoth {
		file, err := os.CreateTemp("", "fireweed-prompt-*")
		if err != nil {
			return result, err
		}
		defer func() {
			if removeErr := os.Remove(file.Name()); removeErr != nil && !os.IsNotExist(removeErr) {
				err = errors.Join(err, removeErr)
			}
		}()
		_, writeErr := file.WriteString(request.Prompt)
		if err := errors.Join(writeErr, file.Close()); err != nil {
			return result, err
		}
		promptFile, err = filepath.Abs(file.Name())
		if err != nil {
			return result, err
		}
	}
	var inline string
	var input []byte
	switch profile.Transport {
	case project.PromptStdin:
		input = []byte(request.Prompt)
	case project.PromptInline, project.PromptBoth:
		inline = request.Prompt
	}
	tokens := []string{"{prompt}", inline, "{prompt_file}", promptFile, "{git_common_dir}", common}
	args, err := Args(profile.Command, tokens...)
	if err != nil {
		return result, fmt.Errorf("%s command: %w", request.Role, err)
	}
	patterns, err := Strings(config["limit_patterns"])
	if err != nil {
		return result, fmt.Errorf("limit_patterns: %w", err)
	}

	if build.Cache != nil {
		// Retain wrapper argument positions for restricted invocations, with
		// an empty cache path so the wrapper can omit the mount.
		tokens = append(tokens, "{build_cache}", cachePath)
	}
	command.Args = append(expand(wrap, strings.NewReplacer(tokens...)), args...)
	command.Timeout, command.Input = timeout, input
	process, err := gitstore.Run(ctx, command)
	result.Stdout, result.Stderr, result.ExitCode = process.Stdout, process.Stderr, process.ExitCode
	result.recordStatus(process.ExitCode, err, patterns)
	if err != nil {
		if errors.Is(err, syscall.E2BIG) {
			return result, argumentSizeError(request.Phase, result.AgentResult, err)
		}
		if strings.Contains(executable, "{prompt}") {
			switch cause := err.(type) {
			case *os.PathError:
				err = agentProcessError{cause.Op + " " + executable + ": " + cause.Err.Error(), err}
			case *exec.Error:
				err = agentProcessError{cause.Err.Error(), err}
			}
		}
		if cause := context.Cause(ctx); cause != ctx.Err() && errors.Is(err, ctx.Err()) {
			err = agentProcessError{err.Error(), errors.Join(err, cause)}
		}
		return result, fmt.Errorf("%s agent %s: %w", request.Role, CommandName(profile.Command), err)
	}
	return result, nil
}

type BuildCacheUnavailable struct{ cause error }

func (e BuildCacheUnavailable) Error() string {
	return fmt.Sprintf("acquire build cache: %v. Restore a writable cache directory or free up space, then retry", e.cause)
}

func (e BuildCacheUnavailable) Unwrap() error { return e.cause }

func RestrictedBuildRemovals(build project.BuildPolicy) []string {
	unset := buildRemovals(build)
	if build.Cache != nil {
		unset = append(unset, build.Cache.Variable)
	}
	return unset
}

func buildRemovals(build project.BuildPolicy) []string {
	var unset []string
	for name, value := range build.Env {
		if value == nil {
			unset = append(unset, name)
		}
	}
	return unset
}

func (result *AttemptResult) recordStatus(exitCode int, err error, patterns []string) {
	var exit *exec.ExitError
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		result.Kind = model.OutcomeTimeout
	case errors.Is(err, context.Canceled):
		result.Kind = model.OutcomeCanceled
	case errors.As(err, &exit):
		result.Kind = model.OutcomeExitFailure
	case err == nil:
		result.Kind = model.OutcomeSuccess
	}
	// A zero on a context error with no output can also be gitstore's
	// default result when cancellation prevented the command from starting.
	if exitCode > 0 || exitCode == 0 && (err == nil || result.Stdout != "" || result.Stderr != "") {
		result.ExitStatus = &exitCode
	}
	if exitCode > 0 {
		result.UsageLimit = matchesLimit(result.AgentResult, patterns)
		if result.UsageLimit && result.Kind == model.OutcomeExitFailure {
			result.Kind = model.OutcomeUsageLimit
		}
	}
}

func usesGitCommonDir(templates []string) bool {
	for _, template := range templates {
		if strings.Contains(template, "{git_common_dir}") {
			return true
		}
	}
	return false
}

// agentProcessError keeps the original cause available without formatting
// process details that may contain expanded arguments.
type agentProcessError struct {
	message string
	cause   error
}

func (e agentProcessError) Error() string { return e.message }
func (e agentProcessError) Unwrap() error { return e.cause }

func argumentSizeError(phase string, result model.AgentResult, cause error) error {
	guidance := "Reduce the size of other command arguments or environment variables."
	if result.Transport == project.PromptInline || result.Transport == project.PromptBoth {
		guidance = "Replace {prompt} with {prompt_file} and configure the command to read the prompt from that file."
	}
	return agentProcessError{
		message: fmt.Sprintf("%s agent launch failed with %s transport and %d prompt bytes: %s. %s",
			phase, result.Transport, result.PromptBytes, syscall.E2BIG, guidance),
		cause: cause,
	}
}

func matchesLimit(result model.AgentResult, patterns []string) bool {
	var lines []string
	for _, stream := range []string{result.Stdout, result.Stderr} {
		if stream = strings.TrimRight(stream, "\r\n"); stream != "" {
			lines = append(lines, strings.Split(stream, "\n")...)
		}
	}
	tail := strings.ToLower(strings.Join(lines[max(0, len(lines)-20):], "\n"))
	for _, pattern := range patterns {
		if strings.Contains(tail, strings.ToLower(pattern)) {
			return true
		}
	}
	return false
}

func logPath(request model.AgentRequest) (string, error) {
	root, run, phase, attempt := request.LogRoot, request.Run, request.Phase, request.Attempt
	if root == "" {
		root = request.Snapshot.Root
	}
	if run == "" {
		var err error
		run, err = NewRun()
		if err != nil {
			return "", err
		}
	}
	if attempt <= 0 {
		attempt = 1
	}
	for _, part := range []string{run, phase} {
		if filepath.Base(part) != part || part == ".." || part == "." {
			return "", fmt.Errorf("invalid agent log run or phase %q", part)
		}
	}
	return filepath.Abs(filepath.Join(root, ".fireweed", "runs", run, fmt.Sprintf("%s-%d.log", phase, attempt)))
}

func appendLog(path string, result *model.AgentResult) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		return err
	}
	result.LogPath = path
	_, err = file.WriteString(fmt.Sprintf("stdout %d bytes\n%s\nstderr %d bytes\n%s\n", len(result.Stdout), result.Stdout, len(result.Stderr), result.Stderr))
	return errors.Join(err, file.Close())
}
