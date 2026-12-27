package engine

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/lurkshark/fireweed/packages/assets"
	"github.com/lurkshark/fireweed/packages/checks/model"
	"github.com/lurkshark/fireweed/packages/contracts"
	"github.com/lurkshark/fireweed/packages/gitstore"
	"github.com/lurkshark/fireweed/packages/project"
	"gopkg.in/yaml.v3"
)

const doctorReply = "FIREWEED_DOCTOR_OK"

var canaryCaseToken = regexp.MustCompile(`Test_[A-Za-z0-9_]+|[A-Za-z][A-Za-z0-9]*-[0-9]+`)

const doctorBlock = "<!-- fireweed:start -->\nThis project uses fireweed. Specs and change files are the source of truth.\nRun `fireweed playbook author-change` before authoring changes and\n`fireweed context <change>` before each step.\n<!-- fireweed:end -->"

type doctorCanaries struct {
	Version      int               `yaml:"version"`
	Baseline     map[string]string `yaml:"baseline"`
	Undeclared   map[string]string `yaml:"undeclared"`
	InternalEval map[string]string `yaml:"internal_eval"`
	FailingEval  map[string]string `yaml:"failing_eval"`
	MissingID    map[string]string `yaml:"missing_id"`
}

type doctorState struct {
	ctx           context.Context
	req           model.DoctorRequest
	report        model.DoctorReport
	root          string
	snapshot      project.Snapshot
	buildPolicy   project.BuildPolicy
	buildRedactor *strings.Replacer
	cachePath     string
	cacheSandbox  model.DoctorCheck
	canaries      doctorCanaries
	names         [2]string
	dirs          [2]string
	prefixes      [2]string
	goModule      string
}

func (d *doctorState) issue(code, msg, path string, warning bool) {
	if code == "C15" {
		msg = d.redactBuildValues(msg)
	}
	d.report.Diagnostics = append(d.report.Diagnostics, project.Diagnostic{Code: code, Message: msg, Path: path, Warning: warning})
}
func (d *doctorState) check(name, module string, ok bool, detail string) {
	d.report.Checks = append(d.report.Checks, model.DoctorCheck{Name: name, Module: module, Passed: ok, Detail: detail})
}
func (d *doctorState) fail(name, module, hook, detail string) {
	d.check(name, module, false, detail)
	if hook == "boundaries" {
		hook = "boundary hook"
	}
	d.issue("C14", name+" "+hook+": "+detail, "", false)
}

func Doctor(ctx context.Context, request model.DoctorRequest) (report model.DoctorReport) {
	if ctx == nil {
		ctx = context.Background()
	}
	d := &doctorState{ctx: ctx, req: request, root: request.Root}
	d.report.Diagnostics = append(d.report.Diagnostics, project.Check(request.Root)...)
	for _, v := range d.report.Diagnostics {
		if !v.Warning {
			return d.report
		}
	}
	d.guidance()
	repo, err := gitstore.Inspect(request.Root)
	if err != nil {
		d.issue("C14", "scratch worktree: "+err.Error(), "", false)
		return d.report
	}
	snapshot, err := project.Load(request.Root)
	if err != nil {
		d.issue("C14", "project: "+err.Error(), "", false)
		return d.report
	}
	d.snapshot = snapshot
	d.boundaryWarnings(snapshot)
	d.buildPolicy, err = project.ResolveBuildPolicy(snapshot.Config)
	if err != nil {
		d.issue("C14", "Check the build policy in fireweed.yaml. "+err.Error(), "", false)
		return d.report
	}
	d.buildRedactor = buildValueRedactor(d.buildPolicy.Env)
	if d.buildPolicy.Cache != nil {
		d.cacheSandbox = model.DoctorCheck{Name: doctorCacheSandbox, Detail: "untested (worker probe did not run)"}
		if request.NoAgent {
			d.cacheSandbox.Detail = "untested (--no-agent)"
		}
		defer func() { report.Checks = append(report.Checks, d.cacheSandbox) }()
	}
	release, ok := d.preflightCache(snapshot.Root)
	if !ok {
		return d.report
	}
	if release != nil {
		defer func() {
			if err := release(); err != nil {
				report.Diagnostics = append(report.Diagnostics, project.Diagnostic{Code: "C14", Message: d.redactBuildValues(err.Error())})
			}
		}()
	}
	if err = d.readRecipe(request.Root); err != nil {
		d.issue("C14", err.Error(), "", false)
		return d.report
	}
	base := filepath.Join(repo.CommonDir, "fireweed", "worktrees")
	if err = os.MkdirAll(base, 0755); err != nil {
		d.issue("C14", "scratch worktree: "+err.Error(), "", false)
		return d.report
	}
	id, err := randomHex(8)
	if err != nil {
		d.issue("C14", "scratch worktree: "+err.Error(), "", false)
		return d.report
	}
	scratch := filepath.Join(base, "doctor-"+id)
	if _, err = d.git(request.Root, "worktree", "add", "--detach", scratch, repo.Head); err != nil {
		d.issue("C14", "scratch worktree: "+err.Error(), "", false)
		return d.report
	}
	defer func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if _, e := d.gitWithContext(cleanupCtx, request.Root, "worktree", "remove", "--force", scratch); e != nil {
			d.issue("C14", "scratch cleanup: "+e.Error(), "", false)
		}
		_ = os.RemoveAll(scratch)
	}()
	if err = d.copyCurrent(request.Root, scratch); err != nil {
		d.issue("C14", "scratch copy: "+err.Error(), "", false)
		return d.report
	}
	d.root = scratch
	setup := mapValue(snapshot.Config, "hooks")["setup"]
	if setup != nil {
		setupSnapshot := snapshot
		setupSnapshot.Root = scratch
		p, e := runHook(ctx, setupSnapshot, setup, nil, request.Bin, request.Timeout)
		if e != nil || p.ExitCode != 0 {
			d.fail("setup", "", "setup", fmt.Sprintf("hook %v: %v; exit %d; %s %s", setup, e, p.ExitCode, p.Stdout, p.Stderr))
			return d.report
		}
	}
	if err = d.renderModules(); err != nil {
		d.issue("C14", err.Error(), "", false)
		return d.report
	}
	d.probeHooks()
	if !request.NoAgent {
		d.probeAgents(request.Root, repo.CommonDir)
	}
	return d.report
}

func randomHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
func (d *doctorState) git(root string, args ...string) (gitstore.Result, error) {
	return d.gitWithContext(d.ctx, root, args...)
}
func (d *doctorState) gitWithContext(ctx context.Context, root string, args ...string) (gitstore.Result, error) {
	argv := append([]string{"git", "-C", root, "-c", "core.hooksPath=/dev/null"}, args...)
	p, e := gitstore.Run(ctx, gitstore.Request{Args: argv, Timeout: 30 * time.Second, Env: map[string]string{"GIT_NO_LAZY_FETCH": "1", "GIT_TERMINAL_PROMPT": "0"}})
	if e != nil {
		return p, fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), e, p.Stderr)
	}
	return p, nil
}
func (d *doctorState) copyCurrent(src, dst string) error {
	p, err := d.git(src, "ls-files", "-co", "--exclude-standard", "-z")
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, rel := range strings.Split(p.Stdout, "\x00") {
		if rel == "" || seen[rel] {
			continue
		}
		seen[rel] = true
		from := filepath.Join(src, filepath.FromSlash(rel))
		to := filepath.Join(dst, filepath.FromSlash(rel))
		info, e := os.Lstat(from)
		if os.IsNotExist(e) {
			_ = os.RemoveAll(to)
			continue
		}
		if e != nil {
			return e
		}
		if e = os.MkdirAll(filepath.Dir(to), 0755); e != nil {
			return e
		}
		_ = os.RemoveAll(to)
		if info.Mode()&os.ModeSymlink != 0 {
			target, e := os.Readlink(from)
			if e != nil {
				return e
			}
			if e = os.Symlink(target, to); e != nil {
				return e
			}
			continue
		}
		if !info.Mode().IsRegular() {
			continue
		}
		in, e := os.Open(from)
		if e != nil {
			return e
		}
		out, e := os.OpenFile(to, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, info.Mode().Perm())
		if e != nil {
			in.Close()
			return e
		}
		_, e = io.Copy(out, in)
		ce := out.Close()
		in.Close()
		if e != nil {
			return e
		}
		if ce != nil {
			return ce
		}
	}
	return nil
}
func (d *doctorState) readRecipe(root string) error {
	templateDir := filepath.Join(root, ".fireweed", "templates", "module")
	entries, err := os.ReadDir(templateDir)
	if err != nil {
		return fmt.Errorf("module template %s: %w", templateDir, err)
	}
	hasSpec := false
	for _, entry := range entries {
		if entry.Name() == "SPEC.md" {
			hasSpec = true
		}
	}
	if !hasSpec {
		return fmt.Errorf("module template SPEC.md missing")
	}
	data, err := os.ReadFile(filepath.Join(root, ".fireweed", "canaries", "canaries.yaml"))
	if err != nil {
		return fmt.Errorf("canary canaries.yaml: %w", err)
	}
	if err = yaml.Unmarshal(data, &d.canaries); err != nil {
		return fmt.Errorf("canary canaries.yaml: %w", err)
	}
	if d.canaries.Version != 1 {
		return fmt.Errorf("canary canaries.yaml version must be 1")
	}
	for _, v := range []struct {
		name  string
		files map[string]string
	}{{"baseline", d.canaries.Baseline}, {"undeclared", d.canaries.Undeclared}, {"internal_eval", d.canaries.InternalEval}, {"failing_eval", d.canaries.FailingEval}, {"missing_id", d.canaries.MissingID}} {
		if len(v.files) == 0 {
			return fmt.Errorf("canary %s map missing or empty in canaries.yaml", v.name)
		}
		for name := range v.files {
			if !safeCanaryPath(name) {
				return fmt.Errorf("canary %s path %q invalid", v.name, name)
			}
		}
	}
	data, err = os.ReadFile(filepath.Join(root, "go.mod"))
	if err == nil {
		for _, line := range strings.Split(string(data), "\n") {
			fields := strings.Fields(line)
			if len(fields) >= 2 && fields[0] == "module" {
				d.goModule = strings.Trim(fields[1], "\"")
				break
			}
		}
	}
	return nil
}
func safeCanaryPath(name string) bool {
	return name != "" && !filepath.IsAbs(name) && filepath.Clean(name) != ".." && !strings.HasPrefix(filepath.Clean(name), ".."+string(filepath.Separator))
}
func renderDoctorText(s string, v map[string]string) string {
	for k, x := range v {
		s = strings.ReplaceAll(s, "{{"+k+"}}", x)
	}
	return s
}
func (d *doctorState) writeMap(dir string, files map[string]string, values map[string]string) ([]string, error) {
	var paths []string
	keys := make([]string, 0, len(files))
	for k := range files {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, name := range keys {
		if !safeCanaryPath(name) {
			return nil, fmt.Errorf("invalid canary path %s", name)
		}
		path := filepath.Join(d.root, dir, filepath.FromSlash(strings.TrimSuffix(name, ".tmpl")))
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			return nil, err
		}
		if err := os.WriteFile(path, []byte(renderDoctorText(files[name], values)), 0644); err != nil {
			return nil, err
		}
		paths = append(paths, path)
	}
	return paths, nil
}
func (d *doctorState) renderModules() error {
	templateDir := filepath.Join(d.root, ".fireweed", "templates", "module")
	templates := map[string]string{}
	err := filepath.WalkDir(templateDir, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(templateDir, path)
		if err != nil {
			return err
		}
		if !entry.Type().IsRegular() {
			return fmt.Errorf("module template %s is not a regular file", rel)
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("module template %s: %w", rel, err)
		}
		templates[filepath.ToSlash(rel)] = string(b)
		return nil
	})
	if err != nil {
		return fmt.Errorf("module template: %w", err)
	}
	for i := 0; i < 2; i++ {
		id, err := randomHex(5)
		if err != nil {
			return err
		}
		d.names[i] = "doctor" + id
		d.prefixes[i] = "DOC" + strings.ToUpper(id)
		d.dirs[i] = filepath.ToSlash(filepath.Join("packages", d.names[i]))
	}
	for i := 0; i < 2; i++ {
		v := map[string]string{"name": d.names[i], "prefix": d.prefixes[i], "package": d.names[i], "go_module": d.goModule, "module_dir": d.dirs[i], "other_dir": d.dirs[1-i]}
		if _, err := d.writeMap(d.dirs[i], templates, v); err != nil {
			return fmt.Errorf("module template: %w", err)
		}
		original, err := os.ReadFile(filepath.Join(d.root, d.dirs[i], "SPEC.md"))
		if err != nil {
			return fmt.Errorf("module template SPEC.md: %w", err)
		}
		if _, err := contracts.ParseDocument(string(original)); err != nil {
			return fmt.Errorf("module template SPEC.md malformed: %w", err)
		}
		if _, err := d.writeMap(d.dirs[i], d.canaries.Baseline, v); err != nil {
			return fmt.Errorf("canary baseline: %w", err)
		}
		b, err := os.ReadFile(filepath.Join(d.root, d.dirs[i], "SPEC.md"))
		if err != nil {
			return fmt.Errorf("module template SPEC.md: %w", err)
		}
		doc, err := contracts.ParseDocument(string(b))
		if err != nil {
			return fmt.Errorf("module template SPEC.md malformed: %w", err)
		}
		if doc.Frontmatter["name"] != d.names[i] || doc.Frontmatter["id_prefix"] != d.prefixes[i] {
			return fmt.Errorf("module template SPEC.md malformed identity")
		}
	}
	// Explicit paths keep the generated graph visible even when the original pattern is narrow.
	config := d.snapshot.Config
	paths := make([]any, 0, len(d.snapshot.Modules)+2)
	for _, m := range d.snapshot.Modules {
		paths = append(paths, m.Dir)
	}
	for _, dir := range d.dirs {
		paths = append(paths, dir)
	}
	config["modules"] = paths
	b, err := yaml.Marshal(config)
	if err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(d.root, "fireweed.yaml"), b, 0644); err != nil {
		return err
	}
	d.snapshot, err = project.Load(d.root)
	if err != nil {
		return fmt.Errorf("module template graph: %w", err)
	}
	return nil
}
func (d *doctorState) values(i int) map[string]string {
	return map[string]string{"name": d.names[i], "prefix": d.prefixes[i], "package": d.names[i], "go_module": d.goModule, "module_dir": d.dirs[i], "other_dir": d.dirs[1-i]}
}
func (d *doctorState) boundaryWarnings(s project.Snapshot) {
	global := mapValue(s.Config, "hooks")["boundaries"]
	configured := global != nil
	required := false
	for _, m := range s.Modules {
		if mapValue(m.Document.Frontmatter, "hooks")["boundaries"] != nil {
			configured = true
		}
		if reason := boundaryReason(m); reason != "" {
			d.issue("X03", m.Name+": boundaries opt-out: "+reason, "", true)
		} else if len(m.Zones.Disposable) > 0 {
			required = true
		}
	}
	if !configured && !required {
		d.issue("X04", "no boundary enforcement required; boundaries hook absent", "", true)
	}
}
func (d *doctorState) guidance() {
	b, err := os.ReadFile(filepath.Join(d.root, "AGENTS.md"))
	if err != nil || !strings.Contains(string(b), doctorBlock) {
		d.issue("C16", "AGENTS.md managed block is missing or stale", "AGENTS.md", true)
	}
	dir := filepath.Join(d.root, ".fireweed", "playbooks")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		name := strings.TrimSuffix(e.Name(), ".md")
		base, err := assets.Playbook(name)
		if err != nil {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		doc, err := contracts.ParseDocument(string(b))
		sum := sha256.Sum256([]byte(base))
		want := hex.EncodeToString(sum[:])
		if err != nil || doc.Frontmatter["embedded_base"] != want {
			d.issue("C16", name+" playbook embedded_base is missing or stale", filepath.Join(".fireweed", "playbooks", e.Name()), true)
		}
	}
}

type doctorVariant struct {
	name    string
	command any
	module  int
	kind    string
}

func (d *doctorState) variants(kind string) []doctorVariant {
	var out []doctorVariant
	if command := mapValue(d.snapshot.Config, "hooks")[kind]; command != nil {
		out = append(out, doctorVariant{name: "global " + kind, command: command, module: 0, kind: kind})
	}
	for _, m := range d.snapshot.Modules {
		if m.Name == d.names[0] || m.Name == d.names[1] {
			continue
		}
		if command := mapValue(m.Document.Frontmatter, "hooks")[kind]; command != nil {
			out = append(out, doctorVariant{name: m.Name + " " + kind + " override", command: command, module: 0, kind: kind})
		}
	}
	return out
}
func (d *doctorState) variantSnapshot(v doctorVariant) project.Snapshot {
	s := d.snapshot
	s.Modules = append([]project.Module(nil), s.Modules...)
	s.Config = make(map[string]any, len(d.snapshot.Config))
	for k, x := range d.snapshot.Config {
		s.Config[k] = x
	}
	hooks := map[string]any{}
	for k, x := range mapValue(d.snapshot.Config, "hooks") {
		hooks[k] = x
	}
	hooks[v.kind] = nil
	if v.kind == "boundaries" {
		hooks[v.kind] = v.command
	} else if v.kind == "eval" {
		hooks[v.kind] = mapValue(d.snapshot.Config, "hooks")[v.kind]
		if hooks[v.kind] == nil {
			hooks[v.kind] = v.command
		}
	}
	s.Config["hooks"] = hooks
	for i := range s.Modules {
		if s.Modules[i].Name == d.names[v.module] {
			front := map[string]any{}
			for k, x := range s.Modules[i].Document.Frontmatter {
				front[k] = x
			}
			front["hooks"] = map[string]any{v.kind: v.command}
			s.Modules[i].Document.Frontmatter = front
			break
		}
	}
	// Other real overrides must not execute during this variant's evidence.
	for i := range s.Modules {
		if s.Modules[i].Name == d.names[0] || s.Modules[i].Name == d.names[1] {
			continue
		}
		front := map[string]any{}
		for k, x := range s.Modules[i].Document.Frontmatter {
			front[k] = x
		}
		delete(front, "hooks")
		s.Modules[i].Document.Frontmatter = front
	}
	return s
}
func (d *doctorState) evalClean(s project.Snapshot, module string) error {
	report, err := Evaluate(d.ctx, model.HookRequest{Snapshot: s, Module: module, Bin: d.req.Bin, Timeout: d.req.Timeout})
	if err != nil {
		return fmt.Errorf("eval: %w", err)
	}
	if report.HookExit != 0 {
		return fmt.Errorf("eval exit %d: %s %s", report.HookExit, report.Stdout, report.Stderr)
	}
	m := project.Module{}
	for _, x := range s.Modules {
		if x.Name == module {
			m = x
			break
		}
	}
	specs, err := moduleSpecs(m)
	if err != nil {
		return fmt.Errorf("eval specs: %w", err)
	}
	if err = RequireCoverage(report, specs); err != nil {
		return fmt.Errorf("eval coverage: %w", err)
	}
	if err = RequirePass(report, specs); err != nil {
		return fmt.Errorf("eval: %w", err)
	}
	return nil
}
func (d *doctorState) boundaryClean(s project.Snapshot) error {
	ds, err := Boundaries(d.ctx, model.BoundaryRequest{Snapshot: s, Bin: d.req.Bin, Timeout: d.req.Timeout})
	if err != nil {
		return fmt.Errorf("boundaries: %w: %v", err, ds)
	}
	return nil
}
func (d *doctorState) crossClean(canary string, evals, bounds []doctorVariant) error {
	if len(evals) > 0 {
		v := evals[0]
		s := d.variantSnapshot(v)
		for _, module := range d.names {
			if err := d.evalClean(s, module); err != nil {
				return fmt.Errorf("%s (%s): %w", canary, v.name, err)
			}
		}
	}
	if len(bounds) > 0 {
		v := bounds[0]
		if err := d.boundaryClean(d.variantSnapshot(v)); err != nil {
			return fmt.Errorf("%s (%s): %w", canary, v.name, err)
		}
	}
	return nil
}
func (d *doctorState) probeHooks() {
	evals := d.variants("eval")
	bounds := d.variants("boundaries")
	// Probe variants supply temporary hooks, so check required coverage on the
	// real modules before those hooks can mask a missing configuration.
	real := d.snapshot
	real.Modules = nil
	globalBoundary := mapValue(real.Config, "hooks")["boundaries"]
	missingBoundary := false
	for _, m := range d.snapshot.Modules {
		if m.Name == d.names[0] || m.Name == d.names[1] {
			continue
		}
		real.Modules = append(real.Modules, m)
		if globalBoundary == nil && mapValue(m.Document.Frontmatter, "hooks")["boundaries"] == nil && len(m.Zones.Disposable) > 0 && boundaryReason(m) == "" {
			missingBoundary = true
		}
	}
	if missingBoundary {
		ds, err := Boundaries(d.ctx, model.BoundaryRequest{Snapshot: real, Bin: d.req.Bin, Timeout: d.req.Timeout})
		for _, diagnostic := range ds {
			if !diagnostic.Warning {
				d.report.Diagnostics = append(d.report.Diagnostics, diagnostic)
			}
		}
		d.fail("baseline boundaries", "", "boundary hook", fmt.Sprintf("required hook missing: %v", err))
		for _, name := range []string{"undeclared", "internal_eval"} {
			d.fail(name, "", "boundary hook", "skipped after missing required boundary hook")
		}
		return
	}
	for _, v := range evals {
		s := d.variantSnapshot(v)
		label := "baseline " + v.name
		if err := d.evalClean(s, d.names[0]); err != nil {
			d.fail(label, d.names[0], "eval", err.Error())
			for _, name := range []string{"failing_eval", "missing_id"} {
				d.fail(name+" "+v.name, d.names[0], "eval", "skipped after failed baseline")
			}
			continue
		}
		d.check(label, d.names[0], true, "eval and coverage pass")
		for _, c := range []struct {
			name  string
			files map[string]string
		}{{"failing_eval", d.canaries.FailingEval}, {"missing_id", d.canaries.MissingID}} {
			if err := d.crossClean(c.name, evals, bounds); err != nil {
				d.fail(label, d.names[0], "eval", err.Error())
				continue
			}
			d.probeEval(s, v, c.name, c.files)
			if err := d.crossClean(c.name, evals, bounds); err != nil {
				d.fail("recovery "+v.name, d.names[0], "eval", err.Error())
			}
		}
	}
	for _, v := range bounds {
		s := d.variantSnapshot(v)
		label := "baseline " + v.name
		if err := d.boundaryClean(s); err != nil {
			d.fail(label, d.names[0], "boundaries", err.Error())
			for _, c := range []struct{ name, module string }{{"undeclared", d.names[0]}, {"internal_eval", d.names[1]}} {
				d.fail(c.name+" "+v.name, c.module, "boundaries", "skipped after failed baseline")
			}
			continue
		}
		d.check(label, d.names[0], true, "boundaries pass")
		for _, c := range []struct {
			name   string
			files  map[string]string
			module int
		}{{"undeclared", d.canaries.Undeclared, 0}, {"internal_eval", d.canaries.InternalEval, 1}} {
			if err := d.crossClean(c.name, evals, bounds); err != nil {
				d.fail(label, d.names[c.module], "boundary hook", err.Error())
				continue
			}
			d.probeBoundary(s, v, c.name, c.files, c.module)
			if err := d.crossClean(c.name, evals, bounds); err != nil {
				d.fail("recovery "+v.name, d.names[c.module], "boundary hook", err.Error())
			}
		}
	}
	if len(evals) == 0 {
		d.issue("C14", "eval hook missing for canaries", "", false)
	}
}
func (d *doctorState) plant(name string, i int, files map[string]string) ([]string, error) {
	paths, err := d.writeMap(d.dirs[i], files, d.values(i))
	if err != nil {
		return nil, fmt.Errorf("%s canary: %w", name, err)
	}
	return paths, nil
}
func removeCanary(paths []string) {
	for _, p := range paths {
		_ = os.Remove(p)
	}
}
func (d *doctorState) probeEval(s project.Snapshot, v doctorVariant, name string, files map[string]string) {
	module := d.names[0]
	label := name + " " + v.name
	paths, err := d.plant(name, 0, files)
	if err != nil {
		d.fail(label, module, "eval", err.Error())
		return
	}
	report, e := Evaluate(d.ctx, model.HookRequest{Snapshot: s, Module: module, Bin: d.req.Bin, Timeout: d.req.Timeout})
	detected := false
	switch name {
	case "failing_eval":
		if e == nil && report.HookExit != 0 {
			for _, c := range report.Cases {
				if c.Result == "fail" {
					for _, id := range c.IDs {
						if id == d.prefixes[0]+"-001" {
							detected = true
						}
					}
				}
			}
		}
	case "missing_id":
		code, _, coded := contracts.ErrorCode(e)
		var unmapped unmappedCaseError
		if coded && code == "C11" && errors.As(e, &unmapped) {
			for path, body := range files {
				if matchesMissingIDCanary(path, renderDoctorText(body, d.values(0)), unmapped.name) {
					detected = true
					break
				}
			}
		}
	}
	if !detected {
		d.fail(label, module, "eval", fmt.Sprintf("missed %s canary: report=%+v error=%v", name, report, e))
	} else {
		d.check(label, module, true, "eval detected "+name)
	}
	removeCanary(paths)
	recovery := "recovery " + v.name
	if err := d.evalClean(s, module); err != nil {
		d.fail(recovery, module, "eval", name+": "+err.Error())
	} else {
		d.check(recovery, module, true, name+": eval and coverage pass")
	}
}

func matchesMissingIDCanary(path, body, name string) bool {
	path = strings.TrimSuffix(path, ".tmpl")
	if !strings.HasSuffix(path, ".go") {
		for _, match := range canaryCaseToken.FindAllString(body, -1) {
			if strings.Contains(name, match) {
				return true
			}
		}
		return false
	}

	// Go reports subtests under the top-level test name, separated by a slash.
	testName, _, _ := strings.Cut(name, "/")
	suffix, isTest := strings.CutPrefix(testName, "Test")
	first, _ := utf8.DecodeRuneInString(suffix)
	if !isTest || unicode.IsLower(first) || !strings.HasSuffix(path, "_test.go") {
		return false
	}
	file, err := parser.ParseFile(token.NewFileSet(), path, body, parser.SkipObjectResolution)
	if err != nil {
		return false
	}
	for _, decl := range file.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv == nil && fn.Name.Name == testName {
			return true
		}
	}
	return false
}

func (d *doctorState) probeBoundary(s project.Snapshot, v doctorVariant, name string, files map[string]string, i int) {
	module := d.names[i]
	label := name + " " + v.name
	paths, err := d.plant(name, i, files)
	if err != nil {
		d.fail(label, module, "boundaries", err.Error())
		return
	}
	ds, e := Boundaries(d.ctx, model.BoundaryRequest{Snapshot: s, Bin: d.req.Bin, Timeout: d.req.Timeout})
	detected := false
	for _, diag := range ds {
		if diag.Code != "X01" || !strings.HasPrefix(diag.Message, module+":") {
			continue
		}
		lower := strings.ToLower(diag.Message)
		if name == "undeclared" || strings.Contains(lower, "interface") || strings.Contains(lower, "retained interface") {
			detected = true
		}
	}
	if !detected {
		d.fail(label, module, "boundaries", fmt.Sprintf("missed %s canary: diagnostics=%v error=%v", name, ds, e))
	} else {
		d.check(label, module, true, "boundaries detected "+name)
	}
	removeCanary(paths)
	recovery := "recovery " + v.name
	if err := d.boundaryClean(s); err != nil {
		d.fail(recovery, module, "boundaries", name+": "+err.Error())
	} else {
		d.check(recovery, module, true, name+": boundaries pass")
	}
}
func agentArgs(command any, values map[string]string) ([]string, error) {
	replace := func(s string, quote bool) string {
		return agentPlaceholder.ReplaceAllStringFunc(s, func(token string) string {
			v := values[strings.Trim(token, "{}")]
			if quote {
				v = shellQuote(v)
			}
			return v
		})
	}
	switch v := command.(type) {
	case string:
		if strings.TrimSpace(v) == "" {
			return nil, errors.New("empty agent command")
		}
		return []string{"sh", "-c", replace(v, true)}, nil
	case []any:
		args := make([]string, len(v))
		for i, x := range v {
			s, ok := x.(string)
			if !ok {
				return nil, errors.New("agent argv contains non-string")
			}
			args[i] = replace(s, false)
		}
		if len(args) == 0 || args[0] == "" {
			return nil, errors.New("empty agent command")
		}
		return args, nil
	case []string:
		args := make([]string, len(v))
		for i, s := range v {
			args[i] = replace(s, false)
		}
		if len(args) == 0 || args[0] == "" {
			return nil, errors.New("empty agent command")
		}
		return args, nil
	default:
		return nil, fmt.Errorf("invalid agent command %T", command)
	}
}

var agentPlaceholder = regexp.MustCompile(`\{(?:prompt|prompt_file|git_common_dir)\}`)

func (d *doctorState) probeAgents(projectRoot, common string) {
	projectRoot, err := filepath.Abs(projectRoot)
	if err != nil {
		d.issue("C15", "doctor agent log root: "+err.Error(), "", false)
		return
	}
	run, err := randomHex(16)
	if err != nil {
		d.issue("C15", "doctor agent log run: "+err.Error(), "", false)
		return
	}
	logDir := filepath.Join(projectRoot, ".fireweed", "runs", run)
	if err := os.MkdirAll(logDir, 0755); err != nil {
		d.issue("C15", "doctor agent log directory: "+err.Error(), "", false)
		return
	}
	config := d.snapshot.Config
	wrap := mapValue(config, "agent")["wrap"]
	for _, role := range []string{"worker", "audit"} {
		profile, err := project.ResolveAgentProfile(config, role, "")
		if err != nil {
			detail := fmt.Sprintf("%s agent selection: %v", role, err)
			d.check(role, "", false, d.redactBuildValues(detail))
			d.issue("C15", detail, "", false)
			continue
		}
		if profile.UsesWorkerDefault {
			d.issue("C15", "audit inherits agent.default; shared-command blind spot", "", true)
		}
		digest, transportErr := d.probePromptTransport(profile, wrap, common)
		shortErr := d.probeAgent(role, profile, wrap, common, logDir)
		d.reportPromptTransport(role, profile.Transport, digest, transportErr, errors.Is(shortErr, syscall.E2BIG))
	}
}

func (d *doctorState) probeAgent(name string, profile project.AgentProfile, wrap any, common, logDir string) error {
	prompt := "Reply with exactly " + doctorReply
	var marker string
	if name == "worker" && d.buildPolicy.Cache != nil {
		var instruction string
		marker, instruction = d.workerCacheChallenge(filepath.Base(logDir))
		prompt += instruction
		defer os.Remove(marker)
	}
	probe, err := d.prepareAgentProbe(profile, wrap, common, prompt)
	display := fmt.Sprint(profile.Command)
	if err != nil {
		d.check(name, "", false, d.redactBuildValues(err.Error()))
		d.issue("C15", name+" command "+display+": "+err.Error(), "", false)
		return err
	}
	defer probe.cleanup()
	if cache := d.buildPolicy.Cache; cache != nil {
		if name == "audit" {
			probe.request.UnsetEnv = []string{cache.Variable}
		} else {
			probe.request.Env = map[string]string{cache.Variable: d.cachePath}
		}
	}
	logPath := filepath.Join(logDir, "doctor-"+name+"-1.log")
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		d.check(name, "", false, "agent log: "+d.redactBuildValues(err.Error()))
		d.issue("C15", name+" agent log: "+err.Error(), "", false)
		return err
	}
	p, e := gitstore.Run(d.ctx, probe.request)
	logErr := errors.Join(writeDoctorProbeLog(logFile, p.Stdout, p.Stderr), logFile.Close())
	detailLog := "; log: " + logPath
	ok := e == nil && p.ExitCode == 0 && strings.Contains(p.Stdout+p.Stderr, doctorReply)
	if logErr != nil {
		d.issue("C15", name+" agent log "+logPath+": "+logErr.Error(), "", false)
	}
	var cacheFailure string
	if marker != "" {
		cacheFailure = d.checkWorkerCache(marker, profile.Transport)
	}
	if ok {
		detail := "fixed reply received" + detailLog
		if logErr != nil {
			detail += "; log error: " + d.redactBuildValues(logErr.Error())
		}
		d.check(name, "", logErr == nil, detail)
	} else {
		d.check(name, "", false, d.redactBuildValues(fmt.Sprintf("exit %d: %v", p.ExitCode, e))+detailLog)
	}
	if !ok || cacheFailure != "" {
		kind := "cache check failed"
		if !ok {
			kind = "command failure"
			tail := strings.ToLower(finalLines(20, p.Stdout, p.Stderr))
			for _, pattern := range doctorStringList(d.snapshot.Config["limit_patterns"]) {
				if pattern != "" && strings.Contains(tail, strings.ToLower(pattern)) {
					kind = "usage limit"
					break
				}
			}
		}
		message := fmt.Sprintf("%s %s: %s; exit %d; %v", name, kind, display, p.ExitCode, e)
		if cacheFailure != "" {
			message += ". " + cacheFailure
		}
		tail := finalLines(20, d.redactBuildValues(p.Stdout), d.redactBuildValues(p.Stderr))
		d.issue("C15", message+"\n"+tail, "", false)
	}
	return e
}
func writeDoctorProbeLog(file *os.File, stdout, stderr string) error {
	if _, err := fmt.Fprintf(file, "stdout %d bytes\n", len(stdout)); err != nil {
		return err
	}
	if _, err := io.WriteString(file, stdout); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(file, "\nstderr %d bytes\n", len(stderr)); err != nil {
		return err
	}
	if _, err := io.WriteString(file, stderr); err != nil {
		return err
	}
	_, err := io.WriteString(file, "\n")
	return err
}
func finalLines(n int, streams ...string) string {
	var lines []string
	for _, stream := range streams {
		if stream != "" {
			// Drop one line terminator while retaining any emitted blank lines.
			lines = append(lines, strings.Split(strings.TrimSuffix(stream, "\n"), "\n")...)
		}
	}
	return strings.Join(lines[max(0, len(lines)-n):], "\n")
}
func doctorStringList(v any) []string {
	var out []string
	switch x := v.(type) {
	case []any:
		for _, a := range x {
			if s, ok := a.(string); ok {
				out = append(out, s)
			}
		}
	case []string:
		out = append(out, x...)
	}
	return out
}
