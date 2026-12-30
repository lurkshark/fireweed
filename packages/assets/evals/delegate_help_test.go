package evals_test

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/lurkshark/fireweed/packages/assets"
	"github.com/lurkshark/fireweed/packages/contracts"
	"gopkg.in/yaml.v3"
)

func Test_AST_098_DelegateCoordinatorGuide(t *testing.T) {
	overview := strings.ReplaceAll(assets.Help(), "`", "")
	requirePattern(t, overview, `(?m)^(?:[ \t]*(?:[-*] )?delegate(?:[ \t]{2,}|[ \t]+[-–—][ \t]+|:|,|$)|[^\n]+(?:[ \t]{2,}|,[ \t]*)delegate(?:,|[ \t]*$))`,
		"delegate in the help overview command list")
	page := mustCommandHelp(t, "delegate")
	passages := cacheHelpPassages(page)
	prose := strings.Join(passages, " ")
	requireContextHelpPassage(t, passages, "describe the manual sequence and its full verification and phase commit",
		`\bmanual\w*\b`, `\bstart\b.*\bcontext\b.*\bverify\b.*\bdone\b`,
		`\bfull verification\b|\bfull checks\b`, `\bphase (?:commit|transition)s?\b`)
	requireContextHelpPassage(t, passages, "explain resumable dispatch with a recoverable invocation ID and duplicate handling",
		`\b(?:dispatch|invocation|delivery)\b`, `\bIDs?\b`, `\b(?:resum\w*|restart\w*|recover\w*)\b`,
		`\b(?:duplicat\w*|redeliver\w*|repeated submission|same completion)\b`)

	requirePattern(t, prose, `(?i)\bCodex\b`, "Codex coordinator example")
	requirePattern(t, prose, `(?i)\bdelegate status\b.*\bdelegate request\b.*\bdelegate complete\b`,
		"coordinator loop checks status, requests a dispatch, then submits completion")
	requireContextHelpPassage(t, passages, "send host capabilities to request through stdin",
		`\bdelegate request\b`, `\bcapabilit\w*\b`, `\bstdin\b`)
	requireContextHelpPassage(t, passages, "report the session and outcome to complete through stdin",
		`\bdelegate complete\b`, `\bsession\b`, `\boutcome\b`, `\bstdin\b`)
	requireContextHelpPassage(t, passages, "record the invocation ID and host session identifier for resumption",
		`\b(?:save|record|persist|store)\w*\b`, `\b(?:invocation|dispatch|delivery) ID\b`,
		`\bsession (?:ID|identifier)\b`, `\b(?:resum\w*|restart\w*|reconnect\w*|recover\w*|launch\w*)\b`)
	requireContextHelpPassage(t, passages, "start an independent empty-history session for each attempt using the required model and effort",
		`\b(?:each|every)\b[^.!?]*\b(?:attempt|invocation|session)\b`, `\b(?:independent\w*|separate)\b`,
		`\b(?:empty|fresh)[- ]history\b`, `\bsession\b`, `\brequired\b`, `\bmodel\b`, `\beffort\b`)
	requireContextHelpPassage(t, passages, "keep the coordinator conversation and control envelope out of every session",
		`\bcoordinator\b`, `\b(?:conversation|chat)\b`, `\b(?:control|coordinator) envelope\b`,
		`\b(?:out of|exclude\w*|omit\w*|never (?:pass|send|share)|do not (?:pass|send|share))\b`, `\b(?:every|each|all)\b[^.!?]*\bsessions?\b`)
	requireContextHelpPassage(t, passages, "give the worker its payload, checkout and permitted tools within phase zones",
		`\bworker\b`, `\b(?:prompt|payload)\b`, `\b(?:checkout|worktree|workspace)\b`, `\btools\b`, `\bzones?\b`)
	requireContextHelpPassage(t, passages, "have the worker leave its edits in the checkout and report its outcome",
		`\bworker\b`, `\b(?:checkout|worktree|workspace)\b`, `\b(?:edits|changes)\b`, `\b(?:outcome|status)\b`)
	requireContextHelpPassage(t, passages, "identify the restricted audit payload contents",
		`\b(?:audit payload|audit packet|verdict packet|audit prompt)\b`, `\bchange\b`, `\bprojected (?:target )?spec\b`,
		`\b(?:target|module)\b[^.!?]*\bevals\b`, `\baudit playbook\b`)
	requireContextHelpPassage(t, passages, "submit Audit Markdown only on successful verdict sessions",
		`\bAudit (?:Markdown|section)\b`, `\b(?:only|exclusively)\b`, `\b(?:success\w*|succeed\w*)\b`, `\b(?:audit\w*|verdict) session\b`)

	requirePattern(t, prose, `(?i)\bevals\b.*\baudit\b.*\bfinding\b.*\b(?:evals|correction)\b.*\bre[- ]?audit\b.*\bpass\w*\b.*\bimpl(?:ementation)?\b`,
		"example sequence from evals through findings, correction, passing re-audit and implementation")
	requireContextHelpPassage(t, passages, "deliver the prior audit finding in the correction worker's payload",
		`\b(?:evals|correction) worker\b`, `\bfinding\w*\b`, `\b(?:payload|prompt|feedback)\b`, `\bassertion\b`)
	requireContextHelpPassage(t, passages, "scope re-audit to IDs from prior findings",
		`\bre[- ]?audit\b`, `\b(?:prior|previous|disputed|findings?)\b`, `\bIDs?\b`, `\b(?:only|scope\w*|narrow\w*)\b`)
	requireContextHelpPassage(t, passages, "return the full required Checked IDs list on a passing re-audit",
		`\bre[- ]?audit\b`, `\b(?:pass\w*|No findings)\b`, `\b(?:full|complete|all)\b[^.!?]*\bChecked IDs\b`)
	requireContextHelpPassage(t, passages, "request a fresh session after failed verification",
		`\b(?:verification|checks?)\b`, `\bfail\w*\b`, `\b(?:new|fresh)\b[^.!?]*\bsession\b`, `\brequest\b`)
	requireContextHelpPassage(t, passages, "select the command auditor by omitting host.audit and run one restricted command audit",
		`\b(?:omit|remove|unset|absent|without)\b`, `\b(?:agent\.)?host\.audit\b`, `\bdelegate audit\b`,
		`\b(?:once|one|single)\b`, `\brestricted\b`)
}

func Test_AST_098_DelegateHostedDelivery(t *testing.T) {
	passages := cacheHelpPassages(mustCommandHelp(t, "delegate"))
	requireContextHelpPassage(t, passages, "read AuditMode from the request result before launching the auditor",
		`\b(?-i:AuditMode)\b`, `\b(?:request (?:result|response)|envelope)\b`, `\b(?:read|inspect|use|check)\w*\b`,
		`\bbefore\b[^.!?]*\b(?:launch\w*|start\w*)\b`)
	requireContextHelpPassage(t, passages, "take the audit mode from the approved configuration, excluding stdin and capability inference",
		`\b(?:audit mode|AuditMode|delivery mode)\b`, `\b(?:approved|configuration)\b`, `\bstdin\b`, `\bcapabilit\w*\b`,
		`\b(?:never|do not|does not|cannot|no|neither)\b`)
	requireContextHelpPassage(t, passages, "deliver the packet text in both strict and trusted modes",
		`\bstrict\b`, `\btrusted\b`, `\bpacket\b`, `\b(?:text|inline)\b`, `\b(?:send|pass|give|provide|deliver)\w*\b`)
	requireContextHelpPassage(t, passages, "disable tools and filesystem access for strict delivery",
		`\bstrict\b`, `\bdisabl\w*\b`, `\btools\b`, `\bfilesystem\b`)
	requireContextHelpPassage(t, passages, "keep worker context out of the audit",
		`\bauditor\b|\baudit sessions?\b`, `\bworker (?:context|prompt|payload)\b`,
		`\b(?:out of|exclude\w*|omit\w*|never|do not|without|no)\b`)
	requireContextHelpPassage(t, passages, "allow only trusted delivery to supply the path, and only if needed",
		`\btrusted\b`, `\b(?:supplied|returned|designated) (?:packet )?path\b|\bPayloadPath\b`,
		`\b(?:only|exclusively)\b`, `\b(?:if|when)\b[^.!?]*\b(?:needed|necessary|cannot|can't|unavailable)\b`)
	requireContextHelpPassage(t, passages, "give the auditor the path instructions before the first read",
		`\b(?:before|prior to)\b[^.!?]*\b(?:first|any|read\w*)\b`, `\b(?:path|packet)\b`, `\b(?:instructions?|restrictions?|read\w*)\b`)
	requireContextHelpPassage(t, passages, "require a packet-only read with no further tools, file access or edits and an Audit Markdown reply",
		`\bread\b[^.!?]*\bonly\b[^.!?]*\bpacket\b`,
		`\b(?:no|avoid|forbid\w*|do not)\b[^.!?]*\b(?:further|other|additional)\b[^.!?]*\btools?\b`,
		`\b(?:file(?:system)? access|reads?)\b`, `\bedits?\b`,
		`\b(?:return|reply|respond)\w*\b[^.!?]*\b(?:Audit Markdown|Markdown[^.!?]*## Audit)\b`)
	requireContextHelpPassage(t, passages, "stop when the packet cannot be read, without exploring the checkout",
		`\bpacket\b`, `\b(?:unreadable|cannot (?:read|open)|can't (?:read|open)|read fails?)\b`,
		`\b(?:stop|fail|abort|report)\w*\b`, `\b(?:do not|without|never)\b[^.!?]*\b(?:explor\w*|search\w*|inspect\w*)\b`)
	requireContextHelpPassage(t, passages, "give hosted reply instructions precedence over the audit playbook's direction to edit a file",
		`\bhosted\b`, `\breply\b`, `\b(?:override\w*|precedence|supersed\w*|take priority|follow)\b`, `\baudit playbook\b`, `\bedit\w*\b`)
}

func Test_AST_099_DelegateChecksAndRecovery(t *testing.T) {
	passages := cacheHelpPassages(mustCommandHelp(t, "delegate"))
	requireContextHelpPassage(t, passages, "attribute fresh history and tool limits to the host's claims",
		`\bhost\b`, `\b(?:claim|declar|report|attest)\w*\b`, `\b(?:fresh|empty)[- ]history\b`,
		`\b(?:actual|actually|in effect|enforces?|really)\b`, `\btools?\b`, `\b(?:filesystem|file access)\b`)
	requireContextHelpPassage(t, passages, "attribute input, phase-zone and transition checks to Fireweed",
		`\bFireweed\b`, `\b(?:check|validat|verif)\w*\b`, `\b(?:approved|protected) inputs?\b`,
		`\bzones?\b`, `\b(?:phase transitions?|phase commits?)\b`)
	requireContextHelpPassage(t, passages, "explain that checkout zone checks do not enforce worker confinement",
		`\bzones?\b`, `\b(?:checkout|worktree)\b`, `\b(?:confin\w*|elsewhere|outside)\b`, `\b(?:host|worker)\b`)
	requireContextHelpPassage(t, passages, "stop before dispatch when required host capabilities are unavailable",
		`\b(?:refus|reject|stop)\w*\b`, `\b(?:before|without)\b`, `\b(?:dispatch|launch)\w*\b`,
		`\bcapabilit\w*\b|\b(?:cannot|can't|unable to) disable tools\b`)
	requireContextHelpPassage(t, passages, "scope a refusal for missing tool or filesystem isolation to strict audits",
		`\bstrict\b`, `\b(?:refus|reject|stop)\w*\b`, `\b(?:missing|cannot|can't|unable|unavailable|false)\b`,
		`\btools?\b|\btools_disabled\b`, `\b(?:filesystem|file access|filesystem_disabled)\b`)
	blanketRefusal := regexp.MustCompile(`(?i)\b(?:stop|refus\w*|reject\w*)\b[^.!?]*\b(?:cannot|can't|unable to)\b[^.!?]*\bdisabl\w*\b[^.!?]*\btools\b[^.!?]*\bfor (?:a|any|each|every|all) hosted audits?\b`)
	for _, passage := range passages {
		if blanketRefusal.MatchString(passage) {
			t.Error("delegate help must not tell coordinators to stop all hosted audits when the host cannot disable tools")
		}
	}
	requireContextHelpPassage(t, passages, "explain that trusted instructions cannot enforce tool and file limits",
		`\btrusted\b`, `\binstructions?\b`, `\b(?:cannot|can't|do not|does not|aren't|are not)\b[^.!?]*\benforc\w*\b`,
		`\btools?\b`, `\b(?:filesystem|file access)\b`)
	requireContextHelpPassage(t, passages, "reject stale completion and recover recorded state through delegate status",
		`\b(?:stale|expired|cancelled|late)\b`, `\b(?:completion|submission|result)\b`, `\b(?:refus|reject)\w*\b`, `\bdelegate status\b`)
	requireContextHelpPassage(t, passages, "let the owner resolve interrupted completion through delegate cancel",
		`\binterrupt\w*\b`, `\bcompletion\b`, `\bdelegate status\b`, `\bowner\b`, `\bdelegate cancel\b`)
	requireContextHelpPassage(t, passages, "require confirmation that the old session has stopped before requesting replacement work",
		`\b(?:confirm|check|verify|report)\w*\b`, `\b(?:terminat\w*|stopped)\b`, `\bsession\b`,
		`\b(?:retry|replac\w*|new (?:dispatch|request)|request again)\b`)
	requireContextHelpPassage(t, passages, "identify doctor, drills and challenge review as command-only",
		`\bdoctor\b`, `\bdrills?\b`, `\b(?:challenge review|review-challenge)\b`,
		`\bcommand[- ]only\b|\b(?:use|run|require|support)\w*\b[^.!?]*\b(?:local|configured) commands?\b`)
	requireContextHelpPassage(t, passages, "show an offline 2 MiB file transfer with cancellation and resumption",
		`\boffline\b`, `\b2\s*MiB\b|\b2097152\b`, `\bfile\b`, `\bcancel\w*\b`, `\b(?:resum\w*|request again)\b`)
}

func Test_AST_100_DelegateDurabilityAndVerification(t *testing.T) {
	passages := cacheHelpPassages(mustCommandHelp(t, "delegate"))
	requireContextHelpPassage(t, passages, "explain that local-only claims, invocations, attempts and uncommitted edits are lost with the container",
		`\blocal clone\b`, `\b(?:only|local-only)\b`, `\bclaims\b`, `\binvocations\b`, `\bsaved attempts\b`,
		`\buncommitted (?:edits|changes|work)\b`, `\bcontainer\b`, `\b(?:lost|lose\w*|disappear\w*)\b`)
	requireContextHelpPassage(t, passages, "resume a new clone only from pushed phase commits and explain that Fireweed never pushes",
		`\b(?:new|fresh) clone\b`, `\bresum\w*\b`, `\bonly\b`, `\bpushed phase commits\b`,
		`\bFireweed (?:never|does not) push\w*\b`)
	requireContextHelpPassage(t, passages, "allow delegate complete the full verification time",
		`\bdelegate complete\b`, `\b(?:allow|wait|give|budget)\w*\b`, `\bfull verification\b`,
		`\b(?:time|finish|duration|runs? to completion)\b`)
}

func Test_AST_103_DelegateJSONExamples(t *testing.T) {
	var strictRequest, strictStoppedRequest, worker, audit bool
	for _, fields := range delegateJSONExamples(t, mustCommandHelp(t, "delegate")) {
		if _, completion := fields["role"]; completion {
			worker = checkDelegateCompletionExample(t, fields, "worker") || worker
			audit = checkDelegateCompletionExample(t, fields, "audit") || audit
			continue
		}

		strict := fields["tools_disabled"] == true && fields["filesystem_disabled"] == true
		expectedFields := 7
		if stopped, present := fields["stopped_invocation_id"]; present {
			expectedFields++
			strictStoppedRequest = strictStoppedRequest || strict
			if id, ok := stopped.(string); !ok || strings.TrimSpace(id) == "" {
				t.Error("stopped_invocation_id must be a nonempty string")
			}
		} else {
			strictRequest = strictRequest || strict
		}
		if len(fields) != expectedFields {
			t.Errorf("request example has missing or unexpected fields: %v", fields)
		}
		for _, key := range []string{"fresh_history", "cancellation", "workspace_confined", "tools_disabled", "filesystem_disabled"} {
			value, ok := fields[key].(bool)
			if !ok || ((key == "fresh_history" || key == "cancellation") && !value) {
				t.Errorf("request example has invalid %s: %v", key, fields[key])
			}
		}
		for _, key := range []string{"models", "efforts"} {
			values, ok := fields[key].([]any)
			if !ok || len(values) == 0 {
				t.Errorf("request example needs a nonempty %s array", key)
			}
			for _, value := range values {
				if name, ok := value.(string); !ok || strings.TrimSpace(name) == "" {
					t.Errorf("request example %s must contain nonempty strings, got %v", key, value)
				}
			}
		}
	}
	if !strictRequest || !strictStoppedRequest || !worker || !audit {
		t.Errorf("delegate help needs strict first and replacement requests, a worker completion and a successful audit completion. Found strict first=%t strict replacement=%t worker=%t audit=%t", strictRequest, strictStoppedRequest, worker, audit)
	}
}

func delegateJSONExamples(t *testing.T, page string) []map[string]any {
	t.Helper()
	// Read JSON objects from the help itself, regardless of indentation or fences.
	starts := regexp.MustCompile(`(?m)^[ \t]*\{`).FindAllStringIndex(page, -1)
	var examples []map[string]any
	for _, start := range starts {
		var fields map[string]any
		decoder := json.NewDecoder(strings.NewReader(page[start[0]:]))
		if err := decoder.Decode(&fields); err != nil {
			t.Errorf("invalid delegate JSON example: %v", err)
			continue
		}
		lineEnd, _, _ := strings.Cut(page[start[0]+int(decoder.InputOffset()):], "\n")
		if strings.TrimSpace(lineEnd) != "" {
			t.Errorf("extra text after delegate JSON object: %q", lineEnd)
		}
		examples = append(examples, fields)
	}
	return examples
}

func checkDelegateCompletionExample(t *testing.T, fields map[string]any, role string) bool {
	t.Helper()
	if fields["role"] != role {
		return false
	}
	keys := []string{"session", "role", "model", "effort", "outcome"}
	if role == "audit" {
		keys = append(keys, "audit")
	}
	if len(fields) != len(keys) {
		t.Errorf("%s completion example must use exactly %v, got %v", role, keys, fields)
	}
	for _, key := range keys {
		if value, ok := fields[key].(string); !ok || strings.TrimSpace(value) == "" {
			t.Errorf("%s completion example needs a nonempty %s string", role, key)
		}
	}
	if role == "audit" {
		if fields["outcome"] != "success" {
			t.Error("hosted audit example must report the success outcome")
		}
		markdown, _ := fields["audit"].(string)
		body, ok := contracts.Section(markdown, "Audit")
		verdict, err := contracts.ParseAudit(body)
		if !ok || err != nil || !verdict.Pass || len(verdict.CheckedIDs) == 0 {
			t.Errorf("audit example needs a passing ## Audit section with checked IDs, got %q", markdown)
		}
	} else {
		outcome, _ := fields["outcome"].(string)
		requirePattern(t, outcome, `^(?:success|launch_failure|exit_failure|canceled|timeout|usage_limit)$`, "valid worker outcome")
	}
	return true
}

func Test_AST_104_DelegateJSONRules(t *testing.T) {
	passages := cacheHelpPassages(mustCommandHelp(t, "delegate"))
	const required = `\b(?:requir\w*|must|needs?|always|set)\b`
	const excluded = `\b(?:omit\w*|leave\b[^.!?]*\bout|exclude\w*|without|only)\b`
	requireContextHelpPassage(t, passages, "require fresh_history to be true for each hosted session",
		`\bfresh_history\b`, `\btrue\b`, required, `\b(?:each|every|all)\b`, `\bsessions?\b`)
	requireContextHelpPassage(t, passages, "require true cancellation for workers",
		`\bcancellation\b`, `\btrue\b`, required, `\bworkers?\b`)
	requireContextHelpPassage(t, passages, "require both access limits to be true for strict hosted audit",
		`\btools_disabled\b`, `\bfilesystem_disabled\b`, `\btrue\b`, required, `\b(?:strict|tool-free)\b`, `\baudit\w*\b`)
	requireContextHelpPassage(t, passages, "treat omitted capabilities as unavailable",
		`\b(?:omitted|missing|unspecified|absent|unreported)\b`, `\bcapabilit\w*\b`, `\b(?:unavailable|unsupported|false)\b`)
	requireContextHelpPassage(t, passages, "send models and efforts when agent.host requires a selection",
		`\bmodels\b`, `\befforts\b`, `\bagent\.host\b`, `\b(?:when|if|for)\b`, `\b(?:select\w*|configur\w*|specif\w*|requir\w*)\b`)
	requireContextHelpPassage(t, passages, "send stopped_invocation_id only after confirming the previous session stopped",
		`\bstopped_invocation_id\b`, `\b(?:after|once|only when)\b`, `\bconfirm\w*\b`, `\bsession\b`, `\b(?:stopped|terminated|exited)\b`)
	requireContextHelpPassage(t, passages, "omit stopped_invocation_id from the first request",
		`\bstopped_invocation_id\b`, excluded, `\b(?:first|initial) request\b`)
	requireContextHelpPassage(t, passages, "require session, role, model, effort and outcome in every completion",
		`\bcompletion\b`, required, `\bsession\b`, `\brole\b`, `\bmodel\b`, `\beffort\b`, `\boutcome\b`)
	requireContextHelpPassage(t, passages, "include the audit field only for successful hosted audits",
		`\b(?:send|include|provide|requir\w*)\b[^.!?]*\baudit\b|\baudit\b[^.!?]*\b(?:field|include\w*|requir\w*)\b`,
		`\bonly\b`, `\bsuccess(?:ful)?\b`, `\bhosted\b`)
	requireContextHelpPassage(t, passages, "list worker and audit as accepted roles",
		`\broles?\b`, `\b(?-i:worker)\b`, `\b(?-i:audit)\b`, `\b(?:accept\w*|valid|one of|either|are|must)\b`)
	requireContextHelpPassage(t, passages, "list all six exact host outcomes",
		`\boutcomes?\b`, `\b(?-i:success)\b`, `\b(?-i:launch_failure)\b`, `\b(?-i:exit_failure)\b`,
		`\b(?-i:canceled)\b`, `\b(?-i:timeout)\b`, `\b(?-i:usage_limit)\b`)
	requireContextHelpPassage(t, passages, "say that other JSON fields are rejected",
		`\b(?:other|unknown|undocumented|unrecognized|extra)\b`, `\b(?:fields?|keys?)\b`, `\breject\w*\b`)
}

func Test_AST_105_DelegateDeadlineAndFinalAttempt(t *testing.T) {
	passages := cacheHelpPassages(mustCommandHelp(t, "delegate"))
	const deadline = `\b(?:the )?invocation(?:'s)? deadline\b`
	const submit = `\b(?:submit|send|deliver)\w*\b[^.!?]*\b(?:completion|delegate complete)\b`
	requireContextHelpPassage(t, passages, "submit the completion before the invocation deadline",
		submit+`[^.!?]*\bbefore\s+`+deadline+`|\bbefore\s+`+deadline+`[^.!?]*`+submit)
	requireContextHelpPassage(t, passages, "allow verification to continue after the invocation deadline",
		`\bverification\b`, `\b(?:can|may|continues?)\b`,
		`\b(?:after|past|beyond)\s+(?:it\b|(?:the )?(?:invocation )?deadline\b)|\boutlast\w*\b[^.!?]*\bdeadline\b`)
	requireContextHelpPassage(t, passages, "save the work and block the change when verification fails on the final attempt",
		`\bverif\w*\b`, `\bfail\w*\b`, `\b(?:last|final) (?:\w+ )?attempt\b`,
		`\b(?:sav\w*|preserv\w*|retain\w*)\b[^.!?]*\b(?:work|edits|attempt)\b`,
		`\bblock\w*\b[^.!?]*\bchange\b|\bchange\b[^.!?]*\bblocked\b`)
	requireContextHelpPassage(t, passages, "direct the owner to recover to resume the blocked change",
		`\bowner\b`, `\b(?:use|run)\w*\b[^.!?]*\brecover\b`, `\b(?:resum\w*|restor\w*)\b`, `\bblock\w*\b`)
}

func Test_AST_106_DelegateAuditModeSelection(t *testing.T) {
	passages := cacheHelpPassages(mustCommandHelp(t, "delegate"))
	requireContextHelpPassage(t, passages, "select command audit when the hosted audit mapping is omitted",
		`\bagent\.host\.audit\b`, `\b(?:omit\w*|absent|without|missing)\b`, `\bcommand audit\w*\b`)
	requireContextHelpPassage(t, passages, "select strict delivery when mode is omitted within the mapping or explicitly set to strict",
		`\b(?:mapping|agent\.host\.audit)\b`,
		`\b(?:omit\w*|absent|without|missing)\b[^.!?]*\bmode\b|\bmode\b[^.!?]*\b(?:omit\w*|absent|missing)\b`,
		`\bstrict\b`, `\b(?:set|specif\w*|explicit\w*)\b[^.!?]*\bstrict\b|\bmode:[ \t]*strict\b`)
	requireContextHelpPassage(t, passages, "require both isolation flags true only in strict mode and allow false capabilities in trusted mode",
		`\btools_disabled\b`, `\bfilesystem_disabled\b`, `\btrue\b`, `\bstrict\b`,
		`\btrusted\b[^.!?]*\b(?:false|unavailable|does not require|need not)\b|\bfalse\b[^.!?]*\btrusted\b`)
	requireContextHelpPassage(t, passages, "rule out fallback from strict to trusted",
		`\bstrict\b`, `\btrusted\b`, `\b(?:no|never|does not|do not|cannot|won't)\b[^.!?]*\bfall[ -]?back\b`)
}

func Test_AST_106_DelegateTrustedExamples(t *testing.T) {
	page := mustCommandHelp(t, "delegate")
	var firstTrustedRequest map[string]any
	for _, fields := range delegateJSONExamples(t, page) {
		if fields["tools_disabled"] == false && fields["filesystem_disabled"] == false {
			firstTrustedRequest = fields
			break
		}
	}
	if firstTrustedRequest == nil {
		t.Error("delegate help needs a trusted request with tools_disabled and filesystem_disabled both false")
	} else if _, present := firstTrustedRequest["stopped_invocation_id"]; present {
		t.Error("the first trusted request must omit stopped_invocation_id")
	}

	// The example may be a fenced YAML block or an indented help excerpt.
	blocks := regexp.MustCompile(`(?m)^([ \t]*)agent:[ \t]*\r?\n(?:[ \t]+[^\r\n]+\r?\n)+[ \t]*audit:[^\r\n]*(?:\r?\n[ \t]+[^\r\n]+)*`)
	for _, block := range blocks.FindAllStringSubmatch(page, -1) {
		lines := strings.Split(block[0], "\n")
		for i, line := range lines {
			lines[i] = strings.TrimPrefix(line, block[1])
		}
		var config struct {
			Agent struct {
				Default  string
				Commands map[string]any
				Host     map[string]struct{ Model, Effort, Mode string }
			}
			Audit struct {
				Enabled bool
				Agent   string
			}
		}
		if err := yaml.Unmarshal([]byte(strings.Join(lines, "\n")), &config); err != nil {
			continue
		}
		agent, audit := config.Agent, config.Audit
		worker, auditor := agent.Host["worker"], agent.Host["audit"]
		if auditor.Mode != "trusted" || worker.Mode != "" || !audit.Enabled || agent.Default == audit.Agent ||
			agent.Commands[agent.Default] == nil || agent.Commands[audit.Agent] == nil ||
			worker.Model == "" || worker.Effort == "" || auditor.Model == "" || auditor.Effort == "" {
			continue
		}
		if firstTrustedRequest != nil {
			models, _ := firstTrustedRequest["models"].([]any)
			efforts, _ := firstTrustedRequest["efforts"].([]any)
			if !slices.Contains(models, any(worker.Model)) || !slices.Contains(models, any(auditor.Model)) ||
				!slices.Contains(efforts, any(worker.Effort)) || !slices.Contains(efforts, any(auditor.Effort)) {
				t.Error("the first trusted request must offer the worker and auditor models and efforts selected by the YAML example")
			}
		}
		return
	}
	t.Error("delegate help must show a YAML configuration with trusted audit mode, model and effort for both hosted roles, and separate command aliases")
}
