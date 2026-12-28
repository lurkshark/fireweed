package runner

import (
	"context"

	"github.com/lurkshark/fireweed/packages/runner/internal/challenge"
	"github.com/lurkshark/fireweed/packages/runner/internal/drill"
	"github.com/lurkshark/fireweed/packages/runner/internal/invoke"
	"github.com/lurkshark/fireweed/packages/runner/internal/next"
	"github.com/lurkshark/fireweed/packages/runner/internal/run"
	"github.com/lurkshark/fireweed/packages/runner/model"
)

type AgentRequest = model.AgentRequest
type AgentResult = model.AgentResult
type NextRequest = model.NextRequest
type NextResult = model.NextResult
type StepResult = model.StepResult
type RunRequest = model.RunRequest
type RunResult = model.RunResult
type PhaseOutcome = model.PhaseOutcome
type VerificationRecord = model.VerificationRecord
type OutcomeKind = model.OutcomeKind
type OutcomeAction = model.OutcomeAction
type QueueSummary = model.QueueSummary
type RunStop = model.RunStop
type DrillRequest = model.DrillRequest
type DrillResult = model.DrillResult
type ReviewChallengeRequest = model.ReviewChallengeRequest
type ReviewChallengeResult = model.ReviewChallengeResult
type HostRequest = model.HostRequest
type HostCapabilities = model.HostCapabilities
type HostResult = model.HostResult
type HostEnvelope = model.HostEnvelope
type HostChecks = model.HostChecks

const (
	OutcomeLaunchFailure       = model.OutcomeLaunchFailure
	OutcomeExitFailure         = model.OutcomeExitFailure
	OutcomeTimeout             = model.OutcomeTimeout
	OutcomeCanceled            = model.OutcomeCanceled
	OutcomeUsageLimit          = model.OutcomeUsageLimit
	OutcomeVerificationFailure = model.OutcomeVerificationFailure
	OutcomeAuditFindings       = model.OutcomeAuditFindings
	OutcomeStepFailure         = model.OutcomeStepFailure
	OutcomeSuccess             = model.OutcomeSuccess

	ActionRetry         = model.ActionRetry
	ActionWait          = model.ActionWait
	ActionAdvance       = model.ActionAdvance
	ActionReturnToEvals = model.ActionReturnToEvals
	ActionApplied       = model.ActionApplied
	ActionBlocked       = model.ActionBlocked
	ActionStop          = model.ActionStop

	RunCompleted   = model.RunCompleted
	RunMaxReached  = model.RunMaxReached
	RunExhausted   = model.RunExhausted
	RunHeldFailure = model.RunHeldFailure
	RunTimeStop    = model.RunTimeStop
	RunUsageStop   = model.RunUsageStop
	RunFailed      = model.RunFailed
)

func InvokeAgent(ctx context.Context, request AgentRequest) (AgentResult, error) {
	return invoke.Agent(ctx, request)
}

func Next(ctx context.Context, request NextRequest) (NextResult, error) {
	return next.Run(ctx, request)
}

func Run(ctx context.Context, request RunRequest) (RunResult, error) {
	return run.Execute(ctx, request)
}

func Drill(ctx context.Context, request DrillRequest) (DrillResult, error) {
	return drill.Run(ctx, request)
}

func ReviewChallenge(ctx context.Context, request ReviewChallengeRequest) (ReviewChallengeResult, error) {
	return challenge.Review(ctx, request)
}

// RequestHost prepares or recovers one hosted attempt for the coordinator.
func RequestHost(ctx context.Context, request HostRequest) (HostResult, error) {
	return next.RequestHost(ctx, request)
}

func IsUsageStop(err error) bool {
	return next.IsUsageStop(err)
}

func IsApprovalRequired(err error) bool {
	return next.IsApprovalRequired(err)
}

func IsTimeStop(err error) bool {
	return run.IsTimeStop(err)
}
