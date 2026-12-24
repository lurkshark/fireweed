package evals_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/lurkshark/fireweed/packages/assets"
	"github.com/lurkshark/fireweed/packages/contracts"
	"gopkg.in/yaml.v3"
)

type initConfig struct {
	Fireweed       string   `yaml:"fireweed"`
	Version        int      `yaml:"version"`
	Base           string   `yaml:"base"`
	Remote         string   `yaml:"remote"`
	Modules        []string `yaml:"modules"`
	ModuleDefaults struct {
		Protected  []string `yaml:"protected"`
		Interface  []string `yaml:"interface"`
		Evals      []string `yaml:"evals"`
		AppendOnly []string `yaml:"append_only"`
		Preserve   []string `yaml:"preserve"`
		Disposable []string `yaml:"disposable"`
	} `yaml:"module_defaults"`
	Hooks          map[string]any `yaml:"hooks"`
	Protected      []string       `yaml:"protected"`
	WorkerWritable []string       `yaml:"worker_writable"`
	Agent          struct {
		Default  string         `yaml:"default"`
		Commands map[string]any `yaml:"commands"`
		Stdin    []string       `yaml:"stdin"`
	} `yaml:"agent"`
	Audit map[string]any `yaml:"audit"`
}

func readInitFile(t *testing.T, root, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
	if err != nil {
		t.Errorf("read %s: %v", name, err)
		return ""
	}
	return string(data)
}

func readInitConfig(t *testing.T, root string) initConfig {
	t.Helper()
	var config initConfig
	if err := yaml.Unmarshal([]byte(readInitFile(t, root, "fireweed.yaml")), &config); err != nil {
		t.Errorf("parse fireweed.yaml: %v", err)
	}
	return config
}

const initCodexPreset = "codex"

var initClaudeCommand = []any{"claude", "-p", "{prompt}", "--permission-mode", "acceptEdits"}

func hasInitCodexPromptRoute(command any, stdin bool) bool {
	argv, ok := command.([]any)
	if !ok || len(argv) < 3 || argv[0] != "codex" || argv[1] != "exec" {
		return false
	}
	for _, value := range argv[2 : len(argv)-1] {
		arg, ok := value.(string)
		if !ok || arg == "-" || strings.Contains(arg, "{prompt}") || strings.Contains(arg, "{prompt_file}") {
			return false
		}
	}
	if stdin {
		return argv[len(argv)-1] == "-"
	}
	return argv[len(argv)-1] == "{prompt}"
}

func assertInitSelectedCommand(t *testing.T, config initConfig, field string, selector any, want any) {
	t.Helper()
	alias, _ := selector.(string)
	got, registered := config.Agent.Commands[alias]
	if strings.TrimSpace(alias) == "" || !registered {
		t.Errorf("%s %#v must select an alias in agent.commands", field, selector)
		return
	}
	if want == initCodexPreset {
		if !hasInitCodexPromptRoute(got, slices.Contains(config.Agent.Stdin, alias)) {
			t.Errorf("%s %q resolves to %#v with agent.stdin=%v; want codex exec argv with an inline {prompt} or a final - for a stdin alias", field, alias, got, config.Agent.Stdin)
		}
	} else if !reflect.DeepEqual(got, want) {
		t.Errorf("%s %q resolves in agent.commands to %#v; want %#v", field, alias, got, want)
	}
}

func assertInitWorkerCommand(t *testing.T, config initConfig, want any) {
	t.Helper()
	assertInitSelectedCommand(t, config, "APP-053 agent.default", config.Agent.Default, want)
}

func assertInitAuditCommand(t *testing.T, config initConfig, want any) {
	t.Helper()
	if config.Audit["enabled"] != true {
		t.Errorf("APP-054 audit.enabled = %#v; want true", config.Audit["enabled"])
	}
	selector, present := config.Audit["agent"]
	if want == nil {
		if present {
			t.Errorf("APP-054 audit.agent = %#v; omit the selector to inherit agent.default", selector)
		}
		return
	}
	assertInitSelectedCommand(t, config, "APP-054 audit.agent", selector, want)
}

func assertInitOutput(t *testing.T, status int, stdout, stderr, instructions string) {
	t.Helper()
	if status != 0 || stderr != "" {
		t.Errorf("init status=%d stderr=%q; want 0 and empty", status, stderr)
	}
	if strings.TrimSuffix(stdout, "\n") != strings.TrimSuffix(instructions, "\n") {
		t.Errorf("init stdout=%q; want instructions %q", stdout, instructions)
	}
}

func assertNoInitConfig(t *testing.T, root string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(root, "fireweed.yaml")); !os.IsNotExist(err) {
		t.Errorf("rejected init created fireweed.yaml or returned unexpected stat error: %v", err)
	}
}

func assertInitQueueDirs(t *testing.T, root string) {
	t.Helper()
	for _, path := range []string{"changes", "changes/archive"} {
		info, err := os.Stat(filepath.Join(root, filepath.FromSlash(path)))
		if err != nil {
			t.Errorf("stat %s: %v", path, err)
		} else if !info.IsDir() {
			t.Errorf("%s must be a directory, got %s", path, info.Mode())
		}
	}
}

func initVersionParts(value string) ([3]int, bool) {
	var parts [3]int
	fields := strings.Split(value, ".")
	if len(fields) == 0 || len(fields) > len(parts) {
		return parts, false
	}
	for i, field := range fields {
		part, err := strconv.Atoi(field)
		if err != nil || part < 0 {
			return parts, false
		}
		parts[i] = part
	}
	return parts, true
}

func initRangeContainsVersion(versionRange, version string) bool {
	want, ok := initVersionParts(version)
	if !ok || strings.TrimSpace(versionRange) == "" {
		return false
	}
	for _, clause := range strings.Split(versionRange, ",") {
		clause = strings.TrimSpace(clause)
		operator := ""
		for _, candidate := range []string{">=", "<=", ">", "<", "="} {
			if strings.HasPrefix(clause, candidate) {
				operator = candidate
				break
			}
		}
		if operator == "" {
			return false
		}
		bound, ok := initVersionParts(strings.TrimSpace(strings.TrimPrefix(clause, operator)))
		if !ok {
			return false
		}
		comparison := 0
		for i := range want {
			if want[i] < bound[i] {
				comparison = -1
				break
			}
			if want[i] > bound[i] {
				comparison = 1
				break
			}
		}
		if !(operator == ">=" && comparison >= 0 || operator == "<=" && comparison <= 0 || operator == ">" && comparison > 0 || operator == "<" && comparison < 0 || operator == "=" && comparison == 0) {
			return false
		}
	}
	return true
}

func Test_APP_041_APP_042_APP_043_APP_044_APP_045_APP_046_APP_050_APP_053_APP_054_APP_059_GoInit(t *testing.T) {
	bin := buildAppBinary(t)
	root := t.TempDir()
	appPut(t, root, "go.mod", "module example.test/initial\n\ngo 1.23\n")
	appPut(t, root, "SYSTEM.md", "# Existing project instructions\n")
	appPut(t, root, "AGENTS.md", "Before the block.\n\n<!-- fireweed:start -->\nold directions\n<!-- fireweed:end -->\n\nAfter the block.\n")
	appPut(t, root, ".gitignore", "custom-entry\n")
	recipe, err := assets.BuiltinRecipe("go")
	if err != nil {
		t.Fatal(err)
	}
	status, stdout, stderr := runAppBinary(t, bin, root, "init", "--recipe", "go", "--agent", "codex")
	assertInitOutput(t, status, stdout, stderr, recipe.Instructions) // APP-046
	config := readInitConfig(t, root)
	if config.Version != 1 || !initRangeContainsVersion(config.Fireweed, assets.Version()) || config.Base != "main" || config.Remote != "origin" || !reflect.DeepEqual(config.Modules, []string{"packages/*"}) {
		t.Errorf("APP-041 configuration header = %+v", config)
	}
	version, ok := initVersionParts(assets.Version())
	if !ok {
		t.Fatalf("APP-041 assets.Version %q is not numeric", assets.Version())
	}
	wantRange := fmt.Sprintf(">=%d.%d, <%d.%d", version[0], version[1], version[0], version[1]+1)
	if config.Fireweed != wantRange {
		t.Errorf("APP-041 binary range = %q; want exact minor window %q", config.Fireweed, wantRange)
	}
	patch := fmt.Sprintf("%d.%d.%d", version[0], version[1], version[2]+1)
	if !initRangeContainsVersion(config.Fireweed, patch) {
		t.Errorf("APP-041 binary range %q excludes later patch %s", config.Fireweed, patch)
	}
	nextMinor := fmt.Sprintf("%d.%d.0", version[0], version[1]+1)
	if initRangeContainsVersion(config.Fireweed, nextMinor) {
		t.Errorf("APP-041 binary range %q accepts next minor %s", config.Fireweed, nextMinor)
	}
	if !reflect.DeepEqual(config.ModuleDefaults.Protected, recipe.ModuleDefaults.Protected) || !reflect.DeepEqual(config.ModuleDefaults.Interface, recipe.ModuleDefaults.Interface) || !reflect.DeepEqual(config.ModuleDefaults.Evals, recipe.ModuleDefaults.Evals) || !reflect.DeepEqual(config.ModuleDefaults.Disposable, recipe.ModuleDefaults.Disposable) || !reflect.DeepEqual(config.Hooks, recipe.Hooks) || !reflect.DeepEqual(config.Protected, recipe.Protected) || !reflect.DeepEqual(config.WorkerWritable, recipe.WorkerWritable) {
		t.Errorf("APP-042 recipe metadata differs: %+v", config)
	}
	if got := readInitFile(t, root, "SYSTEM.md"); got != "# Existing project instructions\n" {
		t.Errorf("APP-043 SYSTEM.md changed: %q", got)
	}
	agents := readInitFile(t, root, "AGENTS.md")
	for _, required := range []string{"Before the block.", "After the block.", "<!-- fireweed:start -->", "<!-- fireweed:end -->", "playbook author-change", "context"} {
		if !strings.Contains(agents, required) {
			t.Errorf("APP-044 AGENTS.md missing %q: %q", required, agents)
		}
	}
	if strings.Contains(agents, "old directions") || strings.Count(agents, "<!-- fireweed:start -->") != 1 {
		t.Errorf("APP-044 managed block was not replaced once: %q", agents)
	}
	if !strings.HasPrefix(agents, "Before the block.\n\n<!-- fireweed:start -->") || !strings.HasSuffix(agents, "<!-- fireweed:end -->\n\nAfter the block.\n") {
		t.Errorf("APP-044 text outside managed block changed: %q", agents)
	}
	for name, want := range recipe.Files {
		if got := readInitFile(t, root, name); got != want {
			t.Errorf("APP-045 %s differs from embedded recipe", name)
		}
	}
	doc, err := contracts.ParseDocument(readInitFile(t, root, "packages/app/SPEC.md"))
	if err != nil {
		t.Fatalf("APP-050 parse generated app SPEC.md: %v", err)
	}
	if doc.Frontmatter["name"] != "app" || doc.Frontmatter["id_prefix"] != "APP" {
		t.Errorf("APP-050 app identity: name=%#v id_prefix=%#v; want app and APP", doc.Frontmatter["name"], doc.Frontmatter["id_prefix"])
	}
	if dependencies, ok := doc.Frontmatter["depends_on"].([]any); !ok || len(dependencies) != 0 {
		t.Errorf("APP-050 depends_on=%#v; want an empty sequence", doc.Frontmatter["depends_on"])
	}
	if !strings.Contains(readInitFile(t, root, "packages/app/api.go"), "package app") {
		t.Error("APP-050 Go interface template was not rendered")
	}
	for _, directory := range []string{"packages/app/evals", "packages/app/internal"} {
		if info, err := os.Stat(filepath.Join(root, filepath.FromSlash(directory))); err != nil || !info.IsDir() {
			t.Errorf("APP-050 Go layout lacks directory %s: %v", directory, err)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "packages/app/api.go.tmpl")); !os.IsNotExist(err) {
		t.Errorf("APP-050 left template filename: %v", err)
	}
	assertInitWorkerCommand(t, config, initCodexPreset)
	assertInitAuditCommand(t, config, nil)
	if ignore := readInitFile(t, root, ".gitignore"); !strings.Contains(ignore, "custom-entry") || !strings.Contains(ignore, ".fireweed/runs/") {
		t.Errorf("APP-059 .gitignore = %q", ignore)
	}
	if status, stdout, stderr := runAppBinary(t, bin, root, "modules", "--json"); status != 0 || stderr != "" {
		t.Errorf("APP-050 generated Go graph modules status=%d stdout=%q stderr=%q", status, stdout, stderr)
	} else {
		envelope := decodeEnvelope(t, stdout)
		var modules []struct {
			Name      string   `json:"name"`
			IDPrefix  string   `json:"id_prefix"`
			Dir       string   `json:"dir"`
			DependsOn []string `json:"depends_on"`
			Zones     struct {
				Interface  []string `json:"interface"`
				Evals      []string `json:"evals"`
				Disposable []string `json:"disposable"`
			} `json:"zones"`
		}
		if err := json.Unmarshal(envelope["data"], &modules); err != nil || len(modules) != 1 {
			t.Errorf("APP-050 generated modules data=%s: %v", envelope["data"], err)
		} else if module := modules[0]; module.Name != "app" || module.IDPrefix != "APP" || module.Dir != "packages/app" || len(module.DependsOn) != 0 || !reflect.DeepEqual(module.Zones.Interface, []string{"api.go"}) || !reflect.DeepEqual(module.Zones.Evals, []string{"evals/**"}) || !reflect.DeepEqual(module.Zones.Disposable, []string{"internal/**"}) {
			t.Errorf("APP-050 generated app graph = %+v", module)
		}
	}
	if status, stdout, stderr := runAppBinary(t, bin, root, "check"); status != 0 || stderr != "" {
		t.Errorf("APP-050 generated Go graph check status=%d stdout=%q stderr=%q", status, stdout, stderr)
	}
}

func Test_APP_043_APP_044_APP_047_APP_051_APP_053_APP_054_APP_161_NoneInit(t *testing.T) {
	bin := buildAppBinary(t)
	root := t.TempDir()
	status, stdout, stderr := runAppBinary(t, bin, root, "init", "--recipe", "none", "--agent", "claude", "--audit-agent", "codex", "--no-app")
	if status != 0 || stderr != "" {
		t.Errorf("none init status=%d stderr=%q", status, stderr)
	}
	assertInitQueueDirs(t, root)
	for _, word := range []string{"eval", "boundaries", "setup"} {
		if !strings.Contains(strings.ToLower(stdout), word) {
			t.Errorf("APP-047 instructions omit %q: %q", word, stdout)
		}
	}
	config := readInitConfig(t, root)
	if len(config.Hooks) != 0 || len(config.ModuleDefaults.Protected)+len(config.ModuleDefaults.Interface)+len(config.ModuleDefaults.Evals)+len(config.ModuleDefaults.AppendOnly)+len(config.ModuleDefaults.Preserve)+len(config.ModuleDefaults.Disposable) != 0 {
		t.Errorf("APP-047 none has language defaults or hooks: %+v", config)
	}
	if _, err := os.Stat(filepath.Join(root, ".fireweed/templates")); !os.IsNotExist(err) {
		t.Errorf("APP-047 none created templates: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, ".fireweed/canaries")); !os.IsNotExist(err) {
		t.Errorf("APP-047 none created canaries: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "packages/app")); !os.IsNotExist(err) {
		t.Errorf("APP-051 --no-app created module: %v", err)
	}
	assertInitWorkerCommand(t, config, initClaudeCommand)
	assertInitAuditCommand(t, config, initCodexPreset)
	if system := readInitFile(t, root, "SYSTEM.md"); strings.TrimSpace(system) == "" {
		t.Error("APP-043 missing editable SYSTEM.md scaffold")
	}
	if agents := readInitFile(t, root, "AGENTS.md"); !strings.Contains(agents, "playbook author-change") || !strings.Contains(agents, "context") {
		t.Errorf("APP-044 missing managed guidance: %q", agents)
	}
}

func Test_APP_050_APP_052_APP_161_NoneDefaultApp(t *testing.T) {
	bin := buildAppBinary(t)
	root := t.TempDir()
	existing := []struct{ path, body string }{
		{"changes/0002-pending.md", "pending change\n"},
		{"changes/archive/0001-finished.md", "archived change\n"},
	}
	for _, file := range existing {
		appPut(t, root, file.path, file.body)
	}
	status, _, stderr := runAppBinary(t, bin, root, "init", "--recipe", "none", "--agent", "codex")
	if status != 0 || stderr != "" {
		t.Errorf("none init status=%d stderr=%q", status, stderr)
	}
	assertInitQueueDirs(t, root)
	for _, file := range existing {
		if got := readInitFile(t, root, file.path); got != file.body {
			t.Errorf("%s changed to %q; want %q", file.path, got, file.body)
		}
	}
	spec := readInitFile(t, root, "packages/app/SPEC.md")
	for _, part := range []string{"name: app", "id_prefix: APP", "depends_on: []", "## Specs", "## Decisions"} {
		if !strings.Contains(spec, part) {
			t.Errorf("APP-050/052 minimal SPEC lacks %q: %q", part, spec)
		}
	}
	if strings.Contains(spec, "### ") {
		t.Errorf("APP-052 minimal SPEC is not empty: %q", spec)
	}
}

func Test_APP_053_APP_054_InitFileOnlyWorkerCommand(t *testing.T) {
	bin := buildAppBinary(t)
	root := t.TempDir()
	agent := "touch FILE_WORKER_RAN && printf '%s' {prompt_file}"
	status, stdout, stderr := runAppBinary(t, bin, root, "init", "--recipe", "none", "--agent", agent, "--no-app")
	if status != 0 || stderr != "" || !strings.Contains(stdout, "eval") {
		t.Errorf("APP-053 file-only worker init: status=%d stdout=%q stderr=%q", status, stdout, stderr)
	}
	if status != 0 {
		assertNoInitConfig(t, root)
		return
	}
	config := readInitConfig(t, root)
	assertInitWorkerCommand(t, config, agent)
	assertInitAuditCommand(t, config, nil)
	if _, err := os.Stat(filepath.Join(root, "FILE_WORKER_RAN")); !os.IsNotExist(err) {
		t.Errorf("init executed worker command: %v", err)
	}
}

func Test_APP_053_APP_054_InitAuditCommandForms(t *testing.T) {
	bin := buildAppBinary(t)
	const fileAuditor = "touch FILE_AUDITOR_RAN && printf '%s' {prompt_file}"
	for _, tc := range []struct {
		name, option string
		want         any
	}{
		{"file-template", fileAuditor, fileAuditor},
		{"claude-preset", "claude", initClaudeCommand},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			status, stdout, stderr := runAppBinary(t, bin, root, "init", "--recipe", "none", "--agent", "codex", "--audit-agent", tc.option, "--no-app")
			if status != 0 || stderr != "" || !strings.Contains(stdout, "eval") {
				t.Errorf("APP-054 init: status=%d stdout=%q stderr=%q", status, stdout, stderr)
			}
			if status != 0 {
				assertNoInitConfig(t, root)
				return
			}
			config := readInitConfig(t, root)
			assertInitWorkerCommand(t, config, initCodexPreset)
			assertInitAuditCommand(t, config, tc.want)
			if _, err := os.Stat(filepath.Join(root, "FILE_AUDITOR_RAN")); !os.IsNotExist(err) {
				t.Errorf("init executed audit command: %v", err)
			}
		})
	}
}

func Test_APP_042_APP_048_APP_049_APP_050_APP_053_APP_054_APP_060_APP_161_LocalInit(t *testing.T) {
	bin := buildAppBinary(t)
	root := t.TempDir()
	recipeDir := filepath.Join(root, "recipe")
	instructions := "# Local setup\nConfigure the eval, boundaries and setup hooks.\n"
	appPut(t, recipeDir, "recipe.yaml", "module_defaults:\n  protected: [schema.lock]\n  interface: [api.txt]\n  evals: [evals/**]\n  disposable: [internal/**]\n  preserve: [data/**]\n  append_only: [log/**]\nhooks:\n  eval: 'touch HOOK_RAN'\n  boundaries: 'touch BOUNDARIES_RAN'\n  setup: 'touch SETUP_RAN'\nprotected: [.fireweed/**, SYSTEM.md]\nworker_writable: [local.lock]\n")
	appPut(t, recipeDir, "recipe.md", instructions)
	appPut(t, recipeDir, "files/assets/banner.txt", "sentinel payload\n")
	appPut(t, recipeDir, "files/.fireweed/templates/module/SPEC.md", "---\nname: {{name}}\nid_prefix: {{prefix}}\ndepends_on: []\n---\n# {{name}}\n\n## Specs\n\n## Decisions\n")
	appPut(t, recipeDir, "files/.fireweed/templates/module/api.txt.tmpl", "package={{package}} name={{name}} prefix={{prefix}}\n")
	agent := "touch AGENT_RAN && printf '%s' {prompt}"
	auditor := "touch AUDITOR_RAN && printf '%s' {prompt}"
	status, stdout, stderr := runAppBinary(t, bin, root, "init", "--recipe", "./recipe", "--agent", agent, "--audit-agent", auditor)
	assertInitOutput(t, status, stdout, stderr, instructions)
	assertInitQueueDirs(t, root)
	config := readInitConfig(t, root)
	if !reflect.DeepEqual(config.ModuleDefaults.Protected, []string{"schema.lock"}) || !reflect.DeepEqual(config.ModuleDefaults.Interface, []string{"api.txt"}) || !reflect.DeepEqual(config.ModuleDefaults.Evals, []string{"evals/**"}) || !reflect.DeepEqual(config.ModuleDefaults.Disposable, []string{"internal/**"}) || !reflect.DeepEqual(config.ModuleDefaults.Preserve, []string{"data/**"}) || !reflect.DeepEqual(config.ModuleDefaults.AppendOnly, []string{"log/**"}) || config.Hooks["eval"] != "touch HOOK_RAN" || config.Hooks["boundaries"] != "touch BOUNDARIES_RAN" || config.Hooks["setup"] != "touch SETUP_RAN" || !reflect.DeepEqual(config.Protected, []string{".fireweed/**", "SYSTEM.md"}) || !reflect.DeepEqual(config.WorkerWritable, []string{"local.lock"}) {
		t.Errorf("APP-042/048 local metadata differs: %+v", config)
	}
	if got := readInitFile(t, root, "assets/banner.txt"); got != "sentinel payload\n" {
		t.Errorf("APP-049 local payload = %q", got)
	}
	if got := readInitFile(t, root, ".fireweed/recipes/local.md"); got != instructions {
		t.Errorf("APP-049 copied instructions = %q", got)
	}
	if got := readInitFile(t, root, "packages/app/api.txt"); got != "package=app name=app prefix=APP\n" {
		t.Errorf("APP-050 rendered template = %q", got)
	}
	doc, err := contracts.ParseDocument(readInitFile(t, root, "packages/app/SPEC.md"))
	if err != nil {
		t.Fatalf("APP-050 parse generated app SPEC.md: %v", err)
	}
	if doc.Frontmatter["name"] != "app" || doc.Frontmatter["id_prefix"] != "APP" {
		t.Errorf("APP-050 app identity: name=%#v id_prefix=%#v; want app and APP", doc.Frontmatter["name"], doc.Frontmatter["id_prefix"])
	}
	assertInitWorkerCommand(t, config, agent)
	assertInitAuditCommand(t, config, auditor)
	for _, marker := range []string{"HOOK_RAN", "BOUNDARIES_RAN", "SETUP_RAN", "AGENT_RAN", "AUDITOR_RAN"} {
		if _, err := os.Stat(filepath.Join(root, marker)); !os.IsNotExist(err) {
			t.Errorf("APP-060 init executed %s: %v", marker, err)
		}
	}
}

func Test_APP_055_APP_056_APP_061_InitUsageAndRecipeErrors(t *testing.T) {
	bin := buildAppBinary(t)
	for _, tc := range []struct {
		name    string
		args    []string
		code    string
		choices bool
	}{
		{"missing-recipe", []string{"--agent", "codex"}, "U01", true},
		{"missing-agent", []string{"--recipe", "go"}, "U01", true},
		{"missing-value", []string{"--recipe", "go", "--agent"}, "U01", true},
		{"invalid-agent", []string{"--recipe", "go", "--agent", "fake-agent"}, "U01", false},
		{"malformed-option", []string{"--recipe", "go", "--agent", "codex", "--bad"}, "U01", false},
		{"extra-position", []string{"--recipe", "go", "--agent", "codex", "extra"}, "U01", false},
		{"unknown-recipe", []string{"--recipe", "ruby", "--agent", "codex"}, "U02", false},
		{"malformed-document", []string{"--recipe", "./recipe", "--agent", "codex"}, "C03", false},
		{"missing-document", []string{"--recipe", "./recipe", "--agent", "codex"}, "C03", false},
		{"invalid-metadata-type", []string{"--recipe", "./recipe", "--agent", "codex"}, "C12", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			switch tc.name {
			case "malformed-document":
				appPut(t, root, "recipe/recipe.yaml", "module_defaults: [broken\n")
				appPut(t, root, "recipe/recipe.md", "instructions\n")
			case "missing-document":
				appPut(t, root, "recipe/recipe.yaml", "module_defaults: {}\nhooks: {}\nprotected: []\nworker_writable: []\n")
			case "invalid-metadata-type":
				appPut(t, root, "recipe/recipe.yaml", "module_defaults: [wrong-type]\nhooks: {}\nprotected: []\nworker_writable: []\n")
				appPut(t, root, "recipe/recipe.md", "instructions\n")
			}
			args := append([]string{"init"}, tc.args...)
			status, stdout, stderr := runAppBinary(t, bin, root, args...)
			if status != 2 || !strings.HasPrefix(strings.TrimSpace(stdout+stderr), tc.code+":") || !corrective(stdout+stderr) {
				t.Errorf("status=%d output=%q; want corrective %s", status, stdout+stderr, tc.code)
			}
			assertNoInitConfig(t, root)
			for _, name := range []string{"SYSTEM.md", "AGENTS.md", ".gitignore", ".fireweed", "packages/app"} {
				if _, err := os.Stat(filepath.Join(root, name)); !os.IsNotExist(err) {
					t.Errorf("rejected init created %s: %v", name, err)
				}
			}
			jsonArgs := append(args, "--json")
			jsonStatus, jsonOut, jsonErr := runAppBinary(t, bin, root, jsonArgs...)
			if jsonStatus != 2 || jsonErr != "" {
				t.Errorf("APP-061 JSON status=%d stderr=%q", jsonStatus, jsonErr)
			}
			jsonMessage := assertFailedJSON(t, jsonOut, tc.code)
			if tc.choices {
				for _, choice := range []string{"go", "rust-cargo", "none", "codex", "claude"} {
					pattern := regexp.MustCompile(`(?:^|[^[:alnum:]_-])` + regexp.QuoteMeta(choice) + `(?:$|[^[:alnum:]_-])`)
					for _, message := range []string{stdout + stderr, jsonMessage} {
						if !pattern.MatchString(message) {
							t.Errorf("APP-055 missing-input diagnostic lacks %q: %q", choice, message)
						}
					}
				}
			}
		})
	}
}

func Test_APP_057_APP_058_InitConflicts(t *testing.T) {
	bin := buildAppBinary(t)
	for _, tc := range []struct{ name, path, body string }{
		{"config", "fireweed.yaml", "existing config\n"},
		{"recipe", ".fireweed/hooks.go", "existing hook\n"},
		{"module", "packages/app/SPEC.md", "existing spec\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			appPut(t, root, tc.path, tc.body)
			appPut(t, root, "SYSTEM.md", "keep system\n")
			status, stdout, stderr := runAppBinary(t, bin, root, "init", "--recipe", "go", "--agent", "codex")
			if status != 2 || !strings.HasPrefix(strings.TrimSpace(stdout+stderr), "P01:") {
				t.Errorf("status=%d output=%q; want P01", status, stdout+stderr)
			}
			if got := readInitFile(t, root, tc.path); got != tc.body {
				t.Errorf("conflict file changed: %q", got)
			}
			if got := readInitFile(t, root, "SYSTEM.md"); got != "keep system\n" {
				t.Errorf("SYSTEM.md changed: %q", got)
			}
			if tc.name != "config" {
				assertNoInitConfig(t, root)
			}
		})
	}
}

func Test_APP_061_APP_161_BuiltinInitJSONSuccess(t *testing.T) {
	bin := buildAppBinary(t)
	for _, name := range []string{"go", "typescript-pnpm", "python-uv", "rust-cargo"} {
		t.Run(name, func(t *testing.T) {
			recipe, err := assets.BuiltinRecipe(name)
			if err != nil {
				t.Fatal(err)
			}
			root := t.TempDir()
			status, stdout, stderr := runAppBinary(t, bin, root, "init", "--recipe", name, "--agent", "codex", "--json")
			if status != 0 || stderr != "" {
				t.Fatalf("JSON init status=%d stdout=%q stderr=%q", status, stdout, stderr)
			}
			if instructions := commandStringData(t, stdout); instructions != recipe.Instructions {
				t.Errorf("JSON instructions differ from recipe: %q", instructions)
			}
			assertInitQueueDirs(t, root)
		})
	}
}

func Test_APP_162_InitQueueDirectoryConflicts(t *testing.T) {
	bin := buildAppBinary(t)
	for _, tc := range []struct {
		name, path string
		jsonMode   bool
	}{
		{"queue", "changes", false},
		{"archive", "changes/archive", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			const body = "existing file\n"
			appPut(t, root, tc.path, body)
			args := []string{"init", "--recipe", "go", "--agent", "codex"}
			if tc.jsonMode {
				args = append(args, "--json")
			}
			status, stdout, stderr := runAppBinary(t, bin, root, args...)
			if status != 2 {
				t.Errorf("init status=%d; want exit 2", status)
			}
			named := regexp.MustCompile(`(?:^|[^[:alnum:]_.-])` + regexp.QuoteMeta(tc.path) + `/?(?:$|[^[:alnum:]_./-])`)
			if tc.jsonMode {
				envelope := decodeEnvelope(t, stdout)
				if stderr != "" || string(envelope["data"]) != "null" {
					t.Errorf("JSON init must return null data and empty stderr, got stderr=%q", stderr)
				}
				var diagnostics []struct{ Code, Message, Path string }
				if err := json.Unmarshal(envelope["diagnostics"], &diagnostics); err != nil || len(diagnostics) == 0 {
					t.Errorf("JSON init diagnostics=%s; want a P01 diagnostic: %v", envelope["diagnostics"], err)
				} else if d := diagnostics[0]; d.Code != "P01" || d.Message == "" || !named.MatchString(d.Path+" "+d.Message) {
					t.Errorf("JSON init diagnostic=%+v; want P01 naming %s", d, tc.path)
				}
			} else if !strings.HasPrefix(strings.TrimSpace(stderr), "P01:") || !named.MatchString(stderr) {
				t.Errorf("plain init stderr=%q; want P01 naming %s", stderr, tc.path)
			}
			if got := readInitFile(t, root, tc.path); got != body {
				t.Errorf("conflicting file %s changed: %q", tc.path, got)
			}
			conflict := filepath.Join(root, filepath.FromSlash(tc.path))
			err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
				if err == nil && !entry.IsDir() && path != conflict {
					t.Errorf("rejected init wrote %s", strings.TrimPrefix(path, root+string(filepath.Separator)))
				}
				return err
			})
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}
