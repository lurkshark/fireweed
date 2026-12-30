package evals_test

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lurkshark/fireweed/packages/assets"
	"github.com/lurkshark/fireweed/packages/contracts"
	"github.com/lurkshark/fireweed/packages/project"
	"github.com/lurkshark/fireweed/packages/runner"
	"github.com/lurkshark/fireweed/packages/workflow"
)

const (
	delegatedEval        = "packages/alpha/evals/value.sh"
	delegatedCorrection  = "packages/alpha/evals/subsequent.sh"
	delegatedFinding     = auditValueFinding + " — There is no assertion about a subsequent call."
	delegatedBook        = "# Project audit instructions Ω\n\nEdit the held change file and write the result in its Audit section.\n"
	delegatedWorkerModel = "fixture-model"
	hostedAuditSettings  = "    audit: {model: " + delegatedWorkerModel + ", effort: high"
)

func delegatedAuditSettings(mode string) string {
	switch mode {
	case "command":
		return ""
	case "verdict":
		return hostedAuditSettings + "}\n"
	default:
		return hostedAuditSettings + ", mode: " + mode + "}\n"
	}
}

func delegatedAuditFixture(t *testing.T, mode string, attempts, rounds, budget int, book string) nextFixture {
	t.Helper()
	return delegatedAuditFixtureWithPolicy(t, hostPolicy+delegatedAuditSettings(mode), attempts, rounds, budget, book)
}

func delegatedAuditFixtureWithPolicy(t *testing.T, hostSettings string, attempts, rounds, budget int, book string) nextFixture {
	t.Helper()
	f := newNextFixture(t, true, true, "exit")
	change := nextRead(t, f.root, nextChange)
	change = strings.Replace(change, "Alpha MUST return the new value.\n", "Alpha MUST return the new value.\n"+auditReturnClause+"\n", 1)
	change = strings.Replace(change, "## Modified", "### new:old-value\n\nAlpha MUST stop returning the old value.\n\n## Modified", 1)
	nextWrite(t, f.root, nextChange, change)
	if book != "" {
		nextWrite(t, f.root, ".fireweed/playbooks/audit.md", book)
	}
	// These competing inputs help detect worker context or an incorrect eval scope.
	nextWrite(t, f.root, "packages/beta/SPEC.md", "---\nname: beta\nid_prefix: BET\ndepends_on: []\n---\n# Beta\n\n## Specs\n\n### BET-001\nBeta MUST work.\n")
	nextWrite(t, f.root, "packages/beta/evals/foreign.txt", "FOREIGN_EVAL_BODY\n")
	nextWrite(t, f.root, "packages/alpha/internal/extra.txt", "PRIVATE_IMPLEMENTATION_BODY\n")
	nextWrite(t, f.root, ".fireweed/eval.sh", `#!/bin/sh
set -eu
printf '%s\n' "$(sed -n 's/^phase: //p' changes/0001-next.md)" >> "$3/verify-calls"
failed=0
{
  printf '<testsuite><testcase name="ALP-001"/>'
  if [ -f packages/alpha/evals/value.sh ]; then
    for id in ALP-002 ALP-003; do
      printf '<testcase name="%s_value" classname="delegation">' "$id"
      if ! sh packages/alpha/evals/value.sh "$id"; then
        printf '<failure message="retained alpha value assertion failed"/>'
        failed=1
      fi
      printf '</testcase>'
    done
  fi
  if [ -f packages/alpha/evals/subsequent.sh ]; then
    printf '<testcase name="ALP-002_subsequent" classname="delegation">'
    if ! sh packages/alpha/evals/subsequent.sh; then
      printf '<failure message="retained subsequent value assertion failed"/>'
      failed=1
    fi
    printf '</testcase>'
  fi
  printf '</testsuite>\n'
} > "$2"
exit "$failed"
`)
	nextWrite(t, f.logDir, "auditor.sh", `#!/bin/bash
set -eu
held=changes/0001-next.md
printf '%s\n' "$PWD" >> "$1/audit-roots"
printf 'audit|%s|%s\n' "$PWD" "$FIREWEED_BIN" >> "$1/invocations"
printf '%s' "$PWD" > "$1/audit.cwd"
printf '%s' "$2" > "$1/audit.prompt"
find . -path './.git' -prune -o -type f -print > "$1/audit.files"
git rev-parse --is-inside-work-tree > "$1/audit.git"
git for-each-ref --format='%(refname)' > "$1/audit.refs"
if git cat-file -e "$(cat "$1/held-audit-oid")^{commit}" 2>/dev/null; then
  printf exposed > "$1/audit-history"
fi
submission=$(cat "$1/audit-reply")
`+replaceFixtureAudit+`
case "$(cat "$1/audit-mode")" in
  exit) exit 17 ;;
  timeout) exec sleep 8 ;;
  outside-change)
    sed 's/One new value is needed./Unapproved motivation./' "$held" > "$1/changed"
    cp "$1/changed" "$held" ;;
  outside-file) printf '\n# unwanted edit\n' >> packages/alpha/evals/value.sh ;;
esac
`)
	config := nextRead(t, f.root, "fireweed.yaml")
	config = strings.Replace(config, "audit:\n", fmt.Sprintf("audit:\n  max_rounds: %d\n", rounds), 1)
	config += fmt.Sprintf("attempts: %d\n", attempts)
	nextWrite(t, f.root, "fireweed.yaml", config)
	settings := hostSettings + "  context: compact\n"
	if budget > 0 {
		settings += fmt.Sprintf("  max_prompt_bytes: %d\n", budget)
	}
	hostStart(t, f, settings)
	return f
}

func delegatedVerdictRequest(f nextFixture) runner.HostRequest {
	req := hostRequest(f.root)
	req.Capabilities.ToolsDisabled = true
	req.Capabilities.FilesystemDisabled = true
	return req
}

func delegatedAuditRequest(f nextFixture, mode string) runner.HostRequest {
	if mode == "trusted" {
		return hostRequest(f.root)
	}
	return delegatedVerdictRequest(f)
}

func writeDelegatedEvals(t *testing.T, f nextFixture, correction bool) {
	t.Helper()
	if correction {
		nextWrite(t, f.root, delegatedCorrection, `#!/bin/sh
value() { sed -n 's/.*return "\([^"]*\)".*/\1/p' packages/alpha/internal/value.go; }
value >/dev/null
test "$(value)" = new # CORRECTION_EVAL_BODY
`)
		return
	}
	nextWrite(t, f.root, delegatedEval, `#!/bin/sh
value=$(sed -n 's/.*return "\([^"]*\)".*/\1/p' packages/alpha/internal/value.go)
case "$1" in
  ALP-002) test "$value" = new ;;
  ALP-003) test "$value" != old ;;
  *) exit 20 ;;
esac
`)
}

func finishDelegatedEvals(t *testing.T, f nextFixture, delivery runner.HostResult, session string, correction bool) {
	t.Helper()
	writeDelegatedEvals(t, f, correction)
	reply := submitHost(t, hostCompletion(delivery, session, runner.OutcomeSuccess))
	state, err := workflow.Current(f.root, nextChange)
	want := 1
	if correction {
		want = 2
	}
	if reply.Error != "" || err != nil || state.Phase != "audit" || delivery.Envelope.Attempt != want {
		t.Fatalf("evals attempt %d completion = phase %q, error %q, current error %v", delivery.Envelope.Attempt, state.Phase, reply.Error, err)
	}
	assertSettledOutcome(t, delivery, reply, runner.OutcomeSuccess, runner.ActionAdvance, state.ClaimOID)
	nextWrite(t, f.logDir, "held-audit-oid", state.Head+"\n")
}

func delegatedAuditReady(t *testing.T, f nextFixture) runner.HostResult {
	t.Helper()
	worker := settlementDispatch(t, hostRequest(f.root))
	finishDelegatedEvals(t, f, worker, "first-evals-worker", false)
	return worker
}

func verdictCompletion(f nextFixture, delivery runner.HostResult, session, markdown string) runner.CompleteHostRequest {
	req := hostCompletion(delivery, session, runner.OutcomeSuccess)
	req.Root, req.AuditReply = f.root, markdown
	return req
}

func auditMarkdown(body string) string { return "## Audit\n\n" + body + "\n" }

func assertDelegatedAuditPayload(t *testing.T, f nextFixture, delivery runner.HostResult, mode, book string, open ...string) string {
	t.Helper()
	envelope := delivery.Envelope
	if envelope.Role != "audit" || envelope.Phase != "audit" || envelope.Alias != "fixture-auditor" ||
		envelope.RequiredModel != delegatedWorkerModel || envelope.RequiredEffort != "high" ||
		envelope.Workspace != "" || envelope.ContextMode != "full" || !envelope.Declared.FreshHistory ||
		mode != "trusted" && (!envelope.Declared.ToolsDisabled || !envelope.Declared.FilesystemDisabled) {
		t.Errorf("unexpected hosted audit envelope: %+v", envelope)
	}
	prompt := string(hostPayload(t, delivery))
	assertAuditFormattingScope(t, prompt, book, open...)
	for _, want := range []string{
		nextRead(t, f.root, nextChange),
		nextRead(t, f.root, delegatedEval), nextRead(t, f.root, "packages/alpha/evals/existing_test.go"),
	} {
		if !strings.Contains(prompt, want) {
			t.Errorf("verdict payload omitted %q", want)
		}
	}
	// The same clause appears in the change's Added section. Parse the projected
	// Specs section to check the copy the auditor will rely on.
	spec, _ := contracts.Section(prompt, "Specs")
	items, err := contracts.ParseItems(spec)
	for _, want := range []struct{ id, clause string }{
		{"ALP-001", "Alpha MUST return its value."},
		{"ALP-002", "Alpha MUST return the new value."},
		{"ALP-002", auditReturnClause},
		{"ALP-003", "Alpha MUST stop returning the old value."},
	} {
		if err != nil || !slices.ContainsFunc(items, func(item contracts.Item) bool {
			return item.ID == want.id && strings.Contains(item.Body, want.clause)
		}) {
			t.Errorf("projected Specs section lacks %s with clause %q: %v", want.id, want.clause, err)
		}
	}
	assertNoDelegatedWorkerContext(t, f, prompt)
	for _, marker := range []string{delivery.Envelope.InvocationID, delivery.PayloadPath, "PermittedOperations"} {
		if strings.Contains(prompt, marker) {
			t.Errorf("audit payload exposed coordinator metadata %q", marker)
		}
	}
	return prompt
}

func assertNoDelegatedWorkerContext(t *testing.T, f nextFixture, prompt string) {
	t.Helper()
	for _, marker := range []string{"FULL_INTERNAL_SECRET", "PRIVATE_IMPLEMENTATION_BODY", "SYSTEM_CONTEXT_MARKER",
		"FOREIGN_EVAL_BODY", "func Value() string { return internal.Value() }", "Permitted edits", f.root} {
		if strings.Contains(prompt, marker) {
			t.Errorf("audit payload exposed %q", marker)
		}
	}
}

func Test_RUN_109_RUN_110_HostAuditInlinesCompactEvalBodies(t *testing.T) {
	book, err := assets.Playbook("audit")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ mode, override, book string }{
		{"verdict", "", book},
		{"strict", hostedAuditConflictingBook, hostedAuditConflictingBook},
		{"trusted", hostedAuditConflictingBook, hostedAuditConflictingBook},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			f := delegatedAuditFixture(t, tc.mode, 2, 2, 0, tc.override)
			worker := settlementDispatch(t, hostRequest(f.root))
			if worker.Envelope.ContextMode != "compact" {
				t.Fatal("fixture worker did not receive compact context")
			}
			workerPrompt := string(hostPayload(t, worker))
			finishDelegatedEvals(t, f, worker, "first-evals-worker", false)
			req := delegatedAuditRequest(f, tc.mode)
			got := settlementDispatch(t, req)
			packet := assertDelegatedAuditPayload(t, f, got, tc.mode, tc.book, "ALP-002", "ALP-003")
			assertHostedAuditInstructions(t, f, packet, tc.book, tc.mode)
			if strings.Contains(packet, workerPrompt) {
				t.Error("audit packet contains the worker prompt")
			}
			req.InvocationID = got.Envelope.InvocationID
			if reopened := settlementDispatch(t, req); !reflect.DeepEqual(reopened, got) || string(hostPayload(t, reopened)) != packet {
				t.Error("restarting the coordinator changed the pending audit delivery or packet bytes")
			}
			f.noAgent(t)
		})
	}
}

func Test_RUN_109_HostAuditRefusesEscapingLinksAndOversizedPayloads(t *testing.T) {
	for _, mode := range []string{"strict", "trusted"} {
		t.Run(mode+"/links", func(t *testing.T) {
			f := delegatedAuditFixture(t, mode, 2, 2, 0, "")
			delegatedAuditReady(t, f)
			req := delegatedAuditRequest(f, mode)
			head := nextGit(t, f.root, "rev-parse", "HEAD")
			for _, input := range []string{"packages/alpha/evals/link.txt", ".fireweed/playbooks/audit.md"} {
				link := filepath.Join(f.root, input)
				if err := os.MkdirAll(filepath.Dir(link), 0755); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(filepath.Join(f.root, disputedValue), link); err != nil {
					t.Fatal(err)
				}
				refusedHost(t, f, req, "")
				if err := os.Remove(link); err != nil {
					t.Fatal(err)
				}
			}
			if got := settlementDispatch(t, req); got.Envelope.Attempt != 1 || nextGit(t, f.root, "rev-parse", "HEAD") != head {
				t.Error("link refusal spent an attempt or moved the held phase base")
			}
			f.noAgent(t)
		})
		t.Run(mode+"/oversized eval", func(t *testing.T) {
			const limit = 48 * 1024
			const largeEval = "packages/alpha/evals/large.txt"
			f := delegatedAuditFixture(t, mode, 2, 2, limit, "")
			worker := settlementDispatch(t, hostRequest(f.root))
			nextWrite(t, f.root, largeEval, strings.Repeat("Ω", limit))
			finishDelegatedEvals(t, f, worker, "first-evals-worker", false)
			refusedHost(t, f, delegatedAuditRequest(f, mode), "P01", "max_prompt_bytes")
			if _, found, err := workflow.Invocation(f.root, ""); err != nil || found {
				t.Errorf("oversized packet reserved an invocation: found=%t error=%v", found, err)
			}
			f.noAgent(t)
		})
	}
}

var hostedAuditReplyInstruction = regexp.MustCompile(`(?i)\b(?:return|reply|respond|send)\b.{0,140}\baudit(?: section)?\b|\baudit section\b.{0,140}\b(?:reply|response)\b`)
var hostedAuditPrecedence = regexp.MustCompile(`(?i)\b(?:overrid\w*|preceden\w*|supersed\w*|ignore\w*|instead|rather than)\b`)

func Test_RUN_110_RUN_111_HostAuditExplanationRetry(t *testing.T) {
	builtin, err := assets.Playbook("audit")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, override, book string }{
		{"embedded", "", builtin}, {"project override", delegatedBook, delegatedBook},
	} {
		t.Run(tc.name, func(t *testing.T) {
			attempts := 2
			if tc.override != "" {
				attempts = 3
			}
			f := delegatedAuditFixture(t, "verdict", attempts, 2, 0, tc.override)
			worker := delegatedAuditReady(t, f)
			req := delegatedVerdictRequest(f)
			first := settlementDispatch(t, req)
			instructions := func(delivery runner.HostResult) string {
				prompt := string(hostPayload(t, delivery))
				assertNoDelegatedWorkerContext(t, f, prompt)
				// Both playbooks ask the auditor to edit a file. The hosted
				// instructions need their own explicit reply and precedence.
				prompt = strings.Replace(prompt, tc.book, "", 1)
				words := strings.Join(strings.Fields(prompt), " ")
				if !hostedAuditReplyInstruction.MatchString(words) || !hostedAuditPrecedence.MatchString(words) {
					t.Error("host instructions do not explicitly give the Audit reply precedence over file-edit directions")
				}
				return prompt
			}
			instructions(first)
			original := nextRead(t, f.root, nextChange)
			reused := submitHost(t, verdictCompletion(f, first, "first-evals-worker", auditMarkdown(auditCompletePass)))
			if reused.Error == "" || reused.Result.Outcome != nil || nextRead(t, f.root, nextChange) != original ||
				first.Envelope.RequiredModel != worker.Envelope.RequiredModel {
				t.Error("audit accepted the worker's session or failed to exercise identical models")
			}

			missing := submitHost(t, verdictCompletion(f, first, "missing-explanation", auditMarkdown(auditValueFinding)))
			if missing.Code != "P09" || missing.Result.NextAction != runner.ActionRetry || missing.Result.AttemptsRemaining != attempts-1 {
				t.Fatalf("missing explanation did not spend one retry: %+v", missing)
			}
			assertHostPromptPathClosed(t, first)
			retry := settlementDispatch(t, req)
			prompt := instructions(retry)
			identity := contracts.AuditFindingIdentity{ID: "ALP-002", Quote: auditReturnClause}
			if retry.Envelope.InvocationID == first.Envelope.InvocationID || retry.Envelope.Attempt != first.Envelope.Attempt+1 ||
				!auditExplanationOnly.MatchString(strings.Join(strings.Fields(prompt), " ")) ||
				!strings.Contains(prompt, auditValueFinding) || !auditPromptHasExample(prompt, identity) {
				t.Error("retry lacks a fresh attempt, original finding identity, explanation-only instruction or valid repair example")
			}
			failure := (&contracts.MissingAuditExplanationError{}).Error()
			if !strings.Contains(missing.Error, failure) || !strings.Contains(prompt, failure) {
				t.Errorf("retry did not convey the missing-explanation failure: %q", missing.Error)
			}
			replay := submitHost(t, verdictCompletion(f, retry, "missing-explanation", auditMarkdown(delegatedFinding)))
			if replay.Error == "" || replay.Result.Outcome != nil {
				t.Fatal("a previous auditor session was accepted for the formatting retry")
			}
			if tc.override != "" {
				_, before := auditFormattingDocument(t, nextRead(t, f.root, nextChange))
				substitute := submitHost(t, verdictCompletion(f, retry, "substitute-pass", auditMarkdown(auditCompletePass)))
				if substitute.Code != "P09" || substitute.Result.NextAction != runner.ActionRetry || substitute.Result.AttemptsRemaining != 1 {
					t.Fatalf("formatting retry accepted a substituted pass: %+v", substitute)
				}
				_, after := auditFormattingDocument(t, nextRead(t, f.root, nextChange))
				if after != before || strings.Contains(after, "No findings") {
					t.Errorf("formatting retry changed the disputed Audit from %q to %q", before, after)
				}
				retry = settlementDispatch(t, req)
				prompt := instructions(retry)
				if retry.Envelope.Attempt != 3 || !auditPromptHasExample(prompt, identity) ||
					!slices.ContainsFunc(substitute.Result.Diagnostics, func(d project.Diagnostic) bool {
						return d.Code == "P09" && d.Message != "" && strings.Contains(prompt, d.Message)
					}) {
					t.Error("retry after the substitute pass lost the latest rejection or the disputed finding")
				}
			}
			corrected := submitHost(t, verdictCompletion(f, retry, "matching-explanation", auditMarkdown(delegatedFinding)))
			if corrected.Error != "" || corrected.Result.NextAction != runner.ActionReturnToEvals {
				t.Fatalf("matching explanation did not reach ordinary audit verification: %+v", corrected)
			}
			doc, heldAudit := auditFormattingDocument(t, nextRead(t, f.root, nextChange))
			if heldAudit != delegatedFinding || doc.Frontmatter["audit_rounds"] != 1 {
				t.Errorf("repair retained Audit %q and round %v, want one accepted finding round", heldAudit, doc.Frontmatter["audit_rounds"])
			}
			settleCalls(t, f, "evals")
			f.noAgent(t)
		})
	}
}

func Test_RUN_111_HostAuditRejectsOutsideSectionsAndWorkerReports(t *testing.T) {
	for _, scenario := range []string{"replacement change", "outside section", "duplicate Audit", "invalid verdict", "wrong role", "worker ID"} {
		t.Run(scenario, func(t *testing.T) {
			f := delegatedAuditFixture(t, "verdict", 2, 2, 0, "")
			if scenario == "worker ID" {
				worker := settlementDispatch(t, hostRequest(f.root))
				req := hostCompletion(worker, "worker-with-audit-reply", runner.OutcomeSuccess)
				req.AuditReply = auditMarkdown(auditCompletePass)
				writeDelegatedEvals(t, f, false)
				head := nextGit(t, f.root, "rev-parse", "HEAD")
				reply := submitHost(t, req)
				if reply.Error == "" || reply.Result.Outcome != nil || nextGit(t, f.root, "rev-parse", "HEAD") != head {
					t.Errorf("worker request with an Audit reply settled or advanced: %+v", reply)
				}
				settleCalls(t, f)
				return
			}
			delegatedAuditReady(t, f)
			delivery := settlementDispatch(t, delegatedVerdictRequest(f))
			original := nextRead(t, f.root, nextChange)
			head := nextGit(t, f.root, "rev-parse", "HEAD")
			req := verdictCompletion(f, delivery, "audit-reply", auditMarkdown(auditCompletePass))
			switch scenario {
			case "replacement change":
				req.AuditReply = strings.Replace(original, "One new value is needed.", "Unapproved motivation.", 1) + "\n" + req.AuditReply
			case "outside section":
				req.AuditReply += "\n## Notes\nUnapproved note.\n"
			case "duplicate Audit":
				req.AuditReply += "\n" + req.AuditReply
			case "invalid verdict":
				req.AuditReply = auditMarkdown("ALP-002 requires more work.")
			case "wrong role":
				req.Role = "worker"
			}
			reply := submitHost(t, req)
			if reply.Error == "" || reply.Result.Outcome != nil && reply.Result.NextAction == runner.ActionAdvance ||
				nextGit(t, f.root, "rev-parse", "HEAD") != head {
				t.Errorf("invalid reply imported or advanced: %+v", reply)
			}
			if scenario == "invalid verdict" {
				if reply.Code != "P09" {
					t.Errorf("invalid Audit grammar returned %q, want P09: %s", reply.Code, reply.Error)
				}
			} else if nextRead(t, f.root, nextChange) != original {
				t.Error("refused reply modified the held change")
			}
			settleCalls(t, f, "evals")
			f.noAgent(t)
		})
	}
}

func delegatedCommand(t *testing.T, f nextFixture, verdict, mode string, timeout time.Duration) settlementReply {
	t.Helper()
	request := delegatedCommandRequest(t, f, verdict, mode, timeout)
	return settlementInProcess(t, settlementCall{Command: &request})
}

func delegatedCommandRequest(t *testing.T, f nextFixture, verdict, mode string, timeout time.Duration) runner.CommandAuditRequest {
	t.Helper()
	nextWrite(t, f.logDir, "audit-reply", verdict+"\n")
	nextWrite(t, f.logDir, "audit-mode", mode+"\n")
	return runner.CommandAuditRequest{
		Root: f.root, Change: nextChange, Bin: "/fixture/host-bin", Timeout: timeout,
	}
}

func Test_RUN_114_RUN_115_FinalMalformedAuditSavesAndReportsTheAttempt(t *testing.T) {
	for _, mode := range []string{"verdict", "command"} {
		t.Run(mode, func(t *testing.T) {
			f := delegatedAuditFixture(t, mode, 1, 2, 0, "")
			delegatedAuditReady(t, f)
			base := nextGit(t, f.root, "rev-parse", "HEAD")
			var completion *runner.CompleteHostRequest
			var reply settlementReply
			var id string
			if mode == "verdict" {
				delivery := settlementDispatch(t, delegatedVerdictRequest(f))
				req := verdictCompletion(f, delivery, "final-malformed-verdict", auditMarkdown(auditValueFinding))
				completion, id = &req, delivery.Envelope.InvocationID
				reply = submitHost(t, req)
				assertHostPromptPathClosed(t, delivery)
			} else {
				reply = delegatedCommand(t, f, auditValueFinding, "", 3*time.Second)
				id = reply.Result.InvocationID
				assertDelegatedCommandWorkspace(t, f)
			}
			cause := (&contracts.MissingAuditExplanationError{}).Error()
			assertHostExhaustion(t, reply, id, "P09", nextChange, cause, true)
			if nextGit(t, f.root, "rev-parse", "HEAD") == base {
				t.Fatal("final malformed audit returned before publishing the block")
			}
			assertBlockCommit(t, f.root, "next", nextChange, base)
			_, saved := auditFormattingDocument(t, nextGit(t, f.root, "show", finalHostAttempt+":"+nextChange))
			if saved != auditValueFinding {
				t.Errorf("saved malformed Audit = %q, want %q", saved, auditValueFinding)
			}
			lookup := &runner.HostInvocationRequest{Root: f.root, InvocationID: id}
			assertHostExhaustionReplay(t, f, lookup, completion, "P09", nextChange, cause)
			if mode == "verdict" {
				f.noAgent(t)
			} else if calls := nextInvocations(t, f); len(calls) != 1 || !strings.HasPrefix(calls[0], "audit|") {
				t.Errorf("command audit and status invoked agents %q, want one audit invocation", calls)
			}
			settleCalls(t, f, "evals")
		})
	}
}

func Test_RUN_114_CommandAuditFinishesAnInterruptedFinalBlock(t *testing.T) {
	f := delegatedAuditFixture(t, "command", 1, 2, 0, "")
	delegatedAuditReady(t, f)
	held, err := workflow.Current(f.root, nextChange)
	if err != nil {
		t.Fatal(err)
	}
	request := delegatedCommandRequest(t, f, auditValueFinding, "", 3*time.Second)
	interruptFinalHostBlock(t, f, held, settlementCall{Command: &request})
	assertDelegatedCommandWorkspace(t, f)

	resumed := settlementInProcess(t, settlementCall{Command: &request})
	cause := (&contracts.MissingAuditExplanationError{}).Error()
	assertHostExhaustion(t, resumed, resumed.Result.InvocationID, "P09", nextChange, cause, true)
	assertBlockCommit(t, f.root, "next", nextChange, held.Head)
	_, saved := auditFormattingDocument(t, nextGit(t, f.root, "show", finalHostAttempt+":"+nextChange))
	if saved != auditValueFinding {
		t.Errorf("interrupted block saved Audit %q, want %q", saved, auditValueFinding)
	}
	if calls := nextInvocations(t, f); len(calls) != 1 || !strings.HasPrefix(calls[0], "audit|") {
		t.Errorf("command audit recovery invoked agents %q, want only the original audit invocation", calls)
	}
	settleCalls(t, f, "evals")
}

func assertDelegatedCommandWorkspace(t *testing.T, f nextFixture) {
	t.Helper()
	auditWorkspaceGone(t, f)
	if got := strings.TrimSpace(nextRead(t, f.logDir, "audit.git")); got != "true" {
		t.Errorf("command auditor did not receive a Git workspace: %q", got)
	}
	assertChallengeFileAbsent(t, f.logDir, "audit-history")
	if refs := nextRead(t, f.logDir, "audit.refs"); strings.Contains(refs, "refs/fireweed/") {
		t.Errorf("command auditor saw shared refs: %q", refs)
	}
	files := strings.Fields(nextRead(t, f.logDir, "audit.files"))
	slices.Sort(files)
	want := []string{"./" + nextChange, "./packages/alpha/SPEC.md",
		"./packages/alpha/evals/existing_test.go", "./" + delegatedEval}
	if _, err := os.Stat(filepath.Join(f.root, delegatedCorrection)); err == nil {
		want = append(want, "./"+delegatedCorrection)
		slices.Sort(want)
	}
	if !slices.Equal(files, want) {
		t.Errorf("command audit workspace contained %v, want %v", files, want)
	}
}

func Test_RUN_112_CommandAuditBoundsAndCleansFailedAttempts(t *testing.T) {
	for _, tc := range []struct {
		mode, code string
		kind       runner.OutcomeKind
		timeout    time.Duration
	}{
		{mode: "exit", kind: runner.OutcomeExitFailure, timeout: 2 * time.Second},
		{mode: "timeout", kind: runner.OutcomeTimeout, timeout: time.Second},
		{mode: "outside-change", code: "P09", timeout: 2 * time.Second},
		{mode: "outside-file", code: "P09", timeout: 2 * time.Second},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			f := delegatedAuditFixture(t, "command", 2, 2, 0, "")
			delegatedAuditReady(t, f)
			before, err := workflow.Current(f.root, nextChange)
			if err != nil {
				t.Fatal(err)
			}
			original := nextRead(t, f.root, nextChange)
			beforeEval := nextRead(t, f.root, delegatedEval)
			reply := delegatedCommand(t, f, auditCompletePass, tc.mode, tc.timeout)
			if tc.kind != "" {
				outcome := reply.Result.Outcome
				if outcome == nil || outcome.Alias != "fixture-auditor" || outcome.Kind != tc.kind ||
					outcome.ClaimOID != before.ClaimOID || outcome.Action != runner.ActionStop ||
					reply.Result.AttemptsRemaining != 1 {
					t.Fatalf("bounded command outcome = %+v", reply)
				}
				if tc.mode == "exit" && (outcome.ExitCode == nil || *outcome.ExitCode != 17) {
					t.Error("command outcome lost exit status 17")
				}
				_, audit := auditFormattingDocument(t, nextRead(t, f.root, nextChange))
				if audit != auditCompletePass {
					t.Errorf("command failure lost its permitted Audit edit: %q", audit)
				}
			} else {
				if reply.Code != tc.code || nextRead(t, f.root, nextChange) != original ||
					nextRead(t, f.root, delegatedEval) != beforeEval {
					t.Fatalf("command audit did not reject the outside edit atomically: %+v", reply)
				}
			}
			if nextGit(t, f.root, "rev-parse", "HEAD") != before.Head ||
				nextGit(t, f.root, "for-each-ref", "--format=%(objectname)", "refs/fireweed/claims") != before.ClaimOID {
				t.Error("command failure advanced or released the held audit")
			}
			assertDelegatedCommandWorkspace(t, f)
			if calls := nextInvocations(t, f); len(calls) != 1 || !strings.HasPrefix(calls[0], "audit|") ||
				!strings.HasSuffix(calls[0], "|/fixture/host-bin") {
				t.Errorf("command audit ran other agents or lost the requested binary: %q", calls)
			}
			settleCalls(t, f, "evals")
		})
	}
}

func Test_RUN_112_DelegatedAuditModesNeverSubstitute(t *testing.T) {
	t.Run("command selected", func(t *testing.T) {
		f := delegatedAuditFixture(t, "command", 2, 2, 0, "")
		delegatedAuditReady(t, f)
		refusedHost(t, f, delegatedVerdictRequest(f), "P01", "command")
		f.noAgent(t)
	})
	t.Run("verdict selected", func(t *testing.T) {
		f := delegatedAuditFixture(t, "verdict", 2, 2, 0, "")
		delegatedAuditReady(t, f)
		before := nextGit(t, f.root, "rev-parse", "HEAD")
		reply := delegatedCommand(t, f, auditCompletePass, "", time.Second)
		if reply.Code != "P01" || reply.Result.Outcome != nil || nextGit(t, f.root, "rev-parse", "HEAD") != before {
			t.Errorf("unavailable command mode returned %+v", reply)
		}
		f.noAgent(t)
	})
}

func settleDelegatedAudit(t *testing.T, f nextFixture, mode, session, verdict string, open ...string) settlementReply {
	t.Helper()
	book, err := assets.Playbook("audit")
	if err != nil {
		t.Fatal(err)
	}
	if mode != "command" {
		delivery := settlementDispatch(t, delegatedAuditRequest(f, mode))
		prompt := assertDelegatedAuditPayload(t, f, delivery, mode, book, open...)
		if slices.Equal(open, []string{"ALP-002"}) {
			if !strings.Contains(prompt, nextRead(t, f.root, delegatedCorrection)) || !strings.Contains(prompt, delegatedFinding) {
				t.Error("scoped re-audit omitted the corrected eval body or the retained finding")
			}
		}
		reply := submitHost(t, verdictCompletion(f, delivery, session, auditMarkdown(verdict)))
		assertHostPromptPathClosed(t, delivery)
		return reply
	}
	reply := delegatedCommand(t, f, verdict, "", 3*time.Second)
	if reply.Result.Outcome == nil {
		t.Fatalf("command audit did not return a settlement: %s", reply.Error)
	}
	assertDelegatedCommandWorkspace(t, f)
	prompt := nextRead(t, f.logDir, "audit.prompt")
	assertAuditFormattingScope(t, prompt, book, open...)
	assertNoDelegatedWorkerContext(t, f, prompt)
	if slices.Equal(open, []string{"ALP-002"}) && !strings.Contains(prompt, delegatedFinding) {
		t.Error("scoped command re-audit omitted the retained finding")
	}
	return reply
}

func assertAuditOutcome(t *testing.T, reply settlementReply, action runner.OutcomeAction, attempt, remaining int) {
	t.Helper()
	o := reply.Result.Outcome
	if reply.Result.Status != workflow.InvocationConsumed || reply.Result.NextAction != action ||
		reply.Result.AttemptsRemaining != remaining || o == nil || o.Phase != "audit" ||
		o.Attempt != attempt || o.Action != action || o.Alias != "fixture-auditor" {
		t.Fatalf("audit attempt %d with %d remaining and action %q returned %+v", attempt, remaining, action, reply)
	}
}

func Test_RUN_113_DelegatedAuditAndReauditConvergeAfterCoordinatorRestart(t *testing.T) {
	for _, mode := range []string{"verdict", "command", "trusted"} {
		t.Run(mode, func(t *testing.T) {
			f := delegatedAuditFixture(t, mode, 3, 2, 0, "")
			originalImpl := nextRead(t, f.root, disputedValue)
			firstWorker := delegatedAuditReady(t, f)
			first := settleDelegatedAudit(t, f, mode, "first-auditor", delegatedFinding, "ALP-002", "ALP-003")
			assertAuditOutcome(t, first, runner.ActionReturnToEvals, 1, 2)
			if first.Error != "" || first.Result.Outcome.Kind != runner.OutcomeAuditFindings {
				t.Fatalf("first audit did not return findings: %+v", first)
			}
			req := hostRequest(f.root)
			correction := settlementDispatch(t, req)
			if correction.Envelope.InvocationID == firstWorker.Envelope.InvocationID ||
				correction.Envelope.Run != firstWorker.Envelope.Run ||
				!strings.Contains(string(hostPayload(t, correction)), delegatedFinding) {
				t.Fatal("fresh correction worker did not receive retained findings from the same run")
			}
			replayed := submitHost(t, hostCompletion(correction, "first-evals-worker", runner.OutcomeSuccess))
			if replayed.Error == "" || replayed.Result.Outcome != nil {
				t.Fatal("correction accepted the previous worker session")
			}
			finishDelegatedEvals(t, f, correction, "correction-worker", true)

			// ALP-003 is still a required pass ID. Only ALP-002 is open
			// for new findings because the first audit passed ALP-003.
			outside := settleDelegatedAudit(t, f, mode, "outside-scope", auditOtherFinding+auditExplanation, "ALP-002")
			assertAuditOutcome(t, outside, runner.ActionRetry, 2, 1)
			if outside.Code != "P09" || outside.Result.Outcome.Kind != runner.OutcomeVerificationFailure {
				t.Fatalf("scoped audit accepted an out-of-scope finding: %+v", outside)
			}
			pass := auditCompletePass
			if mode != "command" {
				pass = "Checked IDs: ALP-002 ALP-003\nNo findings"
			}
			passed := settleDelegatedAudit(t, f, mode, "scoped-pass", pass, "ALP-002")
			assertAuditOutcome(t, passed, runner.ActionAdvance, 3, 0)
			if passed.Error != "" || passed.Result.Outcome.Kind != runner.OutcomeSuccess ||
				nextRead(t, f.root, disputedValue) != originalImpl {
				t.Fatalf("passing re-audit did not stop at implementation: %+v", passed)
			}
			settleCalls(t, f, "evals", "evals")
			impl := settlementDispatch(t, req)
			if impl.Envelope.Phase != "impl" || impl.Envelope.Attempt != 1 {
				t.Fatalf("implementation inherited the exhausted audit allowance: %+v", impl.Envelope)
			}
			nextWrite(t, f.root, disputedValue, "package internal\nfunc Value() string { return \"wrong\" }\n")
			failed := submitHost(t, hostCompletion(impl, "first-implementation", runner.OutcomeSuccess))
			if failed.Code != "E01" || failed.Result.AttemptsRemaining != 2 || failed.Result.NextAction != runner.ActionRetry {
				t.Fatalf("first implementation failure did not have its own allowance: %+v", failed)
			}
			retry := settlementDispatch(t, req)
			if retry.Envelope.InvocationID == impl.Envelope.InvocationID || retry.Envelope.Attempt != 2 {
				t.Fatalf("implementation retry lost its persistent attempt: %+v", retry.Envelope)
			}
			nextWrite(t, f.root, disputedValue, "package internal\nfunc Value() string { return \"new\" }\n")
			applied := submitHost(t, hostCompletion(retry, "corrected-implementation", runner.OutcomeSuccess))
			if applied.Error != "" || applied.Result.NextAction != runner.ActionApplied {
				t.Fatalf("implementation did not apply: %+v", applied)
			}
			assertSettledOutcome(t, retry, applied, runner.OutcomeSuccess, runner.ActionApplied, "")
			doc, audit := auditFormattingDocument(t, nextRead(t, f.root, "changes/archive/0001-next.md"))
			verdict, err := contracts.ParseAudit(audit)
			if err != nil || !verdict.Pass || !slices.Equal(verdict.CheckedIDs, []string{"ALP-002", "ALP-003"}) ||
				doc.Frontmatter["audit_rounds"] != 1 || doc.Frontmatter["run"] != firstWorker.Envelope.Run {
				t.Errorf("archive lost the full checked list, retained run or one accepted audit round: %q, %v", audit, err)
			}
			settleCalls(t, f, "evals", "evals", "impl", "impl")
			if mode != "command" {
				f.noAgent(t)
			} else {
				roots := strings.Fields(nextRead(t, f.logDir, "audit-roots"))
				calls := nextInvocations(t, f)
				if len(roots) != 3 || len(calls) != len(roots) || roots[0] == roots[1] || roots[0] == roots[2] || roots[1] == roots[2] {
					t.Errorf("expected three fresh workspaces and only audit commands: roots=%q calls=%q", roots, calls)
				}
			}
		})
	}
}

func Test_RUN_113_DelegatedAuditPreservesQuestionsAtReviewStops(t *testing.T) {
	for _, mode := range []string{"verdict", "command", "trusted"} {
		for _, reason := range []string{"untestable", "round limit"} {
			t.Run(mode+"/"+reason, func(t *testing.T) {
				f := delegatedAuditFixture(t, mode, 3, 1, 0, "")
				delegatedAuditReady(t, f)
				finding := "- [untestable] " + strings.TrimPrefix(auditValueFinding, "- ") +
					" — The interface provides no way to observe the required state on a subsequent call."
				verifyCalls := []string{"evals"}
				open := []string{"ALP-002", "ALP-003"}
				if reason == "round limit" {
					first := settleDelegatedAudit(t, f, mode, "first-finding", delegatedFinding, open...)
					assertAuditOutcome(t, first, runner.ActionReturnToEvals, 1, 2)
					worker := settlementDispatch(t, hostRequest(f.root))
					finishDelegatedEvals(t, f, worker, "round-correction-worker", true)
					open = []string{"ALP-002"}
					verifyCalls = append(verifyCalls, "evals")
					finding = auditValueFinding + " — The correction still leaves the subsequent value unchecked."
				}
				blocked := settleDelegatedAudit(t, f, mode, "review-stop", finding, open...)
				o := blocked.Result.Outcome
				if blocked.Code != "P06" || o == nil || o.ClaimOID != "" || o.Action != runner.ActionBlocked {
					t.Fatalf("ordinary audit review stop lost its block: %+v", blocked)
				}
				doc, audit := auditFormattingDocument(t, nextRead(t, f.root, nextChange))
				questions, _ := contracts.Section(doc.Body, "Questions")
				if strings.TrimSpace(questions) != finding || audit != finding || doc.Frontmatter["phase"] != "audit" {
					t.Errorf("review stop lost Audit or Questions: %q, %q", audit, questions)
				}
				refusedHost(t, f, delegatedVerdictRequest(f), "")
				if mode == "command" {
					before := nextRead(t, f.logDir, "invocations")
					reply := delegatedCommand(t, f, auditCompletePass, "", time.Second)
					if reply.Error == "" || nextRead(t, f.logDir, "invocations") != before {
						t.Error("command audit resumed a change awaiting owner review")
					}
				}
				settleCalls(t, f, verifyCalls...)
			})
		}
	}
}
