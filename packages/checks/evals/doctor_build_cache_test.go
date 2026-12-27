package evals_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/lurkshark/fireweed/packages/checks"
)

const (
	cacheToolCheck       = `\btools?\b`
	cacheSpaceCheck      = `\b(?:free|space|bytes)\b`
	cacheControllerCheck = `\bcontroller\b`
	cacheSandboxCheck    = `\bsandbox\b`
)

func expectDoctorCacheCheck(t *testing.T, report checks.DoctorReport, label string, passed bool) string {
	t.Helper()
	matcher := regexp.MustCompile("(?i)" + label)
	for _, check := range report.Checks {
		if matcher.MatchString(check.Name) {
			if check.Passed != passed {
				t.Errorf("%s Passed=%t, want %t (%s)", check.Name, check.Passed, passed, check.Detail)
			}
			return check.Detail
		}
	}
	t.Errorf("Doctor lacks a named check matching %s: %s", label, doctorText(report))
	return ""
}

func expectDoctorCacheRemedy(t *testing.T, report checks.DoctorReport, code, subject, remedy string) {
	t.Helper()
	check := regexp.MustCompile("(?i)" + subject)
	fix := regexp.MustCompile("(?i)" + remedy)
	for _, d := range report.Diagnostics {
		if d.Code == code && !d.Warning && check.MatchString(d.Message) && fix.MatchString(d.Message) {
			return
		}
	}
	t.Errorf("Doctor lacks %s identifying %s with a remedy matching %s: %s", code, subject, remedy, doctorText(report))
}

func Test_CHK_094_DoctorChecksBuildCacheBeforeProbes(t *testing.T) {
	const missingTool = "fireweed-eval-tool-that-is-not-installed"
	for _, tc := range []struct {
		name, tool, check, subject, remedy string
		floor                              uint64
	}{
		{"missing tool", missingTool, cacheToolCheck, missingTool, `\b(?:install|PATH|provide|configure)\b`, 0},
		{"low space", "sh", cacheSpaceCheck, `\b(?:floor|space|bytes)\b`, `\b(?:free (?:up )?(?:disk )?space|lower|reduce|reclaim|increase)\b`, ^uint64(0)},
		{"controller write denied", "sh", cacheControllerCheck, `\b(?:controller|writ\w*|permission)\b`, `\b(?:fix|ensure|check|grant|restore|choose|use|repair|make|set)\b.*\b(?:permission\w*|writ\w*|access|directory|ownership)\b`, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := localDoctorFixture(t)
			f.editConfig(func(config map[string]any) { config["build"] = probeBuildConfig(tc.tool, tc.floor) })
			f.commit()
			if tc.check == cacheControllerCheck {
				cache := prepareProbeCache(t, f.root)
				if err := os.Chmod(cache, 0500); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() {
					if err := os.Chmod(cache, 0700); err != nil {
						t.Error(err)
					}
				})
				file, err := os.CreateTemp(cache, "permission-control-")
				if err == nil {
					file.Close()
					if err := os.Remove(file.Name()); err != nil {
						t.Fatal(err)
					}
					t.Skip("test user can write despite the directory permissions")
				}
				if !os.IsPermission(err) {
					t.Fatalf("expected a permission-denied cache fixture, got %v", err)
				}
			}
			report := checks.Doctor(context.Background(), f.request(false))
			expectDoctorCacheCheck(t, report, tc.check, false)
			expectDoctorCacheRemedy(t, report, "C14", tc.subject, tc.remedy)
			if strings.Contains(doctorText(report), probeBuildValue) {
				t.Error("Doctor exposed a configured build environment value")
			}
			if first, _, _ := strings.Cut(doctorLog(f), "\n"); first != "" {
				t.Errorf("preflight failure ran probes, starting with %s", first)
			}
		})
	}
}

func Test_CHK_094_CHK_095_DoctorChecksWorkerCacheWriteThroughWrapper(t *testing.T) {
	f := localDoctorFixture(t)
	f.editConfig(func(config map[string]any) { config["build"] = probeBuildConfig("sh", 1) })
	fixture := t.TempDir()
	deny, blocked := filepath.Join(fixture, "deny-worker"), filepath.Join(fixture, "not-a-directory")
	for _, path := range []string{deny, blocked} {
		if err := os.WriteFile(path, nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	f.commit()
	cache := prepareProbeCache(t, f.root)
	// Start with inherited access so the audit probe must omit the managed path
	// even when it is already in the caller's environment.
	t.Setenv(probeCacheVar, cache)
	f.put(".fireweed/wrap.sh", fmt.Sprintf(`#!/bin/bash
printf 'wrap:%%s\n' "$2" >> %q
case "$2" in
  .fireweed/agent.sh)
    if test -f %q; then export %s=%q; fi ;;
  .fireweed/audit.sh)
    test "${%s-}" != %q || exit 23 ;;
esac
exec "$@"
`, f.log, deny, probeCacheVar, blocked, probeCacheVar, cache))
	// Read the requested leaf without executing any prompt text. Use the cache
	// variable for the actual write, so the wrapper can deny that operation.
	f.put(".fireweed/agent.sh", fmt.Sprintf(`#!/bin/bash
printf 'worker:invoked\n' >> %q
prompt=$1
for prefix in %q '$%s/' '${%s}/'; do
  case "$prompt" in
    *"$prefix"*)
      suffix=${prompt#*"$prefix"}
      if [[ $suffix =~ ^([[:alnum:]_.-]+) ]]; then
        marker=${BASH_REMATCH[1]%%.}
        if [[ $marker != . && $marker != .. ]]; then
          printf 'marker:%%s\n' "$marker" >> %q
          if (set -C; printf 'fixture worker wrote here\n' > "${%s:?}/$marker"); then
            printf 'cache-write:passed\n' >> %q
          else
            printf 'cache-write:denied\n' >> %q
          fi
          break
        fi
      fi ;;
  esac
done
printf 'FIREWEED_DOCTOR_OK\n'
`, f.log, cache+"/", probeCacheVar, probeCacheVar, f.log, probeCacheVar, f.log, f.log))
	f.put(".fireweed/audit.sh", fmt.Sprintf(`#!/bin/bash
printf 'audit:invoked\n' >> %q
test "${%s-}" != %q || exit 24
case "$1" in *%q*|*%q*) exit 25 ;; esac
printf 'FIREWEED_DOCTOR_OK\n'
`, f.log, probeCacheVar, cache, cache, probeCacheVar))

	var attemptedMarker string
	for _, mode := range []string{"denied", "retry", "no-agent"} {
		t.Run(mode, func(t *testing.T) {
			if err := os.Remove(f.log); err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
			if mode == "retry" {
				if err := os.Remove(deny); err != nil {
					t.Fatal(err)
				}
				t.Setenv(probeCacheVar, t.TempDir())
			}
			report := checks.Doctor(context.Background(), f.request(mode == "no-agent"))
			for _, check := range []string{cacheToolCheck, cacheSpaceCheck, cacheControllerCheck} {
				expectDoctorCacheCheck(t, report, check, true)
			}
			detail := expectDoctorCacheCheck(t, report, cacheSandboxCheck, mode == "retry")
			for _, canary := range []string{"baseline", "undeclared", "internal_eval", "failing_eval", "missing_id", "recovery"} {
				if !hasDoctorCheck(report, canary, true) {
					t.Errorf("missing passing %s probe: %s", canary, doctorText(report))
				}
			}
			log := doctorLog(f)
			if mode == "no-agent" {
				if !regexp.MustCompile(`(?i)\b(?:untested|not tested|skipped)\b`).MatchString(detail) || doctorErrors(report) {
					t.Errorf("NoAgent did not mark sandbox access untested: %s", doctorText(report))
				}
				if strings.Contains(log, "worker:") || strings.Contains(log, "audit:") || strings.Contains(log, "wrap:") {
					t.Errorf("NoAgent invoked a worker, auditor or wrapper: %s", log)
				}
				return
			}
			for _, prefix := range []string{"worker:invoked\n", "audit:invoked\n", "wrap:.fireweed/agent.sh\n", "wrap:.fireweed/audit.sh\n"} {
				if count := strings.Count(log, prefix); count != 1 {
					t.Errorf("%q occurred %d times, want one invocation", strings.TrimSpace(prefix), count)
				}
			}
			expectDoctorRealProbe(t, report, "audit", true)
			marker := ""
			for _, line := range strings.Split(log, "\n") {
				if name, found := strings.CutPrefix(line, "marker:"); found {
					marker = name
				}
			}
			if marker == "" {
				t.Error("the worker prompt did not request a cache marker")
			}
			if mode == "denied" {
				attemptedMarker = marker
				if !strings.Contains(log, "cache-write:denied\n") {
					t.Error("the wrapper did not cause the requested worker write to fail")
				}
				doctorProbeLog(t, f, report, "worker", "FIREWEED_DOCTOR_OK")
				expectDoctorCacheRemedy(t, report, "C15", `\b(?:sandbox|worker)\b.*\b(?:cache|writ\w*)\b`, `\b(?:allow|grant|configure|check|fix|mount|enable|ensure|add|adjust)\b`)
			} else {
				if marker == attemptedMarker || !strings.Contains(log, "cache-write:passed\n") || doctorErrors(report) {
					t.Errorf("retry did not prove a fresh successful cache write: %s", doctorText(report))
				}
				expectDoctorRealProbe(t, report, "worker", true)
			}
		})
	}
}
