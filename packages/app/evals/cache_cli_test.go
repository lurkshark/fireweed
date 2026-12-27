package evals_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/lurkshark/fireweed/packages/contracts"
	"github.com/lurkshark/fireweed/packages/project"
)

func cacheCLIFixture(t *testing.T, enabled bool) (bin, root, dir string) {
	t.Helper()
	bin, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("FIREWEED_APP_EVAL_CLI", "1")
	t.Setenv("FIREWEED_CACHE_CLI_VALUE", cacheCLIParent)
	root = authoringFixture(t)
	if enabled {
		appPut(t, root, "fireweed.yaml", appFixtureConfig+cacheCLIBuild)
	}
	cliGit(t, root, "init", "-q", "-b", "main")
	cliCommit(t, root, "cache CLI fixture")
	return bin, root, appNestedDir(t, root)
}

func cacheCLIAcquire(t *testing.T, root, key string) (string, func()) {
	t.Helper()
	env, release, err := project.AcquireBuildCache(root, project.BuildCachePolicy{Key: key, Variable: cacheCLIVariable})
	if err != nil || release == nil || env[cacheCLIVariable] == "" {
		t.Fatalf("acquire cache %q: %v", key, err)
	}
	releaseOnce := sync.OnceFunc(func() {
		if err := release(); err != nil {
			t.Errorf("release cache %q: %v", key, err)
		}
	})
	t.Cleanup(releaseOnce)
	return env[cacheCLIVariable], releaseOnce
}

func cacheCLICall(t *testing.T, bin, dir string, args ...string) string {
	t.Helper()
	status, out, stderr := runNextCLI(t, bin, dir, args...)
	cacheCLIPrivateOutput(t, out, stderr)
	if status != 0 || stderr != "" || strings.TrimSpace(out) == "" {
		t.Fatalf("%v: exit=%d stdout=%q stderr=%q", args, status, out, stderr)
	}
	return out
}

func cacheCLIJSONRows(t *testing.T, out string, reportActivity bool, want ...project.BuildCacheEntry) {
	t.Helper()
	env := decodeEnvelope(t, out)
	var diagnostics []json.RawMessage
	if err := json.Unmarshal(env["diagnostics"], &diagnostics); err != nil || diagnostics == nil || len(diagnostics) != 0 {
		t.Errorf("success diagnostics=%s, want no diagnostics", env["diagnostics"])
	}
	data := env["data"]
	// Accept a row array directly or inside an object with result metadata.
	if strings.HasPrefix(string(data), "{") {
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(data, &fields); err != nil {
			t.Fatal(err)
		}
		data = nil
		for _, field := range fields {
			if strings.HasPrefix(string(field), "[") {
				if data != nil {
					t.Fatalf("cache response has ambiguous result lists: %s", env["data"])
				}
				data = field
			}
		}
	}
	var rows []struct {
		Key, Path string
		Bytes     *int64
		Active    *bool
	}
	if err := json.Unmarshal(data, &rows); err != nil || rows == nil || len(rows) != len(want) {
		t.Fatalf("cache results=%s, want %d entries: %v", env["data"], len(want), err)
	}
	for _, entry := range want {
		matches := 0
		for _, row := range rows {
			if row.Key == entry.Key && row.Path == entry.Path && row.Bytes != nil && *row.Bytes == entry.Bytes &&
				(!reportActivity || row.Active != nil && *row.Active == entry.Active) {
				matches++
			}
		}
		if matches != 1 {
			t.Errorf("cache results=%s, want one row for %+v", data, entry)
		}
	}
}

func cacheCLIPlainRows(t *testing.T, out string, reportActivity bool, want ...project.BuildCacheEntry) {
	t.Helper()
	active := regexp.MustCompile(`(?i)\b(?:active|in use)\b`)
	idle := regexp.MustCompile(`(?i)\b(?:inactive|idle|active\s*[=:]\s*false|not (?:active|in use))\b`)
	for _, entry := range want {
		size := regexp.MustCompile(fmt.Sprintf(`(?i)\b(?:%d\s+(?:bytes|B)|bytes\s*[=:]?\s*%d)\b`, entry.Bytes, entry.Bytes))
		if !slices.ContainsFunc(strings.Split(out, "\n"), func(line string) bool {
			remainder := strings.ReplaceAll(line, entry.Path, "")
			state := idle.MatchString(remainder)
			if entry.Active {
				state = active.MatchString(remainder) && !state
			}
			return line != remainder && strings.Contains(remainder, entry.Key) && size.MatchString(remainder) && (!reportActivity || state)
		}) {
			t.Errorf("cache output lacks key, path, bytes or activity for %+v: %q", entry, out)
		}
	}
}

func Test_APP_188_CacheUsageAndDryRunAreReadOnly(t *testing.T) {
	bin, root, dir := cacheCLIFixture(t, true)
	activePath, _ := cacheCLIAcquire(t, root, cacheCLIKey)
	idlePath, releaseIdle := cacheCLIAcquire(t, root, "idle-build")
	releaseIdle()
	foreign := filepath.Join(filepath.Dir(idlePath), "foreign-cache")
	payloads := map[string]string{
		filepath.Join(activePath, "objects/first"):  strings.Repeat("a", 17),
		filepath.Join(activePath, "objects/second"): strings.Repeat("b", 26),
		filepath.Join(idlePath, "payload"):          strings.Repeat("c", 71),
		filepath.Join(foreign, "keep"):              "unowned data",
	}
	for path, body := range payloads {
		appPut(t, filepath.Dir(path), filepath.Base(path), body)
	}
	active := project.BuildCacheEntry{Key: cacheCLIKey, Path: activePath, Bytes: 43, Active: true}
	idle := project.BuildCacheEntry{Key: "idle-build", Path: idlePath, Bytes: 71}
	for _, tc := range []struct {
		args []string
		want []project.BuildCacheEntry
	}{
		{[]string{"cache"}, []project.BuildCacheEntry{active, idle}},
		{[]string{"cache", "clean", "--dry-run"}, []project.BuildCacheEntry{idle}},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			plain := cacheCLICall(t, bin, dir, tc.args...)
			cacheCLIPlainRows(t, plain, true, tc.want...)
			if strings.Contains(plain, foreign) || len(tc.want) == 1 && strings.Contains(plain, activePath) {
				t.Errorf("cache output lists an ineligible location: %q", plain)
			}
			cacheCLIJSONRows(t, cacheCLICall(t, bin, dir, append(slices.Clone(tc.args), "--json")...), true, tc.want...)
		})
	}
	for path, want := range payloads {
		if got := string(mustReadNextCLI(t, path)); got != want {
			t.Errorf("read-only cache command changed %s", path)
		}
	}
	if entries, err := project.BuildCacheUsage(root); err != nil || len(entries) != 2 ||
		!slices.Contains(entries, active) || !slices.Contains(entries, idle) {
		t.Errorf("usage or dry run changed cache inventory: %+v, %v", entries, err)
	}
}

func Test_APP_188_CacheEmptyAndDisabled(t *testing.T) {
	for _, tc := range []struct {
		name    string
		enabled bool
	}{{"empty", true}, {"disabled", false}} {
		t.Run(tc.name, func(t *testing.T) {
			bin, root, dir := cacheCLIFixture(t, tc.enabled)
			for _, args := range [][]string{{"cache"}, {"cache", "clean", "--dry-run"}} {
				plain := cacheCLICall(t, bin, dir, args...)
				if !regexp.MustCompile(`(?i)\b(?:empty|disabled|not configured|no\b|0\s+(?:bytes|entries|caches))`).MatchString(plain) {
					t.Errorf("%v did not report the empty or disabled cache: %q", args, plain)
				}
				cacheCLIJSONRows(t, cacheCLICall(t, bin, dir, append(slices.Clone(args), "--json")...), true)
			}
			newModuleAbsent(t, root, ".git/fireweed/cache")
		})
	}
}

func Test_APP_189_CacheCleanReportsOnlyActualRemovals(t *testing.T) {
	bin, root, dir := cacheCLIFixture(t, true)
	linked := filepath.Join(t.TempDir(), "linked")
	cliGit(t, root, "worktree", "add", "--quiet", "--detach", linked, "HEAD")
	sharedPath, releaseShared := cacheCLIAcquire(t, root, cacheCLIKey)
	releaseShared()
	idlePath, releaseIdle := cacheCLIAcquire(t, root, "idle-build")
	releaseIdle()
	appPut(t, sharedPath, "object", "shared data")
	appPut(t, idlePath, "object", "remove me")
	shared := project.BuildCacheEntry{Key: cacheCLIKey, Path: sharedPath, Bytes: 11}
	idle := project.BuildCacheEntry{Key: "idle-build", Path: idlePath, Bytes: 9}
	t.Run("preview", func(t *testing.T) {
		cacheCLIJSONRows(t, cacheCLICall(t, bin, dir, "cache", "clean", "--dry-run", "--json"), true, shared, idle)
	})

	// A different worktree starts using a candidate after the operator previews it.
	path, release := cacheCLIAcquire(t, linked, cacheCLIKey)
	if path != sharedPath {
		t.Fatalf("linked cache=%q, want %q", path, sharedPath)
	}
	cacheCLICall(t, bin, dir, "gc")
	if readInitFile(t, idlePath, "object") != "remove me" {
		t.Fatal("gc removed a build cache")
	}
	foreign := filepath.Join(filepath.Dir(idlePath), "foreign-cache")
	appPut(t, foreign, "keep", "unowned data")
	appPut(t, root, ".fireweed/runs/fixture/impl-1.log", "retained log\n")
	head := cliGit(t, root, "rev-parse", "HEAD")
	const attempt = "refs/fireweed/attempts/retained/1"
	gcCLIRef(t, root, attempt, head)

	cacheCLIJSONRows(t, cacheCLICall(t, bin, dir, "cache", "clean", "--json"), false, idle)
	newModuleAbsent(t, idlePath, ".")
	if got := readInitFile(t, sharedPath, "object"); got != "shared data" {
		t.Errorf("clean changed active cache data to %q", got)
	}
	release()
	plain := cacheCLICall(t, bin, dir, "cache", "clean")
	if !strings.Contains(strings.ToLower(plain), "remov") || strings.Contains(plain, idlePath) {
		t.Errorf("cleanup did not report only the newly removed cache: %q", plain)
	}
	cacheCLIPlainRows(t, plain, false, shared)
	newModuleAbsent(t, sharedPath, ".")
	cacheCLIJSONRows(t, cacheCLICall(t, bin, dir, "cache", "clean", "--json"), false)
	if cliGit(t, root, "rev-parse", "HEAD") != head || cliGit(t, root, "rev-parse", attempt) != head ||
		readInitFile(t, root, "packages/alpha/SPEC.md") != authoringSpec ||
		readInitFile(t, root, ".fireweed/runs/fixture/impl-1.log") != "retained log\n" ||
		readInitFile(t, foreign, "keep") != "unowned data" {
		t.Error("cache cleanup changed data outside the removed caches")
	}
}

func Test_APP_189_CacheCleanUsageConfigurationAndUnsafeStore(t *testing.T) {
	bin, root, dir := cacheCLIFixture(t, true)
	path, release := cacheCLIAcquire(t, root, cacheCLIKey)
	release()
	appPut(t, path, "keep", "owned data\n")
	for _, args := range [][]string{
		{"cache", "clean", "extra"}, {"cache", "clean", "--unknown"}, {"cache", "--dry-run"}, {"cache", "unknown"},
	} {
		status, out, stderr := runNextCLI(t, bin, dir, append(args, "--json")...)
		assertAppHistoryFailure(t, status, 2, out, stderr, true, "U01", "cache")
	}
	for _, config := range []string{
		appFixtureConfig + "build: {cache: {key: ../outside, variable: GOCACHE}}\n",
		incompatibleConfig(appFixtureConfig) + cacheCLIBuild,
	} {
		appPut(t, root, "fireweed.yaml", config)
		status, out, stderr := runNextCLI(t, bin, dir, "cache", "clean", "--json")
		assertAppHistoryFailure(t, status, 2, out, stderr, true, "C01", "")
	}
	if got := readInitFile(t, path, "keep"); got != "owned data\n" {
		t.Fatalf("usage or configuration refusal changed cache data to %q", got)
	}
	appPut(t, root, "fireweed.yaml", appFixtureConfig+cacheCLIBuild)

	store := filepath.Dir(path)
	moved := filepath.Join(t.TempDir(), "moved-cache")
	if err := os.Rename(store, moved); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(moved, store); err != nil {
		t.Fatal(err)
	}
	appPut(t, moved, "foreign/keep", "unowned data\n")
	_, cause := project.CleanBuildCache(root, []string{cacheCLIKey})
	code, _, coded := contracts.ErrorCode(cause)
	if !coded || code != "P01" {
		t.Fatalf("linked cache store fixture should trigger a coded project refusal: %v", cause)
	}
	for _, jsonMode := range []bool{false, true} {
		args := []string{"cache", "clean"}
		if jsonMode {
			args = append(args, "--json")
		}
		status, out, stderr := runNextCLI(t, bin, dir, args...)
		assertAppHistoryFailure(t, status, 1, out, stderr, jsonMode, code, cause.Error())
	}
	if target, err := os.Readlink(store); err != nil || target != moved {
		t.Errorf("refusal changed linked store: %q, %v", target, err)
	}
	if readInitFile(t, filepath.Join(moved, filepath.Base(path)), "keep") != "owned data\n" ||
		readInitFile(t, moved, "foreign/keep") != "unowned data\n" {
		t.Error("refusal changed data in the linked store")
	}
}
