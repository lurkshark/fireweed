package fixture

import "github.com/lurkshark/fireweed/packages/project/model"

// ResolveAgentProfile is the eval-phase stub for agent profile resolution.
func ResolveAgentProfile(config map[string]any, role, alias string) (model.AgentProfile, error) {
	command, inherited, err := ResolveAgentCommand(config, role, alias)
	return model.AgentProfile{Command: command, UsesWorkerDefault: inherited}, err
}
