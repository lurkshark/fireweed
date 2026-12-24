package primitives

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/lurkshark/fireweed/packages/contracts/model"
)

const (
	auditNoFindings   = "No findings"
	auditCheckedIDs   = "Checked IDs:"
	archivedAuditPass = "No findings; checked"
	auditUntestable   = "[untestable] "
)

var auditID = regexp.MustCompile(`^` + assignedIDPattern + `$`)

// Match the closing quote together with its separator so embedded quotes can
// be part of the exact clause. A final separator may have a blank explanation.
var auditQuoteAndExplanation = regexp.MustCompile(`^(.*)"[ \t]+[—–-](?:[ \t]+(.*)|$)$`)

func ParseAudit(body string) (model.Audit, error) {
	var lines []string
	for _, line := range strings.Split(body, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	switch len(lines) {
	case 0:
		return model.Audit{}, errors.New("empty audit submission")
	case 1:
		if ids, ok := strings.CutPrefix(lines[0], archivedAuditPass); ok &&
			(ids == "" || ids[0] == ' ' || ids[0] == '\t') {
			return parseAuditPass(ids)
		}
	case 2:
		if lines[1] == auditNoFindings {
			lines[0], lines[1] = lines[1], lines[0]
		}
		if ids, ok := strings.CutPrefix(lines[1], auditCheckedIDs); lines[0] == auditNoFindings && ok {
			return parseAuditPass(ids)
		}
	}

	findings := make([]model.AuditFinding, 0, len(lines))
	missing := false
	for _, line := range lines {
		finding, ok := parseAuditFinding(line)
		if !ok {
			return model.Audit{}, fmt.Errorf("malformed audit submission: %s", line)
		}
		findings = append(findings, finding)
		missing = missing || finding.Explanation == ""
	}
	if missing {
		identities := make([]model.AuditFindingIdentity, 0, len(findings))
		for _, finding := range findings {
			identities = append(identities, model.AuditFindingIdentity{
				ID: finding.ID, Quote: finding.Quote, Untestable: finding.Untestable,
			})
		}
		return model.Audit{}, &model.MissingAuditExplanationError{Findings: identities}
	}
	return model.Audit{Findings: findings}, nil
}

func parseAuditPass(text string) (model.Audit, error) {
	audit := model.Audit{Pass: true}
	if strings.TrimSpace(text) == "" {
		return audit, nil
	}
	for _, group := range strings.Split(text, ",") {
		ids := strings.Fields(group)
		if len(ids) == 0 {
			return model.Audit{}, errors.New("empty checked audit ID")
		}
		for _, id := range ids {
			if !auditID.MatchString(id) {
				return model.Audit{}, fmt.Errorf("invalid checked audit ID: %q", id)
			}
		}
		audit.CheckedIDs = append(audit.CheckedIDs, ids...)
	}
	return audit, nil
}

func parseAuditFinding(line string) (model.AuditFinding, bool) {
	item, ok := strings.CutPrefix(line, "- ")
	if !ok || strings.ContainsAny(line, "\r\n") {
		return model.AuditFinding{}, false
	}
	item, untestable := strings.CutPrefix(item, auditUntestable)
	id, rest, ok := strings.Cut(item, `: "`)
	if !ok || !auditID.MatchString(id) {
		return model.AuditFinding{}, false
	}
	var quote, explanation string
	if fields := auditQuoteAndExplanation.FindStringSubmatch(rest); fields != nil {
		quote, explanation = fields[1], strings.TrimSpace(fields[2])
	} else if quote, ok = strings.CutSuffix(rest, `"`); !ok {
		return model.AuditFinding{}, false
	}
	if strings.TrimSpace(quote) == "" {
		return model.AuditFinding{}, false
	}
	return model.AuditFinding{
		ID: id, Quote: quote, Explanation: explanation, Untestable: untestable, OriginalLine: line,
	}, true
}

func RenderAudit(audit model.Audit) (string, error) {
	if audit.Pass {
		if len(audit.Findings) != 0 {
			return "", errors.New("audit pass cannot contain findings")
		}
		checked := auditCheckedIDs
		for _, id := range audit.CheckedIDs {
			if !auditID.MatchString(id) {
				return "", fmt.Errorf("invalid checked audit ID: %q", id)
			}
		}
		if len(audit.CheckedIDs) > 0 {
			checked += " " + strings.Join(audit.CheckedIDs, ", ")
		}
		return auditNoFindings + "\n" + checked + "\n", nil
	}
	if len(audit.CheckedIDs) != 0 || len(audit.Findings) == 0 {
		return "", errors.New("audit requires a pass or findings")
	}

	var body strings.Builder
	for i, finding := range audit.Findings {
		prefix := "- "
		if finding.Untestable {
			prefix += auditUntestable
		}
		line := fmt.Sprintf(`%s%s: "%s" — %s`, prefix, finding.ID, finding.Quote, finding.Explanation)
		// Use the parser to validate that the fields fit the single-line grammar.
		parsed, ok := parseAuditFinding(strings.TrimSpace(line))
		if !ok || parsed.Explanation == "" ||
			parsed.ID != finding.ID || parsed.Quote != finding.Quote || parsed.Explanation != finding.Explanation {
			return "", fmt.Errorf("invalid or incomplete audit finding %d", i+1)
		}
		body.WriteString(line)
		body.WriteByte('\n')
	}
	return body.String(), nil
}
