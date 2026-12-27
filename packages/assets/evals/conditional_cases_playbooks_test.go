package evals_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/lurkshark/fireweed/packages/assets"
	"github.com/lurkshark/fireweed/packages/contracts"
	"gopkg.in/yaml.v3"
)

func Test_AST_093_ConditionalCasePlaybooks(t *testing.T) {
	for _, name := range []string{"author-change", "evals"} {
		t.Run(name, func(t *testing.T) {
			playbook, err := assets.Playbook(name)
			if err != nil {
				t.Fatal(err)
			}
			checkConditionalCaseExample(t, playbook)
			blocks := playbookProse(t, name)
			requirePlaybookPassage(t, blocks, "retain separate coverage and fail-first evidence for reachable behavior",
				`\b(?:separate|independent|another|other|ordinary|unconditional)\b[^.!?]*\b(?:coverage|evals?|tests?|cases?)\b`,
				`\breachable\s+behaviou?r\b`, `\bcoverage\b`, `\bfail[- ]first\b`)
			requirePlaybookPassage(t, blocks, "require the declared case to execute and pass when the prerequisite lands",
				`\b(?:declared|conditional|deferred)\s+(?:JUnit\s+)?(?:test\s*)?case\b`,
				`\b(?:when|once|after|during|before)\b[^.!?]*\b(?:prerequisite|reading-glossary)\b[^.!?]*\b(?:impl\w*|land\w*|appl\w*|verif\w*|activat\w*)\b`,
				`\b(?:must|require\w*|mandatory)\b[^.!?]*\b(?:run|execute)\b[^.!?]*\bpass\b`)
			requirePlaybookPassage(t, blocks, "reject continued skipping by a command availability guard once the case is due",
				`\bcommand\b[^.!?]*\bavailab\w*\b|\bavailab\w*\b[^.!?]*\bcommand\b`,
				`\b(?:guard|check|probe)\b`,
				`\b(?:cannot|must not|can't|do not|fails? verification|reject\w*)\b[^.!?]*\bskip\w*\b|\bskip\w*\b[^.!?]*\b(?:fails? verification|reject\w*|is an error)\b`,
				`\b(?:activat\w*|due|prerequisite|reading-glossary)\b`)
		})
	}
}

func checkConditionalCaseExample(t *testing.T, playbook string) {
	t.Helper()
	requirePattern(t, playbook, `\bscene-book\b`, "scene-book change in the conditional case example")

	// Extract the YAML key and its indented children from the displayed example.
	declaration := regexp.MustCompile(`(?m)^conditional_cases:[^\r\n]*(?:\r?\n[ \t]+[^\r\n]*)*`).FindString(playbook)
	if declaration == "" {
		t.Error("playbook must show a conditional_cases YAML declaration")
		return
	}
	var example struct {
		Cases []map[string]any `yaml:"conditional_cases"`
	}
	if err := yaml.Unmarshal([]byte(declaration), &example); err != nil || len(example.Cases) != 1 {
		t.Errorf("conditional_cases example must be a YAML list with one case, got %+v (%v)", example.Cases, err)
		return
	}
	fields := example.Cases[0]
	keys := []string{"id", "classname", "name", "requires", "reason"}
	if len(fields) != len(keys) {
		t.Errorf("conditional case must use exactly the keys %v, got %v", keys, fields)
	}
	for _, key := range keys {
		value, ok := fields[key].(string)
		if !ok || (key != "classname" && strings.TrimSpace(value) == "") {
			t.Errorf("conditional case needs a string value for %q, nonempty except for classname, got %#v", key, fields[key])
		}
	}
	if fields["id"] != "CUE-014" || fields["requires"] != "reading-glossary" {
		t.Errorf("scene-book example must link CUE-014 to the reading-glossary prerequisite, got id=%v requires=%v", fields["id"], fields["requires"])
	}
	name, _ := fields["name"].(string)
	classname, _ := fields["classname"].(string)
	if !contracts.MatchesID("CUE-014", name, classname) {
		t.Errorf("JUnit case (%q, %q) must map to CUE-014", classname, name)
	}
}
