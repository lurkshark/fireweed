package evals_test

import (
	"regexp"
	"strings"
	"testing"
)

func Test_AST_092_ManualVerificationHelp(t *testing.T) {
	const quick = `\b(?:fireweed )?verify\s+--quick\b`
	const done = `\bfireweed done\b`
	const fresh = `\b(?:fresh|new)\s+(?:full )?(?:checks?|verification|run)\b|\breruns?\b[^.!?]*\b(?:checks?|verification)\b|` +
		`\bruns?\b[^.!?]*\b(?:checks?|verification)\b[^.!?]*\b(?:afresh|anew|again|each time)\b`
	for _, command := range []string{"done", "verify"} {
		t.Run(command, func(t *testing.T) {
			page := strings.ReplaceAll(mustCommandHelp(t, command), "`", "")
			passages := regexp.MustCompile(`\r?\n[ \t]*\r?\n`).Split(page, -1)
			for i, passage := range passages {
				passages[i] = strings.Join(strings.Fields(passage), " ")
			}

			requirePattern(t, page, `(?i)\bmanual(?:ly)?\b`, "manual workflow guidance")
			requireContextHelpPassage(t, passages, "offer the worker quick feedback as an optional check",
				`\bworkers?\b`, quick, `\b(?:optional\w*|may|can|if (?:needed|desired|useful))\b`, `\b(?:feedback|iterat\w*)\b`)
			requireContextHelpPassage(t, passages, "tell the controller to run one done for full verification and the phase transition",
				`\bcontroller\b`, done, `\b(?:once|one|single|one time)\b`, `\bfull (?:checks?|verification)\b`,
				`\b(?:phase|step) transition\b|\b(?:advanc|commit|complet)\w*\b[^.!?]*\b(?:phase|step)\b`)
			requireContextHelpPassage(t, passages, "explain that quick checks cannot authorize a commit",
				quick+`|\bquick (?:checks?|results?|verification|mode)\b`,
				`\b(?:cannot|can't|never|does not|do not|won't|will not|insufficient)\b[^.!?]*\b(?:commit\w*|phase transition)\b|`+
					`\b(?:commit\w*|phase transition)\b[^.!?]*\b(?:requires? full|cannot|can't)\b`)
			prose := strings.Join(passages, " ")
			requireGuidanceTogether(t, prose, "explain that explicit verify performs fresh checks",
				`\b(?:explicit\w*|separate|standalone|plain|running|invoking|each|every)\b[^.!?]*\b(?:fireweed )?verify\b|`+
					`\bfireweed verify\b[^.!?]*\b(?:always|each time|without --quick)\b`, fresh)
			requireGuidanceTogether(t, prose, "explain that repeating done performs fresh checks",
				`\b(?:repeat|retry|rerun|reissue)\w*\b[^.!?]*\bdone\b|\b(?:each|every)\b[^.!?]*\bdone\b|\bdone\b[^.!?]*\b(?:each time|again|always)\b`, fresh)
			requireGuidanceTogether(t, prose, "explain that CI performs fresh checks", `\bCI\b`, fresh)
			requireContextHelpPassage(t, passages, "direct the controller to retry done after the failure is corrected",
				`\bcontroller\b`, `\bdone\b[^.!?]*\bfail\w*\b|\bfail\w*\b[^.!?]*\bdone\b`,
				`\b(?:fix|correct|address|resolve)\w*\b`, `\b(?:retry|rerun|repeat|reissue)\b[^.!?]*\bdone\b|\bdone\b[^.!?]*\bagain\b`)
		})
	}
}
