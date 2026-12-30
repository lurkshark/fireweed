package evals_test

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/lurkshark/fireweed/packages/runner"
)

const hostedAuditPromptMarker = "HOSTED_AUDIT_EVAL_SOURCE"

func Test_APP_195_DelegateReportsApprovedHostedAuditMode(t *testing.T) {
	bin := buildAppBinary(t)
	isolated := delegateCapabilities("")
	withoutDenials := strings.NewReplacer(
		`"tools_disabled":true`, `"tools_disabled":false`,
		`"filesystem_disabled":true`, `"filesystem_disabled":false`,
	).Replace(isolated)
	for _, tc := range []struct {
		name, mode, input string
		denials           bool
	}{
		{"strict", "strict", isolated, true},
		{"trusted", "trusted", isolated, true},
		{"trusted without denials", "trusted", withoutDenials, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newDelegateFixture(t, bin, true, false)
			doctorCLIConfig(t, f.root, func(config map[string]any) {
				config["agent"].(map[string]any)["host"].(map[string]any)["audit"].(map[string]any)["mode"] = tc.mode
			})
			f.approveConfig(t)
			worker, payload := hostedAuditModeRequest(t, f, "evals", "worker", "", isolated, delegatePrivate, true)
			f.work(t, payload, delegateFirst, "# "+hostedAuditPromptMarker+"\n"+delegateInitialEval)
			f.result(t, 0, delegateReport("worker", "mode-fixture-evals", runner.OutcomeSuccess, ""), "complete", worker)

			if tc.mode == "strict" {
				override := strings.TrimSuffix(withoutDenials, "}") + `,"audit_mode":"trusted"}`
				assertHostedAuditRequestRefusal(t, f, override, 2, "U01", "field")
				assertHostedAuditRequestRefusal(t, f, withoutDenials, 1, "P01", "strict", "tool", "filesystem")
				f.status(t, delegateSlug, worker, "audit", 3)
				f.calls(t, "evals")
			}

			auditor, _ := hostedAuditModeRequest(t, f, "audit", "audit", tc.mode, tc.input, hostedAuditPromptMarker, tc.denials)
			assertDelegateAction(t, f.status(t, delegateSlug, auditor, "audit", 2), "wait", "complete")
			f.calls(t, "evals")

			if !tc.denials {
				reply := delegateReport("audit", "mode-fixture-fresh-audit", runner.OutcomeSuccess, delegatePass)
				f.result(t, 0, reply, "complete", auditor)
				advanced := f.status(t, delegateSlug, auditor, "impl", 3)
				advanced.object("outcome").want(t, "phase", "audit")
				advanced.object("outcome").want(t, "kind", runner.OutcomeSuccess)
				advanced.object("outcome").want(t, "action", runner.ActionAdvance)
				assertDelegateAction(t, advanced, "request")

				impl, payload := f.request(t, "", "impl", "worker", 1)
				f.work(t, payload, delegateValue, "new\n")
				reply = delegateReport("worker", "mode-fixture-impl", runner.OutcomeSuccess, "")
				// Discard the final response and recover using only the change slug.
				if exit, _, stderr := f.call(t, f.dir, reply, "complete", impl, "--json"); exit != 0 || stderr != "" {
					t.Fatalf("final complete: exit=%d stderr=%q", exit, stderr)
				}
				applied := f.status(t, delegateSlug, impl, "applied", 2)
				applied.object("outcome").want(t, "action", runner.ActionApplied)
				f.calls(t, "evals", "impl", "boundaries")
			}
		})
	}
}

func hostedAuditModeRequest(t *testing.T, f delegateFixture, phase, role, mode, input, marker string, denials bool) (id, payload string) {
	t.Helper()
	data, out := f.result(t, 0, input, "request", delegateChange)
	var envelope delegateData
	if err := json.Unmarshal(data["envelope"], &envelope); err != nil || envelope == nil {
		t.Fatalf("request envelope=%s: %v", data["envelope"], err)
	}
	envelope.want(t, "phase", phase)
	envelope.want(t, "role", role)
	envelope.want(t, "attempt", 1)
	if mode != "" {
		statusEqualField(t, envelope, "AuditMode", mode)
	} else if envelope.field("AuditMode") != nil {
		t.Error("worker request included an audit mode in JSON")
	}
	statusEqualField(t, envelope, "Declared", runner.HostCapabilities{
		FreshHistory: true, Cancellation: true, ToolsDisabled: denials, FilesystemDisabled: denials,
		Models: []string{"fixture-writer", "fixture-critic"}, Efforts: []string{"high", "medium"},
	})
	statusEqualField(t, envelope, "Checked", runner.HostChecks{ApprovedChange: true, ProtectedInputs: true})

	id, payload = envelope.string("invocation_id"), data.string("payload_path")
	if id == "" || !filepath.IsAbs(payload) {
		t.Fatalf("request omitted the invocation ID or absolute payload path: %v", data)
	}
	body := f.work(t, payload, "", "")
	if !strings.Contains(body, marker) {
		t.Fatal("fixture payload lacks the prompt content marker")
	}
	envelope.want(t, "prompt_bytes", len(body))

	before := migrateCapture(t, f.root)
	exit, plain, stderr := f.call(t, f.dir, input, "request", delegateChange)
	if exit != 0 || stderr != "" || !strings.Contains(plain, id) || !strings.Contains(plain, payload) {
		t.Errorf("plain redelivery must return the same ID and path: exit=%d stdout=%q stderr=%q", exit, plain, stderr)
	}
	if after := migrateCapture(t, f.root); !reflect.DeepEqual(after, before) {
		t.Error("pending redelivery changed the checkout, refs or index")
	}
	if strings.Contains(out+plain+stderr, marker) {
		t.Error("request output included prompt content")
	}
	assertPlainHostedAuditMode(t, plain, mode, denials)
	return id, payload
}

func assertPlainHostedAuditMode(t *testing.T, plain, mode string, denials bool) {
	t.Helper()
	modeLabel := regexp.MustCompile(`\baudit[ _-]*mode\b`)
	modeValue := regexp.MustCompile(`\b(strict|trusted)\b`)
	accessCheck := regexp.MustCompile(`\b(?:isolation|sandbox|tools?|filesystem)(?:\b|_)`)
	isolationClaim := regexp.MustCompile(`\b(?:(?:verified|confirmed) (?:host |audit |auditor )?isolation|isolation (?:is |was )?(?:verified|confirmed))\b`)
	lines := strings.Split(strings.ToLower(plain), "\n")
	var modes []string
	for _, line := range lines {
		if modeLabel.MatchString(line) && !strings.Contains(line, "declared") && !strings.Contains(line, "checked") {
			modes = append(modes, modeValue.FindString(line))
		}
	}
	if mode == "" && len(modes) != 0 || mode != "" && !slices.Equal(modes, []string{mode}) {
		t.Errorf("plain request audit mode=%q, want %q: %s", modes, mode, plain)
	}
	if !slices.ContainsFunc(lines, func(line string) bool {
		return strings.Contains(line, "host declared") && strings.Contains(line, fmt.Sprintf("tools_disabled=%t", denials)) &&
			strings.Contains(line, fmt.Sprintf("filesystem_disabled=%t", denials))
	}) {
		t.Errorf("plain request must show the host's two denial declarations: %s", plain)
	}
	if !slices.ContainsFunc(lines, func(line string) bool {
		return strings.Contains(line, "fireweed checked") && strings.Contains(line, "approved_change=true") &&
			strings.Contains(line, "protected_inputs=true") && !accessCheck.MatchString(line)
	}) || isolationClaim.MatchString(strings.ToLower(plain)) {
		t.Errorf("plain request must report Fireweed's checks separately from host isolation: %s", plain)
	}
}

func assertHostedAuditRequestRefusal(t *testing.T, f delegateFixture, input string, wantExit int, code string, cause ...string) {
	t.Helper()
	before := migrateCapture(t, f.root)
	exit, out, stderr := f.call(t, f.dir, input, "request", delegateSlug, "--json")
	nextCLIDiagnostic(t, exit, wantExit, out, stderr, true, code)
	message := assertFailedJSON(t, out, code)
	for _, detail := range append(cause, "delegate status") {
		if !strings.Contains(strings.ToLower(message), detail) {
			t.Errorf("%s diagnostic lacks %q: %s", code, detail, message)
		}
	}
	if after := migrateCapture(t, f.root); !reflect.DeepEqual(after, before) {
		t.Error("refused request changed the checkout, refs or index")
	}
}
