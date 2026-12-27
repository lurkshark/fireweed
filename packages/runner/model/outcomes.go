package model

import (
	"github.com/lurkshark/fireweed/packages/project"
	"github.com/lurkshark/fireweed/packages/workflow"
)

type OutcomeKind string

const (
	OutcomeLaunchFailure       OutcomeKind = "launch_failure"
	OutcomeExitFailure         OutcomeKind = "exit_failure"
	OutcomeTimeout             OutcomeKind = "timeout"
	OutcomeCanceled            OutcomeKind = "canceled"
	OutcomeUsageLimit          OutcomeKind = "usage_limit"
	OutcomeVerificationFailure OutcomeKind = "verification_failure"
	OutcomeAuditFindings       OutcomeKind = "audit_findings"
	OutcomeStepFailure         OutcomeKind = "step_failure"
	OutcomeSuccess             OutcomeKind = "success"
)

type OutcomeAction string

const (
	ActionRetry         OutcomeAction = "retry"
	ActionWait          OutcomeAction = "wait"
	ActionAdvance       OutcomeAction = "advance"
	ActionReturnToEvals OutcomeAction = "return_to_evals"
	ActionApplied       OutcomeAction = "applied"
	ActionBlocked       OutcomeAction = "blocked"
	ActionStop          OutcomeAction = "stop"
)

// VerificationRecord holds the workflow budget data from one verification.
type VerificationRecord struct {
	Change             string // Repository-relative path of the pending change.
	Run                string
	Phase              string
	Attempt            int
	BudgetObservations []workflow.BudgetObservation
	Diagnostics        []project.Diagnostic
	// ReportPath is the repository-relative cost report, when retained.
	// Workflow replaces this phase report on subsequent measurements.
	ReportPath string
}

// PhaseOutcome holds the metadata for one attempt, including any resulting
// lifecycle transition. Captured output is available separately in Steps.
type PhaseOutcome struct {
	Change       string // Repository-relative path of the pending change.
	Run          string
	Phase        string
	Alias        string
	Attempt      int
	Kind         OutcomeKind
	ClaimOID     string // Empty once the claim is released.
	Action       OutcomeAction
	Transport    project.PromptTransport
	ContextMode  string // Selected automatic context mode, full or compact.
	PromptBytes  int
	ExitCode     *int   // Nil when the process has no numeric exit status.
	LogPath      string // Repository-relative path of an existing invocation log.
	SavedRef     string
	Verification *VerificationRecord // Nil when the attempt has no budget measurements.
}

// QueueSummary reports pending counts at return and the number of changes
// applied during this invocation. Available applies only to Pending.
type QueueSummary struct {
	Pending   workflow.QueueCounts
	Available bool
	Applied   int
}

type RunStop string

const (
	RunCompleted   RunStop = "completed"
	RunMaxReached  RunStop = "max_reached"
	RunExhausted   RunStop = "exhausted"
	RunHeldFailure RunStop = "held_failure"
	RunTimeStop    RunStop = "time_stop"
	RunUsageStop   RunStop = "usage_stop"
	RunFailed      RunStop = "failed"
)
