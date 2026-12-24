package evals_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/lurkshark/fireweed/packages/contracts"
	"github.com/lurkshark/fireweed/packages/project"
)

func requireAgentProfile(t *testing.T, config map[string]any, role, alias string, want project.AgentProfile) {
	t.Helper()
	got, err := project.ResolveAgentProfile(config, role, alias)
	if err != nil {
		t.Fatalf("ResolveAgentProfile(%q, %q): %v", role, alias, err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ResolveAgentProfile(%q, %q) = %#v; want %#v", role, alias, got, want)
	}
}

func Test_PRJ_091_AgentProfileSelectsStdinByAlias(t *testing.T) {
	const command = "codex exec -"
	agent := map[string]any{
		"default":  "streaming",
		"commands": map[string]any{"plain": command, "streaming": command},
		"stdin":    []any{"streaming"},
	}
	config := map[string]any{"agent": agent}
	streaming := project.AgentProfile{Alias: "streaming", Command: command, Transport: project.PromptStdin}
	requireAgentProfile(t, config, "worker", "", streaming)
	// Drills pass their explicit alias as a worker selection.
	requireAgentProfile(t, config, "worker", "plain", project.AgentProfile{
		Alias: "plain", Command: command, Transport: project.PromptNone,
	})

	inherited := streaming
	inherited.UsesWorkerDefault = true
	requireAgentProfile(t, config, "audit", "", inherited)

	agent["default"] = "missing-worker"
	config["audit"] = map[string]any{"agent": "streaming"}
	requireAgentProfile(t, config, "audit", "unlisted-override", streaming)
}

func Test_PRJ_091_AgentProfileClassifiesCommandAndWrapperPlaceholders(t *testing.T) {
	for _, tc := range []struct {
		name          string
		command, wrap any
		transport     project.PromptTransport
	}{
		{"inline_shell", "worker --message={prompt}", nil, project.PromptInline},
		{"redirected_file_shell", "codex exec - < {prompt_file}", nil, project.PromptFile},
		{"inline_wrapper_only", []any{"worker"}, []any{"wrap", "--message={prompt}"}, project.PromptInline},
		{"file_wrapper_only", "worker", []string{"wrap", "{prompt_file}"}, project.PromptFile},
		{"both_across_argv_and_wrapper", []string{"worker", "{prompt}"}, []any{"wrap", "{prompt_file}"}, project.PromptBoth},
		{"no_prompt_placeholders", []any{"codex", "exec", "-"}, []any{"wrap", "{git_common_dir}"}, project.PromptNone},
	} {
		t.Run(tc.name, func(t *testing.T) {
			agent := map[string]any{
				"default":  "standard",
				"commands": map[string]any{"standard": tc.command},
			}
			if tc.wrap != nil {
				agent["wrap"] = tc.wrap
			}
			requireAgentProfile(t, map[string]any{"agent": agent}, "worker", "", project.AgentProfile{
				Alias: "standard", Command: tc.command, Transport: tc.transport,
			})
		})
	}
}

func Test_PRJ_091_AgentProfilePreservesAgentSelectionErrors(t *testing.T) {
	const unknown = "unlisted-agent"
	commands := map[string]any{"standard": workerShellTemplate, "broken": []any{"", "{prompt}"}}
	for _, tc := range []struct {
		name, role, alias, code, setting string
		agent                            map[string]any
		audit                            any
	}{
		{"unknown_alias", "worker", unknown, "U02", unknown, map[string]any{"commands": commands}, nil},
		{"malformed_mapping", "worker", "standard", "C01", "agent.commands", map[string]any{"commands": []any{workerShellTemplate}}, nil},
		{"invalid_selected_command", "worker", "broken", "C01", "broken", map[string]any{"commands": commands}, nil},
		{"invalid_default", "worker", "", "C01", "agent.default", map[string]any{"commands": commands, "default": unknown}, nil},
		{"invalid_audit_reference", "audit", "", "C01", "audit.agent", map[string]any{"commands": commands, "default": "standard"}, map[string]any{"agent": unknown}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			config := map[string]any{"agent": tc.agent}
			if tc.audit != nil {
				config["audit"] = tc.audit
			}
			_, err := project.ResolveAgentProfile(config, tc.role, tc.alias)
			code, subject, ok := contracts.ErrorCode(err)
			if !ok || code != tc.code {
				t.Fatalf("ResolveAgentProfile error = %v; want %s", err, tc.code)
			}
			if tc.code == "U02" {
				if subject != tc.alias || !strings.Contains(err.Error(), tc.alias) {
					t.Errorf("unknown alias error = %q (subject %q); want alias %q in both", err, subject, tc.alias)
				}
			} else if !strings.Contains(err.Error(), tc.setting) && !strings.Contains(subject, tc.setting) {
				t.Errorf("ResolveAgentProfile error = %q (subject %q); want it to identify %q", err, subject, tc.setting)
			}
		})
	}
}

func Test_PRJ_092_AgentProfileRejectsInvalidStdinLists(t *testing.T) {
	for _, tc := range []struct {
		name  string
		stdin any
	}{
		{"null", nil},
		{"scalar", "streaming"},
		{"mapping", map[string]any{"streaming": true}},
		{"nonstring_member", []any{"streaming", 42}},
		{"unregistered_member", []any{"streaming", "missing-agent"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			config := map[string]any{"agent": map[string]any{
				"default":  "standard",
				"commands": map[string]any{"standard": "worker", "streaming": "worker"},
				"stdin":    tc.stdin,
			}}
			_, err := project.ResolveAgentProfile(config, "worker", "")
			code, subject, ok := contracts.ErrorCode(err)
			if !ok || code != "C01" {
				t.Fatalf("ResolveAgentProfile with stdin %#v = %v; want C01", tc.stdin, err)
			}
			if !strings.Contains(err.Error(), "agent.stdin") && !strings.Contains(subject, "agent.stdin") {
				t.Errorf("ResolveAgentProfile error = %q (subject %q); want it to identify agent.stdin", err, subject)
			}
		})
	}
}

func Test_PRJ_092_AgentProfileRejectsStdinPlaceholderConflicts(t *testing.T) {
	for _, tc := range []struct {
		name, placeholder string
		command, wrap     any
	}{
		{"prompt_in_shell", "{prompt}", "worker --message={prompt}", nil},
		{"file_in_argv", "{prompt_file}", []any{"worker", "--file={prompt_file}"}, nil},
		{"prompt_in_wrapper", "{prompt}", "worker", []any{"wrap", "--message={prompt}"}},
		{"file_in_wrapper", "{prompt_file}", []any{"worker"}, []any{"wrap", "--file={prompt_file}"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			agent := map[string]any{
				"default":  "plain",
				"commands": map[string]any{"plain": "worker", "streaming": tc.command},
				"stdin":    []any{"streaming"},
			}
			if tc.wrap != nil {
				agent["wrap"] = tc.wrap
			}
			config := map[string]any{"agent": agent}
			_, err := project.ResolveAgentProfile(config, "worker", "streaming")
			code, subject, ok := contracts.ErrorCode(err)
			if !ok || code != "C01" {
				t.Errorf("ResolveAgentProfile for stdin alias with %s = %v; want C01", tc.placeholder, err)
			} else {
				diagnostic := strings.ToLower(subject + " " + err.Error())
				if !strings.Contains(diagnostic, "stdin") ||
					(!strings.Contains(diagnostic, tc.placeholder) && !strings.Contains(diagnostic, "placeholder")) {
					t.Errorf("ResolveAgentProfile error = %q (subject %q); want the stdin conflict with %s", err, subject, tc.placeholder)
				}
			}

			if _, err := project.ResolveAgentProfile(config, "worker", "plain"); err != nil {
				t.Errorf("ResolveAgentProfile rejected the alias outside agent.stdin: %v", err)
			}
		})
	}
}
