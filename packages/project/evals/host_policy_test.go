package evals_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lurkshark/fireweed/packages/contracts"
	"github.com/lurkshark/fireweed/packages/project"
)

func requireHostPolicy(t *testing.T, config map[string]any, want project.HostPolicy) {
	t.Helper()
	got, err := project.ResolveHostPolicy(config)
	if err != nil || got != want {
		t.Errorf("ResolveHostPolicy = (%+v, %v); want (%+v, nil)", got, err, want)
	}
}

func Test_PRJ_103_HostPolicyKeepsOrdinaryCommandSelection(t *testing.T) {
	if project.AuditTrusted != "trusted" {
		t.Errorf("AuditTrusted = %q; want trusted", project.AuditTrusted)
	}
	t.Run("no_agent_configuration", func(t *testing.T) {
		policy, err := project.ResolveHostPolicy(nil)
		if err != nil || policy.Enabled {
			t.Errorf("ResolveHostPolicy without agent configuration = (%+v, %v); want disabled", policy, err)
		}
	})
	t.Run("legacy_audit_inherits", func(t *testing.T) {
		config := namedAgentConfig()
		policy, err := project.ResolveHostPolicy(config)
		if err != nil || policy.Enabled {
			t.Errorf("ResolveHostPolicy without agent.host = (%+v, %v); want disabled", policy, err)
		}
		requireAgentCommand(t, config, "audit", "", workerShellTemplate, true)
		requireAgentProfile(t, config, "audit", "", project.AgentProfile{
			Alias: "standard", Command: workerShellTemplate, UsesWorkerDefault: true, Transport: project.PromptInline,
		})
	})

	root := fixture(t)
	// The command auditor is available locally. The writer executable is absent
	// and its command line has model and effort settings for ordinary execution.
	writer := fmt.Sprintf(`%q --model local-model --effort local-effort < {prompt_file}`, filepath.Join(root, "absent-writer"))
	auditor := []any{"/bin/sh", "-c", "exit 0", "{prompt}"}
	for _, tc := range []struct {
		name, host string
		delivery   project.AuditDelivery
	}{
		{"command_audit", "{worker: {}}", project.AuditCommand},
		{"omitted_mode", "{audit: {}, worker: {}}", project.AuditToolFree},
		{"strict_mode", "{worker: {}, audit: {mode: strict}}", project.AuditToolFree},
		{"trusted_mode", "{audit: {mode: trusted}, worker: {}}", project.AuditTrusted},
	} {
		t.Run(tc.name, func(t *testing.T) {
			put(t, root, "fireweed.yaml", fixtureConfig+fmt.Sprintf(`
agent:
  default: writer
  commands:
    critic: [/bin/sh, -c, "exit 0", "{prompt}"]
    writer: %q
  host: %s
audit: {enabled: true, agent: critic}
`, writer, tc.host))
			snapshot, err := project.Load(root)
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			config := snapshot.Config
			requireHostPolicy(t, config, project.HostPolicy{
				Enabled: true, Worker: project.HostRole{Alias: "writer"},
				Auditor: project.HostRole{Alias: "critic"}, AuditDelivery: tc.delivery,
			})
			requireAgentCommand(t, config, "worker", "", writer, false)
			requireAgentCommand(t, config, "audit", "", auditor, false)
			requireAgentProfile(t, config, "worker", "", project.AgentProfile{
				Alias: "writer", Command: writer, Transport: project.PromptFile,
			})
			requireAgentProfile(t, config, "audit", "", project.AgentProfile{
				Alias: "critic", Command: auditor, Transport: project.PromptInline,
			})
		})
	}
}

func hostPolicyConfig() map[string]any {
	config := namedAgentConfig()
	config["agent"].(map[string]any)["host"] = map[string]any{"worker": map[string]any{}}
	config["audit"] = map[string]any{"enabled": true, "agent": "reviewer"}
	return config
}

func Test_PRJ_104_HostPolicyReturnsRequiredSelectionsPerRole(t *testing.T) {
	root := fixture(t)
	put(t, root, "fireweed.yaml", fixtureConfig+`
agent:
  default: standard
  commands: {standard: "worker {prompt}", reviewer: "review {prompt}"}
  host:
    worker: {model: host-model, effort: worker-effort}
    audit: {effort: auditor-effort, model: host-model}
audit: {agent: reviewer}
`)
	snapshot, err := project.Load(root)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	config := snapshot.Config
	host := config["agent"].(map[string]any)["host"].(map[string]any)
	worker := host["worker"].(map[string]any)
	auditor := host["audit"].(map[string]any)
	want := project.HostPolicy{
		Enabled:       true,
		Worker:        project.HostRole{Alias: "standard", Model: "host-model", Effort: "worker-effort"},
		Auditor:       project.HostRole{Alias: "reviewer", Model: "host-model", Effort: "auditor-effort"},
		AuditDelivery: project.AuditToolFree,
	}
	requireHostPolicy(t, config, want)

	auditor["mode"] = "strict"
	requireHostPolicy(t, config, want)
	auditor["mode"] = "trusted"
	want.AuditDelivery = project.AuditTrusted
	requireHostPolicy(t, config, want)

	delete(worker, "effort")
	delete(auditor, "model")
	want.Worker.Effort = ""
	want.Auditor.Model = ""
	requireHostPolicy(t, config, want)
}

const (
	hostPrivateValue       = "synthetic-host-value-9475"
	hostedAuditModeSetting = "agent.host.audit.mode"
)

var invalidHostedAuditModes = []struct {
	name, yaml string
	private    string
}{
	{name: "null", yaml: "null"},
	{name: "empty", yaml: `""`, private: `""`},
	{name: "boolean", yaml: "true"},
	{name: "collection", yaml: "[" + hostPrivateValue + "]", private: hostPrivateValue},
	{name: "command", yaml: "command", private: `"command"`},
	{name: "wrong_case", yaml: "tRuStEd", private: "tRuStEd"},
	{name: "surrounding_spaces", yaml: `" trusted "`, private: `" trusted "`},
	{name: "unknown", yaml: hostPrivateValue, private: hostPrivateValue},
}

func Test_PRJ_104_HostPolicyRejectsInvalidAuditModes(t *testing.T) {
	for _, tc := range invalidHostedAuditModes {
		doc, err := contracts.ParseDocument("---\nmode: " + tc.yaml + "\n---\n")
		if err != nil {
			t.Fatalf("decode %s fixture: %v", tc.name, err)
		}
		config := hostPolicyConfig()
		host := config["agent"].(map[string]any)["host"].(map[string]any)
		host["audit"] = doc.Frontmatter
		_, err = project.ResolveHostPolicy(config)
		code, subject, ok := contracts.ErrorCode(err)
		if !ok || code != "C01" {
			t.Errorf("%s mode: ResolveHostPolicy error = %v; want C01", tc.name, err)
			continue
		}
		diagnostic := subject + " " + err.Error()
		if !strings.Contains(diagnostic, hostedAuditModeSetting) {
			t.Errorf("%s mode: diagnostic %q must name %s", tc.name, diagnostic, hostedAuditModeSetting)
		}
		if tc.private != "" && strings.Contains(diagnostic, tc.private) {
			t.Errorf("%s mode: diagnostic exposed the setting value", tc.name)
		}
	}
}

func requireHostPolicyC01(t *testing.T, config map[string]any, setting string) {
	t.Helper()
	_, err := project.ResolveHostPolicy(config)
	code, subject, ok := contracts.ErrorCode(err)
	if !ok || code != "C01" {
		t.Fatalf("ResolveHostPolicy error = %v; want C01 for %s", err, setting)
	}
	diagnostic := subject + " " + err.Error()
	if !strings.Contains(diagnostic, setting) {
		t.Errorf("diagnostic %q must name %s", diagnostic, setting)
	}
	if strings.Contains(diagnostic, hostPrivateValue) {
		t.Error("diagnostic exposed the setting value")
	}
}

func Test_PRJ_104_HostPolicyRejectsInvalidSettingsAndAliases(t *testing.T) {
	for _, tc := range []struct {
		name, setting string
		host          any
	}{
		{"null_host", "agent.host", nil},
		{"empty_host", "agent.host", map[string]any{}},
		{"audit_only", "agent.host", map[string]any{"audit": map[string]any{}}},
		{"null_worker", "agent.host.worker", map[string]any{"worker": nil}},
		{"null_auditor", "agent.host.audit", map[string]any{"worker": map[string]any{}, "audit": nil}},
		{"unknown_host_field", "agent.host", map[string]any{"worker": map[string]any{}, "unexpected": hostPrivateValue}},
		{"unknown_auditor_field", "agent.host.audit", map[string]any{"worker": map[string]any{}, "audit": map[string]any{"alias": hostPrivateValue}}},
		{"mode_on_worker", "agent.host.worker", map[string]any{"worker": map[string]any{"mode": "strict"}}},
		{"empty_worker_model", "agent.host.worker.model", map[string]any{"worker": map[string]any{"model": ""}}},
		{"nonstring_worker_effort", "agent.host.worker.effort", map[string]any{"worker": map[string]any{"effort": []any{hostPrivateValue}}}},
		{"nonstring_audit_model", "agent.host.audit.model", map[string]any{"worker": map[string]any{}, "audit": map[string]any{"model": []any{hostPrivateValue}}}},
		{"empty_auditor_effort", "agent.host.audit.effort", map[string]any{"worker": map[string]any{}, "audit": map[string]any{"effort": ""}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			config := hostPolicyConfig()
			config["agent"].(map[string]any)["host"] = tc.host
			requireHostPolicyC01(t, config, tc.setting)
		})
	}

	for _, tc := range []struct{ section, field string }{
		{"agent", "default"},
		{"audit", "agent"},
	} {
		config := hostPolicyConfig()
		config[tc.section].(map[string]any)[tc.field] = hostPrivateValue
		requireHostPolicyC01(t, config, tc.section+"."+tc.field)
	}
}

const auditCheckAgent = `
agent:
  default: writer
  commands: {writer: "write {prompt}", critic: "review {prompt}"}
`

func auditCheckFixture(t *testing.T, config string) string {
	t.Helper()
	root := fixture(t)
	put(t, root, "packages/alpha/SPEC.md", alphaSpecHeader+"### ALP-001\nAlpha MUST work.\n")
	put(t, root, "fireweed.yaml", fixtureConfig+auditCheckAgent+config)
	return root
}

func Test_PRJ_106_CheckAcceptsOmittedAndValidAuditModes(t *testing.T) {
	for _, tc := range []struct{ name, config string }{
		{"command_only", ""},
		{"omitted_mode", "  host: {worker: {}, audit: {}}\naudit: {agent: critic}\n"},
		{"strict_mode", "  host: {worker: {}, audit: {mode: strict}}\naudit: {agent: critic}\n"},
		{"trusted_mode", "  host: {worker: {}, audit: {mode: trusted}}\naudit: {agent: critic}\n"},
		{"role_and_alias_resolution_is_separate", "  host: {audit: {mode: trusted}}\naudit: {agent: missing}\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := auditCheckFixture(t, tc.config)
			for _, diagnostic := range project.Check(root) {
				if !diagnostic.Warning {
					t.Errorf("Check reported an error for this audit mode configuration: %+v", diagnostic)
				}
			}
		})
	}
}

func Test_PRJ_106_CheckRejectsInvalidAuditModes(t *testing.T) {
	for _, tc := range invalidHostedAuditModes {
		t.Run(tc.name, func(t *testing.T) {
			root := auditCheckFixture(t, `  host:
    worker: {}
    audit:
      mode: `+tc.yaml+"\naudit: {agent: critic}\n")
			diagnostics := project.Check(root)
			found := false
			for _, diagnostic := range diagnostics {
				if tc.private != "" && strings.Contains(diagnostic.Path+" "+diagnostic.Message, tc.private) {
					t.Error("Check exposed the audit mode value")
				}
				if !diagnostic.Warning && diagnostic.Code == "C01" && diagnostic.Path == "fireweed.yaml" &&
					strings.Contains(diagnostic.Message, hostedAuditModeSetting) {
					found = true
				}
			}
			if !found {
				t.Errorf("Check diagnostics = %+v; want non-warning C01 at fireweed.yaml naming %s", diagnostics, hostedAuditModeSetting)
			}
		})
	}
}

func Test_PRJ_105_HostPolicyRequiresExplicitAuditAliasWhenAuditIsEnabled(t *testing.T) {
	for _, tc := range []struct {
		name   string
		audit  map[string]any
		hosted bool
	}{
		{"command_audit_explicitly_enabled", map[string]any{"enabled": true}, false},
		{"command_audit_enabled_by_default", nil, false},
		{"hosted_audit_explicitly_enabled", map[string]any{"enabled": true}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			config := hostPolicyConfig()
			if tc.audit == nil {
				delete(config, "audit")
			} else {
				config["audit"] = tc.audit
			}
			if tc.hosted {
				config["agent"].(map[string]any)["host"].(map[string]any)["audit"] = map[string]any{}
			}
			requireHostPolicyC01(t, config, "audit.agent")
		})
	}
}

func Test_PRJ_105_HostPolicyKeepsDisabledAuditOff(t *testing.T) {
	config := hostPolicyConfig()
	t.Run("worker_only_without_audit_alias", func(t *testing.T) {
		config["audit"] = map[string]any{"enabled": false}
		requireHostPolicy(t, config, project.HostPolicy{
			Enabled: true, Worker: project.HostRole{Alias: "standard"}, AuditDelivery: project.AuditDisabled,
		})
	})
	t.Run("reject_hosted_audit_even_with_distinct_alias", func(t *testing.T) {
		config["audit"] = map[string]any{"enabled": false, "agent": "reviewer"}
		config["agent"].(map[string]any)["host"].(map[string]any)["audit"] = map[string]any{}
		requireHostPolicyC01(t, config, "audit")
	})
}

func Test_PRJ_105_HostPolicyRequiresDistinctAliasForHostedAudit(t *testing.T) {
	config := hostPolicyConfig()
	agent := config["agent"].(map[string]any)
	agent["default"] = hostPrivateValue
	agent["commands"].(map[string]any)[hostPrivateValue] = workerShellTemplate
	agent["host"].(map[string]any)["audit"] = map[string]any{}
	config["audit"].(map[string]any)["agent"] = hostPrivateValue
	requireHostPolicyC01(t, config, "audit.agent")
}
