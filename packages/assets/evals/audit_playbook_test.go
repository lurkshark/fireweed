package evals_test

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/lurkshark/fireweed/packages/assets"
	"github.com/lurkshark/fireweed/packages/contracts"
)

func Test_AST_086_AuditExamples(t *testing.T) {
	playbook, err := assets.Playbook("audit")
	if err != nil {
		t.Fatal(err)
	}
	specs := auditExampleSpecs(t)
	outcomes := map[string]bool{}
	reAudit := regexp.MustCompile(`(?i)\bre[- ]?audit\w*\b`)
	for _, example := range auditExamples(playbook) {
		audit, err := contracts.ParseAudit(example.body)
		if err != nil {
			t.Errorf("invalid Audit example after %q: %v\n%s", example.intro, err, example.body)
			continue
		}
		for _, id := range audit.CheckedIDs {
			if _, exists := specs[id]; !exists {
				t.Errorf("example pass lists unknown spec ID %s", id)
			}
		}
		for _, finding := range audit.Findings {
			if !strings.Contains(specs[finding.ID], finding.Quote) {
				t.Errorf("example finding for %s does not quote an exact clause: %q", finding.ID, finding.Quote)
			}
		}
		checkAuditRoundTrip(t, audit)

		switch {
		case audit.Pass:
			if len(audit.CheckedIDs) < 2 {
				t.Errorf("example pass must demonstrate a complete list with multiple IDs, got %v", audit.CheckedIDs)
			}
			if reAudit.MatchString(example.intro) {
				outcomes["passing re-audit"] = true
			} else {
				outcomes["pass"] = true
			}
		case len(audit.Findings) > 1:
			outcomes["multiple findings"] = true
		case len(audit.Findings) == 1 && audit.Findings[0].Untestable:
			outcomes["untestable clause"] = true
		case len(audit.Findings) == 1:
			outcomes["missing assertion"] = true
		}
	}
	for _, outcome := range []string{"pass", "missing assertion", "multiple findings", "untestable clause", "passing re-audit"} {
		if !outcomes[outcome] {
			t.Errorf("audit playbook needs a complete, parseable ## Audit example for %s", outcome)
		}
	}
}

func Test_AST_087_AuditSubmissionGuidance(t *testing.T) {
	blocks := playbookProse(t, "audit")
	requirePlaybookPassage(t, blocks, "require each finding to include an ID, exact double-quoted clause, spaced dash and nonempty explanation",
		`\b(?:each|every|per)\b[^.!?]*\bfinding\b|\bfindings?\b[^.!?]*\b(?:must|require|include|write|use|needs?)\b`,
		`\b(?:spec )?ID\b`,
		`\b(?:exact|verbatim)\b`, `\bclause\b`, `\bdouble[- ]quot\w*\b`,
		`\bspaced\b[^.!?]*\bdash\b|\bdash\b[^.!?]*\b(?:space[sd]?|whitespace)\b|\b(?:spaces|whitespace)\b[^.!?]*\bdash\b`,
		`\b(?:non[- ]?empty|non[- ]?blank)\s+explanation\b|\bexplanation\b[^.!?]*\b(?:required|non[- ]?empty|non[- ]?blank)\b`)
	requirePlaybookPassage(t, blocks, "recheck only IDs disputed in the preceding audit",
		`\bre[- ]?audit\w*\b`,
		`\b(?:reconsider|recheck|revisit|review|check|audit|examine)\w*\b[^.!?]*\bonly\b|\bonly\b[^.!?]*\b(?:reconsider|recheck|revisit|review|check|audit|examine)\w*\b`,
		`\bIDs?\b`, `\b(?:prior|previous\w*|preceding|last|earlier)\b[^.!?]*\b(?:findings?|disput\w*|round|audit)\b`)
	requirePlaybookPassage(t, blocks, "copy the full required Checked IDs list when a re-audit passes",
		`\bre[- ]?audit\w*\b`, `\bpass\w*\b|\bNo findings\b`,
		`\b(?:copy|include|list|use|provide|submit|write|report)\b[^.!?]*\b(?:full|complete|all|every|entire)\b`,
		`\brequired\b|\benforced\b`, `\bChecked IDs\b`)
}

func Test_AST_087_P09MissingExplanationRepair(t *testing.T) {
	text, err := assets.Explain("P09")
	if err != nil {
		t.Fatal(err)
	}
	prose := strings.Join(strings.Fields(text), " ")
	requireGuidanceTogether(t, prose, "repair a missing explanation by adding one after a spaced dash",
		`\b(?:add|supply|append|provide|write|follow)\w*\b`, `\bexplanation\b`, `\bdash\b|[—–]`)
	lines := regexp.MustCompile(`(?m)(?:^[ \t]*|\x60)(- (?:\[untestable\] )?[A-Z][A-Z0-9]*-[0-9]+: "[^\r\n]+?)(?:\x60|[ \t]*\r?$)`)
	specs := auditExampleSpecs(t)
	for _, line := range lines.FindAllStringSubmatch(text, -1) {
		audit, err := contracts.ParseAudit(line[1])
		if err != nil || audit.Pass || len(audit.Findings) != 1 {
			continue
		}
		finding := audit.Findings[0]
		if strings.Contains(specs[finding.ID], finding.Quote) {
			checkAuditRoundTrip(t, audit)
			return
		}
	}
	t.Error("P09 must show a repaired, parseable finding with a real ID, exact clause and explanation")
}

type auditExample struct {
	intro string
	body  string
}

func auditExamples(playbook string) []auditExample {
	playbook = strings.ReplaceAll(playbook, "\r\n", "\n")
	heading := regexp.MustCompile(`(?m)^## Audit[ \t]*$`)
	fence := regexp.MustCompile(`^[ \t]*(\x60{3,}|~{3,})`)
	var examples []auditExample
	for _, section := range heading.FindAllStringIndex(playbook, -1) {
		before := strings.TrimSpace(playbook[:section[0]])
		intro, lastLine := "", before
		if i := strings.LastIndex(before, "\n"); i >= 0 {
			intro, lastLine = before[:i], before[i+1:]
		}
		body := strings.TrimLeft(playbook[section[1]:], " \t\n")
		if delimiter := fence.FindStringSubmatch(lastLine); delimiter != nil {
			end := regexp.MustCompile(`(?m)^[ \t]*` + delimiter[1] + `[ \t]*$`).FindStringIndex(body)
			if end != nil {
				body = body[:end[0]]
			}
			intro = strings.TrimSpace(intro)
		} else {
			intro = before
			body, _, _ = strings.Cut(body, "\n\n")
		}
		if i := strings.LastIndex(intro, "\n\n"); i >= 0 {
			intro = intro[i+2:]
		}
		examples = append(examples, auditExample{intro: intro, body: body})
	}
	return examples
}

func auditExampleSpecs(t *testing.T) map[string]string {
	t.Helper()
	byID := map[string]string{}
	for _, path := range []string{"../SPEC.md", "../../contracts/SPEC.md"} {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		section, ok := contracts.Section(string(raw), "Specs")
		if !ok {
			t.Fatalf("missing Specs in %s", path)
		}
		items, err := contracts.ParseItems(section)
		if err != nil {
			t.Fatalf("parse Specs in %s: %v", path, err)
		}
		for _, item := range items {
			byID[item.ID] = item.Body
		}
	}
	return byID
}

func checkAuditRoundTrip(t *testing.T, audit contracts.Audit) {
	t.Helper()
	rendered, err := contracts.RenderAudit(audit)
	if err != nil {
		t.Fatalf("render parsed Audit example: %v", err)
	}
	reparsed, err := contracts.ParseAudit(rendered)
	if err != nil {
		t.Fatalf("reparse rendered Audit example: %v", err)
	}
	sameFindings := slices.EqualFunc(audit.Findings, reparsed.Findings, func(a, b contracts.AuditFinding) bool {
		a.OriginalLine, b.OriginalLine = "", ""
		return a == b
	})
	if audit.Pass != reparsed.Pass || !slices.Equal(audit.CheckedIDs, reparsed.CheckedIDs) || !sameFindings {
		t.Errorf("render and reparse changed the example result: before %+v, after %+v", audit, reparsed)
	}
}
