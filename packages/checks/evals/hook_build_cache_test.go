package evals_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lurkshark/fireweed/packages/checks"
	"github.com/lurkshark/fireweed/packages/project"
)

const (
	probeCacheKey   = "fixture-build"
	probeCacheVar   = "FIREWEED_TEST_BUILD_CACHE"
	probeBuildValue = "synthetic-build-override"
)

func probeBuildConfig(tool string, floor uint64) map[string]any {
	return map[string]any{
		"tools": []any{tool},
		"env": map[string]any{
			"FIREWEED_TEST_BUILD_VALUE":  probeBuildValue,
			"FIREWEED_TEST_BUILD_REMOVE": nil,
			"FIREWEED_TEST_BUILD_EMPTY":  "",
		},
		"cache": map[string]any{"key": probeCacheKey, "variable": probeCacheVar, "min_free_bytes": floor},
	}
}

func prepareProbeCache(t *testing.T, root string) string {
	t.Helper()
	env, release, err := project.AcquireBuildCache(root, project.BuildCachePolicy{Key: probeCacheKey, Variable: probeCacheVar})
	if err != nil {
		t.Fatal(err)
	}
	if err := release(); err != nil {
		t.Fatal(err)
	}
	return env[probeCacheVar]
}

func expectProbeCacheActive(t *testing.T, root, path string, active bool) {
	t.Helper()
	entries, err := project.BuildCacheUsage(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.Key == probeCacheKey {
			if entry.Path != path || entry.Active != active {
				t.Errorf("cache entry = %+v, want path %q and Active=%t", entry, path, active)
			}
			return
		}
	}
	t.Errorf("cache inventory lacks %q: %+v", probeCacheKey, entries)
}

func Test_CHK_093_HooksApplySnapshotBuildPolicyAndProtectCache(t *testing.T) {
	for _, hook := range []string{"eval", "boundaries", "setup"} {
		for _, outcome := range []string{"exit", "cancel", "launch failure"} {
			t.Run(hook+"/"+outcome, func(t *testing.T) {
				f := localDoctorFixture(t)
				inheritedCache := t.TempDir()
				t.Setenv(probeCacheVar, inheritedCache)
				t.Setenv("FIREWEED_TEST_BUILD_VALUE", "synthetic-inherited-value")
				t.Setenv("FIREWEED_TEST_BUILD_REMOVE", "synthetic-inherited-removal")
				t.Setenv("FIREWEED_TEST_BUILD_EMPTY", "synthetic-inherited-empty")
				f.editConfig(func(config map[string]any) {
					disk := probeBuildConfig("sh", 0)
					disk["cache"].(map[string]any)["key"] = "other-cache"
					disk["env"].(map[string]any)["FIREWEED_TEST_BUILD_VALUE"] = "synthetic-disk-value"
					config["build"] = disk
				})
				f.commit()
				cache := prepareProbeCache(t, f.root)
				syncDir := t.TempDir()
				ready, finish := filepath.Join(syncDir, "ready"), filepath.Join(syncDir, "finish")
				f.put(".fireweed/hold-hook.sh", fmt.Sprintf(`#!/bin/sh
printf '%%s\n' "$FIREWEED_TEST_BUILD_VALUE" "${FIREWEED_TEST_BUILD_REMOVE+present}" \
  "${FIREWEED_TEST_BUILD_EMPTY-unset}" "${%s-unset}" > %q
printf 'hook-used-cache' > "$%s/hook-object" || exit 17
touch %q
while test ! -f %q; do sleep 0.02; done
exec sh %q "$@"
`, probeCacheVar, filepath.Join(syncDir, "env"), probeCacheVar, ready, finish, ".fireweed/"+map[string]string{
					"eval": "eval.sh", "boundaries": "boundary.sh", "setup": "setup.sh",
				}[hook]))
				command := []any{"sh", ".fireweed/hold-hook.sh"}
				if hook == "eval" {
					command = append(command, "{module}", "{module_dir}", "{report}")
				}
				if outcome == "launch failure" {
					command = []any{filepath.Join(syncDir, "missing-build-hook")}
				}
				apply := func(config map[string]any) {
					config["build"] = probeBuildConfig("sh", 0)
					config["hooks"].(map[string]any)[hook] = command
				}
				snapshot, err := project.Load(f.root)
				if err != nil {
					t.Fatal(err)
				}
				if hook == "setup" {
					f.editConfig(apply)
				} else {
					apply(snapshot.Config)
				}

				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer cancel()
				results := make(chan error, 1)
				go func() {
					switch hook {
					case "eval":
						_, err := checks.Evaluate(ctx, checks.HookRequest{Snapshot: snapshot, Module: "alpha", Timeout: 5 * time.Second})
						results <- err
					case "boundaries":
						_, err := checks.Boundaries(ctx, checks.BoundaryRequest{Snapshot: snapshot, Timeout: 5 * time.Second})
						results <- err
					case "setup":
						report := checks.Doctor(ctx, f.request(true))
						if doctorErrors(report) {
							results <- fmt.Errorf("%s", doctorText(report))
						} else {
							results <- nil
						}
					}
				}()
				if outcome != "launch failure" {
					waitForCacheHook(t, ctx, results, ready)
					wantEnv := probeBuildValue + "\n\n\n" + cache + "\n"
					if got := string(mustRead(t, filepath.Join(syncDir, "env"))); got != wantEnv {
						t.Errorf("hook environment = %q, want %q", got, wantEnv)
					}
					if got, err := os.ReadFile(filepath.Join(cache, "hook-object")); err != nil || string(got) != "hook-used-cache" {
						t.Errorf("hook write in shared cache = %q, %v", got, err)
					}
					expectProbeCacheActive(t, f.root, cache, true)
					if outcome == "cancel" {
						cancel()
					} else if err := os.WriteFile(finish, nil, 0600); err != nil {
						t.Fatal(err)
					}
				}
				select {
				case err := <-results:
					switch outcome {
					case "exit":
						if err != nil {
							t.Errorf("hook failed: %v", err)
						}
					case "cancel":
						if hook == "setup" {
							if err == nil || !strings.Contains(err.Error(), "context canceled") {
								t.Errorf("missing setup cancellation: %v", err)
							}
						} else if !errors.Is(err, context.Canceled) {
							t.Errorf("missing hook cancellation: %v", err)
						}
					case "launch failure":
						if err == nil || !strings.Contains(err.Error(), "missing-build-hook") {
							t.Errorf("missing hook launch failure: %v", err)
						}
					}
				case <-time.After(8 * time.Second):
					t.Fatal("hook did not return")
				}
				expectProbeCacheActive(t, f.root, cache, false)
			})
		}
	}
}

func waitForCacheHook(t *testing.T, ctx context.Context, results <-chan error, ready string) {
	t.Helper()
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for {
		if _, err := os.Stat(ready); err == nil {
			return
		} else if !os.IsNotExist(err) {
			t.Fatal(err)
		}
		select {
		case err := <-results:
			t.Fatalf("hook returned before reporting readiness: %v", err)
		case <-ctx.Done():
			t.Fatal("hook never reported readiness")
		case <-tick.C:
		}
	}
}
