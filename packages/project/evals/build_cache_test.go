package evals_test

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lurkshark/fireweed/packages/contracts"
	"github.com/lurkshark/fireweed/packages/gitstore"
	"github.com/lurkshark/fireweed/packages/project"
)

func cacheRepository(t *testing.T) (root, base string) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	revisionGit(t, root, "init", "-q")
	put(t, root, "source.txt", "versioned source")
	revisionCommit(t, root, "record source")
	repo, err := gitstore.Inspect(root)
	if err != nil {
		t.Fatal(err)
	}
	commonDir, err := filepath.EvalSymlinks(repo.CommonDir)
	if err != nil {
		t.Fatal(err)
	}
	return root, filepath.Join(commonDir, "fireweed", "cache")
}

func linkedCacheWorktree(t *testing.T, root string) string {
	t.Helper()
	parent, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	linked := filepath.Join(parent, "linked worktree")
	revisionGit(t, root, "worktree", "add", "--quiet", "--detach", linked, "HEAD")
	return linked
}

func goCache(key string) project.BuildCachePolicy {
	return project.BuildCachePolicy{Key: key, Variable: "GOCACHE"}
}

func acquiredCachePath(t *testing.T, base string, policy project.BuildCachePolicy, env map[string]string) string {
	t.Helper()
	path := env[policy.Variable]
	rel, err := filepath.Rel(base, path)
	if len(env) != 1 || !filepath.IsAbs(path) || err != nil || !filepath.IsLocal(rel) || rel == "." {
		t.Fatalf("acquisition returned %v; want an absolute %s directory below %s", env, policy.Variable, base)
	}
	if info, err := os.Stat(path); err != nil || !info.IsDir() {
		t.Fatalf("acquired location %s is unavailable as a directory: %v", path, err)
	}
	return path
}

func acquireCache(t *testing.T, root, base string, policy project.BuildCachePolicy) (string, func()) {
	t.Helper()
	env, release, err := project.AcquireBuildCache(root, policy)
	if err != nil || release == nil {
		t.Fatalf("acquire %s = %v, release present %t, %v", policy.Key, env, release != nil, err)
	}
	closeLease := cacheLeaseRelease(t, policy.Key, release)
	return acquiredCachePath(t, base, policy, env), closeLease
}

func cacheLeaseRelease(t *testing.T, key string, release func() error) func() {
	t.Helper()
	closeLease := sync.OnceFunc(func() {
		if err := release(); err != nil {
			t.Errorf("release %s: %v", key, err)
		}
	})
	t.Cleanup(closeLease)
	return closeLease
}

func requireCacheP01(t *testing.T, err error, location string, causes ...string) {
	t.Helper()
	code, subject, ok := contracts.ErrorCode(err)
	if !ok || code != "P01" {
		t.Fatalf("cache operation at %s returned %v; want P01", location, err)
	}
	if !strings.Contains(subject+" "+err.Error(), location) {
		t.Errorf("cache error %q (subject %q) must identify %s", err, subject, location)
	}
	message := strings.ToLower(err.Error())
	if !slices.ContainsFunc(causes, func(cause string) bool { return strings.Contains(message, cause) }) {
		t.Errorf("cache error %q must explain the problem (%v)", err, causes)
	}
}

func requireCacheMissing(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Errorf("Lstat(%s) = %v; want an absent path", path, err)
	}
}

func requireCacheContent(t *testing.T, root, path, want string) {
	t.Helper()
	if got := string(staleRead(t, root, path)); got != want {
		t.Errorf("%s contains %q; want %q", filepath.Join(root, path), got, want)
	}
}

func Test_PRJ_097_AcquireSharesCacheAcrossWorktreesAndIsolatesKeysAndRepositories(t *testing.T) {
	root, base := cacheRepository(t)
	linked := linkedCacheWorktree(t, root)
	requireCacheMissing(t, base)
	policy := goCache("go-build")
	type acquisition struct {
		env     map[string]string
		release func() error
		err     error
	}
	start := make(chan struct{})
	results := make(chan acquisition, 2)
	for _, caller := range []string{root, linked} {
		go func() {
			<-start
			env, release, err := project.AcquireBuildCache(caller, policy)
			results <- acquisition{env, release, err}
		}()
	}
	close(start)
	first, second := <-results, <-results
	var releases []func()
	for _, got := range []acquisition{first, second} {
		if got.release != nil {
			releases = append(releases, cacheLeaseRelease(t, policy.Key, got.release))
		}
	}
	if first.err != nil || second.err != nil || first.release == nil || second.release == nil {
		t.Fatalf("simultaneous acquisitions failed: %v, %v", first.err, second.err)
	}
	shared := acquiredCachePath(t, base, policy, first.env)
	if other := acquiredCachePath(t, base, policy, second.env); other != shared {
		t.Errorf("linked worktrees returned different cache paths %q and %q", shared, other)
	}
	put(t, shared, "cached-object", "reuse between phases")
	for _, release := range releases {
		release()
	}
	// The lease can be released between phases without discarding cached data.
	later, _ := acquireCache(t, linked, base, policy)
	if later != shared {
		t.Errorf("reacquired cache = %q; want %q", later, shared)
	}
	requireCacheContent(t, later, "cached-object", "reuse between phases")
	otherKey, _ := acquireCache(t, root, base, goCache("go-tools"))
	otherRoot, otherBase := cacheRepository(t)
	otherRepo, _ := acquireCache(t, otherRoot, otherBase, policy)
	if otherKey == shared || otherRepo == shared {
		t.Errorf("cache paths were reused across keys or repositories: %q, %q, %q", shared, otherKey, otherRepo)
	}
	requireCacheMissing(t, filepath.Join(otherKey, "cached-object"))
	requireCacheMissing(t, filepath.Join(otherRepo, "cached-object"))
}

func Test_PRJ_097_AcquireRejectsUnavailableUnwritableAndLowSpaceCaches(t *testing.T) {
	t.Run("unavailable", func(t *testing.T) {
		root, base := cacheRepository(t)
		put(t, filepath.Dir(base), filepath.Base(base), "a file blocks the cache directory")
		env, _, err := project.AcquireBuildCache(root, goCache("go-build"))
		requireCacheP01(t, err, "cache", "directory", "file", "creat", "unavailable")
		if len(env) != 0 {
			t.Errorf("unavailable cache published environment %v", env)
		}
		requireCacheContent(t, filepath.Dir(base), filepath.Base(base), "a file blocks the cache directory")
	})
	t.Run("unwritable", func(t *testing.T) {
		root, base := cacheRepository(t)
		policy := goCache("go-build")
		path, release := acquireCache(t, root, base, policy)
		release()
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path, 0500); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := os.Chmod(path, info.Mode().Perm()); err != nil {
				t.Error(err)
			}
		})
		probe, err := os.CreateTemp(path, "write-test-")
		if err == nil {
			probe.Close()
			if err := os.Remove(probe.Name()); err != nil {
				t.Fatal(err)
			}
			t.Skip("test user can write despite the directory permissions")
		}
		if !os.IsPermission(err) {
			t.Fatalf("expected permission-denied fixture, got %v", err)
		}
		env, _, err := project.AcquireBuildCache(root, policy)
		requireCacheP01(t, err, policy.Key, "writ", "permission", "denied")
		if len(env) != 0 {
			t.Errorf("unwritable cache published environment %v", env)
		}
	})
	t.Run("free_space_floor", func(t *testing.T) {
		root, base := cacheRepository(t)
		policy := goCache("go-build")
		policy.MinFreeBytes = ^uint64(0)
		env, _, err := project.AcquireBuildCache(root, policy)
		requireCacheP01(t, err, policy.Key, "space", "bytes", "floor")
		if len(env) != 0 {
			t.Errorf("cache below floor published environment %v", env)
		}
		policy.MinFreeBytes = 0
		acquireCache(t, root, base, policy)
	})
}

func cacheUsage(t *testing.T, root string) []project.BuildCacheEntry {
	t.Helper()
	entries, err := project.BuildCacheUsage(root)
	if err != nil {
		t.Fatalf("BuildCacheUsage: %v", err)
	}
	return entries
}

func cachePlan(t *testing.T, root string) []project.BuildCacheEntry {
	t.Helper()
	entries, err := project.PlanBuildCacheCleanup(root)
	if err != nil {
		t.Fatalf("PlanBuildCacheCleanup: %v", err)
	}
	return entries
}

func requireCacheEntries(t *testing.T, got []project.BuildCacheEntry, want ...project.BuildCacheEntry) {
	t.Helper()
	lookup := make(map[string]project.BuildCacheEntry, len(want))
	for _, entry := range want {
		lookup[entry.Key] = entry
	}
	if len(got) != len(want) {
		t.Errorf("cache entries = %+v; want %+v", got, want)
	}
	for _, entry := range got {
		if expected, ok := lookup[entry.Key]; !ok || expected != entry {
			t.Errorf("unexpected cache entry %+v; want %+v", entry, want)
		}
		delete(lookup, entry.Key)
	}
}

type cacheFileState struct {
	mode    fs.FileMode
	changed time.Time
	content string
}

func cacheFiles(t *testing.T, base string) map[string]cacheFileState {
	t.Helper()
	states := make(map[string]cacheFileState)
	err := filepath.WalkDir(base, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		state := cacheFileState{mode: info.Mode(), changed: info.ModTime()}
		if info.Mode().IsRegular() {
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			state.content = string(data)
		}
		states[path] = state
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return states
}

func Test_PRJ_098_UsageAndPlanningLeaveMissingAndEmptyStoresAlone(t *testing.T) {
	root, base := cacheRepository(t)
	requireCacheEntries(t, cacheUsage(t, root))
	requireCacheEntries(t, cachePlan(t, root))
	requireCacheMissing(t, base)
	if err := os.MkdirAll(base, 0700); err != nil {
		t.Fatal(err)
	}
	before := cacheFiles(t, base)
	requireCacheEntries(t, cacheUsage(t, root))
	requireCacheEntries(t, cachePlan(t, root))
	if !maps.Equal(before, cacheFiles(t, base)) {
		t.Error("reading the empty cache store changed it")
	}
}

func Test_PRJ_098_InventoryAndPlanTrackBothLinkedWorktreeAcquisitions(t *testing.T) {
	if root := os.Getenv(linkedCacheRootEnv); root != "" {
		holdLinkedCache(t, root)
		return
	}
	root, base := cacheRepository(t)
	linked := linkedCacheWorktree(t, root)
	shared, release := acquireCache(t, root, base, goCache("shared"))
	idle, releaseIdle := acquireCache(t, root, base, goCache("idle"))
	releaseIdle()
	put(t, shared, "objects/first", "abc")
	put(t, shared, "objects/second", "12345")
	put(t, idle, "cached", "abcd")
	put(t, base, "foreign/data", "not owned")
	releaseLinked := acquireCacheInProcess(t, linked, shared)

	activeEntry := project.BuildCacheEntry{Key: "shared", Path: shared, Bytes: 8, Active: true}
	idleEntry := project.BuildCacheEntry{Key: "idle", Path: idle, Bytes: 4}
	before := cacheFiles(t, base)
	requireCacheEntries(t, cacheUsage(t, linked), activeEntry, idleEntry)
	requireCacheEntries(t, cachePlan(t, linked), idleEntry)
	if !maps.Equal(before, cacheFiles(t, base)) {
		t.Error("cache usage or cleanup planning changed the store")
	}

	release()
	requireCacheEntries(t, cacheUsage(t, root), activeEntry, idleEntry)
	requireCacheEntries(t, cachePlan(t, root), idleEntry)
	releaseLinked()
	activeEntry.Active = false
	requireCacheEntries(t, cacheUsage(t, root), activeEntry, idleEntry)
	requireCacheEntries(t, cachePlan(t, root), activeEntry, idleEntry)
}

const linkedCacheRootEnv = "FIREWEED_TEST_LINKED_CACHE_ROOT"

func acquireCacheInProcess(t *testing.T, root, wantPath string) func() {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^Test_PRJ_098_InventoryAndPlanTrackBothLinkedWorktreeAcquisitions$")
	cmd.Env = append(os.Environ(), linkedCacheRootEnv+"="+root)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		stdin.Close()
		cancel()
		t.Fatal(err)
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		stdin.Close()
		stdout.Close()
		cancel()
		t.Fatal(err)
	}
	output := bufio.NewReader(stdout)
	released := false
	release := func() {
		if released {
			return
		}
		released = true
		defer cancel()
		stdin.Close()
		remaining, _ := io.ReadAll(output)
		if err := cmd.Wait(); err != nil {
			t.Errorf("linked cache lease helper: %v\n%s", err, remaining)
		}
	}
	t.Cleanup(release)
	line, err := output.ReadString('\n')
	if strings.TrimSuffix(line, "\n") != wantPath || err != nil {
		t.Fatalf("linked process reported cache %q, %v; want %q", line, err, wantPath)
	}
	return release
}

func holdLinkedCache(t *testing.T, root string) {
	t.Helper()
	policy := goCache("shared")
	env, release, err := project.AcquireBuildCache(root, policy)
	if err != nil || release == nil {
		t.Fatalf("acquire from linked process: %v", err)
	}
	fmt.Fprintln(os.Stdout, env[policy.Variable])
	_, readErr := io.Copy(io.Discard, os.Stdin)
	if err := release(); err != nil {
		t.Errorf("release from linked process: %v", err)
	}
	if readErr != nil {
		t.Errorf("wait for linked release: %v", readErr)
	}
}

func Test_PRJ_099_CleanupRechecksStalePlanAndPreservesOtherProjectData(t *testing.T) {
	root, base := cacheRepository(t)
	linked := linkedCacheWorktree(t, root)
	const log = ".fireweed/runs/cache-fixture/impl-1.log"
	put(t, root, log, "attempt log")
	const attempt = "refs/fireweed/attempts/cache-fixture/1"
	oid := revisionGit(t, root, "rev-parse", "HEAD")
	revisionGit(t, root, "update-ref", attempt, oid)
	shared, releaseShared := acquireCache(t, root, base, goCache("shared"))
	idle, releaseIdle := acquireCache(t, root, base, goCache("idle"))
	put(t, shared, "data", "in use soon")
	put(t, idle, "data", "remove")
	releaseShared()
	releaseIdle()
	plan := cachePlan(t, root)
	var keys []string
	for _, candidate := range plan {
		keys = append(keys, candidate.Key)
	}
	if len(keys) != 2 || !slices.Contains(keys, "shared") || !slices.Contains(keys, "idle") {
		t.Fatalf("expected a stale plan for shared and idle, got %+v", plan)
	}
	_, releaseLinked := acquireCache(t, linked, base, goCache("shared"))
	unrelated, releaseUnrelated := acquireCache(t, root, base, goCache("unrelated"))
	put(t, unrelated, "data", "not requested")
	releaseUnrelated()

	removed, err := project.CleanBuildCache(root, keys)
	if err != nil {
		t.Fatal(err)
	}
	requireCacheEntries(t, removed, project.BuildCacheEntry{Key: "idle", Path: idle, Bytes: 6})
	requireCacheMissing(t, idle)
	requireCacheContent(t, shared, "data", "in use soon")
	releaseLinked()

	removed, err = project.CleanBuildCache(linked, []string{"shared"})
	if err != nil {
		t.Fatal(err)
	}
	requireCacheEntries(t, removed, project.BuildCacheEntry{Key: "shared", Path: shared, Bytes: 11})
	requireCacheMissing(t, shared)
	requireCacheContent(t, unrelated, "data", "not requested")
	requireCacheContent(t, root, "source.txt", "versioned source")
	requireCacheContent(t, linked, "source.txt", "versioned source")
	requireCacheContent(t, root, log, "attempt log")
	if got := revisionGit(t, linked, "rev-parse", "--verify", attempt); got != oid {
		t.Errorf("attempt ref = %s; want %s", got, oid)
	}
}

func Test_PRJ_099_CleanupRefusesUnownedLocationsAndSymlinkSubstitution(t *testing.T) {
	t.Run("foreign_directory", func(t *testing.T) {
		root, base := cacheRepository(t)
		put(t, base, "foreign/object", "foreign data")
		removed, err := project.CleanBuildCache(root, []string{"foreign"})
		requireCacheP01(t, err, "foreign", "own", "managed", "foreign", "marker")
		requireCacheEntries(t, removed)
		requireCacheContent(t, base, "foreign/object", "foreign data")
	})
	for _, substitution := range []string{"foreign_replacement", "symlink_replacement", "symlink_cache_root"} {
		t.Run(substitution, func(t *testing.T) {
			root, base := cacheRepository(t)
			cache, release := acquireCache(t, root, base, goCache("replaceable"))
			put(t, cache, "object", "original asset")
			release()
			plan := cachePlan(t, root)
			if len(plan) != 1 || plan[0].Key != "replaceable" {
				t.Fatalf("expected a plan for replaceable, got %+v", plan)
			}
			moved := filepath.Join(t.TempDir(), "moved")
			outside := t.TempDir()
			switch substitution {
			case "foreign_replacement", "symlink_replacement":
				if err := os.Rename(cache, moved); err != nil {
					t.Fatal(err)
				}
				if substitution == "foreign_replacement" {
					outside = cache
				} else if err := os.Symlink(outside, cache); err != nil {
					t.Fatal(err)
				}
			case "symlink_cache_root":
				outsideStore := filepath.Join(outside, "owned")
				if err := os.Rename(base, outsideStore); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(outsideStore, base); err != nil {
					t.Fatal(err)
				}
				rel, err := filepath.Rel(base, cache)
				if err != nil {
					t.Fatal(err)
				}
				moved = filepath.Join(outside, "owned", rel)
			}
			put(t, outside, "keep", "foreign data")
			before := cacheFiles(t, outside)
			removed, err := project.CleanBuildCache(root, []string{plan[0].Key})
			if substitution == "foreign_replacement" {
				requireCacheP01(t, err, "replaceable", "own", "managed", "foreign", "marker")
			} else {
				requireCacheP01(t, err, "cache", "link", "escape", "unsafe")
			}
			requireCacheEntries(t, removed)
			if after := cacheFiles(t, outside); !maps.Equal(after, before) {
				t.Error("cleanup changed the foreign location")
			}
			requireCacheContent(t, moved, "object", "original asset")
		})
	}
}
