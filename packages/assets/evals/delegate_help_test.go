package evals_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/lurkshark/fireweed/packages/assets"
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
	requireContextHelpPassage(t, passages, "give the worker its payload, checkout and permitted tools within phase zones",
		`\bworker\b`, `\b(?:prompt|payload)\b`, `\b(?:checkout|worktree|workspace)\b`, `\btools\b`, `\bzones?\b`)
	requireContextHelpPassage(t, passages, "have the worker leave its edits in the checkout and report its outcome",
		`\bworker\b`, `\b(?:checkout|worktree|workspace)\b`, `\b(?:edits|changes)\b`, `\b(?:outcome|status)\b`)
	requireContextHelpPassage(t, passages, "send the auditor only the audit payload as text with tools and filesystem access disabled",
		`\bauditor\b`, `\b(?:audit payload|verdict packet|audit prompt)\b`, `\b(?:text|inline)\b`,
		`\b(?:only|self-contained)\b`, `\btools\b`, `\b(?:filesystem|files|checkout)\b`,
		`\b(?:disabl\w*|denied|no tools|without tools)\b`)
	requireContextHelpPassage(t, passages, "identify the restricted audit payload contents",
		`\b(?:audit payload|verdict packet|audit prompt)\b`, `\bchange\b`, `\bprojected (?:target )?spec\b`,
		`\b(?:target|module)\b[^.!?]*\bevals\b`, `\baudit playbook\b`)
	requireContextHelpPassage(t, passages, "submit Audit Markdown only on successful verdict sessions",
		`\bAudit (?:Markdown|section)\b`, `\b(?:only|exclusively)\b`, `\b(?:success\w*|succeed\w*)\b`, `\b(?:audit\w*|verdict) session\b`)

	requirePattern(t, prose, `(?i)\bevals\b.*\baudit\b.*\bfinding\b.*\b(?:evals|correction)\b.*\bre[- ]?audit\b.*\bpass\w*\b.*\bimpl(?:ementation)?\b`,
		"example sequence from evals through findings, correction, passing re-audit and implementation")
	requireContextHelpPassage(t, passages, "scope re-audit to IDs from prior findings",
		`\bre[- ]?audit\b`, `\b(?:prior|previous|disputed|findings?)\b`, `\bIDs?\b`, `\b(?:only|scope\w*|narrow\w*)\b`)
	requireContextHelpPassage(t, passages, "request a fresh session after failed verification",
		`\b(?:verification|checks?)\b`, `\bfail\w*\b`, `\b(?:new|fresh)\b[^.!?]*\bsession\b`, `\brequest\b`)
	requireContextHelpPassage(t, passages, "select the command auditor by omitting host.audit and run one restricted command audit",
		`\b(?:omit|remove|unset|absent|without)\b`, `\b(?:agent\.)?host\.audit\b`, `\bdelegate audit\b`,
		`\b(?:once|one|single)\b`, `\brestricted\b`)
	checkDelegateConfigExample(t, page)
}

func Test_AST_099_DelegateChecksAndRecovery(t *testing.T) {
	passages := cacheHelpPassages(mustCommandHelp(t, "delegate"))
	requireContextHelpPassage(t, passages, "attribute fresh history and tool limits to the host's claims",
		`\bhost\b`, `\b(?:claim|declar|report|attest)\w*\b`, `\b(?:fresh|empty)[- ]history\b`, `\btools?\b`)
	requireContextHelpPassage(t, passages, "attribute input, phase-zone and transition checks to Fireweed",
		`\bFireweed\b`, `\b(?:check|validat|verif)\w*\b`, `\b(?:approved|protected) inputs?\b`,
		`\bzones?\b`, `\b(?:phase transitions?|phase commits?)\b`)
	requireContextHelpPassage(t, passages, "explain that checkout zone checks do not enforce worker confinement",
		`\bzones?\b`, `\b(?:checkout|worktree)\b`, `\b(?:confin\w*|elsewhere|outside)\b`, `\b(?:host|worker)\b`)
	requireContextHelpPassage(t, passages, "stop before dispatch when required host capabilities are unavailable",
		`\b(?:refus|reject|stop)\w*\b`, `\b(?:before|without)\b`, `\b(?:dispatch|launch)\w*\b`,
		`\bcapabilit\w*\b|\b(?:cannot|can't|unable to) disable tools\b`)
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

func checkDelegateConfigExample(t *testing.T, page string) {
	t.Helper()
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
				Host     map[string]struct{ Model string }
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
		if agent.Host["worker"].Model != "" && agent.Host["audit"].Model != "" && audit.Enabled &&
			agent.Default != audit.Agent && agent.Commands[agent.Default] != nil && agent.Commands[audit.Agent] != nil {
			return
		}
	}
	t.Error("delegate help must show a YAML configuration with worker and audit host models and separate command aliases")
}
