package evals_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/lurkshark/fireweed/packages/assets"
)

const decisionSpecID = `[A-Z][A-Z0-9]*-[0-9]+`

func Test_AST_096_AuthorDecisionExample(t *testing.T) {
	blocks := playbookProse(t, "author-change")
	prose := strings.Join(blocks, "\n")
	const frameRounding = `(?:\bround\w*\b[^.!?]*\bframes?\b|\bframes?\b[^.!?]*\bround\w*\b)`
	roundingSpec := regexp.MustCompile(`\b(` + decisionSpecID + `)\b[^.!?]{0,180}\bMUST\b[^.!?]*` + frameRounding)
	spec := roundingSpec.FindStringSubmatch(prose)
	if spec == nil {
		t.Fatal("author-change playbook must show a frame rounding obligation as a normative spec with an ID")
	}
	// Require the example's eval and linked choice to refer to its sample spec.
	id := regexp.QuoteMeta(spec[1])
	testID := strings.ReplaceAll(id, "-", "") // playbookProse strips underscores from test names.
	requirePlaybookPassage(t, blocks, "show an eval that checks the frame rounding obligation under the spec ID",
		`\b(?:evals?|tests?)\b`, `\b(?:assert|check|expect|verify|cover)\w*\b`,
		`\b`+id+`\b|\b(?:test)?`+testID+`\w*\b|\b(?:same|that|this)\s+ID\b`,
		`\b(?:round\w*|frames?|offsets?|bounds?)\b`)
	requirePattern(t, prose,
		`(?i)@spec\([^\r\n)]*\b`+id+`\b[^\r\n)]*\)\s+[^\r\n]*\b(?:use|choose|prefer|keep|retain|preserve|reuse|cache|store|resolve|return|break)\b`,
		"a lasting decision linked to the example spec ID with @spec")
	requirePattern(t, prose,
		`(?i)\bnotes?\b[^\r\n]*\b(?:verif\w*|evals?|tests?|checks?)\b[^\r\n]*\b(?:pass\w*|fail\w*|reran|re-?ran|confirm\w*)\b|`+
			`(?i)\bnotes?\b[^\r\n]*\b(?:reran|re-?ran|pass\w*|fail\w*|confirm\w*)\b[^\r\n]*\b(?:verif\w*|evals?|tests?|checks?)\b`,
		"a Note recording a verification event")
}

func Test_AST_096_AuthorDecisionLinkGuidance(t *testing.T) {
	blocks := playbookProse(t, "author-change")
	requirePlaybookPassage(t, blocks, "show a shared decision linked to multiple spec IDs in one marker",
		`@spec\(\s*`+decisionSpecID+`\s*,\s*`+decisionSpecID+`\s*[,)]`,
		`\b(?:shared|multiple|several|both|more than one|one choice|one decision)\b`)
	requirePlaybookPassage(t, blocks, "show how a Decision links to a change-local handle declared under Added",
		`@spec\([^)]*\bnew:[a-z0-9-]+\b[^)]*\)`, `\bAdded\b`,
		`\b(?:change[- ]local|same change|this change|within (?:the|a) change)\b`)
	requirePlaybookPassage(t, blocks, "explain that legacy entries without a marker are still readable as unscoped choices",
		`\b(?:unmarked|unlinked|legacy|without (?:a |an )?(?:@spec|marker|link))\b`,
		`\bunscoped\b`, `\b(?:read\w*|show\w*|remain\w*|visible|list\w*|retain\w*|preserv\w*)\b`)
	requirePlaybookPassage(t, blocks, "retire a choice by quoting it under Removed decisions while keeping the obligation and coverage",
		`\bRemoved decisions\b`, `\b(?:retire|drop|remove|supersede)\w*\b`, `\bquot\w*\b`,
		`\b(?:keep|retain|preserve|maintain)\w*\b[^.!?]*\b(?:obligation|requirement|spec(?: ID)?)s?\b`,
		`\b(?:keep|retain|preserve|maintain)\w*\b[^.!?]*\b(?:coverage|evals?|tests?)\b`)
}

func Test_AST_097_DecisionLookupHelp(t *testing.T) {
	if len(helpOverviewEntries(assets.Help())["decisions"]) == 0 {
		t.Error("Help() lacks a command entry for decisions")
	}
	page := strings.ReplaceAll(mustCommandHelp(t, "decisions"), "`", "")
	const lookup = `\bfireweed[ \t]+decisions[ \t]+[a-z][a-z0-9-]*[ \t]+`
	requirePattern(t, page, lookup+`--id[ \t]+`+decisionSpecID+`\b`, "module lookup example by spec ID")
	requirePattern(t, page, lookup+`--origin[ \t]+[a-z][a-z0-9-]*\b`, "module lookup example by origin slug")

	passages := cacheHelpPassages(page)
	requireContextHelpPassage(t, passages, "describe shared decisions as linked to multiple IDs and shown once with all links",
		`\bshared\b`, `\b(?:once|single|one (?:entry|row|result))\b`, `\b(?:all|every|each)\b[^.!?]*\b(?:links?|IDs?)\b`)
	requireContextHelpPassage(t, passages, "describe unscoped entries as readable by ID lookup without an inferred link",
		`\bunscoped\b`, `\b(?:without|no|never|lack\w*)\b[^.!?]*\b(?:IDs?|links?|scop\w*)\b|\bunmarked\b`,
		`--id\b|\b(?:ID|spec)[ -](?:lookup|filter|search)\b`)
	requireContextHelpPassage(t, passages, "describe superseded choices and identify the change that retired them",
		`\bsuperseded\b`, `\b(?:retir\w*|remov\w*)\b`, `\b(?:change|slug|archive)\b`)
	requireContextHelpPassage(t, passages, "explain how to inspect full context for a choice",
		`\b(?:open|read|inspect|review|run|use|see|follow)\b`,
		`\b(?:full (?:context|spec|history|change)|Provenance|Motivation)\b`,
		`\bfireweed show\b|\bSPEC\.md\b|\b(?:archive\w*|originat\w*)\b[^.!?]*\b(?:change|path|file)\b`)
}
