package fixture

import (
	"errors"
	"strings"

	"github.com/lurkshark/fireweed/packages/project/internal/source"
	"github.com/lurkshark/fireweed/packages/project/model"
)

func ResolveHostPolicy(config map[string]any) (model.HostPolicy, error) {
	agent, _ := config["agent"].(map[string]any)
	raw, present := agent["host"]
	if !present {
		return model.HostPolicy{AuditDelivery: model.AuditDisabled}, nil
	}
	host, ok := raw.(map[string]any)
	if !ok {
		return model.HostPolicy{}, hostSettingError("agent.host", "must be a mapping")
	}
	for field := range host {
		if field != "worker" && field != "audit" {
			return model.HostPolicy{}, hostSettingError("agent.host", "supports only worker and audit")
		}
	}
	worker, err := parseHostRole(host["worker"], "agent.host.worker")
	if err != nil {
		return model.HostPolicy{}, err
	}
	worker.Alias, err = hostRoleAlias(agent, agent["default"], "agent.default")
	if err != nil {
		return model.HostPolicy{}, err
	}

	var auditor model.HostRole
	rawAuditRole, hostedAudit := host["audit"]
	if hostedAudit {
		auditor, err = parseHostRole(rawAuditRole, "agent.host.audit")
		if err != nil {
			return model.HostPolicy{}, err
		}
	}
	audit, ok := config["audit"].(map[string]any)
	if _, present := config["audit"]; present && !ok {
		return model.HostPolicy{}, hostSettingError("audit", "must be a mapping")
	}
	policy := model.HostPolicy{Enabled: true, Worker: worker, AuditDelivery: model.AuditDisabled}
	if enabled, ok := audit["enabled"].(bool); ok && !enabled {
		if hostedAudit {
			return model.HostPolicy{}, hostSettingError("agent.host.audit", "requires enabled audit")
		}
		return policy, nil
	}

	auditor.Alias, err = hostRoleAlias(agent, audit["agent"], "audit.agent")
	if err != nil {
		return model.HostPolicy{}, err
	}
	policy.Auditor = auditor
	policy.AuditDelivery = model.AuditCommand
	if hostedAudit {
		if auditor.Alias == worker.Alias {
			return model.HostPolicy{}, hostSettingError("audit.agent", "must differ from agent.default for hosted audit")
		}
		policy.AuditDelivery = model.AuditToolFree
	}
	return policy, nil
}

func parseHostRole(raw any, setting string) (model.HostRole, error) {
	var role model.HostRole
	fields, ok := raw.(map[string]any)
	if !ok || fields == nil {
		return role, hostSettingError(setting, "must be a mapping")
	}
	for field := range fields {
		if field != "model" && field != "effort" {
			return role, hostSettingError(setting, "supports only model and effort")
		}
	}
	for _, field := range []struct {
		key   string
		value *string
	}{{"model", &role.Model}, {"effort", &role.Effort}} {
		if raw, present := fields[field.key]; present {
			value, ok := raw.(string)
			if !ok || strings.TrimSpace(value) == "" {
				return model.HostRole{}, hostSettingError(setting+"."+field.key, "must be a nonempty string")
			}
			*field.value = value
		}
	}
	return role, nil
}

func hostRoleAlias(agent map[string]any, reference any, setting string) (string, error) {
	alias, ok := reference.(string)
	if !ok || alias == "" {
		return "", hostSettingError(setting, "must explicitly name an agent command with a nonempty string")
	}
	if _, err := namedAgentCommand(agent, alias, setting); err != nil {
		// The ordinary command diagnostic can contain the configured alias.
		return "", hostSettingError(setting, "must reference a valid entry in agent.commands")
	}
	return alias, nil
}

func hostSettingError(setting, message string) error {
	return source.FileError("C01", setting, errors.New(message))
}
