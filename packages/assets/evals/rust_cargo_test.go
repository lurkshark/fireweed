package evals_test

import (
	"context"
	"errors"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/lurkshark/fireweed/packages/assets"
	"github.com/lurkshark/fireweed/packages/contracts"
)

const rustRecipeName = "rust-cargo"
const moduleTemplateDir = ".fireweed/templates/module/"

func Test_AST_004_RustBuiltinRecipe(t *testing.T) {
	for _, name := range []string{"go", "typescript-pnpm", "python-uv", rustRecipeName} {
		if recipe := additionalRecipe(t, name); recipe.Name != name || len(recipe.Files) == 0 {
			t.Errorf("BuiltinRecipe(%q) returned name %q and %d embedded files", name, recipe.Name, len(recipe.Files))
		}
	}
	if _, err := assets.BuiltinRecipe("unknown-rust-recipe"); err == nil {
		t.Error("BuiltinRecipe accepted an unknown recipe")
	}
}

func Test_AST_079_RustWorkspaceBundle(t *testing.T) {
	recipe := additionalRecipe(t, rustRecipeName)
	for _, file := range []string{
		"Cargo.toml", ".fireweed/recipes/rust-cargo.md",
		moduleTemplateDir + "SPEC.md",
	} {
		if strings.TrimSpace(recipe.Files[file]) == "" {
			t.Errorf("missing bundled project file %s", file)
		}
	}
	requirePattern(t, recipe.Files["Cargo.toml"], `(?m)^\s*\[workspace\]`, "Cargo workspace")
	if !containsString(recipe.WorkerWritable, "Cargo.lock") {
		t.Errorf("Cargo.lock missing from worker_writable: %q", recipe.WorkerWritable)
	}
	for _, glue := range []string{"Cargo.toml", "fireweed.yaml", moduleTemplateDir + "SPEC.md", ".fireweed/canaries/canaries.yaml"} {
		if !rustProtected(recipe, glue) {
			t.Errorf("recipe glue %s is unprotected", glue)
		}
	}
	retainedSource, crateManifest := false, false
	for file, body := range recipe.Files {
		if filepath.IsAbs(file) || filepath.Clean(file) != file || strings.HasPrefix(file, "../") {
			t.Errorf("bundle path %q is not project-relative", file)
		}
		if target, ok := strings.CutPrefix(file, moduleTemplateDir); ok {
			target = strings.TrimSuffix(target, ".tmpl")
			if target == "Cargo.toml" && strings.TrimSpace(body) != "" {
				crateManifest = true
			}
			if strings.HasSuffix(target, ".rs") && strings.TrimSpace(body) != "" &&
				contracts.ResolveZone(target, recipe.ModuleDefaults) == "interface" {
				retainedSource = true
			}
		}
		if (strings.HasPrefix(file, ".fireweed/") || strings.HasPrefix(file, ".cargo/") ||
			strings.HasPrefix(file, ".config/")) && !rustProtected(recipe, file) {
			t.Errorf("bundled glue %s is unprotected", file)
		}
	}
	if !retainedSource {
		t.Error("bundle lacks a Rust interface template in the retained zone")
	}
	if !crateManifest {
		t.Error("bundle lacks a Cargo manifest module template")
	}
	if zone := contracts.ResolveZone("tests/rust_recipe.rs", recipe.ModuleDefaults); zone != "evals" {
		t.Errorf("Cargo integration test resolves to %q, want evals", zone)
	}
	disposableSource := false
	for _, path := range rustSourcePaths(recipe.Instructions) {
		if contracts.ResolveZone(path, recipe.ModuleDefaults) == "disposable" {
			disposableSource = true
		}
	}
	if !disposableSource {
		t.Errorf("documented implementation paths do not resolve to the disposable zone: %q", recipe.ModuleDefaults.Disposable)
	}
	for _, name := range []string{"setup", "eval", "boundaries"} {
		if hook, ok := recipe.Hooks[name].(string); !ok || strings.TrimSpace(hook) == "" {
			t.Errorf("missing %s hook command", name)
		}
	}
}

func rustProtected(recipe assets.Recipe, file string) bool {
	for _, pattern := range recipe.Protected {
		if contracts.MatchGlob(pattern, file) {
			return true
		}
	}
	return false
}

func rustSourcePaths(guide string) []string {
	return regexp.MustCompile(`\b[A-Za-z0-9_./-]+\.rs\b`).FindAllString(guide, -1)
}

func Test_AST_080_RustSetupInstructions(t *testing.T) {
	recipe := additionalRecipe(t, rustRecipeName)
	guide := recipe.Instructions
	prose := strings.Join(strings.Fields(strings.ReplaceAll(guide, "`", "")), " ")
	for _, check := range []struct{ pattern, description string }{
		{`(?i)\b(?:rustup|rustc|Rust toolchain|stable Rust|Rust and Cargo|Rust [0-9])\b`, "Rust toolchain prerequisite"},
		{`(?i)\b(?:cargo-nextest|cargo nextest)\b`, "nextest prerequisite"},
		{`(?i)\bscratch\b`, "setup for scratch workspaces"},
		{`(?i)\bcargo\s+(?:fetch|check|metadata|generate-lockfile|nextest)\b`, "Cargo workspace setup command"},
		{`(?i)\b(?:tests/|integration tests?\b)`, "integration eval location"},
		{`(?i)\b(?:nam\w*|link\w*|match\w*|map\w*)\b[^.!?]*\b(?:spec (?:IDs?|prefix)|ID of the spec)\b`, "naming integration tests with spec IDs"},
		{`\b[A-Z][A-Z0-9]*[-_][0-9]{3}\b`, "example spec ID"},
		{`(?i)\bstub\b`, "temporary implementation stub"},
		{`(?i)\b(?:delegat\w*|call\w*|forward\w*)\b`, "retained signature delegates to the stub"},
		{`\bpub\s+fn\s+\w+\s*\(`, "example retained Rust signature"},
	} {
		requirePattern(t, prose, check.pattern, check.description)
	}
	hasInterface, hasStub := false, false
	for _, path := range rustSourcePaths(guide) {
		switch contracts.ResolveZone(path, recipe.ModuleDefaults) {
		case "interface":
			hasInterface = true
		case "disposable":
			hasStub = true
		}
	}
	if !hasInterface || !hasStub {
		t.Errorf("stub instructions must identify retained and disposable Rust files, found %v", rustSourcePaths(guide))
	}
}

func Test_AST_081_InitListsRustBuiltin(t *testing.T) {
	help := mustCommandHelp(t, "init")
	requirePattern(t, strings.Join(strings.Fields(help), " "),
		`(?i)\bbuilt[ -]ins?\b[^.!?]*\brust-cargo\b`, "rust-cargo in the built-in recipe list")
}

func Test_AST_082_RustEvalJUnitAndExit(t *testing.T) {
	recipe := additionalRecipe(t, rustRecipeName)
	requireRustTools(t)
	w := newRustWorkspace(t, recipe)
	w.write("packages/alpha/tests/rust_results.rs", `
#[test]
fn ALC001Pass() {}

#[test]
#[ignore]
fn ALC001Ignored() { panic!("ignored tests must remain skipped"); }
`)
	w.write("packages/beta/tests/other_crate.rs", `
#[test]
fn BET001OtherCrate() { panic!("the beta crate must be excluded"); }
`)
	libraryPath := rustLibraryPath(t, recipe)
	library, err := os.ReadFile(filepath.Join(w.root, "packages/alpha", libraryPath))
	if err != nil {
		t.Fatal(err)
	}
	w.write(filepath.Join("packages/alpha", libraryPath), string(library)+`
#[cfg(test)]
mod unit_tests {
    #[test]
    fn ALC001UnitOnly() { panic!("unit tests must be excluded"); }
}
`)
	report, output, err := w.hook("eval", "alpha")
	if err != nil {
		t.Fatalf("alpha integration evals must pass despite failing beta and unit tests: %v\n%s", err, output)
	}
	checkRustCases(t, report, map[string]string{"ALC001Pass": "pass", "ALC001Ignored": "skip"})

	w.write("packages/alpha/tests/failing.rs", `
#[test]
fn ALC001Fail() { panic!("intentional integration test failure"); }
`)
	report, output, err = w.hook("eval", "alpha")
	hookExit := rustExitCode(t, err, output)
	checkRustCases(t, report, map[string]string{"ALC001Pass": "pass", "ALC001Ignored": "skip", "ALC001Fail": "fail"})
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	direct := exec.CommandContext(ctx, "cargo", "nextest", "run", "--test", "failing")
	direct.Dir = filepath.Join(w.root, "packages/alpha")
	directOutput, directErr := direct.CombinedOutput()
	if directExit := rustExitCode(t, directErr, string(directOutput)); hookExit != directExit {
		t.Errorf("eval hook exit = %d, want nextest test failure status %d", hookExit, directExit)
	}
}

func rustLibraryPath(t *testing.T, recipe assets.Recipe) string {
	t.Helper()
	for file := range recipe.Files {
		if target, ok := strings.CutPrefix(file, moduleTemplateDir); ok {
			target = strings.TrimSuffix(target, ".tmpl")
			if filepath.Base(target) == "lib.rs" && contracts.ResolveZone(target, recipe.ModuleDefaults) == "interface" {
				return target
			}
		}
	}
	t.Fatal("bundle has no retained lib.rs template")
	return ""
}

func rustExitCode(t *testing.T, err error, output string) int {
	t.Helper()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() <= 0 {
		t.Fatalf("expected an ordinary test failure exit, got %v\n%s", err, output)
	}
	return exit.ExitCode()
}

func checkRustCases(t *testing.T, report junitSuite, expected map[string]string) {
	t.Helper()
	if len(report.Cases) != len(expected) {
		t.Errorf("JUnit has %d testcases, want %d: %+v", len(report.Cases), len(expected), report.Cases)
	}
	for name, result := range expected {
		item := report.caseNamed(name)
		if item == nil {
			t.Errorf("JUnit missing testcase %q: %+v", name, report.Cases)
			continue
		}
		if item.state() != result || strings.TrimSpace(item.Classname) == "" {
			t.Errorf("JUnit testcase %q needs result %q and a classname: %+v", name, result, item)
		}
		if seconds, err := strconv.ParseFloat(item.Time, 64); err != nil || math.IsNaN(seconds) || math.IsInf(seconds, 0) || seconds < 0 {
			t.Errorf("JUnit testcase %q has invalid duration %q", name, item.Time)
		}
	}
}

func Test_AST_083_RustProjectBoundaries(t *testing.T) {
	recipe := additionalRecipe(t, rustRecipeName)
	requireRustTools(t)
	w := newRustWorkspace(t, recipe)
	w.write("packages/alpha/Cargo.toml", `
[package]
name = "fixture-engine"
version = "0.1.0"
edition = "2021"

[dependencies]
ledger = { package = "fixture-ledger", path = "../beta" }
`)
	w.write("packages/beta/Cargo.toml", `
[package]
name = "fixture-ledger"
version = "0.1.0"
edition = "2021"
`)
	w.write("packages/alpha/src/lib.rs", "pub fn api() -> u8 { ledger::api() }\n")
	w.write("packages/beta/src/lib.rs", "pub fn api() -> u8 { 7 }\n")
	w.write("packages/beta/tests/support/mod.rs", "pub const EXPECTED: u8 = 7;\n")
	w.write("packages/beta/tests/public.rs", `
mod support;
#[test]
fn BET001PublicAPI() { assert_eq!(fixture_ledger::api(), support::EXPECTED); }
`)

	// First permit the Cargo edge and a helper compiled beneath the tests directory.
	w.graph([]string{"beta"}, "tests/**", recipe.ModuleDefaults.Interface)
	if _, output, err := w.hook("boundaries", ""); err != nil {
		t.Fatalf("declared Cargo edge and local test helper rejected: %v\n%s", err, output)
	}
	query, err := os.ReadFile(filepath.Join(w.root, "modules-query.log"))
	if err != nil || !containsString(strings.Split(string(query), "\n"), "modules --json") {
		t.Errorf("boundaries did not query FIREWEED_BIN modules --json: %v, log %q", err, query)
	}

	w.graph(nil, "tests/**", recipe.ModuleDefaults.Interface)
	_, output, err := w.hook("boundaries", "")
	if !rustBoundaryLine(output, "alpha", "beta", "fixture-ledger") || hasBoundaryLine(output, "beta") {
		t.Errorf("expected the undeclared Cargo edge attributed to alpha: %v\n%s", err, output)
	}
	w.graph([]string{"beta"}, "tests/**", recipe.ModuleDefaults.Interface)
	w.write("packages/beta/src/private_fixture.rs", "pub const VALUE: u8 = 7;\n")
	w.write("packages/beta/tests/reach_outside.rs", `
#[path = "../src/private_fixture.rs"]
mod private_fixture;
#[test]
fn BET001PrivateSource() { assert_eq!(private_fixture::VALUE, 7); }
`)
	_, output, err = w.hook("boundaries", "")
	if !rustBoundaryLine(output, "beta", "private_fixture.rs", "reach_outside") || hasBoundaryLine(output, "alpha") {
		t.Errorf("expected the source compiled from outside tests attributed to beta: %v\n%s", err, output)
	}
}

func rustBoundaryLine(output, module string, details ...string) bool {
	for _, line := range strings.Split(output, "\n") {
		if !strings.HasPrefix(line, module+":") {
			continue
		}
		for _, detail := range details {
			if strings.Contains(line, detail) {
				return true
			}
		}
	}
	return false
}

func Test_AST_084_RustDoctorCanaryMap(t *testing.T) {
	canaries := readExtraCanaries(t, additionalRecipe(t, rustRecipeName))
	if canaries.Version != 1 {
		t.Errorf("canary map version = %d, want 1", canaries.Version)
	}
	for name, files := range map[string]map[string]string{
		"baseline": canaries.Baseline, "undeclared": canaries.Undeclared,
		"internal_eval": canaries.InternalEval, "failing_eval": canaries.FailingEval, "missing_id": canaries.MissingID,
	} {
		if len(files) == 0 {
			t.Errorf("canary %s has no entries", name)
		}
		for path, body := range files {
			clean := filepath.Clean(path)
			if path == "" || filepath.IsAbs(path) || clean == ".." || strings.HasPrefix(clean, "../") || strings.TrimSpace(body) == "" {
				t.Errorf("canary %s has invalid entry %q", name, path)
			}
		}
	}
}

func Test_AST_084_RustDoctorDetectionAndRecovery(t *testing.T) {
	recipe := additionalRecipe(t, rustRecipeName)
	requireRustTools(t)
	w := newRustWorkspace(t, recipe)
	canaries := readExtraCanaries(t, recipe)
	for _, module := range []struct{ name, id string }{{"alpha", "ALC-001"}, {"beta", "BET-001"}} {
		w.apply(canaries.Baseline, module.name)
		spec, err := os.ReadFile(filepath.Join(w.root, "packages", module.name, "SPEC.md"))
		if err != nil {
			t.Fatal(err)
		}
		doc, err := contracts.ParseDocument(string(spec))
		if err != nil {
			t.Fatal(err)
		}
		section, _ := contracts.Section(doc.Body, "Specs")
		items, err := contracts.ParseItems(section)
		if err != nil || len(items) != 1 || items[0].ID != module.id {
			t.Fatalf("canary baseline for %s must declare %s: %+v, %v", module.name, module.id, items, err)
		}
	}
	checkBaseline := func(t *testing.T, w *extraWorkspace) {
		t.Helper()
		for _, module := range []struct{ name, id string }{{"alpha", "ALC-001"}, {"beta", "BET-001"}} {
			report, output, err := w.hook("eval", module.name)
			if err != nil || !rustLinkedCase(report, module.id, "pass") || report.hasFailure() || report.hasUnlinked(module.id) {
				t.Errorf("%s baseline needs a passing, covered eval: %v\n%s\n%+v", module.name, err, output, report.Cases)
			}
		}
		_, output, err := w.hook("boundaries", "")
		if err != nil || hasBoundaryLine(output, "alpha") || hasBoundaryLine(output, "beta") {
			t.Errorf("baseline boundaries must pass: %v\n%s", err, output)
		}
	}
	checkBaseline(t, w)
	for _, canary := range []struct {
		name, module string
		files        map[string]string
	}{
		{"undeclared", "alpha", canaries.Undeclared},
		{"internal_eval", "beta", canaries.InternalEval},
		{"failing_eval", "alpha", canaries.FailingEval},
		{"missing_id", "alpha", canaries.MissingID},
	} {
		t.Run(canary.name, func(t *testing.T) {
			w := *w
			w.t = t
			paths := w.apply(canary.files, canary.module)
			switch canary.name {
			case "undeclared", "internal_eval":
				_, output, err := w.hook("boundaries", "")
				if !hasBoundaryLine(output, canary.module) {
					t.Errorf("boundaries missed %s canary in %s: %v\n%s", canary.name, canary.module, err, output)
				}
				if canary.name == "internal_eval" && !rustBoundaryLine(strings.ToLower(output), canary.module, "interface") {
					t.Errorf("internal_eval needs a module-prefixed interface violation for Doctor: %s", output)
				}
			case "failing_eval":
				report, output, err := w.hook("eval", canary.module)
				if err == nil || !rustLinkedCase(report, "ALC-001", "fail") {
					t.Errorf("canary did not cause a spec-linked failure: %v\n%s\n%+v", err, output, report.Cases)
				}
			case "missing_id":
				report, output, err := w.hook("eval", canary.module)
				if err != nil || !rustUnmappedCanary(report, canary.files) {
					t.Errorf("canary did not report an unmapped eval: %v\n%s\n%+v", err, output, report.Cases)
				}
			}
			w.remove(paths)
			checkBaseline(t, &w)
		})
	}
}

func rustLinkedCase(report junitSuite, id, result string) bool {
	for _, c := range report.Cases {
		if c.state() == result && contracts.MatchesID(id, c.Name, c.Classname) {
			return true
		}
	}
	return false
}

func rustUnmappedCanary(report junitSuite, files map[string]string) bool {
	for _, c := range report.Cases {
		if c.state() != "pass" || contracts.MatchesID("ALC-001", c.Name, c.Classname) {
			continue
		}
		parts := strings.Split(c.Name, "::")
		name := parts[len(parts)-1]
		for _, body := range files {
			if name != "" && strings.Contains(body, name) {
				return true
			}
		}
	}
	return false
}

func requireRustTools(t *testing.T) {
	t.Helper()
	for _, args := range [][]string{
		{"rustc", "--version"}, {"cargo", "--version"}, {"cargo", "nextest", "--version"}, {"python3", "--version"},
	} {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		output, err := exec.CommandContext(ctx, args[0], args[1:]...).CombinedOutput()
		cancel()
		if err != nil {
			t.Skipf("Rust recipe prerequisite %s unavailable: %v\n%s", strings.Join(args, " "), err, output)
		}
	}
	t.Setenv("CARGO_NET_OFFLINE", "true")
}

func newRustWorkspace(t *testing.T, recipe assets.Recipe) *extraWorkspace {
	t.Helper()
	w := &extraWorkspace{t: t, root: t.TempDir(), recipe: recipe}
	t.Setenv("CARGO_TARGET_DIR", filepath.Join(w.root, "target"))
	for path, body := range recipe.Files {
		w.write(path, body)
		if target, ok := strings.CutPrefix(path, moduleTemplateDir); ok {
			for _, module := range []string{"alpha", "beta"} {
				w.write(filepath.Join("packages", module, strings.TrimSuffix(target, ".tmpl")), renderExtra(body, module))
			}
		}
	}
	w.graph(nil, "tests/**", recipe.ModuleDefaults.Interface)
	if _, output, err := w.hook("setup", ""); err != nil {
		t.Fatalf("Rust setup hook failed on the rendered Cargo workspace: %v\n%s", err, output)
	}
	return w
}
