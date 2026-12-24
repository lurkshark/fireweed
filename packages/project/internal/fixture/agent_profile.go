package fixture

import (
	"fmt"
	"slices"
	"strings"

	"github.com/lurkshark/fireweed/packages/project/internal/source"
	"github.com/lurkshark/fireweed/packages/project/model"
)

func ResolveAgentProfile(config map[string]any, role, alias string) (model.AgentProfile, error) {
	agent, _ := config["agent"].(map[string]any)
	profile, err := selectAgentCommand(config, agent, role, alias)
	if err != nil {
		return model.AgentProfile{}, err
	}
	stdin, err := agentStdinAliases(agent)
	if err != nil {
		return model.AgentProfile{}, err
	}

	wrap := agent["wrap"]
	inline := hasPlaceholder(profile.Command, "{prompt}") || hasPlaceholder(wrap, "{prompt}")
	file := hasPlaceholder(profile.Command, "{prompt_file}") || hasPlaceholder(wrap, "{prompt_file}")
	switch {
	case slices.Contains(stdin, profile.Alias):
		if inline || file {
			return model.AgentProfile{}, source.Failure("C01", "agent.stdin",
				fmt.Errorf("agent.stdin alias %q conflicts with a prompt placeholder in its command or agent.wrap", profile.Alias))
		}
		profile.Transport = model.PromptStdin
	case inline && file:
		profile.Transport = model.PromptBoth
	case inline:
		profile.Transport = model.PromptInline
	case file:
		profile.Transport = model.PromptFile
	default:
		profile.Transport = model.PromptNone
	}
	return profile, nil
}

func agentStdinAliases(agent map[string]any) ([]string, error) {
	const setting = "agent.stdin"
	raw, present := agent["stdin"]
	if !present {
		return nil, nil
	}
	aliases, ok := raw.([]string)
	if !ok {
		var err error
		aliases, err = stringList(setting, raw)
		if err != nil {
			return nil, source.Failure("C01", setting, err)
		}
	}
	commands, _ := agent["commands"].(map[string]any)
	for _, alias := range aliases {
		if _, registered := commands[alias]; !registered {
			return nil, source.Failure("C01", setting, fmt.Errorf("%s names unlisted agent command %q", setting, alias))
		}
	}
	return aliases, nil
}

func hasPlaceholder(value any, placeholder string) bool {
	switch value := value.(type) {
	case string:
		return strings.Contains(value, placeholder)
	case []string:
		return slices.ContainsFunc(value, func(arg string) bool {
			return strings.Contains(arg, placeholder)
		})
	case []any:
		return slices.ContainsFunc(value, func(arg any) bool {
			s, ok := arg.(string)
			return ok && strings.Contains(s, placeholder)
		})
	default:
		return false
	}
}
