package evals_test

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func Test_AST_085_InitCodexStdinPreset(t *testing.T) {
	page := mustCommandHelp(t, "init")
	// Accept shell notation and both flow and block YAML argv lists.
	withoutListMarkers := regexp.MustCompile(`(?m)^[ \t]*-[ \t]+`).ReplaceAllString(page, "")
	words := strings.NewReplacer("`", "", `"`, "", "'", "", "[", " ", "]", " ", ",", " ").Replace(withoutListMarkers)
	requirePattern(t, strings.Join(strings.Fields(words), " "), `\bcodex exec -(?:\s|[.)]|$)`, "generated Codex preset command with a final dash")
	requireInitHelpGuidance(t, page, "the generated Codex preset reads the prompt from stdin",
		`\bcodex\b`, `\bstdin\b`, `\b(?:init|preset|generat\w*)\b|--agent\b`)
}

func Test_AST_085_InitCodexStdinMigration(t *testing.T) {
	page := mustCommandHelp(t, "init")
	requireInitHelpGuidance(t, page, "replace the inline prompt argument with a dash",
		`\b(?:replac\w*|chang\w*|swap\w*|substitut\w*)\b`, `\{prompt\}`, `\bdash\b|\s-(?:\s|[.,)]|$)`)
	requireInitHelpGuidance(t, page, "explicit opt-in to stdin for existing aliases",
		`\b(?:add|list|include|register|put|opt[ -]in|manual\w*|explicit\w*)\b`, `\balias(?:es)?\b`, `\bagent\.stdin\b`)
	requirePattern(t, page,
		"(?m)\\bfireweed[ \\t]+doctor[ \\t]*(?:`|[.!]|$|[ \\t](?:--json\\b|(?:to|with|without|after)\\s))",
		"agent-enabled fireweed doctor check")

	for _, example := range helpAgentExamples(page) {
		for _, alias := range example.Stdin {
			if isCodexStdinCommand(example.Commands[alias]) {
				return
			}
		}
	}
	t.Error("migration example must map the alias listed in agent.stdin to a Codex command with a final dash and no prompt placeholders")
}

func Test_AST_085_InitAgentSelectionAndCompatibility(t *testing.T) {
	page := mustCommandHelp(t, "init")
	requireInitHelpGuidance(t, page, "agent.default selects the worker",
		`\bagent\.default\b`, `\bworkers?\b`, `\b(?:select\w*|choos\w*|use\w*|set\w*|nam\w*|points? to|defaults?)\b`)
	requireInitHelpGuidance(t, page, "audit.agent selects the auditor",
		`\baudit\.agent\b`, `\baudit(?:or)?\w*\b`, `\b(?:select\w*|choos\w*|use\w*|set\w*|nam\w*|points? to)\b`)
	requireInitHelpGuidance(t, page, "selectors refer to aliases in agent.commands",
		`\bagent\.commands\b`, `\balias(?:es)?\b`, `\bagent\.default\b|\baudit\.agent\b`)
	requireInitHelpGuidance(t, page, "auditor inherits the worker default when its selector is omitted",
		`\baudit(?:\.agent|or)?\b`, `\b(?:omit\w*|unset|absent|missing|not set|without)\b`,
		`\b(?:inherit\w*|falls? back|use\w*)\b`, `\b(?:worker\s+(?:default|command)|agent\.default)\b`)
	const wrapper = `\b(?:agent\.wrap|wrappers?)\b`
	requireInitHelpGuidance(t, page, "wrapper forwards stdin to the agent",
		wrapper, `\b(?:forward\w*|pass\w*|preserv\w*|inherit\w*)\b`, `\bstdin\b`)
	requireInitHelpGuidance(t, page, "stdin wrappers cannot contain prompt placeholders",
		wrapper, `\bstdin\b`, `\b(?:cannot|never|must not|must be free of|without|forbidden|reject\w*|avoid|no|remove|disallow\w*)\b`,
		`\bprompt placeholders?\b|\{prompt\}.*\{prompt_file\}|\{prompt_file\}.*\{prompt\}`)
	const support = `\b(?:still|continue\w*|remain\w*|support\w*|work\w*|retain\w*|valid|unchanged)\b`
	for _, form := range []string{"shell", "argv", "{prompt_file}"} {
		requireInitHelpGuidance(t, page, "continued support for "+form+" templates", support, regexp.QuoteMeta(form))
	}
}

func requireInitHelpGuidance(t *testing.T, page, description string, terms ...string) {
	t.Helper()
	patterns := make([]*regexp.Regexp, len(terms))
	for i, term := range terms {
		patterns[i] = regexp.MustCompile(`(?i)` + term)
	}
	for _, passage := range regexp.MustCompile(`\r?\n[ \t]*\r?\n`).Split(page, -1) {
		passage = strings.Join(strings.Fields(strings.ReplaceAll(passage, "`", "")), " ")
		if !slices.ContainsFunc(patterns, func(pattern *regexp.Regexp) bool { return !pattern.MatchString(passage) }) {
			return
		}
	}
	t.Errorf("init help must explain %s", description)
}

type helpAgentExample struct {
	Default  string         `yaml:"default"`
	Commands map[string]any `yaml:"commands"`
	Stdin    []string       `yaml:"stdin"`
}

func helpAgentExamples(page string) []helpAgentExample {
	var examples []helpAgentExample
	lines := strings.Split(page, "\n")
	for i, line := range lines {
		if strings.TrimSpace(line) != "agent:" {
			continue
		}
		indent := len(line) - len(strings.TrimLeft(line, " \t"))
		end := i + 1
		for end < len(lines) {
			child := lines[end]
			if strings.TrimSpace(child) != "" && len(child)-len(strings.TrimLeft(child, " \t")) <= indent {
				break
			}
			end++
		}
		var config struct{ Agent helpAgentExample }
		if err := yaml.Unmarshal([]byte(strings.Join(lines[i:end], "\n")), &config); err == nil {
			examples = append(examples, config.Agent)
		}
	}
	return examples
}

func isCodexStdinCommand(command any) bool {
	var argv []any
	switch command := command.(type) {
	case string:
		for _, word := range strings.Fields(command) {
			argv = append(argv, word)
		}
	case []any:
		argv = command
	}
	if len(argv) < 3 || argv[0] != "codex" || argv[1] != "exec" || argv[len(argv)-1] != "-" {
		return false
	}
	return !slices.ContainsFunc(argv[2:len(argv)-1], func(arg any) bool {
		word, ok := arg.(string)
		return !ok || strings.Contains(word, "{prompt}") || strings.Contains(word, "{prompt_file}")
	})
}
