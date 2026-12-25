package evals_test

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/lurkshark/fireweed/packages/contracts"
)

func Test_CON_020_ParseAuditPass(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
		ids  []string
	}{
		{"no_findings_first", "\nNo findings\nChecked IDs: CUE-014, CUE-002\n\n", []string{"CUE-014", "CUE-002"}},
		{"checked_ids_first", "Checked IDs: CUE-014, CUE-002\nNo findings", []string{"CUE-014", "CUE-002"}},
		{"archived", "No findings; checked CUE-014, CUE-002", []string{"CUE-014", "CUE-002"}},
		{"explicit_empty", "No findings\nChecked IDs:", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			audit, err := contracts.ParseAudit(tc.body)
			if err != nil {
				t.Fatalf("ParseAudit: %v", err)
			}
			if !audit.Pass || !slices.Equal(audit.CheckedIDs, tc.ids) || len(audit.Findings) != 0 {
				t.Errorf("got %+v; want a pass checking %v", audit, tc.ids)
			}
		})
	}
}

func Test_CON_020_RejectInvalidAuditPasses(t *testing.T) {
	const finding = `- CUE-014: "exact clause" — The test misses the clause.`
	for _, tc := range []struct{ name, body string }{
		{"missing_checked_ids", "No findings"},
		{"missing_no_findings", "Checked IDs: CUE-014"},
		{"invalid_token", "No findings\nChecked IDs: CUE-014, CUE_002"},
		{"invalid_archived_token", "No findings; checked cue-014, CUE-002"},
		{"mixed_two_line_pass", "No findings\nChecked IDs: CUE-014\n" + finding},
		{"mixed_archived_pass", finding + "\nNo findings; checked CUE-014"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := contracts.ParseAudit(tc.body); err == nil {
				t.Errorf("ParseAudit accepted %q", tc.body)
			}
		})
	}
}

func Test_CON_021_ParseAuditFindings(t *testing.T) {
	const em = `- CUE-014: "pronunciation entries when present" — The test never supplies pronunciation entries.`
	const en = `- [untestable] CUE-003: "report the "source" field" – The source field is unspecified.`
	const hyphen = `- CUE-002: "retain the input order" - The fixture contains only one entry.`
	first := contracts.AuditFinding{
		ID: "CUE-014", Quote: "pronunciation entries when present",
		Explanation: "The test never supplies pronunciation entries.", OriginalLine: em,
	}
	for _, tc := range []struct {
		name string
		body string
		want []contracts.AuditFinding
	}{
		{"single", em, []contracts.AuditFinding{first}},
		{"ordered", "\n  " + em + " \t\n" + en + "\n" + hyphen + "\n", []contracts.AuditFinding{
			first,
			{ID: "CUE-003", Quote: `report the "source" field`, Explanation: "The source field is unspecified.", Untestable: true, OriginalLine: en},
			{ID: "CUE-002", Quote: "retain the input order", Explanation: "The fixture contains only one entry.", OriginalLine: hyphen},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			audit, err := contracts.ParseAudit(tc.body)
			if err != nil {
				t.Fatalf("ParseAudit: %v", err)
			}
			if audit.Pass || len(audit.CheckedIDs) != 0 || !reflect.DeepEqual(audit.Findings, tc.want) {
				t.Errorf("got %+v; want findings %+v", audit, tc.want)
			}
		})
	}
}

func Test_CON_021_MissingAuditExplanationsPreserveFindingIdentities(t *testing.T) {
	const incomplete = `- CUE-014: "pronunciation entries when present"`
	const complete = `- CUE-003: "report the "source" field" — The tests never check the source field.`
	const flagged = `- [untestable] CUE-014: "pronunciation entries when present"`
	const later = `- CUE-002: "retain the input order" - The fixture contains only one entry.`
	identity := contracts.AuditFindingIdentity{ID: "CUE-014", Quote: "pronunciation entries when present"}
	flaggedIdentity := contracts.AuditFindingIdentity{ID: "CUE-014", Quote: "pronunciation entries when present", Untestable: true}
	for _, tc := range []struct {
		name string
		body string
		want []contracts.AuditFindingIdentity
	}{
		{"missing_separator", incomplete, []contracts.AuditFindingIdentity{identity}},
		{"blank_explanation", incomplete + " — \t", []contracts.AuditFindingIdentity{identity}},
		{"partial_list", complete + "\n" + flagged + "\n" + later, []contracts.AuditFindingIdentity{
			{ID: "CUE-003", Quote: `report the "source" field`},
			flaggedIdentity,
			{ID: "CUE-002", Quote: "retain the input order"},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := contracts.ParseAudit(tc.body)
			var missing *contracts.MissingAuditExplanationError
			if !errors.As(err, &missing) {
				t.Fatalf("ParseAudit error = %T (%v); want MissingAuditExplanationError", err, err)
			}
			if !reflect.DeepEqual(missing.Findings, tc.want) {
				t.Errorf("error findings = %+v; want %+v", missing.Findings, tc.want)
			}
		})
	}
}

func Test_CON_021_MalformedAuditFindingsAreNotMissingExplanations(t *testing.T) {
	for _, tc := range []struct{ name, body string }{
		{"unrelated", "The coverage looks adequate."},
		{"unclosed_quote", `- CUE-014: "pronunciation entries when present`},
		{"empty_quote", `- CUE-014: ""`},
		{"invalid_id", `- CUE_014: "pronunciation entries when present" — The fixture omits them.`},
		{"malformed_item_after_incomplete_finding", "- CUE-014: \"pronunciation entries when present\"\nUnrelated prose."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := contracts.ParseAudit(tc.body)
			if err == nil {
				t.Fatalf("ParseAudit accepted malformed input %q", tc.body)
			}
			var missing *contracts.MissingAuditExplanationError
			if errors.As(err, &missing) {
				t.Errorf("malformed input %q yielded MissingAuditExplanationError", tc.body)
			}
		})
	}
}

func Test_CON_022_RenderAuditPassRoundTrip(t *testing.T) {
	for _, tc := range []struct {
		name string
		ids  []string
	}{
		{"ordinary", []string{"CUE-003", "CUE-002", "CUE-014"}},
		{"re_audit", []string{"CUE-014", "CUE-003"}},
		{"explicit_empty", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body, err := contracts.RenderAudit(contracts.Audit{Pass: true, CheckedIDs: tc.ids})
			if err != nil {
				t.Fatalf("RenderAudit: %v", err)
			}
			lines := strings.Split(strings.Trim(body, "\r\n"), "\n")
			if len(lines) != 2 {
				t.Fatalf("rendered pass = %q; want two lines", body)
			}
			if lines[1] == "No findings" {
				lines[0], lines[1] = lines[1], lines[0]
			}
			if lines[0] != "No findings" || !strings.HasPrefix(lines[1], "Checked IDs:") {
				t.Errorf("rendered pass = %q; want No findings and Checked IDs on separate lines", body)
			}
			parsed, err := contracts.ParseAudit(body)
			if err != nil {
				t.Fatalf("ParseAudit of rendered body %q: %v", body, err)
			}
			if !parsed.Pass || !slices.Equal(parsed.CheckedIDs, tc.ids) || len(parsed.Findings) != 0 {
				t.Errorf("round trip = %+v; want a pass checking %v", parsed, tc.ids)
			}
		})
	}
}

func Test_CON_022_RenderAuditFindingsRoundTrip(t *testing.T) {
	first := contracts.AuditFinding{
		ID: "CUE-014", Quote: "pronunciation entries when present",
		Explanation:  "The fixture omits them.",
		OriginalLine: `- CUE-014: "pronunciation entries when present" - The fixture omits them.`,
	}
	second := contracts.AuditFinding{
		ID: "CUE-003", Quote: `report the "source" field`,
		Explanation: "The source field is unspecified.", Untestable: true,
	}
	const firstLine = `- CUE-014: "pronunciation entries when present" — The fixture omits them.`
	const secondLine = `- [untestable] CUE-003: "report the "source" field" — The source field is unspecified.`
	for _, tc := range []struct {
		name     string
		findings []contracts.AuditFinding
		body     string
	}{
		{"single", []contracts.AuditFinding{first}, firstLine},
		{"ordered_with_untestable", []contracts.AuditFinding{first, second}, firstLine + "\n" + secondLine},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body, err := contracts.RenderAudit(contracts.Audit{Findings: tc.findings})
			if err != nil {
				t.Fatalf("RenderAudit: %v", err)
			}
			if got := strings.TrimSuffix(body, "\n"); got != tc.body {
				t.Errorf("rendered body = %q; want %q", got, tc.body)
			}
			parsed, err := contracts.ParseAudit(body)
			if err != nil {
				t.Fatalf("ParseAudit of rendered body %q: %v", body, err)
			}
			want := slices.Clone(tc.findings)
			for i := range want {
				want[i].OriginalLine = ""
			}
			for i := range parsed.Findings {
				parsed.Findings[i].OriginalLine = ""
			}
			if parsed.Pass || len(parsed.CheckedIDs) != 0 || !reflect.DeepEqual(parsed.Findings, want) {
				t.Errorf("round trip = %+v; want findings %+v", parsed, want)
			}
		})
	}
}

func Test_CON_022_RenderAuditRejectsIncompleteFindings(t *testing.T) {
	complete := contracts.AuditFinding{ID: "CUE-003", Quote: "retain all entries", Explanation: "The fixture uses one entry."}
	for _, tc := range []struct {
		name    string
		finding contracts.AuditFinding
	}{
		{"missing_id", contracts.AuditFinding{Quote: "exact clause", Explanation: "The fixture omits it."}},
		{"missing_quote", contracts.AuditFinding{ID: "CUE-014", Explanation: "The fixture omits it."}},
		{"missing_explanation", contracts.AuditFinding{ID: "CUE-014", Quote: "exact clause"}},
		{"blank_explanation", contracts.AuditFinding{ID: "CUE-014", Quote: "exact clause", Explanation: " \t"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			audit := contracts.Audit{Findings: []contracts.AuditFinding{complete, tc.finding}}
			if _, err := contracts.RenderAudit(audit); err == nil {
				t.Errorf("RenderAudit accepted incomplete finding %+v", tc.finding)
			}
		})
	}
}
