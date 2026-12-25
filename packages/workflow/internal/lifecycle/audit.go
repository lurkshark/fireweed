package lifecycle

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/lurkshark/fireweed/packages/contracts"
	"github.com/lurkshark/fireweed/packages/workflow/model"
)

const auditPassRequired = "audit requires Checked IDs and No findings"

type auditResult struct {
	text    string
	next    string
	blocked string
	rounds  int
}

func auditSubmission(state model.State, held claim) (auditResult, error) {
	result := auditResult{next: "impl", rounds: integer(state.Change.Document.Frontmatter["audit_rounds"], 0)}
	body := section(state.Change.Document, "Audit")
	submission, err := contracts.ParseAudit(body)
	if err != nil {
		return result, auditParseError(state.Change.Path, body, err)
	}
	specs, err := items(moduleNamed(state.Snapshot, state.Change.Module).Document, "Specs")
	if err != nil {
		return result, err
	}
	if submission.Pass {
		for _, id := range changedIDs(state.Change, specs) {
			if !slices.Contains(submission.CheckedIDs, id) {
				return result, failure("P09", state.Change.Path, "audit did not check %s", id)
			}
		}
		known := itemIDs(specs)
		for _, id := range submission.CheckedIDs {
			if !slices.Contains(known, id) {
				return result, failure("P09", state.Change.Path, "audit checked unknown spec ID %s", id)
			}
		}
		verdict := "No findings; checked"
		if len(submission.CheckedIDs) > 0 {
			verdict += " " + strings.Join(submission.CheckedIDs, ", ")
		}
		result.text = "\n" + verdict + "\n\n"
		return result, nil
	}

	var allowed []string
	if result.rounds != 0 {
		approved, err := held.approvedDocument()
		if err != nil {
			return result, err
		}
		allowed = priorFindingIDs(approved)
	}
	var findings []string
	var untestable bool
	for _, finding := range submission.Findings {
		if result.rounds != 0 && !slices.Contains(allowed, finding.ID) {
			continue
		}
		if slices.ContainsFunc(specs, func(spec contracts.Item) bool {
			return spec.ID == finding.ID && strings.Contains(spec.Body, finding.Quote)
		}) {
			findings = append(findings, finding.OriginalLine)
			untestable = untestable || finding.Untestable
		}
	}
	if len(findings) == 0 {
		return result, failure("P09", state.Change.Path, auditPassRequired)
	}
	result.text = "\n" + strings.Join(findings, "\n") + "\n\n"
	switch {
	case untestable:
		result.blocked = "audit found an untestable clause"
	case result.rounds >= integer(mapping(state.Snapshot.Config["audit"])["max_rounds"], 2):
		result.blocked = "audit round limit reached"
	default:
		result.next = "evals"
		result.rounds++
	}
	if result.blocked != "" {
		result.next = "audit"
	}
	return result, nil
}

func auditParseError(path, body string, err error) error {
	var missing *contracts.MissingAuditExplanationError
	if errors.As(err, &missing) {
		examples := contracts.Audit{Findings: make([]contracts.AuditFinding, 0, len(missing.Findings))}
		for _, finding := range missing.Findings {
			explanation := "Describe the missing assertion here."
			if finding.Untestable {
				explanation = "Explain what prevents an assertion here."
			}
			examples.Findings = append(examples.Findings, contracts.AuditFinding{
				ID: finding.ID, Quote: finding.Quote, Untestable: finding.Untestable, Explanation: explanation,
			})
		}
		if example, renderErr := contracts.RenderAudit(examples); renderErr == nil {
			err = fmt.Errorf("%w. Add a nonempty explanation after the dash, using this format:\n%s", err, strings.TrimSuffix(example, "\n"))
		}
		return coded("P09", path, err)
	}
	body = strings.TrimSpace(body)
	if body == "" || body == "No findings" || strings.HasPrefix(body, "Checked IDs:") && !strings.Contains(body, "\n") {
		err = fmt.Errorf("%s: %w", auditPassRequired, err)
	}
	return coded("P09", path, err)
}

func recordedAuditFindings(doc contracts.Document) []contracts.AuditFinding {
	var findings []contracts.AuditFinding
	for _, line := range strings.Split(section(doc, "Audit"), "\n") {
		if audit, err := contracts.ParseAudit(line); err == nil {
			findings = append(findings, audit.Findings...)
		}
	}
	return findings
}

func auditEnabled(config map[string]any) bool {
	enabled, ok := mapping(config["audit"])["enabled"].(bool)
	return !ok || enabled
}

func appendSection(doc contracts.Document, name, text string) string {
	body := strings.TrimRight(section(doc, name), "\r\n")
	return contracts.ReplaceSection(doc.Body, name, body+"\n"+strings.TrimSpace(text)+"\n\n")
}
