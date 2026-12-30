package evals_test

import (
	"strings"
	"testing"

	"github.com/lurkshark/fireweed/packages/assets"
)

func Test_AST_107_WorkerModeHelp(t *testing.T) {
	requirePattern(t, strings.Join(helpOverviewEntries(assets.Help())["worker-mode"], " "),
		`(?i)read|inspect|query`, "worker-mode grouped with read commands")
	page := mustCommandHelp(t, "worker-mode")
	requirePattern(t, page, `fireweed worker-mode --json\b`, "JSON example")
	for _, option := range []string{"--help", "-h", "--json"} {
		requirePattern(t, page, `(?:^|[\s,])`+option+`\b`, "common option "+option)
	}
	p := cacheHelpPassages(page)
	requireContextHelpPassage(t, p, "explain mode", `\bmode\b`, `\bcommand\b`, `\bdelegate\b`)
	requireContextHelpPassage(t, p, "explain source", `\bsource\b`, `\bdefault\b`, `\benvironment\b`)
	requireContextHelpPassage(t, p, "explain audit delivery", `\baudit\b`, `deliver|auditor|audit runs`)
	requireContextHelpPassage(t, p, "use local command workers by default", `local|laptop`, `unset`, `FIREWEED_WORKER_MODE`, `\bcommand\b`)
	requireContextHelpPassage(t, p, "opt into delegation on Codex Cloud with the same configuration",
		`Codex Cloud`, `FIREWEED_WORKER_MODE=delegate`, `same|unchanged|without (editing|changing)`, `fireweed\.yaml|configuration`)
}

func Test_AST_108_WorkerModeValues(t *testing.T) {
	p := cacheHelpPassages(mustCommandHelp(t, "worker-mode"))
	requireContextHelpPassage(t, p, "give the two exact values and reject empty or unknown input",
		`exact|only`, `\bcommand\b`, `\bdelegate\b`, `empty`, `unknown|other|unrecognized`, `reject|invalid|error`)
	requireContextHelpPassage(t, p, "rule out environment detection", `does not|no |never`, `detect|infer|guess`, `environment|host|cloud`)
	requireContextHelpPassage(t, p, "show a single invocation override", `FIREWEED_WORKER_MODE=command fireweed (next|run)\b`)
	requireContextHelpPassage(t, p, "keep explicit delegation available",
		`fireweed delegate\b`, `available|work|usable`, `either mode|both modes|regardless`)
}

func Test_AST_109_WorkerModeCoordinator(t *testing.T) {
	p := cacheHelpPassages(mustCommandHelp(t, "worker-mode"))
	requireContextHelpPassage(t, p, "inspect the mode before claiming", `fireweed worker-mode`, `before.*(claim|start)`)
	requireContextHelpPassage(t, p, "route command work", `command mode`, `\bnext\b`, `\brun\b`)
	requireContextHelpPassage(t, p, "route delegated work to fresh host sessions",
		`delegate mode`, `fireweed help delegate`, `host.*(start|launch|create).*fresh.*session`)
	requireContextHelpPassage(t, p, "resume an existing delivery via status", `existing|pending|outstanding`, `delegate status`, `resum|reconnect`)
	requireContextHelpPassage(t, p, "stop rather than switch on unavailable selection",
		`stop`, `unavailable|cannot|error`, `(do not|don't|never|without).*(switch|fall back|fallback)`)
}

func Test_AST_110_WorkerModeAuditPolicy(t *testing.T) {
	p := cacheHelpPassages(mustCommandHelp(t, "worker-mode"))
	requireContextHelpPassage(t, p, "require a hosted worker mapping", `delegat`, `require|need`, `agent\.host\.worker`, `mapping`)
	requireContextHelpPassage(t, p, "preserve the project audit policy",
		`audit policy`, `unchanged|does not change|never changes|preserve`, `project|approved`)
	requireContextHelpPassage(t, p, "explain disabled audit", `disabled`, `no audit|skip|off`)
	requireContextHelpPassage(t, p, "require usable command auditor", `command`, `need|require`, `CLI`)
	requireContextHelpPassage(t, p, "explain strict isolation", `strict`, `tool`, `file`, `disable|enforce|deny|block`)
	requireContextHelpPassage(t, p, "explain explicit trust", `trusted`, `explicit|opt.in`, `instruction|trusts|unenforced`)
	requireContextHelpPassage(t, p, "distinguish configuration from capability checks",
		`configur`, `capabilit`, `does not|without|cannot|only |separate`)
}

func Test_AST_111_WorkerModeNavigation(t *testing.T) {
	for _, name := range []string{"next", "run"} {
		requireContextHelpPassage(t, cacheHelpPassages(mustCommandHelp(t, name)),
			"explain refusal and point to worker selection and delegation from "+name,
			`FIREWEED_WORKER_MODE=delegate`, `stop|refus|reject`, `command|launch`, `fireweed worker-mode`, `fireweed help delegate`)
	}
	requireContextHelpPassage(t, cacheHelpPassages(mustCommandHelp(t, "delegate")),
		"select and inspect delegate mode", `FIREWEED_WORKER_MODE=delegate`, `fireweed worker-mode`)
}
