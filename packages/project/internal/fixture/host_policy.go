package fixture

import (
	"errors"
	"maps"
	"slices"
	"strings"

	"github.com/lurkshark/fireweed/packages/project/internal/source"
	"github.com/lurkshark/fireweed/packages/project/model"
)

const hostedAuditSetting = "agent.host.audit"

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
	for _, field := range slices.Sorted(maps.Keys(host)) {
		if field != "worker" && field != "audit" {
			return model.HostPolicy{}, hostSettingError("agent.host."+field, "is an unknown setting")
		}
	}
	workerFields, _ := host["worker"].(map[string]any)
	worker, err := parseHostRole(workerFields, "agent.host.worker")
	if err != nil {
		return model.HostPolicy{}, err
	}
	worker.Alias, err = hostRoleAlias(agent, agent["default"], "agent.default")
	if err != nil {
		return model.HostPolicy{}, err
	}

	var auditor model.HostRole
	delivery := model.AuditCommand
	rawAuditRole, hostedAudit := host["audit"]
	if hostedAudit {
		auditFields, _ := rawAuditRole.(map[string]any)
		auditor, err = parseHostRole(auditFields, hostedAuditSetting)
		if err != nil {
			return model.HostPolicy{}, err
		}
		delivery, err = hostedAuditDelivery(auditFields)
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
			return model.HostPolicy{}, hostSettingError(hostedAuditSetting, "requires enabled audit")
		}
		return policy, nil
	}

	auditor.Alias, err = hostRoleAlias(agent, audit["agent"], "audit.agent")
	if err != nil {
		return model.HostPolicy{}, err
	}
	if hostedAudit && auditor.Alias == worker.Alias {
		return model.HostPolicy{}, hostSettingError("audit.agent", "must differ from agent.default for hosted audit")
	}
	policy.Auditor = auditor
	policy.AuditDelivery = delivery
	return policy, nil
}

func hostedAuditDelivery(fields map[string]any) (model.AuditDelivery, error) {
	raw, present := fields["mode"]
	if !present {
		return model.AuditToolFree, nil
	}
	switch raw {
	case "strict":
		return model.AuditToolFree, nil
	case "trusted":
		return model.AuditTrusted, nil
	default:
		return "", hostSettingError(hostedAuditSetting+".mode", "must be strict or trusted")
	}
}

func checkHostedAuditMode(config map[string]any) error {
	agent, _ := config["agent"].(map[string]any)
	host, _ := agent["host"].(map[string]any)
	audit, _ := host["audit"].(map[string]any)
	if _, err := hostedAuditDelivery(audit); err != nil {
		return source.Failure("C01", configPath, err)
	}
	return nil
}

func parseHostRole(fields map[string]any, setting string) (model.HostRole, error) {
	var role model.HostRole
	if fields == nil {
		return role, hostSettingError(setting, "must be a mapping")
	}
	for _, field := range slices.Sorted(maps.Keys(fields)) {
		switch field {
		case "model", "effort":
			continue
		case "mode":
			if setting == hostedAuditSetting {
				continue
			}
		}
		return role, hostSettingError(setting+"."+field, "is an unknown setting")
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
