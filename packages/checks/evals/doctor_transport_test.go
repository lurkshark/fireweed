package evals_test

import (
	"context"
	"crypto/sha256"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/lurkshark/fireweed/packages/checks"
	"github.com/lurkshark/fireweed/packages/project"
)

const (
	doctorTransportBytes   = 2 << 20
	doctorTransportPattern = "λЖϟӜ"
)

func doctorTransportChecks(report checks.DoctorReport) []checks.DoctorCheck {
	var found []checks.DoctorCheck
	for _, check := range report.Checks {
		if strings.Contains(strings.ToLower(check.Name), "transport") {
			found = append(found, check)
		}
	}
	return found
}

func expectDoctorTransport(t *testing.T, report checks.DoctorReport, role string, transport project.PromptTransport, passed bool) {
	t.Helper()
	roleWord := regexp.MustCompile(`\b` + role + `\b`)
	routeWord := regexp.MustCompile(`\b` + string(transport) + `\b`)
	size := regexp.MustCompile(`\b(?:2097152|2[,_ ]097[,_ ]152|2\s*mib)\b`)
	untested := regexp.MustCompile(`\b(?:untested|not tested)\b`)
	matches := 0
	for _, check := range doctorTransportChecks(report) {
		detail := strings.ToLower(check.Name + " " + check.Module + " " + check.Detail)
		if !roleWord.MatchString(detail) {
			continue
		}
		matches++
		if transport == project.PromptNone {
			if !untested.MatchString(detail) {
				t.Errorf("%s has no prompt route and must be reported as untested", role)
			}
		} else if !routeWord.MatchString(detail) || !size.MatchString(detail) || check.Passed != passed {
			t.Errorf("%s transport check must report %s, %d bytes, and Passed=%t", role, transport, doctorTransportBytes, passed)
		}
		if passed {
			payload := strings.Repeat(doctorTransportPattern, doctorTransportBytes/len(doctorTransportPattern))
			want := fmt.Sprintf("%x", sha256.Sum256([]byte(payload)))
			if !strings.Contains(strings.ToLower(check.Detail), want) {
				t.Errorf("%s %s transport result lacks the receiver checksum for the complete %d-byte payload", role, transport, doctorTransportBytes)
			}
		}
	}
	if matches != 1 {
		t.Errorf("%s has %d named transport checks, want one", role, matches)
	}
}

func expectDoctorTransportPayloadRedacted(t *testing.T, report checks.DoctorReport) {
	t.Helper()
	escaped := regexp.MustCompile(`(?i)\\u(?:03bb|0416|03df|04dc)`)
	for _, diagnostic := range report.Diagnostics {
		if diagnostic.Code == "C15" && (strings.ContainsAny(diagnostic.Message, doctorTransportPattern) || escaped.MatchString(diagnostic.Message)) {
			t.Error("C15 discloses part of the synthetic transport payload")
		}
	}
}

func expectDoctorRealProbe(t *testing.T, report checks.DoctorReport, role string, passed bool) {
	t.Helper()
	for _, check := range report.Checks {
		if check.Name == role {
			if check.Passed != passed {
				t.Errorf("real %s probe Passed=%t, want %t", role, check.Passed, passed)
			}
			return
		}
	}
	t.Errorf("missing real %s probe", role)
}

func Test_CHK_087_CHK_088_DoctorProbesInheritedStdinAlias(t *testing.T) {
	f := localDoctorFixture(t)
	f.editConfig(func(config map[string]any) {
		delete(config["audit"].(map[string]any), "agent")
		doctorCommands(config)[doctorWorkerAlias] = []string{"bash", ".fireweed/agent.sh", "{git_common_dir}"}
		config["agent"].(map[string]any)["stdin"] = []string{doctorWorkerAlias}
	})
	f.put(".fireweed/expected-prompt", doctorProbePrompt)
	f.put(".fireweed/agent.sh", fmt.Sprintf(`#!/bin/bash
printf 'stdin-call\n' >> %q
test "$#" -eq 1 && test "$1" = "$(git rev-parse --path-format=absolute --git-common-dir)" || exit 11
dd bs=1 count=%d 2>/dev/null | cmp -s .fireweed/expected-prompt - || exit 12
printf 'FIREWEED_DOCTOR_OK\n'
`, f.log, len(doctorProbePrompt)+1))
	f.commit()

	report := checks.Doctor(context.Background(), f.request(false))
	expectDoctorTransport(t, report, "worker", project.PromptStdin, true)
	expectDoctorTransport(t, report, "audit", project.PromptStdin, true)
	expectDoctorRealProbe(t, report, "worker", true)
	expectDoctorRealProbe(t, report, "audit", true)
	if !hasDoctorDiagnostic(report, "C15", true, "audit", "shared") {
		t.Error("inherited stdin alias must retain the shared-command warning")
	}
	log := doctorLog(f)
	if strings.Count(log, "stdin-call\n") != 2 || strings.Count(log, "wrap:") != 2 || strings.Contains(log, "audit:") {
		t.Errorf("want two real calls to the inherited alias through the wrapper, got %s", log)
	}
}

func Test_CHK_087_DoctorProbesFileRouteFromWrapperAndExplicitAuditor(t *testing.T) {
	f := localDoctorFixture(t)
	f.editConfig(func(config map[string]any) {
		doctorCommands(config)[doctorWorkerAlias] = []string{"bash", ".fireweed/agent.sh"}
		doctorCommands(config)[doctorAuditAlias] = "bash .fireweed/audit.sh < {prompt_file}"
		config["agent"].(map[string]any)["wrap"] = []string{"bash", ".fireweed/wrap.sh", "{prompt_file}"}
	})
	f.put(".fireweed/expected-prompt", doctorProbePrompt)
	f.put(".fireweed/wrap.sh", fmt.Sprintf(`#!/bin/bash
printf 'file-wrap\n' >> %q
cmp -s .fireweed/expected-prompt "$1" || exit 13
shift
exec "$@"
`, f.log))
	f.put(".fireweed/audit.sh", fmt.Sprintf(`#!/bin/bash
printf 'file-audit\n' >> %q
dd bs=1 count=%d 2>/dev/null | cmp -s .fireweed/expected-prompt - || exit 14
printf 'FIREWEED_DOCTOR_OK\n'
`, f.log, len(doctorProbePrompt)+1))
	f.commit()

	report := checks.Doctor(context.Background(), f.request(false))
	expectDoctorTransport(t, report, "worker", project.PromptFile, true)
	expectDoctorTransport(t, report, "audit", project.PromptFile, true)
	expectDoctorRealProbe(t, report, "worker", true)
	expectDoctorRealProbe(t, report, "audit", true)
	log := doctorLog(f)
	if strings.Count(log, "file-wrap\n") != 2 || strings.Count(log, "worker:") != 1 || strings.Count(log, "file-audit\n") != 1 {
		t.Errorf("want one real call per role and two wrapper calls, got %s", log)
	}
}

func Test_CHK_087_CHK_089_DoctorWarnsOnSyntheticInlineOversize(t *testing.T) {
	f := localDoctorFixture(t)
	f.editConfig(func(config map[string]any) {
		doctorCommands(config)[doctorAuditAlias] = []string{"bash", ".fireweed/audit.sh", "{prompt_file}"}
	})
	f.put(".fireweed/agent.sh", fmt.Sprintf(`#!/bin/bash
printf 'inline-worker\n' >> %q
test "$#" -eq 2 && test "$1" = %q || exit 15
printf 'FIREWEED_DOCTOR_OK\n'
`, f.log, doctorProbePrompt))
	f.put(".fireweed/expected-prompt", doctorProbePrompt)
	f.put(".fireweed/audit.sh", fmt.Sprintf(`#!/bin/bash
printf 'file-audit\n' >> %q
test "$#" -eq 1 && cmp -s .fireweed/expected-prompt "$1" || exit 16
printf 'FIREWEED_DOCTOR_OK\n'
`, f.log))
	f.commit()

	report := checks.Doctor(context.Background(), f.request(false))
	expectDoctorTransport(t, report, "worker", project.PromptInline, false)
	expectDoctorTransport(t, report, "audit", project.PromptFile, true)
	expectDoctorRealProbe(t, report, "worker", true)
	expectDoctorRealProbe(t, report, "audit", true)
	if doctorErrors(report) {
		t.Error("the synthetic inline size failure must have warning severity when the short probe passes")
	}
	expectDoctorTransportPayloadRedacted(t, report)
	remedy := regexp.MustCompile(`(?i)\b(?:use|switch|replace|configure|choose|prefer|move|try)\b`)
	warned := false
	for _, d := range report.Diagnostics {
		if d.Code != "C15" || !d.Warning || !strings.Contains(strings.ToLower(d.Message), "worker") {
			continue
		}
		lower := strings.ToLower(d.Message)
		warned = warned || remedy.MatchString(lower) && (strings.Contains(lower, "stdin") || strings.Contains(lower, "file"))
	}
	if !warned {
		t.Error("missing worker C15 warning recommending file or stdin delivery")
	}
	log := doctorLog(f)
	if strings.Count(log, "inline-worker\n") != 1 || strings.Count(log, "file-audit\n") != 1 || strings.Count(log, "wrap:") != 2 {
		t.Errorf("want a single short call for each role through the wrapper, got %s", log)
	}
}

func Test_CHK_087_DoctorMarksCommandsWithoutPromptUntested(t *testing.T) {
	f := localDoctorFixture(t)
	f.editConfig(func(config map[string]any) {
		doctorCommands(config)[doctorWorkerAlias] = []string{"bash", ".fireweed/agent.sh"}
		doctorCommands(config)[doctorAuditAlias] = []string{"bash", ".fireweed/audit.sh"}
	})
	f.commit()

	report := checks.Doctor(context.Background(), f.request(false))
	for _, role := range []string{"worker", "audit"} {
		expectDoctorTransport(t, report, role, project.PromptNone, false)
		expectDoctorRealProbe(t, report, role, true)
	}
	if doctorErrors(report) {
		t.Error("a command without a prompt route must still be eligible for the fixed-reply probe")
	}
}

func Test_CHK_087_DoctorNoAgentSkipsOfflineAndRealProbes(t *testing.T) {
	f := localDoctorFixture(t)
	f.commit()
	report := checks.Doctor(context.Background(), f.request(true))
	if found := doctorTransportChecks(report); len(found) != 0 {
		t.Errorf("NoAgent reported %d transport checks, want none", len(found))
	}
	for _, check := range report.Checks {
		if check.Name == "worker" || check.Name == "audit" {
			t.Errorf("NoAgent reported a real %s probe", check.Name)
		}
	}
	log := doctorLog(f)
	if strings.Contains(log, "wrap:") || strings.Contains(log, "worker:") || strings.Contains(log, "audit:") {
		t.Errorf("NoAgent ran a wrapper or agent: %s", log)
	}
	if doctorErrors(report) || !hasDoctorCheck(report, "undeclared", true) || !hasDoctorCheck(report, "recovery", true) {
		t.Errorf("NoAgent must retain passing hook canaries and recovery: %s", doctorText(report))
	}
}

func Test_CHK_089_DoctorRejectsInvalidSelectedTransportBeforeLaunch(t *testing.T) {
	for _, tc := range []struct {
		name  string
		stdin any
		audit bool
	}{
		{name: "malformed setting", stdin: doctorWorkerAlias},
		{name: "selected alias conflicts with inline prompt", stdin: []string{doctorWorkerAlias}, audit: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := localDoctorFixture(t)
			f.editConfig(func(config map[string]any) {
				config["agent"].(map[string]any)["stdin"] = tc.stdin
				doctorCommands(config)[doctorAuditAlias] = []string{"bash", ".fireweed/audit.sh"}
			})
			f.commit()

			report := checks.Doctor(context.Background(), f.request(false))
			expectDoctorRealProbe(t, report, "worker", false)
			expectDoctorRealProbe(t, report, "audit", tc.audit)
			if !hasDoctorDiagnostic(report, "C15", false, "worker", "agent.stdin") {
				t.Error("invalid worker transport must report a C15 error naming agent.stdin")
			}
			if !tc.audit && !hasDoctorDiagnostic(report, "C15", false, "audit", "agent.stdin") {
				t.Error("invalid shared transport setting must report an audit C15 error naming agent.stdin")
			}
			log := doctorLog(f)
			wantCalls := 0
			if tc.audit {
				wantCalls = 1
			}
			worker, audit, wrap := strings.Count(log, "worker:"), strings.Count(log, "audit:"), strings.Count(log, "wrap:")
			if worker != 0 || audit != wantCalls || wrap != wantCalls {
				t.Errorf("calls worker=%d audit=%d wrap=%d, want worker=0 audit=%d wrap=%d", worker, audit, wrap, wantCalls, wantCalls)
			}
		})
	}
}

func Test_CHK_089_DoctorReportsFileTransportSetupFailure(t *testing.T) {
	f := localDoctorFixture(t)
	f.editConfig(func(config map[string]any) {
		doctorCommands(config)[doctorWorkerAlias] = []string{"bash", ".fireweed/agent.sh", "{prompt_file}"}
		doctorCommands(config)[doctorAuditAlias] = []string{"bash", ".fireweed/audit.sh"}
	})
	f.commit()
	// A missing temp directory also affects hook reports, which have a separate diagnostic code.
	t.Setenv("TMPDIR", filepath.Join(t.TempDir(), "missing"))

	report := checks.Doctor(context.Background(), f.request(false))
	expectDoctorTransport(t, report, "worker", project.PromptFile, false)
	expectDoctorRealProbe(t, report, "worker", false)
	expectDoctorRealProbe(t, report, "audit", true)
	expectDoctorTransportPayloadRedacted(t, report)
	remedy := regexp.MustCompile(`(?i)\b(?:use|check|choose|set|ensure|configure|fix|verify|provide|switch|try|create|writable)\b`)
	target := regexp.MustCompile(`(?i)\b(?:writable|writeable|TMPDIR|stdin|exists|permissions)\b`)
	diagnosed := false
	for _, d := range report.Diagnostics {
		lower := strings.ToLower(d.Message)
		if d.Code == "C15" && !d.Warning && strings.Contains(lower, "worker") && strings.Contains(lower, "file") {
			diagnosed = diagnosed || remedy.MatchString(lower) && target.MatchString(lower)
		}
	}
	if !diagnosed {
		t.Error("missing worker file transport C15 error naming a remedy")
	}
}
