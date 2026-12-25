package evals_test

import (
	"strings"
	"testing"
)

func Test_AST_088_RecoveryHelp(t *testing.T) {
	page := strings.ReplaceAll(mustCommandHelp(t, "recover"), "`", "")
	prose := strings.Join(strings.Fields(page), " ")

	const attempt = `\b(?:saved attempt|attempt number)\b`
	const compatible = `\b(?:compatible|eligible|recoverable)\b`
	const status = `\bfireweed status\b`
	const interrupted = `\binterrupt\w*\b`
	const repeat = `\b(?:retry|repeat|rerun|reissue|run again)\b`
	const sameRequest = `\b(?:same|identical|original)\b[^.!?]*\b(?:command|request|arguments|parameters)\b|\bsame\b[^.!?]*\battempt\b[^.!?]*\breason\b`
	for _, check := range []struct{ pattern, description string }{
		{status + `.{0,160}(?:` + attempt + `[^.!?]*` + compatible + `|` + compatible + `[^.!?]*` + attempt + `)`, "status guidance to choose a compatible saved attempt"},
		{`\b(?:blocked[^.!?]*pending|pending[^.!?]*blocked)\b`, "blocked pending change selector"},
		{`\bclean\b[^.!?]*\b(?:worktree|checkout)\b`, "clean worktree precondition"},
		{`\bunclaimed\b|\b(?:no|without)\b[^.!?]*\b(?:claims?|claim conflicts?)\b|\b(?:claim[- ]free|free of (?:live )?claims)\b`, "unclaimed checkout precondition"},
		{`\b(?:queue[^.!?]*(?:eligib|head|rules?)|eligib\w*[^.!?]*queue)`, "ordinary queue eligibility precondition"},
		{`\bpositive (?:integer|number)\b`, "positive attempt number precondition"},
		{`\bnon[- ]?(?:blank|empty)\b[^.!?]*\b(?:reason|rationale|text)\b|\b(?:reason|rationale)\b[^.!?]*\bnon[- ]?(?:blank|empty)\b`, "nonblank recovery reason"},
		{interrupted + `.{0,140}` + repeat + `[^.!?]*(?:` + sameRequest + `)|` + repeat + `[^.!?]*(?:` + sameRequest + `)[^.!?]*` + interrupted, "repeat the same recovery request after an interruption"},
		{`\b(?:correct|fix|address|resolve)\w*\b[^.!?]*\b(?:audit|eval|finding|issue|problem|failure|block|reason|work)\w*\b.{0,140}\bfireweed verify\b`, "correct the restored work and run normal verification"},
	} {
		requirePattern(t, prose, `(?i)`+check.pattern, check.description)
	}

	const noAttempt = `\b(?:no|without|lacks?|missing)\b[^.!?]*\b(?:saved )?attempts?\b`
	const author = `\b(?:author|owner)\b`
	const followUp = `\b(?:review|address|resolve|answer|clarif|attention|intervention)\w*\b`
	requirePattern(t, prose, `(?i)`+noAttempt+`.{0,140}(?:`+author+`[^.!?]*`+followUp+`|`+followUp+`[^.!?]*`+author+`)`,
		"author attention when there is no saved attempt to restore")
	const exampleReason = `(?:"[^"\n]*[^"\s][^"\n]*"|'[^'\n]*[^'\s][^'\n]*'|` + exampleArg + `)`
	requirePattern(t, page, `(?m)^[ \t]*(?:\$ )?fireweed recover scene-book --attempt [1-9][0-9]* --reason `+exampleReason+`[ \t]*\r?$`,
		"runnable scene-book example with an attempt number and nonblank reason")
}

func Test_AST_088_StartHelpDistinguishesBlockedRecovery(t *testing.T) {
	page := strings.ReplaceAll(mustCommandHelp(t, "start"), "`", "")
	prose := strings.Join(strings.Fields(page), " ")
	requirePattern(t, prose,
		`(?i)--from-attempt\b[^.!?]*\b(?:restore|resume|load)\w*\b[^.!?]*\b(?:saved|attempt)\b`,
		"ordinary --from-attempt restores a saved attempt")
	const blocked = `\bblocked\b`
	const direct = `\b(?:use|run|see|read|consult)\b[^.!?]*\bfireweed (?:help recover|recover)\b`
	requirePattern(t, prose, `(?i)`+blocked+`[^.!?]*`+direct+`|`+direct+`[^.!?]*`+blocked,
		"blocked changes use explicit recover rather than ordinary start")
}
