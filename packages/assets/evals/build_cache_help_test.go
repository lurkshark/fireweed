package evals_test

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/lurkshark/fireweed/packages/assets"
	"gopkg.in/yaml.v3"
)

func Test_AST_094_CacheCommandHelp(t *testing.T) {
	if len(helpOverviewEntries(assets.Help())["cache"]) == 0 {
		t.Error("Help() lacks a command entry for cache")
	}
	page := strings.ReplaceAll(mustCommandHelp(t, "cache"), "`", "")
	const invocation = `(?m)^[ \t]*(?:\$ )?fireweed[ \t]+cache`
	const options = `(?:[ \t]+\[--[^\]\r\n]+\])*[ \t]*\r?$`
	requirePattern(t, page, invocation+options, "cache usage synopsis")
	requirePattern(t, page, invocation+`[ \t]+clean`+options, "explicit cleanup usage")
	requirePattern(t, page, invocation+`[ \t]+clean\b[^\r\n]*--dry-run\b`, "dry-run usage")

	passages := cacheHelpPassages(page)
	requireContextHelpPassage(t, passages, "describe cache usage reporting",
		`\b(?:usage|entries)\b`, `\b(?:report|show|list|inspect)\w*\b`)
	requireContextHelpPassage(t, passages, "describe --dry-run as a cleanup plan without deletion",
		`--dry-run\b`, `\b(?:plan|preview|would remove|eligible)\w*\b`,
		`\b(?:without|no|never|does not|doesn't|leaves?)\b[^.!?]*\b(?:delet\w*|remov\w*|writ\w*|chang\w*|mutat\w*|untouched|intact)\b|\bread[- ]only\b`)
	requireContextHelpPassage(t, passages, "explain that explicit cache clean removes entries",
		`\bcache clean\b`, `\b(?:remov\w*|delet\w*)\b`, `\b(?:explicit\w*|without --dry-run|to (?:remove|delete))\b`)
	requireContextHelpPassage(t, passages, "limit cleanup to entries owned by this repository or project",
		`\b(?:project|repository)\b`, `\b(?:own\w*|ownership)\b`, `\b(?:only|refus\w*|exclud\w*|verif\w*|rechecks?)\b`,
		`\b(?:remov\w*|delet\w*|clean\w*)\b`)
	requireContextHelpPassage(t, passages, "protect cache entries with active users from cleanup",
		`\b(?:active|live|in use|in-use)\b`,
		`\b(?:protect\w*|preserv\w*|skip\w*|keep\w*|exclud\w*|refus\w*)\b|\bonly\b[^.!?]*\binactive\b|\bleav\w*\b[^.!?]*\b(?:in place|intact|untouched)\b`,
		`\b(?:remov\w*|delet\w*|clean\w*)\b`)
}

func Test_AST_094_DoctorCacheAccessHelp(t *testing.T) {
	passages := cacheHelpPassages(mustCommandHelp(t, "doctor"))
	requireContextHelpPassage(t, passages, "describe checking controller write access to the cache",
		`\bcache\b`, `\b(?:check|test|probe|verif)\w*\b`,
		`\bcontroller\b[^.!?]*\bwrit\w*\b|\bwrit\w*\b[^.!?]*\bcontroller\b`)
	requireContextHelpPassage(t, passages, "describe a worker sandbox write check distinct from controller access",
		`\bworker\b`, `\b(?:check|test|probe|verif)\w*\b`,
		`\bsandbox\b[^.!?]*\bwrit\w*\b|\bwrit\w*\b[^.!?]*\bsandbox\b`)
	requireContextHelpPassage(t, passages, "report the sandbox access check as skipped when --no-agent is used",
		`--no-agent\b`, `\bsandbox\b`, `\b(?:skip\w*|untested|unchecked|not (?:tested|checked|run))\b`)
}

func Test_AST_095_GoRecipeBuildPolicy(t *testing.T) {
	recipe := goRecipe(t)
	for _, guide := range []struct{ name, text string }{
		{"instructions", recipe.Instructions},
		{"bundled guide", recipe.Files[".fireweed/recipes/go.md"]},
	} {
		t.Run(guide.name, func(t *testing.T) {
			checkGoBuildPolicyExample(t, guide.text)
			passages := cacheHelpPassages(guide.text)
			requireContextHelpPassage(t, passages, "explain that build caching is opt-in and disabled by default",
				`\b(?:cache|build\.cache)\b`, `\b(?:opt[- ]in|optional|enable\w*)\b`,
				`\b(?:default|omit\w*|absent|without (?:a |the )?build section)\b`, `\b(?:disabled|off|inactive|omit\w*|no (?:managed )?cache)\b`)
			requireContextHelpPassage(t, passages, "explain selecting a cache key for compatible builds",
				`\b(?:cache\s+)?keys?\b`, `\b(?:compatib\w*|incompatib\w*|match\w*|same|different)\b`,
				`\b(?:toolchains?|Go (?:versions?|releases?)|platforms?|architectures?|build settings)\b`)
			requireContextHelpPassage(t, passages, "explain min_free_bytes as the free-space threshold for using the cache",
				`\bmin_free_bytes\b`, `\b(?:free|available)\b[^.!?]*\b(?:space|bytes|disk)\b`,
				`\b(?:minimum|floor|threshold|at least|required|below)\b`)
			requireContextHelpPassage(t, passages, "show how a worker sandbox can mount the managed cache",
				`\b(?:sandbox|worker)\b`, `\b(?:mount|writable directory|writable path)\w*\b`,
				`\{build_cache\}`, `\bagent\.wrap\b|\bwrapper\b`)
			requireContextHelpPassage(t, passages, "exclude the ordinary cache from restricted audit, review and drill inputs",
				`\bcache\b`, `\b(?:audit\w*)\b`, `\b(?:review\w*)\b`, `\b(?:drill\w*|reconstruction)\b`,
				`\b(?:exclud\w*|omit\w*|without|isolat\w*|outside)\b|\b(?:no|not|never)\b[^.!?]*\b(?:access|mount\w*|cop\w*|includ\w*|shar\w*)\b`)
		})
	}
	if source, ok := recipe.Files["fireweed.yaml"]; ok {
		var defaults goRecipeBuildExample
		if err := yaml.Unmarshal([]byte(source), &defaults); err != nil {
			t.Fatal("the bundled fireweed.yaml is invalid YAML")
		}
		if defaults.Build.Cache != nil || len(defaults.Build.Tools) != 0 || len(defaults.Build.Env) != 0 {
			t.Error("the Go recipe must leave the build policy opt-in in its bundled configuration")
		}
	}
}

func cacheHelpPassages(text string) []string {
	passages := regexp.MustCompile(`\r?\n[ \t]*\r?\n`).Split(strings.ReplaceAll(text, "`", ""), -1)
	for i, passage := range passages {
		passages[i] = strings.Join(strings.Fields(passage), " ")
	}
	return passages
}

type goRecipeBuildExample struct {
	Build struct {
		Cache *struct {
			Key          string `yaml:"key"`
			Variable     string `yaml:"variable"`
			MinFreeBytes uint64 `yaml:"min_free_bytes"`
		} `yaml:"cache"`
		Tools []string       `yaml:"tools"`
		Env   map[string]any `yaml:"env"`
	} `yaml:"build"`
}

func checkGoBuildPolicyExample(t *testing.T, guide string) {
	t.Helper()
	yamlFence := regexp.MustCompile(`(?ms)^ {0,3}(?:\x60{3,}|~{3,})ya?ml[ \t]*\r?\n(.*?)^ {0,3}(?:\x60{3,}|~{3,})[ \t]*\r?$`)
	key := regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]*$`)
	variable := regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	syntheticName := regexp.MustCompile(`(?:^|_)(?:EXAMPLE|DEMO|SAMPLE|TEST|FIXTURE|DUMMY)(?:_|$)`)
	for _, block := range yamlFence.FindAllStringSubmatch(guide, -1) {
		var example goRecipeBuildExample
		if err := yaml.Unmarshal([]byte(block[1]), &example); err != nil {
			continue
		}
		build := example.Build
		if build.Cache == nil || build.Cache.Variable != "GOCACHE" || !key.MatchString(build.Cache.Key) || !slices.Contains(build.Tools, "go") {
			continue
		}
		override, removal, synthetic := false, false, false
		valid := true
		for name, value := range build.Env {
			if !variable.MatchString(name) || name == "GOCACHE" || name == "FIREWEED_BIN" {
				valid = false
			}
			switch value.(type) {
			case string:
				override = true
			case nil:
				removal = true
			default:
				valid = false
			}
			synthetic = synthetic || syntheticName.MatchString(name)
		}
		if valid && override && removal && synthetic {
			return
		}
	}
	t.Error("show a parsable build policy with a safe GOCACHE key, the go tool, a string override, and a null removal using a synthetic variable")
}
