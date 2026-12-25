package evals_test

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

func Test_AST_091_AutomaticContextHelp(t *testing.T) {
	for _, command := range []string{"next", "run"} {
		t.Run(command, func(t *testing.T) {
			page := strings.ReplaceAll(mustCommandHelp(t, command), "`", "")
			passages := regexp.MustCompile(`\r?\n[ \t]*\r?\n`).Split(page, -1)
			for i, passage := range passages {
				passages[i] = strings.Join(strings.Fields(passage), " ")
			}

			const mode = `\bagent\.context\b`
			const budget = `\bagent\.max_prompt_bytes\b`
			requireContextHelpPassage(t, passages, "opt into compact context in fireweed.yaml",
				`\bfireweed\.yaml\b`, mode, `\bcompact\b`, `\b(?:set|choose|use|select|opt[- ]in|enable|configure)\w*\b`)
			requireContextHelpPassage(t, passages, "return to the full default",
				`\bfull(?:\s+(?:context|mode))?\s*(?:is (?:the )?|\([^)]*)default\b|\bdefaults?\b[^.!?]*\bfull\b`,
				`\b(?:set|switch|return|restore|reset|chang\w*|us\w*|choos\w*|select\w*)\b[^.!?]*\bfull\b|`+
					`\b(?:omit|remove|unset|clear|delet\w*|leav\w*)\b[^.!?]*\b(?:agent\.context|context setting|setting|key)\b|`+
					`\b(?:agent\.context|context setting|setting|key)\b[^.!?]*\b(?:omitted|unset|absent)\b`)
			requireContextHelpPassage(t, passages, "configure a positive byte limit",
				budget, `\b(?:set|use|configure|add|optional|positive)\w*\b`, `\bbytes?\b`)
			requirePattern(t, page,
				`(?m)^[ \t]*(?:agent\.)?max_prompt_bytes[ \t]*[:=][ \t]*[1-9][0-9]*[ \t]*(?:#[^\r\n]*)?\r?$`,
				"configuration example with a positive prompt byte limit")
			requireContextHelpPassage(t, passages, "select context independently of alias-level prompt delivery",
				`\b(?:context|mode)\b`, `\bagent\.stdin\b|\{prompt(?:_file)?\}|\b(?:transport|delivery)\b|\breceiv\w*\b[^.!?]*\bprompt\b`,
				`\b(?:alias(?:es)?|per[- ]command)\b`,
				`\b(?:separate|distinct|independent|unrelated|unchanged)\w*\b|\b(?:does not|doesn't) (?:affect|change|alter|depend on)\b`)

			requireContextHelpPassage(t, passages, "describe what compact worker prompts still include",
				`\bcompact\b`, `\bworkers?\b`, `\b(?:retain|include|inline|embed|keep|contain|receiv)\w*\b`,
				`\bchange\b`, `\bprojected spec\b`, `\b(?:public |retained )?interface\b`, `\bSYSTEM\.md\b`, `\bplaybook\b`)
			requireContextHelpPassage(t, passages, "explain that workers use a path and size inventory to read files on demand",
				`\b(?:inventory|inventories|list\w*)\b`, `\bpaths?\b`, `\b(?:sizes?|byte counts?)\b`,
				`\b(?:read|open|consult|load)\w*\b[^.!?]*\b(?:on demand|as needed|when needed|as necessary|when necessary)\b`)
			requireContextHelpPassage(t, passages, "explain compact auditors' restricted access to inventoried evals",
				`\baudit(?:or|ors)?\b`, `\b(?:restricted|isolated|separate|temporary)\b`,
				`\b(?:evals?|tests?)\b`, `\b(?:inventory|inventories|list\w*|paths?)\b`,
				`\b(?:omit\w*|exclud\w*|without|cannot|can't|no)\b[^.!?]*\bimplementation\b|`+
					`\bimplementation\b[^.!?]*\b(?:unavailable|inaccessible|absent|excluded|(?:never|not) (?:copied|included|accessible))\b|`+
					`\b(?:access|contain|include|cop)\w*\b[^.!?]*\bonly\b[^.!?]*\b(?:evals?|tests?)\b`)
			requireContextHelpPassage(t, passages, "explain refusal before launch when content or retry feedback exceeds the byte limit",
				budget+`|\b(?:budget|byte limit)\b`, `\b(?:exceed\w*|over|too (?:large|long)|does not fit|doesn't fit)\b`,
				`\b(?:required|mandatory|complete)\b[^.!?]*\b(?:content|context|input|prompt|material)\b`,
				`\b(?:retry|verification|attempt)\s+(?:\w+\s+)?feedback\b`,
				`\b(?:refus\w*|stop\w*|reject\w*|abort\w*|fail\w*)\b[^.!?]*\b(?:before|without)\b[^.!?]*\b(?:launch|invok|invoc|start|run)\w*\b|`+
					`\b(?:does not|doesn't|will not|won't)\b[^.!?]*\b(?:launch|invoke|start|run)\b`)
		})
	}
}

// Keep each requirement tied to one passage while allowing different wording
// and line wrapping across help pages.
func requireContextHelpPassage(t *testing.T, passages []string, description string, terms ...string) {
	t.Helper()
	patterns := make([]*regexp.Regexp, 0, len(terms))
	for _, term := range terms {
		patterns = append(patterns, regexp.MustCompile(`(?i)`+term))
	}
	for _, passage := range passages {
		if !slices.ContainsFunc(patterns, func(pattern *regexp.Regexp) bool { return !pattern.MatchString(passage) }) {
			return
		}
	}
	t.Errorf("command help must %s", description)
}
