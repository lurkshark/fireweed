package evals_test

import (
	"encoding/json"
	"path"
	"regexp"
	"strings"
	"testing"

	"github.com/lurkshark/fireweed/packages/assets"
)

func Test_AST_089_ImplChallengeExample(t *testing.T) {
	playbook, err := assets.Playbook("impl")
	if err != nil {
		t.Fatal(err)
	}
	fence := regexp.MustCompile("(?ms)^ {0,3}(`{3,}|~{3,})[ \\t]*fireweed-challenge[ \\t]*\\r?\\n(.*?)^ {0,3}(`{3,}|~{3,})[ \\t]*\\r?$")
	match := fence.FindStringSubmatchIndex(playbook)
	if match == nil || !strings.HasPrefix(playbook[match[6]:match[7]], playbook[match[2]:match[3]]) {
		t.Fatal("impl playbook must show a complete fireweed-challenge JSON fence")
	}
	intro := strings.Join(strings.Fields(playbook[:match[0]]), " ")
	requirePattern(t, intro, `(?i)\bNotes\b.{0,220}$`, "put the challenge example in Notes")

	var fields map[string]string
	if err := json.Unmarshal([]byte(playbook[match[4]:match[5]]), &fields); err != nil {
		t.Fatalf("challenge fence must contain one JSON object with string fields: %v", err)
	}
	keys := []string{"id", "path", "assertion", "expected", "observed", "reproduction"}
	if len(fields) != len(keys) {
		t.Errorf("challenge object must contain exactly %v, got %v", keys, fields)
	}
	for _, key := range keys {
		if strings.TrimSpace(fields[key]) == "" {
			t.Errorf("challenge example needs a nonempty %q string", key)
		}
	}
	requirePattern(t, fields["id"], `^[A-Z][A-Z0-9]*-[0-9]+$`, "an assigned spec ID")
	if file := fields["path"]; path.IsAbs(file) || path.Clean(file) != file || file == "." || file == ".." || strings.HasPrefix(file, "../") {
		t.Errorf("challenge path must be repository-relative: %q", file)
	}
	if fields["expected"] == fields["observed"] {
		t.Error("challenge example must show a difference between expected and observed results")
	}
	requirePattern(t, fields["expected"]+"\n"+fields["observed"], `\[304,\s*416\)`, "half-open source frame interval [304,416) in the disputed results")
	prose := strings.Join(strings.Fields(playbook), " ")
	requirePattern(t, prose, `(?i)\b19\s*[-–]\s*26\s*ms\b[^.!?]*\b16\s*kHz\b|\b16\s*kHz\b[^.!?]*\b19\s*[-–]\s*26\s*ms\b`, "19–26 ms at the 16 kHz source rate")
	requirePlaybookPassage(t, playbookProse(t, "impl"), "keep 336 frames at 48 kHz in a separate timebase",
		`\b336\s+(?:(?:output|resampled)\s+)?frames\b`, `\b48\s*kHz\b`, `\b(?:separate|different|distinct)\b[^.!?]*\b(?:timebase|time base|frame clock)\b`)
}

func Test_AST_089_ChallengePlaybookRoles(t *testing.T) {
	impl := playbookProse(t, "impl")
	const forbid = `\b(?:do not|never|must not|may not|cannot|don't)\b`
	const frozen = `\b(?:frozen|audited)\s+(?:evals?|tests?)\b`
	requirePlaybookPassage(t, impl, "forbid changing frozen tests while reporting a challenge",
		`\b(?:challenge|disput\w*)\b`,
		forbid+`[^.!?]*\b(?:edit|change|modify|rewrite)\w*\b[^.!?]*`+frozen+`|\b(?:leave|keep)\b[^.!?]*`+frozen+`[^.!?]*\b(?:intact|unchanged|untouched)\b`)
	requirePlaybookPassage(t, impl, "forbid issuing a verdict while reporting a challenge",
		`\b(?:challenge|disput\w*)\b`,
		forbid+`[^.!?]*\b(?:issue|give|supply|render|record|write|include|decide)\w*\b[^.!?]*\bverdict\b|\b(?:leave|reserve)\b[^.!?]*\bverdict\b[^.!?]*\breviewer\b`)

	evals := playbookProse(t, "evals")
	requirePlaybookPassage(t, evals, "limit a reviewed correction to the disputed eval file",
		`\b(?:challenge|reviewed|disput\w*)\b`, `\bcorrect\w*\b`,
		`\b(?:only|limit\w*|restrict\w*)\b[^.!?]*\b(?:eval|test)\s+(?:file|path)\b`)
	requirePlaybookPassage(t, evals, "collect fresh fail-first evidence for the originally required IDs on the pre-implementation baseline",
		`\bcorrect\w*\b`, `\bfail[- ]first\b`, `\b(?:fresh|new|rerun|re[- ]?run|repeat|again)\b`,
		`\boriginal\w*\b[^.!?]*\b(?:IDs|obligations|requirements)\b`,
		`\b(?:pre[- ]?implementation|before implementation)\b`)

	audit := playbookProse(t, "audit")
	requirePlaybookPassage(t, audit, "perform an independent re-audit of the disputed ID before replay",
		`\b(?:challenge|correct\w*)\b`, `\bindependent\w*\b`, `\bre[- ]?audit\w*\b`,
		`\b(?:only|limit\w*|restrict\w*)\b[^.!?]*\b(?:disputed|challenged|reopened|affected)\s+(?:spec\s+)?ID\b`,
		`\bbefore\b[^.!?]*\breplay\w*\b`)
	requirePlaybookPassage(t, audit, "keep ordinary audit findings limited to missing assertions",
		`\b(?:findings?|report)\b`, `\bonly\b[^.!?]*\bclauses?\b`, `\b(?:without|missing|lack\w*)\b[^.!?]*\bassertions?\b`)
}

func Test_AST_090_ReviewChallengeHelp(t *testing.T) {
	requirePattern(t, assets.Help(), `(?m)^[ \t]*(?:(?:[-*] )?[\x60]?review-challenge[\x60]?(?:[ \t]{2,}|[ \t]+-[ \t]+|:|$)|[^\n]+[ \t]{2,}[^\n]*\breview-challenge\b)`, "review-challenge in the command list")
	page := strings.ReplaceAll(mustCommandHelp(t, "review-challenge"), "`", "")
	requirePattern(t, page, `\bfireweed review-challenge <change>`, "review-challenge usage with a change selector")
	blocks := regexp.MustCompile(`\r?\n[ \t]*\r?\n`).Split(page, -1)
	for i, block := range blocks {
		blocks[i] = strings.Join(strings.Fields(block), " ")
	}
	const independent = `\b(?:separate|independent|distinct|different)\b`
	for _, guidance := range []struct {
		description string
		terms       []string
	}{
		{"select the configured challenge.reviewer alias from agent.commands independently of the implementation worker", []string{
			`\bchallenge\.reviewer\b`, `\bagent\.commands\b`, `\balias\b`, independent, `\bimplementation worker\b`,
		}},
		{"enable audit and configure audit.agent independently of the implementation worker for eval correction", []string{
			`\baudit\.agent\b`, `\b(?:enable\w*|audit\.enabled)\b`, independent, `\bimplementation worker\b`,
		}},
		{"restore implementation work for correction with the frozen tests intact on an implementation verdict", []string{
			`\bimplementation\b`, `\b(?:restore|resume)\w*\b`, `\b(?:fix|correct)\w*\b`, `\b(?:frozen|unchanged|intact)\b[^.!?]*\b(?:evals?|tests?)\b|\b(?:evals?|tests?)\b[^.!?]*\b(?:frozen|unchanged|intact)\b`,
		}},
		{"open scoped eval correction followed by re-audit and replay on an eval verdict", []string{
			`\beval\b`, `\b(?:scope\w*|only|limit\w*)\b`, `\bcorrect\w*\b`, `\bre[- ]?audit\w*\b`, `\breplay\w*\b`,
		}},
		{"leave a spec conflict blocked and record a question on a spec verdict", []string{
			`\bspec\b`, `\bconflict\w*\b`, `\bblock\w*\b`, `\bquestions?\b`,
		}},
		{"retry the same review after interruption with its saved attempt retained", []string{
			`\binterrupt\w*\b`, `\b(?:retry|reissue|rerun|repeat|run again)\b`, `\bsame\b`, `\b(?:review-challenge|review command)\b`, `\bsaved (?:implementation |review )?attempt\b`,
		}},
		{"distinguish passing eval_fix from challenge correction requiring fail-first", []string{
			`\beval_fix\b`, `\bpass\w*\b`, `\b(?:challenge|correct\w*)\b`, `\bfail[- ]first\b`,
		}},
	} {
		requirePlaybookPassage(t, blocks, guidance.description, guidance.terms...)
	}
	requirePattern(t, page, `\bfireweed status\b`, "status inspection during challenge recovery")
}
