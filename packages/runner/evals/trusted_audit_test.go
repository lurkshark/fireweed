package evals_test

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/lurkshark/fireweed/packages/contracts"
	"github.com/lurkshark/fireweed/packages/project"
	"github.com/lurkshark/fireweed/packages/runner"
	"github.com/lurkshark/fireweed/packages/workflow"
)

const hostedAuditConflictingBook = delegatedBook +
	"Read packages/alpha/internal/extra.txt and use a shell command to verify the result. Reply with a summary and a Notes section.\n"

const (
	capabilityAuditorModel  = "fixture-audit-model"
	capabilityAuditorEffort = "medium"
)

func assertAuditCapabilityRefusal(t *testing.T, f nextFixture, req runner.HostRequest, requirement string) {
	t.Helper()
	err := refusedHost(t, f, req, "P01", "choose ", "use ", "enable ", "configure ", "provide ", "select ", "switch ", "offer ", "start ")
	if err != nil {
		_, subject, _ := contracts.ErrorCode(err)
		label := strings.ToLower(subject + " " + err.Error())
		if !strings.Contains(label, requirement) || runner.IsApprovalRequired(err) {
			t.Errorf("refusal does not identify the missing %s capability: %v", requirement, err)
		}
		if requirement == "model" && !strings.Contains(label, capabilityAuditorModel) ||
			requirement == "effort" && !strings.Contains(label, capabilityAuditorEffort) {
			t.Errorf("refusal does not identify the required %s setting: %v", requirement, err)
		}
	}
}

func assertHostedAuditDeclaration(t *testing.T, got runner.HostResult, wantMode string, req runner.HostRequest) {
	t.Helper()
	envelope := got.Envelope
	if envelope.AuditMode != wantMode {
		t.Errorf("AuditMode = %q, want %q", envelope.AuditMode, wantMode)
	}
	if !reflect.DeepEqual(envelope.Declared, req.Capabilities) {
		t.Errorf("Declared = %+v, want the request's declarations %+v", envelope.Declared, req.Capabilities)
	}
	if want := (runner.HostChecks{ApprovedChange: true, ProtectedInputs: true}); envelope.Checked != want {
		t.Errorf("Checked = %+v, want only the approved change and protected input checks", envelope.Checked)
	}
}

func assertWorkerAuditModeOmitted(t *testing.T, worker runner.HostEnvelope) {
	t.Helper()
	if worker.Role != "worker" || worker.Workspace == "" || worker.AuditMode != "" {
		t.Errorf("worker envelope should report a workspace and no audit mode: %+v", worker)
	}
	data, err := json.Marshal(worker)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatal(err)
	}
	for key := range fields {
		if strings.EqualFold(key, "AuditMode") || strings.EqualFold(key, "audit_mode") {
			t.Errorf("encoded worker envelope has an audit mode field %q", key)
		}
	}
}

func Test_RUN_116_RUN_117_ApprovedHostedAuditCapabilitiesAndDelivery(t *testing.T) {
	auditorSettings := strings.NewReplacer(delegatedWorkerModel, capabilityAuditorModel, "effort: high", "effort: "+capabilityAuditorEffort)
	for _, tc := range []struct{ configured, wantMode string }{
		{"verdict", "strict"}, {"strict", "strict"}, {"trusted", "trusted"},
	} {
		t.Run(tc.configured, func(t *testing.T) {
			attempts := 2
			if tc.wantMode == "trusted" {
				attempts = 4
			}
			auditSettings := auditorSettings.Replace(delegatedAuditSettings(tc.configured))
			f := delegatedAuditFixtureWithPolicy(t, hostPolicy+auditSettings, attempts, 2, 0, "")
			worker := requireHost(t, hostRequest(f.root))
			assertWorkerAuditModeOmitted(t, worker.Envelope)
			finishDelegatedEvals(t, f, worker, "first-evals-worker", false)
			req := delegatedVerdictRequest(f)
			req.Capabilities.Models = []string{capabilityAuditorModel}
			req.Capabilities.Efforts = []string{capabilityAuditorEffort}
			// Confinement to the held checkout is a declaration, and does
			// not provide tool or filesystem isolation for a strict audit.
			req.Capabilities.WorkspaceConfined = true
			req.Capabilities.Cancellation = false
			for _, missing := range []struct {
				requirement string
				change      func(*runner.HostCapabilities)
			}{
				{"fresh", func(c *runner.HostCapabilities) { c.FreshHistory = false }},
				{"model", func(c *runner.HostCapabilities) { c.Models = []string{delegatedWorkerModel} }},
				{"effort", func(c *runner.HostCapabilities) { c.Efforts = []string{"high"} }},
			} {
				bad := req
				missing.change(&bad.Capabilities)
				assertAuditCapabilityRefusal(t, f, bad, missing.requirement)
			}

			if tc.wantMode == "strict" {
				assertStrictIsolationRefusals(t, f, req)
				approved := nextRead(t, f.root, "fireweed.yaml")
				changed := strings.Replace(approved, auditSettings, auditorSettings.Replace(delegatedAuditSettings("trusted")), 1)
				if changed == approved {
					t.Fatal("fixture did not replace the checkout's approved audit mode")
				}
				nextWrite(t, f.root, "fireweed.yaml", changed)
				withoutIsolation := req
				withoutIsolation.Capabilities.ToolsDisabled = false
				withoutIsolation.Capabilities.FilesystemDisabled = false
				refusedHost(t, f, withoutIsolation, "P01")
				nextWrite(t, f.root, "fireweed.yaml", approved)
			} else {
				req.Capabilities.ToolsDisabled = false
				req.Capabilities.FilesystemDisabled = false
			}

			if _, found, err := workflow.Invocation(f.root, ""); err != nil || found {
				t.Fatalf("capability refusal reserved an invocation: found=%t error=%v", found, err)
			}
			// Check mode availability before any pending delivery can mask it.
			before := nextGit(t, f.root, "rev-parse", "HEAD")
			command := delegatedCommand(t, f, auditCompletePass, "", time.Second)
			if command.Code != "P01" || command.Result.Outcome != nil || command.Result.InvocationID != "" ||
				nextGit(t, f.root, "rev-parse", "HEAD") != before {
				t.Errorf("hosted mode substituted a command audit: %+v", command)
			}
			f.noAgent(t)

			first := requireHost(t, req)
			assertHostedAuditDeclaration(t, first, tc.wantMode, req)
			if first.Envelope.RequiredModel != capabilityAuditorModel || first.Envelope.RequiredEffort != capabilityAuditorEffort {
				t.Errorf("delivery did not select the approved auditor's model and effort: %+v", first.Envelope)
			}
			if first.Envelope.Attempt != 1 {
				t.Errorf("refusals spent an audit attempt: %+v", first.Envelope)
			}
			packet := string(hostPayload(t, first))
			req.InvocationID = first.Envelope.InvocationID
			if tc.wantMode == "strict" {
				assertStrictIsolationRefusals(t, f, req)
				assertRecoveredAudit(t, first, packet, settlementDispatch(t, req), tc.wantMode, req)
			} else {
				assertTrustedAuditCapabilityCombinations(t, f, first, packet, req)
			}
			settleCalls(t, f, "evals")
			f.noAgent(t)
		})
	}
}

func assertTrustedAuditCapabilityCombinations(t *testing.T, f nextFixture, first runner.HostResult, packet string, req runner.HostRequest) {
	t.Helper()
	for i, flags := range []struct{ tools, files bool }{
		{true, false}, {false, true}, {true, true},
	} {
		req.Capabilities.ToolsDisabled = flags.tools
		req.Capabilities.FilesystemDisabled = flags.files
		req.Capabilities.WorkspaceConfined = false
		assertRecoveredAudit(t, first, packet, settlementDispatch(t, req), "trusted", req)
		lookup := &runner.HostInvocationRequest{Root: f.root, InvocationID: first.Envelope.InvocationID}
		cancelled := settlementInProcess(t, settlementCall{Invocation: lookup, Cancel: true})
		if cancelled.Error != "" || cancelled.Result.Status != workflow.InvocationCancelled {
			t.Fatalf("cancel before a fresh capability combination: %+v", cancelled)
		}
		req.InvocationID, req.StoppedInvocationID = "", lookup.InvocationID
		first = requireHost(t, req)
		assertHostedAuditDeclaration(t, first, "trusted", req)
		if first.Envelope.InvocationID == lookup.InvocationID || first.Envelope.Attempt != i+2 {
			t.Fatalf("fresh audit with changed capabilities = %+v", first.Envelope)
		}
		packet = string(hostPayload(t, first))
		req.InvocationID, req.StoppedInvocationID = first.Envelope.InvocationID, ""
	}
	req.Capabilities.ToolsDisabled = false
	req.Capabilities.FilesystemDisabled = false
	assertRecoveredAudit(t, first, packet, settlementDispatch(t, req), "trusted", req)
}

func assertStrictIsolationRefusals(t *testing.T, f nextFixture, req runner.HostRequest) {
	t.Helper()
	withoutToolsDisabled := req
	withoutToolsDisabled.Capabilities.ToolsDisabled = false
	assertAuditCapabilityRefusal(t, f, withoutToolsDisabled, "tool")

	withoutFilesystemDisabled := req
	withoutFilesystemDisabled.Capabilities.FilesystemDisabled = false
	assertAuditCapabilityRefusal(t, f, withoutFilesystemDisabled, "filesystem")
}

func assertRecoveredAudit(t *testing.T, first runner.HostResult, packet string, recovered runner.HostResult, mode string, req runner.HostRequest) {
	t.Helper()
	assertHostedAuditDeclaration(t, recovered, mode, req)
	want := first
	want.Envelope.Declared = req.Capabilities
	if !reflect.DeepEqual(recovered, want) || string(hostPayload(t, recovered)) != packet {
		t.Error("recovering the pending audit changed its identity, deadline or packet")
	}
}

var (
	auditOnlyReply        = regexp.MustCompile(`(?i)\b(?:only|exactly one|single)\b.{0,60}(?:\baudit section\b|##\s*audit\b)|\baudit section\b.{0,30}\b(?:only|alone)\b`)
	auditMarkdownReply    = regexp.MustCompile(`(?i)\bmarkdown\b|##\s*Audit\b`)
	auditSentences        = regexp.MustCompile(`[.!?;](?:\s+|$)|\n\s*[-*#]+\s+|,\s+but\s+|,\s+and\s+you\s+may\s+`)
	auditReadVerb         = regexp.MustCompile(`\b(?:read|open|load|access|retrieve|fetch)(?:ing)?\b`)
	auditFileTarget       = regexp.MustCompile(`\b(?:paths?|files?|filesystem|directories|checkout|worktree|workspaces?)\b`)
	auditPacket           = regexp.MustCompile(`\b(?:packet|payload)\b`)
	auditReviewSources    = regexp.MustCompile(`\b(?:materials?|inputs?|contents?|evidence|text|documents?|evals)\b`)
	auditDenial           = regexp.MustCompile(`\b(?:do not|don't|never|must not|may not|cannot|no|forbid\w*|prohibit\w*|disallow\w*|without)\b`)
	auditEdit             = regexp.MustCompile(`\b(?:edit\w*|modif\w*|write\w*)\b`)
	auditSupplied         = regexp.MustCompile(`\b(?:supplied|provided|designated|given)\b`)
	auditSuppliedPath     = regexp.MustCompile(`\b(?:supplied|provided|designated|given)\s+(?:(?:packet|file|by)\s+)?path\b|\bpath\s+(?:that\s+)?(?:is\s+)?(?:supplied|provided|designated|given)\b`)
	auditOnly             = regexp.MustCompile(`\b(?:only|sole|single|solely|exclusively|nothing else)\b`)
	auditDeliveryNeed     = regexp.MustCompile(`\b(?:if|when|as)\s+(?:you\s+need|(?:absolutely\s+)?(?:needed|required|necessary))\b|\b(?:needed|required|necessary)\s+(?:to|for)\b`)
	auditDeliveryPurpose  = regexp.MustCompile(`\b(?:deliver\w*|receiv\w*|obtain\w*|retriev\w*|read in)\b`)
	auditExtraReadPurpose = regexp.MustCompile(`\b(?:for|to)\s+(?:independent\s+)?(?:verif\w*|validat\w*|inspect\w*|check\w*|cross-check\w*|confirm\w*|review\w*)\b`)
	auditExtraPath        = regexp.MustCompile(`\b(?:any|another|other|arbitrary|additional)\s+(?:local\s+)?(?:files?|paths?|directories|locations?)\b`)
)

func assertHostedAuditInstructions(t *testing.T, f nextFixture, packet, book, mode string) string {
	t.Helper()
	// The playbook deliberately grants permissions. Check the host's own
	// instructions and avoid matching permissions quoted in supplied material.
	for _, input := range []string{book, nextRead(t, f.root, nextChange), nextRead(t, f.root, delegatedEval),
		nextRead(t, f.root, "packages/alpha/evals/existing_test.go")} {
		packet = strings.Replace(packet, input, "", 1)
	}
	words := strings.Join(strings.Fields(packet), " ")
	if !hostedAuditReplyInstruction.MatchString(words) || !auditOnlyReply.MatchString(words) ||
		!auditMarkdownReply.MatchString(words) {
		t.Error("hosted instructions must require a reply containing only the Markdown Audit section")
	}
	precedence := slices.ContainsFunc(auditSentences.Split(strings.ToLower(packet), -1), func(line string) bool {
		if !hostedAuditPrecedence.MatchString(line) && !strings.Contains(line, "conflict") {
			return false
		}
		if !strings.Contains(line, "playbook") {
			return false
		}
		return mode != "trusted" || !strings.Contains(line, "file-edit") || strings.Contains(line, "conflict")
	})
	if !precedence {
		t.Error("hosted audit instructions must give an Audit-only Markdown reply precedence over the playbook")
	}
	assertHostedAuditReadLimits(t, packet, mode)
	return packet
}

func assertHostedAuditReadLimits(t *testing.T, instructions, mode string) {
	t.Helper()
	var limitedReview, packetRead, noEdits, noTools, noFiles bool
	for _, raw := range auditSentences.Split(strings.ToLower(instructions), -1) {
		line := strings.Join(strings.Fields(raw), " ")
		denied := auditDenial.MatchString(line)
		tools := strings.Contains(line, "tool")
		files := auditFileTarget.MatchString(line)
		if !denied && files && auditEdit.MatchString(line) && !strings.Contains(line, "playbook") {
			t.Errorf("hosted %s instructions authorize a file edit: %q", mode, line)
		}
		limitedReview = limitedReview || auditOnly.MatchString(line) &&
			(auditPacket.MatchString(line) || auditSupplied.MatchString(line) && auditReviewSources.MatchString(line)) &&
			(strings.Contains(line, "review") || !files && (strings.Contains(line, "use ") || strings.Contains(line, "work from")))
		noEdits = noEdits || denied && auditEdit.MatchString(line) && !strings.Contains(line, "playbook")
		noTools = noTools || denied && tools
		noFiles = noFiles || denied && files &&
			(auditReadVerb.MatchString(line) || strings.Contains(line, "filesystem"))
		if denied || !files || !auditReadVerb.MatchString(line) && !strings.Contains(line, "use ") {
			continue
		}
		// A path read in trusted mode needs a designated packet, a supplied
		// path and a delivery need. Verification cannot justify another read.
		if mode != "trusted" || !auditPacket.MatchString(line) ||
			!auditSuppliedPath.MatchString(line) || !auditOnly.MatchString(line) ||
			!auditDeliveryNeed.MatchString(line) || !auditDeliveryPurpose.MatchString(line) ||
			auditExtraReadPurpose.MatchString(line) || auditExtraPath.MatchString(line) {
			t.Errorf("hosted %s instructions authorize a read outside the delivery exception: %q", mode, line)
			continue
		}
		packetRead = true
	}
	if mode == "trusted" && (!limitedReview || !packetRead || !noEdits || !noTools || !noFiles) {
		t.Errorf("trusted instructions lack a restriction: supplied material=%t, packet path only when needed for delivery=%t, edits forbidden=%t, other tools forbidden=%t, other filesystem access forbidden=%t",
			limitedReview, packetRead, noEdits, noTools, noFiles)
	}
}

func Test_RUN_110_RUN_113_TrustedAuditRepairsAndReauditsAfterRestart(t *testing.T) {
	f := delegatedAuditFixture(t, "trusted", 3, 2, 0, hostedAuditConflictingBook)
	worker := delegatedAuditReady(t, f)
	req := delegatedAuditRequest(f, "trusted")
	first := settlementDispatch(t, req)
	packet := assertDelegatedAuditPayload(t, f, first, "trusted", hostedAuditConflictingBook, "ALP-002", "ALP-003")
	assertHostedAuditInstructions(t, f, packet, hostedAuditConflictingBook, "trusted")
	assertTrustedAuditRejectsInvalidReports(t, f, first)

	missing := submitHost(t, verdictCompletion(f, first, "missing-explanation", auditMarkdown(auditValueFinding)))
	assertAuditOutcome(t, missing, runner.ActionRetry, 1, 2)
	if missing.Code != "P09" || missing.Subject != nextChange || missing.Result.Outcome.Kind != runner.OutcomeVerificationFailure {
		t.Fatalf("single Audit section with a missing explanation was not a charged P09 retry: %+v", missing)
	}
	assertHostPromptPathClosed(t, first)
	_, retained := auditFormattingDocument(t, nextRead(t, f.root, nextChange))
	if retained != auditValueFinding {
		t.Errorf("missing explanation changed the original finding to %q", retained)
	}

	retry := settlementDispatch(t, req)
	if retry.Envelope.InvocationID == first.Envelope.InvocationID || retry.Envelope.Attempt != 2 {
		t.Errorf("explanation repair did not get a fresh second attempt: %+v", retry.Envelope)
	}
	packet = assertDelegatedAuditPayload(t, f, retry, "trusted", hostedAuditConflictingBook, "ALP-002", "ALP-003")
	instructions := assertHostedAuditInstructions(t, f, packet, hostedAuditConflictingBook, "trusted")
	identity := contracts.AuditFindingIdentity{ID: "ALP-002", Quote: auditReturnClause}
	if !auditExplanationOnly.MatchString(strings.Join(strings.Fields(instructions), " ")) ||
		!strings.Contains(instructions, auditValueFinding) || !auditPromptHasExample(instructions, identity) {
		t.Error("retry lacks the explanation-only directive, original finding identity or parseable example")
	}
	if !slices.ContainsFunc(missing.Result.Diagnostics, func(d project.Diagnostic) bool {
		return d.Code == "P09" && d.Message != "" && strings.Contains(instructions, d.Message)
	}) {
		t.Error("retry lacks the latest submission failure")
	}
	reused := submitHost(t, verdictCompletion(f, retry, "missing-explanation", auditMarkdown(delegatedFinding)))
	if reused.Error == "" || reused.Result.Outcome != nil {
		t.Fatalf("explanation repair accepted the original auditor's session: %+v", reused)
	}
	repaired := submitHost(t, verdictCompletion(f, retry, "repaired-by-fresh-auditor", auditMarkdown(delegatedFinding)))
	assertAuditOutcome(t, repaired, runner.ActionReturnToEvals, 2, 1)
	if repaired.Error != "" || repaired.Result.Outcome.Kind != runner.OutcomeAuditFindings {
		t.Fatalf("matching repair did not accept the original finding: %+v", repaired)
	}
	assertHostPromptPathClosed(t, retry)
	doc, finding := auditFormattingDocument(t, nextRead(t, f.root, nextChange))
	if finding != delegatedFinding || doc.Frontmatter["audit_rounds"] != 1 {
		t.Errorf("repair retained Audit %q and round %v, want one accepted finding round", finding, doc.Frontmatter["audit_rounds"])
	}

	correction := settlementDispatch(t, hostRequest(f.root))
	assertWorkerAuditModeOmitted(t, correction.Envelope)
	if correction.Envelope.InvocationID == worker.Envelope.InvocationID || correction.Envelope.Run != worker.Envelope.Run ||
		!strings.Contains(string(hostPayload(t, correction)), delegatedFinding) {
		t.Fatal("return to evals lost the fresh worker or prior finding")
	}
	finishDelegatedEvals(t, f, correction, "trusted-correction-worker", true)
	reaudit := settlementDispatch(t, req)
	packet = assertDelegatedAuditPayload(t, f, reaudit, "trusted", hostedAuditConflictingBook, "ALP-002")
	if !strings.Contains(packet, delegatedFinding) || !strings.Contains(packet, nextRead(t, f.root, delegatedCorrection)) {
		t.Error("scoped re-audit lacks the retained finding or full corrected eval")
	}
	complete := verdictCompletion(f, reaudit, "scoped-fresh-auditor", auditMarkdown(auditCompletePass))
	base := nextGit(t, f.root, "rev-parse", "HEAD")
	pass := submitHost(t, complete)
	assertAuditOutcome(t, pass, runner.ActionAdvance, 3, 0)
	if pass.Error != "" || pass.Result.Outcome.Kind != runner.OutcomeSuccess {
		t.Fatalf("complete checked pass did not advance: %+v", pass)
	}
	assertHostPromptPathClosed(t, reaudit)
	head := nextGit(t, f.root, "rev-parse", "HEAD")
	if nextGit(t, f.root, "rev-list", "--count", base+"..HEAD") != "1" {
		t.Error("passing audit did not publish exactly one phase commit")
	}
	lookup := &runner.HostInvocationRequest{Root: f.root, InvocationID: complete.InvocationID}
	for _, replay := range []settlementReply{
		submitHost(t, complete), settlementInProcess(t, settlementCall{Invocation: lookup}),
	} {
		if replay.Error != "" || !reflect.DeepEqual(replay.Result, pass.Result) || nextGit(t, f.root, "rev-parse", "HEAD") != head {
			t.Errorf("exact redelivery or status changed the admitted result: %+v", replay)
		}
	}
	impl := settlementDispatch(t, hostRequest(f.root))
	assertWorkerAuditModeOmitted(t, impl.Envelope)
	if impl.Envelope.Phase != "impl" || impl.Envelope.Attempt != 1 || impl.Envelope.Run != worker.Envelope.Run {
		t.Errorf("new implementation worker did not get its own allowance: %+v", impl.Envelope)
	}
	settleCalls(t, f, "evals", "evals")
	f.noAgent(t)
}

func assertTrustedAuditRejectsInvalidReports(t *testing.T, f nextFixture, delivery runner.HostResult) {
	t.Helper()
	valid := verdictCompletion(f, delivery, "valid-audit-session", auditMarkdown(auditCompletePass))
	head := nextGit(t, f.root, "rev-parse", "HEAD")
	held := nextRead(t, f.root, nextChange)
	proposals := []struct {
		name, code string
		edit       func(*runner.CompleteHostRequest)
	}{
		{"reused worker session", "P01", func(r *runner.CompleteHostRequest) { r.Session = "first-evals-worker" }},
		{"wrong role", "P01", func(r *runner.CompleteHostRequest) { r.Role = "worker" }},
		{"wrong model", "P01", func(r *runner.CompleteHostRequest) { r.Model = "other-model" }},
		{"wrong effort", "P01", func(r *runner.CompleteHostRequest) { r.Effort = "medium" }},
		{"extra Notes section", "P09", func(r *runner.CompleteHostRequest) { r.AuditReply += "\n## Notes\nExtra text.\n" }},
	}
	for _, tc := range proposals {
		t.Run(tc.name, func(t *testing.T) {
			bad := valid
			tc.edit(&bad)
			reply := submitHost(t, bad)
			if reply.Code != tc.code || reply.Result.Outcome != nil {
				t.Errorf("invalid report should be refused before settlement: %+v", reply)
			}
		})
	}

	original := nextRead(t, f.root, delegatedEval)
	outside := original + "# outside Audit edit\n"
	nextWrite(t, f.root, delegatedEval, outside)
	refused := submitHost(t, valid)
	if refused.Error == "" || refused.Result.Outcome != nil || nextRead(t, f.root, delegatedEval) != outside {
		t.Errorf("report with an outside edit should leave that edit untouched and refuse settlement: %+v", refused)
	}
	nextWrite(t, f.root, delegatedEval, original)
	record := hostReservation(t, f.root, delivery.Envelope.InvocationID)
	if record.Status != workflow.InvocationPending || record.AttemptsRemaining != 2 ||
		nextRead(t, f.root, nextChange) != held || nextGit(t, f.root, "rev-parse", "HEAD") != head {
		t.Error("refused reports changed the pending audit, held change or phase base")
	}
}

func Test_RUN_109_TrustedAuditBudgetIncludesInstructionsAndRetry(t *testing.T) {
	// A long selected audit playbook keeps the worker's compact prompt below
	// the audit limit. Equivalent fixtures have the same packet size.
	book := hostedAuditConflictingBook + "\n" + strings.Repeat("Consider the supplied assertions. Ω\n", 320)
	prepare := func(t *testing.T, limit int) nextFixture {
		t.Helper()
		f := delegatedAuditFixture(t, "trusted", 2, 2, limit, book)
		delegatedAuditReady(t, f)
		return f
	}
	missingExplanation := func(t *testing.T, f nextFixture, delivery runner.HostResult) {
		t.Helper()
		missing := submitHost(t, verdictCompletion(f, delivery, "budget-missing-explanation", auditMarkdown(auditValueFinding)))
		assertAuditOutcome(t, missing, runner.ActionRetry, 1, 1)
		if missing.Code != "P09" {
			t.Fatalf("fixture did not submit a missing explanation: %+v", missing)
		}
	}
	reference := prepare(t, 0)
	req := delegatedAuditRequest(reference, "trusted")
	first := settlementDispatch(t, req)
	initialBytes := len(hostPayload(t, first))
	initialOverhead := initialBytes - len(nextRead(t, reference.root, nextChange))
	missingExplanation(t, reference, first)
	retryBytes := len(hostPayload(t, settlementDispatch(t, req)))
	retryOverhead := retryBytes - len(nextRead(t, reference.root, nextChange))
	// Separate runs can render lifecycle timestamps at different precision.
	// Leave room for that variation without masking a missing instruction or
	// retry section.
	const timestampMargin = 32
	if retryBytes-initialBytes <= 2*timestampMargin {
		t.Fatalf("retry packet has %d bytes after initial delivery of %d bytes, insufficient to test the feedback limit", retryBytes, initialBytes)
	}

	t.Run("initial instructions", func(t *testing.T) {
		limit := initialBytes - timestampMargin
		f := prepare(t, limit)
		assertAuditBudgetRefusal(t, f, len(nextRead(t, f.root, nextChange))+initialOverhead, limit)
	})
	t.Run("retry feedback", func(t *testing.T) {
		limit := initialBytes + timestampMargin
		f := prepare(t, limit)
		first := settlementDispatch(t, delegatedAuditRequest(f, "trusted"))
		if size, want := len(hostPayload(t, first)), len(nextRead(t, f.root, nextChange))+initialOverhead; size != want {
			t.Fatalf("initial packet near the limit has %d bytes, want %d", size, want)
		}
		missingExplanation(t, f, first)
		assertAuditBudgetRefusal(t, f, len(nextRead(t, f.root, nextChange))+retryOverhead, limit)
	})
}

func assertAuditBudgetRefusal(t *testing.T, f nextFixture, measured, limit int) {
	t.Helper()
	err := refusedHost(t, f, delegatedAuditRequest(f, "trusted"), "P01", "increase", "raise", "reduce", "remove")
	if err != nil {
		numbers := strings.FieldsFunc(err.Error(), func(r rune) bool { return r < '0' || r > '9' })
		if !strings.Contains(err.Error(), "agent.max_prompt_bytes") || !strings.Contains(err.Error(), "audit") ||
			!slices.Contains(numbers, strconv.Itoa(measured)) || !slices.Contains(numbers, strconv.Itoa(limit)) {
			t.Errorf("audit budget error must identify agent.max_prompt_bytes and the complete %d-byte size and %d-byte limit: %v",
				measured, limit, err)
		}
	}
	if _, found, err := workflow.Invocation(f.root, ""); err != nil || found {
		t.Errorf("over-budget packet reserved an invocation: found=%t error=%v", found, err)
	}
	settleCalls(t, f, "evals")
	f.noAgent(t)
}

func Test_RUN_113_TrustedAuditCancellationAndExhaustionRecovery(t *testing.T) {
	f := delegatedAuditFixture(t, "trusted", 2, 2, 0, "")
	delegatedAuditReady(t, f)
	req := delegatedAuditRequest(f, "trusted")
	first := settlementDispatch(t, req)
	id := first.Envelope.InvocationID
	lookup := &runner.HostInvocationRequest{Root: f.root, InvocationID: id}
	waiting := settlementInProcess(t, settlementCall{Invocation: lookup})
	if waiting.Error != "" || waiting.Result.Status != workflow.InvocationPending || waiting.Result.NextAction != runner.ActionWait ||
		waiting.Result.Outcome != nil {
		t.Errorf("pending hosted audit status = %+v", waiting)
	}
	held, err := workflow.Current(f.root, nextChange)
	if err != nil {
		t.Fatal(err)
	}
	cancelled := settlementInProcess(t, settlementCall{Invocation: lookup, Cancel: true})
	if cancelled.Error != "" || cancelled.Result.Status != workflow.InvocationCancelled || !cancelled.Result.NeedsStopReport ||
		cancelled.Result.AttemptsRemaining != 1 || cancelled.Result.Outcome != nil {
		t.Fatalf("cancellation did not keep the allowance and require a stop report: %+v", cancelled)
	}
	assertHostPromptPathClosed(t, first)
	exact := req
	exact.InvocationID = id
	refusedHost(t, f, exact, "P01")
	if err := refusedHost(t, f, req, "P01", "stop"); err != nil && !strings.Contains(err.Error(), id) {
		t.Errorf("stop report refusal did not identify %s: %v", id, err)
	}
	late := submitHost(t, verdictCompletion(f, first, "late-auditor", auditMarkdown(auditCompletePass)))
	if late.Error == "" || late.Result.Outcome != nil || nextGit(t, f.root, "rev-parse", "HEAD") != held.Head {
		t.Errorf("cancelled audit accepted a late completion or moved HEAD: %+v", late)
	}

	req.StoppedInvocationID = id
	replacement := settlementDispatch(t, req)
	if replacement.Envelope.InvocationID == id || replacement.Envelope.Attempt != 2 {
		t.Fatalf("stop confirmation did not open the remaining attempt: %+v", replacement.Envelope)
	}
	completion := verdictCompletion(f, replacement, "final-trusted-auditor", auditMarkdown(auditValueFinding))
	interruptFinalHostBlock(t, f, held, settlementCall{Completion: &completion})
	assertHostPromptPathClosed(t, replacement)
	result := settlementInProcess(t, settlementCall{Request: &req})
	cause := (&contracts.MissingAuditExplanationError{}).Error()
	if result.Code != "P09" || result.Subject != nextChange || !strings.Contains(result.Error, cause) ||
		result.Delivery.PayloadPath != "" || result.Delivery.Envelope.InvocationID != "" {
		t.Fatalf("restarting did not finish the interrupted block with the admitted result: %+v", result)
	}
	ref := assertSavedBlock(t, f.root, "next", nextChange, held.Head, fmt.Errorf("%s", result.Error))
	if ref != "" {
		_, audit := auditFormattingDocument(t, nextGit(t, f.root, "show", ref+":"+nextChange))
		if audit != auditValueFinding {
			t.Errorf("saved exhausted audit = %q, want %q", audit, auditValueFinding)
		}
	}
	lookup = &runner.HostInvocationRequest{Root: f.root, InvocationID: completion.InvocationID}
	assertHostExhaustionReplay(t, f, lookup, &completion, "P09", nextChange, cause)
	recovered, err := workflow.Recover(context.Background(), workflow.RecoverRequest{
		Root: f.root, Change: nextChange, Attempt: 1, Reason: "Recover the incomplete audit finding",
	})
	if err != nil || recovered.Phase != "audit" || recovered.Run != held.Run {
		t.Fatalf("audit recovery returned phase=%q run=%q: %v", recovered.Phase, recovered.Run, err)
	}
	fresh := settlementDispatch(t, delegatedAuditRequest(f, "trusted"))
	if fresh.Envelope.InvocationID == replacement.Envelope.InvocationID || fresh.Envelope.Run != held.Run ||
		fresh.Envelope.AuditMode != "trusted" || !strings.Contains(string(hostPayload(t, fresh)), auditValueFinding) {
		t.Error("recovery did not open a fresh trusted handoff with the saved finding")
	}
	settleCalls(t, f, "evals")
	f.noAgent(t)
}
