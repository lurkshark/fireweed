package content

import (
	"fmt"
	"strings"

	"github.com/lurkshark/fireweed/packages/contracts"
)

const auditInstructions = `# Audit evals
Read the change, spec and evals only. Report only exact spec clauses without
assertions. Keep findings about helpers, fixtures, observers, unnamed edge
cases and conventions out of the audit. Edit only the change's Audit section
and do not commit.

Each finding must be a single bullet with a spec ID followed by a colon, the
exact clause in double quotes, an em dash with a space on each side, and a
nonempty explanation of the missing assertion. If a clause is untestable, put
[untestable] before the ID and explain what prevents an assertion.

On an ordinary re-audit, recheck only the IDs with findings in the previous
audit. If the re-audit passes, copy the full required list for the change into
Checked IDs, including IDs that already passed.

For eval_fix, check that corrected tests still assert the listed specs.

After a challenge correction, perform an independent re-audit of only the
disputed spec ID before Fireweed can replay the saved implementation. Check
that the corrected eval asserts the spec clause. On a pass, submit the full
required Checked IDs list, including the IDs whose prior passes still apply.

Use the applicable example below to write the Audit section. Leave out the
surrounding code fence. For a pass, use the actual checked IDs in your submission.
For findings, use the IDs, clauses and explanations from your review.
`

var missingAssertionExample = contracts.AuditFinding{
	ID:          "AST-009",
	Quote:       "The audit playbook MUST restrict findings to exact spec clauses without assertions.",
	Explanation: "The eval checks that findings quote clauses exactly but has no assertion that findings are limited to clauses without test assertions.",
}

func auditPlaybook() (string, error) {
	pass := contracts.Audit{Pass: true, CheckedIDs: []string{"AST-009", "AST-010"}}
	examples := []struct {
		intro string
		audit contracts.Audit
	}{
		{"Passing audit for two required IDs.", pass},
		{"One clause with a missing assertion.", contracts.Audit{Findings: []contracts.AuditFinding{missingAssertionExample}}},
		{"Two clauses with missing assertions.", contracts.Audit{Findings: []contracts.AuditFinding{
			missingAssertionExample,
			{
				ID:          "AST-010",
				Quote:       "The audit playbook MUST restrict re-audits to IDs with prior findings.",
				Explanation: "No eval asserts that a re-audit is limited to IDs with prior findings.",
			},
		}}},
		{"An untestable clause in a change whose proposed interface provides no way to read the author playbook.", contracts.Audit{Findings: []contracts.AuditFinding{
			{
				ID:          "AST-011",
				Quote:       "The author playbook MUST require a user-visible or design basis for Motivation.",
				Explanation: "The proposed interface has no operation that exposes the author playbook, so the eval cannot observe its guidance about Motivation.",
				Untestable:  true,
			},
		}}},
		{"Passing re-audit after the single finding for AST-009 is resolved. AST-010 already passed and belongs in the required list.", pass},
	}

	var playbook strings.Builder
	playbook.WriteString(auditInstructions)
	for _, example := range examples {
		body, err := contracts.RenderAudit(example.audit)
		if err != nil {
			return "", fmt.Errorf("render audit playbook example %q: %w", example.intro, err)
		}
		fmt.Fprintf(&playbook, "\n%s\n\n~~~markdown\n## Audit\n\n%s~~~\n", example.intro, body)
	}
	return playbook.String(), nil
}

func explainAuditSubmission() (string, error) {
	body, err := contracts.RenderAudit(contracts.Audit{Findings: []contracts.AuditFinding{missingAssertionExample}})
	if err != nil {
		return "", fmt.Errorf("render P09 repair example: %w", err)
	}
	return `A passing audit submission is incomplete if No findings or any required ID
is missing from the result. Include No findings and a complete Checked IDs list
for a passing audit. A finding with a missing explanation is also invalid.
If a finding is missing an explanation, add a spaced dash after the closing
double quote and write a nonempty explanation. Keep the original ID and quote.

A repaired finding looks like this.

~~~markdown
` + body + "~~~\n", nil
}
