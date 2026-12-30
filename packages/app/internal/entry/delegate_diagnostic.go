package entry

import (
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strings"

	"github.com/lurkshark/fireweed/packages/contracts"
	"github.com/lurkshark/fireweed/packages/project"
	"github.com/lurkshark/fireweed/packages/runner"
	"github.com/lurkshark/fireweed/packages/workflow"
)

func delegateDiagnosticMessage(parts ...string) string {
	var message strings.Builder
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if message.Len() > 0 {
			message.WriteByte(' ')
		}
		message.WriteString(strings.TrimSuffix(part, "."))
		message.WriteByte('.')
	}
	return message.String()
}

func delegateErrorDiagnostic(err error) project.Diagnostic {
	d := project.Diagnostic{Code: cause(err, "P01")}
	if err == nil {
		return d
	}
	_, d.Path, _ = contracts.ErrorCode(err)
	var process *exec.Error
	var exit *exec.ExitError
	switch {
	case errors.As(err, &process):
		d.Message = "Could not launch the configured command"
	case errors.As(err, &exit):
		d.Message = fmt.Sprintf("A command failed with exit status %d", exit.ExitCode())
		// Git errors can wrap an exit status and append execution output.
		if strings.HasPrefix(err.Error(), "git ") {
			command, _, _ := strings.Cut(strings.TrimPrefix(err.Error(), "git "), " ")
			d.Message = fmt.Sprintf("git %s failed with exit status %d", command, exit.ExitCode())
		}
	default:
		d.Message = err.Error()
	}
	return safeDelegateDiagnostic(d)
}

func delegateSettlementDiagnostic(err error, record workflow.InvocationRecord, outcome *runner.PhaseOutcome) project.Diagnostic {
	if record.Outcome != nil && record.Outcome.Failure != nil {
		d := *record.Outcome.Failure
		if d.Code == "" {
			d.Code = "P01"
		}
		if err == nil || cause(err, "P01") == d.Code {
			return safeDelegateDiagnostic(d)
		}
	}
	d := delegateErrorDiagnostic(err)
	if d.Path == "" {
		d.Path = record.Change
	}
	if outcome != nil && outcome.Kind == runner.OutcomeLaunchFailure && d.Code == "P01" &&
		(record.Host == nil || record.Host.Session == "") {
		row := outcomeRow{Kind: outcome.Kind, Alias: outcome.Alias, Transport: outcome.Transport}
		row.describe()
		row.describeLaunch(err)
		d.Message = delegateDiagnosticMessage(row.Cause, row.Remedy)
	}
	return d
}

var (
	delegateBoundaryExit    = regexp.MustCompile(`^(?:global boundary hook|[a-zA-Z0-9_-]+ boundary hook override): exit status [0-9-]+`)
	delegateBoundaryMissing = regexp.MustCompile(`^[a-zA-Z0-9_-]+: missing boundaries hook$`)
	delegateAuditID         = regexp.MustCompile(`^(?:audit did not check|audit checked unknown spec ID) [A-Z0-9]+-[0-9]+(?:$|\b)`)
)

// Audit parser errors can contain a rejected verdict line or example. Boundary
// diagnostics can contain complete lines of hook output. Display the problem
// category and retain only metadata with a known format.
func safeDelegateDiagnostic(d project.Diagnostic) project.Diagnostic {
	switch d.Code {
	case "P09":
		d.Message = delegateAuditCause(d.Message)
	case "X01":
		d.Message = "Boundary checks reported a violation. Review the checks configured in hooks.boundaries"
	case "X02":
		switch {
		case delegateBoundaryMissing.MatchString(d.Message) || d.Message == "missing required boundaries hook":
			d.Message += ". Configure hooks.boundaries"
		case delegateBoundaryExit.MatchString(d.Message):
			d.Message = delegateBoundaryExit.FindString(d.Message) + ". Check hooks.boundaries"
		default:
			d.Message = "The boundary hook failed to complete. Check hooks.boundaries"
		}
	case "C11":
		switch {
		case strings.HasPrefix(d.Message, "missing eval hook for "):
			d.Message = "No eval hook is configured. Set hooks.eval"
		case strings.HasPrefix(d.Message, "read JUnit report:"):
			d.Message = "Could not read the JUnit report. Check that hooks.eval writes the report"
		case strings.HasPrefix(d.Message, "parse JUnit:") || strings.HasPrefix(d.Message, "invalid JUnit root "):
			d.Message = "Invalid JUnit report. Check the report produced by hooks.eval"
		case strings.HasPrefix(d.Message, "run hook:"):
			d.Message = "The eval hook failed to run. Check hooks.eval"
		}
	case "C03":
		switch {
		case strings.Contains(d.Message, "malformed item heading:"):
			d.Message = "A spec item heading is malformed. Check the document's item headings"
			if strings.HasPrefix(d.Path, "###") {
				d.Path = ""
			}
		case strings.Contains(d.Message, "invalid YAML frontmatter:"):
			d.Message = "The document has invalid YAML frontmatter. Check its syntax"
		}
	case "P03":
		if strings.HasPrefix(d.Message, "read active change:") {
			d.Message = "Could not read the active change document. Check its syntax and approved metadata"
		}
	case "P06":
		// A worker-declared block can carry an arbitrary explanation.
		switch d.Message {
		case "change blocked: audit found an untestable clause", "change blocked: audit round limit reached", "eval challenge is pending review", "saved implementation is pending replay":
		default:
			d.Message = "The change is blocked. Use fireweed status to review recovery options"
		}
	}
	return d
}

func delegateAuditCause(message string) string {
	if detail := delegateAuditID.FindString(message); detail != "" {
		if strings.HasPrefix(detail, "audit did not check") {
			return detail + ". Include this spec ID in Checked IDs"
		}
		return detail + ". Use IDs from the projected spec"
	}
	switch {
	case strings.HasPrefix(message, "audit finding is missing an explanation"):
		return "An audit finding is missing an explanation. Add a nonempty explanation after the dash and preserve the finding"
	case strings.HasPrefix(message, "audit requires Checked IDs and No findings"):
		return "The audit requires Checked IDs and No findings for a pass. For findings, cite an in-scope spec ID and its exact clause"
	case strings.HasPrefix(message, "auditor reply must contain exactly one Audit section"):
		return "The auditor reply must contain exactly one Audit section"
	case strings.HasPrefix(message, "invalid checked audit ID:"), strings.HasPrefix(message, "empty checked audit ID"):
		return "The audit verdict has a missing or invalid ID in Checked IDs. Use IDs from the projected spec"
	case strings.HasPrefix(message, "invalid audit workspace submission:"):
		return "The command audit returned an invalid workspace submission. Edit only the Audit section"
	default:
		return "The audit verdict is malformed or invalid. Correct the Audit Markdown and resubmit through a fresh audit if the attempt has settled"
	}
}
