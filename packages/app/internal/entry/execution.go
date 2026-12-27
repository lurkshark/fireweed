package entry

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"syscall"

	"github.com/lurkshark/fireweed/packages/contracts"
	"github.com/lurkshark/fireweed/packages/project"
	"github.com/lurkshark/fireweed/packages/runner"
	"github.com/lurkshark/fireweed/packages/workflow"
)

type pendingCounts struct {
	Eligible int `json:"eligible"`
	Active   int `json:"active"`
	Waiting  int `json:"waiting"`
	Blocked  int `json:"blocked"`
	Total    int `json:"total"`
}

type queueSummary struct {
	State        string         `json:"state"`
	Pending      *pendingCounts `json:"pending"`
	AppliedCount *int           `json:"applied_count,omitempty"`
}

func summarizeQueue(counts workflow.QueueCounts, available bool) queueSummary {
	summary := queueSummary{State: "unavailable"}
	if !available {
		return summary
	}
	pending := pendingCounts(counts)
	summary.Pending = &pending
	switch {
	case counts.Total == 0:
		summary.State = "empty"
	case counts.Eligible == 0:
		summary.State = "no_eligible"
	default:
		summary.State = "eligible"
	}
	return summary
}

func (q queueSummary) writeText(out io.Writer) {
	fmt.Fprintf(out, "Queue state %s. ", strings.ReplaceAll(q.State, "_", " "))
	if p := q.Pending; p != nil {
		fmt.Fprintf(out, "Pending total=%d, eligible=%d, active=%d, waiting=%d, blocked=%d.\n",
			p.Total, p.Eligible, p.Active, p.Waiting, p.Blocked)
	} else {
		fmt.Fprintln(out, "Pending counts unavailable.")
	}
	if q.AppliedCount != nil {
		fmt.Fprintf(out, "Applied %d this invocation.\n", *q.AppliedCount)
	}
}

type outcomeRow struct {
	Change      string                  `json:"change"`
	Run         string                  `json:"run"`
	Phase       string                  `json:"phase"`
	Alias       string                  `json:"alias"`
	Attempt     int                     `json:"attempt"`
	Kind        runner.OutcomeKind      `json:"kind"`
	Action      runner.OutcomeAction    `json:"action"`
	ClaimOID    string                  `json:"claim_oid"`
	Transport   project.PromptTransport `json:"transport"`
	ContextMode string                  `json:"context_mode"`
	PromptBytes int                     `json:"prompt_bytes"`
	ExitCode    *int                    `json:"exit_code"`
	LogPath     string                  `json:"log_path,omitempty"`
	SavedRef    string                  `json:"saved_ref,omitempty"`
	Cause       string                  `json:"cause"`
	Remedy      string                  `json:"remedy,omitempty"`
}

type executionSummary struct {
	Outcomes      []outcomeRow                `json:"outcomes"`
	Queue         queueSummary                `json:"queue_summary"`
	Stop          runner.RunStop              `json:"stop,omitempty"`
	Verifications []runner.VerificationRecord `json:"verifications,omitempty"`
}

func summarizeExecution(outcomes []runner.PhaseOutcome, queue runner.QueueSummary, stop runner.RunStop, err error) executionSummary {
	result := executionSummary{
		Outcomes: make([]outcomeRow, 0, len(outcomes)),
		Queue:    summarizeQueue(queue.Pending, queue.Available),
		Stop:     stop,
	}
	result.Queue.AppliedCount = &queue.Applied
	for i, outcome := range outcomes {
		row := outcomeRow{
			Change: outcome.Change, Run: outcome.Run, Phase: outcome.Phase, Alias: outcome.Alias, Attempt: outcome.Attempt,
			Kind: outcome.Kind, Action: outcome.Action, ClaimOID: outcome.ClaimOID, Transport: outcome.Transport,
			ContextMode: outcome.ContextMode, PromptBytes: outcome.PromptBytes,
			ExitCode: outcome.ExitCode, LogPath: outcome.LogPath, SavedRef: outcome.SavedRef,
		}
		row.describe()
		if i == len(outcomes)-1 && row.Kind == runner.OutcomeLaunchFailure {
			row.describeLaunch(err)
		}
		result.Outcomes = append(result.Outcomes, row)
	}
	return result
}

func (o *outcomeRow) describe() {
	switch o.Kind {
	case runner.OutcomeLaunchFailure:
		o.Cause = "Agent launch failed"
		o.Remedy = "Check the command and prompt delivery in fireweed.yaml."
	case runner.OutcomeExitFailure:
		o.Cause = "Agent exited unsuccessfully"
		if o.ExitCode != nil {
			o.Cause = fmt.Sprintf("Agent exited with status %d", *o.ExitCode)
		}
		o.Remedy = "Check the agent configuration before resuming."
		if o.LogPath != "" {
			o.Remedy = "Inspect the agent log and check the agent configuration before resuming."
		}
	case runner.OutcomeTimeout:
		o.Cause = "Attempt exceeded the time limit"
		o.Remedy = "Review the attempt before resuming."
	case runner.OutcomeCanceled:
		o.Cause = "Attempt was canceled"
		o.Remedy = "Review the attempt before resuming."
	case runner.OutcomeUsageLimit:
		o.Cause = "Agent reported a usage limit"
		if o.Action == runner.ActionStop {
			o.Remedy = "Resume when the agent is available again."
		}
	case runner.OutcomeVerificationFailure:
		o.Cause = "Verification failed"
		if o.Phase == "audit" {
			o.Remedy = "Review the audit feedback and correct the submission."
		} else {
			o.Remedy = "Check the eval reports for missing coverage or failed checks."
		}
	case runner.OutcomeAuditFindings:
		o.Cause = "Audit reported findings"
		o.Remedy = "Address the findings in the evals."
	case runner.OutcomeStepFailure:
		o.Cause = "Lifecycle step failed"
		o.Remedy = "Use fireweed context to review the held step."
	case runner.OutcomeSuccess:
		o.Cause = "Phase passed"
	}
	if o.Action == runner.ActionBlocked {
		o.Remedy = strings.TrimSpace(o.Remedy + " Use fireweed status to review recovery options.")
	}
}

func (o *outcomeRow) describeLaunch(err error) {
	var errno syscall.Errno
	switch {
	case errors.Is(err, syscall.E2BIG):
		o.Cause = "Agent launch failed (" + syscall.E2BIG.Error() + ")"
		switch o.Transport {
		case project.PromptInline, project.PromptBoth:
			o.Remedy = fmt.Sprintf("Replace {prompt} with {prompt_file} in agent.commands[%q] and configure that command to read the prompt from the file. Update agent.wrap too if it passes {prompt}.", o.Alias)
		default:
			o.Remedy = fmt.Sprintf("Reduce other arguments for agent.commands[%q] or reduce the size of the environment.", o.Alias)
		}
	case errors.Is(err, exec.ErrNotFound):
		o.Cause = "Agent executable was not found"
	case errors.As(err, &errno):
		o.Cause += " (" + errno.Error() + ")"
	}
}

func (s executionSummary) failure(err error, action string) response {
	// Process errors can include the expanded executable or values from its
	// template. Describe unsuccessful agent calls with invocation metadata.
	if len(s.Outcomes) > 0 {
		last := s.Outcomes[len(s.Outcomes)-1]
		if last.Action == runner.ActionStop && last.agentError(err) {
			detail := last.Cause
			if last.Alias != "" {
				detail = fmt.Sprintf("%s for alias %q in %s with %s transport and %d prompt bytes",
					detail, last.Alias, last.Phase, last.Transport, last.PromptBytes)
			}
			_, subject, _ := contracts.ErrorCode(err)
			err = coded(cause(err, "P01"), subject, errors.New(detail+". "+strings.TrimSuffix(last.Remedy, ".")))
		}
	}
	result := configuredOperationFailure(err, action)
	result.execution = &s
	return result
}

func (o outcomeRow) agentError(err error) bool {
	switch o.Kind {
	case runner.OutcomeLaunchFailure, runner.OutcomeExitFailure:
		return true
	case runner.OutcomeTimeout:
		return errors.Is(err, context.DeadlineExceeded)
	case runner.OutcomeCanceled:
		return errors.Is(err, context.Canceled)
	case runner.OutcomeUsageLimit:
		var exit *exec.ExitError
		return errors.As(err, &exit)
	default:
		return false
	}
}

func (s executionSummary) writeText(out io.Writer) {
	for _, o := range s.Outcomes {
		o.writeText(out)
	}
	if s.Stop != "" {
		fmt.Fprintf(out, "Run stop %s.\n", strings.ReplaceAll(string(s.Stop), "_", " "))
	}
	s.Queue.writeText(out)
}

func (o outcomeRow) writeText(out io.Writer) {
	claim := "released"
	if o.ClaimOID != "" {
		claim = "held " + o.ClaimOID
	}
	fmt.Fprintf(out, "Outcome %q run=%q phase=%s alias=%q attempt=%d kind=%s action=%s claim=%s",
		o.Change, o.Run, o.Phase, o.Alias, o.Attempt, o.Kind, o.Action, claim)
	if o.Transport != "" {
		fmt.Fprintf(out, " transport=%s", o.Transport)
	}
	fmt.Fprintf(out, " context_mode=%s prompt_bytes=%d", o.ContextMode, o.PromptBytes)
	if o.ExitCode != nil {
		fmt.Fprintf(out, " exit_code=%d", *o.ExitCode)
	}
	if o.LogPath != "" {
		fmt.Fprintf(out, " log=%q", o.LogPath)
	}
	if o.SavedRef != "" {
		fmt.Fprintf(out, " saved_ref=%q", o.SavedRef)
	}
	fmt.Fprintf(out, ". %s.", o.Cause)
	if o.Remedy != "" {
		fmt.Fprint(out, " "+o.Remedy)
	}
	fmt.Fprintln(out)
}
