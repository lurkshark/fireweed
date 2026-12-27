package engine

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/lurkshark/fireweed/packages/checks/model"
	"github.com/lurkshark/fireweed/packages/contracts"
	"github.com/lurkshark/fireweed/packages/gitstore"
	"github.com/lurkshark/fireweed/packages/project"
)

func mapValue(parent map[string]any, key string) map[string]any {
	value, _ := parent[key].(map[string]any)
	return value
}

var placeholder = regexp.MustCompile(`\{(?:module_dir|module|report)\}`)

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'"
}

func hookArgs(command any, values map[string]string) ([]string, error) {
	replace := func(s string, quote bool) string {
		return placeholder.ReplaceAllStringFunc(s, func(token string) string {
			value := values[strings.Trim(token, "{}")]
			if quote {
				return shellQuote(value)
			}
			return value
		})
	}
	switch v := command.(type) {
	case string:
		if strings.TrimSpace(v) == "" {
			return nil, fmt.Errorf("empty hook command")
		}
		return []string{"sh", "-c", replace(v, true)}, nil
	case []any:
		args := make([]string, 0, len(v))
		for _, arg := range v {
			s, ok := arg.(string)
			if !ok {
				return nil, fmt.Errorf("hook argv contains non-string")
			}
			args = append(args, replace(s, false))
		}
		if len(args) == 0 || args[0] == "" {
			return nil, fmt.Errorf("empty hook argv")
		}
		return args, nil
	case []string:
		args := make([]string, len(v))
		for i, s := range v {
			args[i] = replace(s, false)
		}
		if len(args) == 0 || args[0] == "" {
			return nil, fmt.Errorf("empty hook argv")
		}
		return args, nil
	default:
		return nil, fmt.Errorf("invalid hook command %T", command)
	}
}

func runHook(ctx context.Context, snapshot project.Snapshot, command any, values map[string]string, bin string, timeout time.Duration) (result gitstore.Result, err error) {
	args, err := hookArgs(command, values)
	if err != nil {
		return gitstore.Result{}, err
	}
	policy, err := project.ResolveBuildPolicy(snapshot.Config)
	if err != nil {
		return gitstore.Result{}, err
	}
	request := gitstore.Request{
		Args: args, Dir: snapshot.Root, Timeout: timeout,
		Env: map[string]string{"FIREWEED_BIN": bin},
	}
	for name, value := range policy.Env {
		if value == nil {
			request.UnsetEnv = append(request.UnsetEnv, name)
		} else {
			request.Env[name] = *value
		}
	}
	if policy.Cache != nil {
		cacheEnv, release, acquireErr := project.AcquireBuildCache(snapshot.Root, *policy.Cache)
		if acquireErr != nil {
			return gitstore.Result{}, acquireErr
		}
		defer func() {
			if releaseErr := release(); releaseErr != nil {
				err = errors.Join(err, releaseErr)
			}
		}()
		maps.Copy(request.Env, cacheEnv)
	}
	result, err = gitstore.Run(ctx, request)
	if err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			return result, fmt.Errorf("run hook: %w", err)
		}
	}
	return result, nil
}

func moduleSpecs(module project.Module) ([]contracts.Item, error) {
	section, ok := contracts.Section(module.Document.Body, "Specs")
	if !ok {
		return nil, nil
	}
	return contracts.ParseItems(section)
}

func Evaluate(ctx context.Context, request model.HookRequest) (model.Report, error) {
	var module *project.Module
	for i := range request.Snapshot.Modules {
		if request.Snapshot.Modules[i].Name == request.Module {
			module = &request.Snapshot.Modules[i]
			break
		}
	}
	if module == nil {
		return model.Report{}, contracts.CodedError{Code: "U02", Subject: request.Module, Cause: fmt.Errorf("unknown module %q", request.Module)}
	}
	command := mapValue(request.Snapshot.Config, "hooks")["eval"]
	if override, ok := mapValue(module.Document.Frontmatter, "hooks")["eval"]; ok {
		command = override
	}
	if command == nil {
		return model.Report{}, contracts.CodedError{Code: "C11", Subject: module.Name, Cause: fmt.Errorf("missing eval hook for %s", module.Name)}
	}
	specs, err := moduleSpecs(*module)
	if err != nil {
		return model.Report{}, err
	}
	temp, err := os.MkdirTemp("", "fireweed-junit-")
	if err != nil {
		return model.Report{}, contracts.CodedError{Code: "C11", Subject: module.Name, Cause: err}
	}
	defer os.RemoveAll(temp)
	reportPath := filepath.Join(temp, "report.xml")
	values := map[string]string{"module": module.Name, "module_dir": module.Dir, "report": reportPath}
	process, err := runHook(ctx, request.Snapshot, command, values, request.Bin, request.Timeout)
	report := model.Report{HookExit: process.ExitCode, Stdout: process.Stdout, Stderr: process.Stderr}
	if err != nil {
		return report, contracts.CodedError{Code: "C11", Subject: module.Name, Cause: err}
	}
	data, err := os.ReadFile(reportPath)
	if err != nil {
		return report, contracts.CodedError{Code: "C11", Subject: module.Name, Cause: fmt.Errorf("read JUnit report: %w", err)}
	}
	parsed, err := ParseJUnit(data, specs)
	if err != nil {
		return report, err
	}
	report.Cases, report.Seconds = parsed.Cases, parsed.Seconds
	failed := false
	for _, c := range report.Cases {
		if c.Result == "fail" {
			failed = true
			break
		}
	}
	if (process.ExitCode != 0) != failed {
		return report, contracts.CodedError{
			Code:    "C11",
			Subject: module.Name,
			Cause:   fmt.Errorf("eval hook exit %d disagrees with JUnit failures", process.ExitCode),
		}
	}
	return report, nil
}
