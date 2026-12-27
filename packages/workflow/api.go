package workflow

import (
	"context"

	"github.com/lurkshark/fireweed/packages/project"
	"github.com/lurkshark/fireweed/packages/workflow/internal/lifecycle"
	"github.com/lurkshark/fireweed/packages/workflow/model"
)

type State = model.State
type ApprovedSnapshot = model.ApprovedSnapshot
type Request = model.Request
type Result = model.Result
type ModuleCost = model.ModuleCost
type BudgetObservation = model.BudgetObservation
type CostSnapshot = model.CostSnapshot
type QueueCounts = model.QueueCounts
type StatusReport = model.StatusReport
type ConditionalCaseStatus = model.ConditionalCaseStatus
type PRBodyReport = model.PRBodyReport
type StatusEntry = model.StatusEntry
type SavedAttempt = model.SavedAttempt
type Challenge = model.Challenge
type Quarantine = model.Quarantine
type BoundaryOptOut = model.BoundaryOptOut
type BlockRequest = model.BlockRequest
type BlockResult = model.BlockResult
type RecoverRequest = model.RecoverRequest
type ReviewRequest = model.ReviewRequest
type GCRequest = model.GCRequest
type GCResult = model.GCResult
type ReserveInvocationRequest = model.ReserveInvocationRequest
type InvocationRecord = model.InvocationRecord
type InvocationStatus = model.InvocationStatus
type InvocationHostReport = model.InvocationHostReport
type FinishInvocationRequest = model.FinishInvocationRequest
type FinishInvocationResult = model.FinishInvocationResult
type InvocationDisposition = model.InvocationDisposition
type InvocationRecoveryAction = model.InvocationRecoveryAction

const (
	InvocationPending            = model.InvocationPending
	InvocationCancelled          = model.InvocationCancelled
	InvocationExpired            = model.InvocationExpired
	InvocationConsumed           = model.InvocationConsumed
	InvocationCompleting         = model.InvocationCompleting
	InvocationInterrupted        = model.InvocationInterrupted
	InvocationAdvanced           = model.InvocationAdvanced
	InvocationBlocked            = model.InvocationBlocked
	InvocationVerificationFailed = model.InvocationVerificationFailed
	InvocationHostFailed         = model.InvocationHostFailed
	InvocationInspect            = model.InvocationInspect
	InvocationCancel             = model.InvocationCancel
	InvocationReserve            = model.InvocationReserve
)

func Start(root, change string) (State, error) { return lifecycle.Start(root, change) }
func StartFromAttempt(root, change string, attempt int) (State, error) {
	return lifecycle.StartFromAttempt(root, change, attempt)
}
func Eligible(root string) ([]project.Change, error) { return lifecycle.Eligible(root) }
func Current(root, change string) (State, error)     { return lifecycle.Current(root, change) }
func Approved(root string) (ApprovedSnapshot, bool, error) {
	return lifecycle.Approved(root)
}
func Commits(root, change string) ([]string, error) { return lifecycle.Commits(root, change) }
func Abandon(root, change string) (string, error)   { return lifecycle.Abandon(root, change) }
func Release(root, change string) error             { return lifecycle.Release(root, change) }

// ReserveInvocation allocates or recovers an attempt for the exact held claim.
func ReserveInvocation(request ReserveInvocationRequest) (InvocationRecord, error) {
	return lifecycle.ReserveInvocation(request)
}

// Invocation reads a known ID or the current outstanding invocation when id is empty.
// The boolean reports whether the requested record exists.
func Invocation(root, id string) (InvocationRecord, bool, error) {
	return lifecycle.Invocation(root, id)
}

// FinishInvocation settles the delivery for a reservation.
func FinishInvocation(ctx context.Context, request FinishInvocationRequest) (FinishInvocationResult, error) {
	return lifecycle.FinishInvocation(ctx, request)
}

// CancelInvocation invalidates a pending invocation or resolves an interrupted completion.
func CancelInvocation(root, id string) error {
	return lifecycle.CancelInvocation(root, id)
}

func Verify(ctx context.Context, request Request) (Result, error) {
	return lifecycle.Verify(ctx, request)
}
func Done(ctx context.Context, request Request) (Result, error) {
	return lifecycle.Done(ctx, request)
}

// AuditScope returns the required pass IDs and the IDs open for findings in a held audit.
func AuditScope(root, change string) (requiredIDs, findingIDs []string, err error) {
	return lifecycle.AuditScope(root, change)
}

// ApplyAuditEdit imports an Audit section edit into the original change body.
func ApplyAuditEdit(original, submitted string) (string, error) {
	return lifecycle.ApplyAuditEdit(original, submitted)
}

// IsVerificationFailure reports whether err wraps a failure from Done's full verification.
func IsVerificationFailure(err error) bool { return lifecycle.IsVerificationFailure(err) }

func Block(request BlockRequest) (BlockResult, error) {
	return lifecycle.Block(request)
}
func Recover(ctx context.Context, request RecoverRequest) (State, error) {
	return lifecycle.Recover(ctx, request)
}

// SavedChallenge reads the evidence for a pending challenge on the selected change.
func SavedChallenge(root, change string) (Challenge, error) {
	return lifecycle.SavedChallenge(root, change)
}

// Review records the configured reviewer's decision on the selected saved challenge.
func Review(ctx context.Context, request ReviewRequest) (State, error) {
	return lifecycle.Review(ctx, request)
}

// PendingReplay identifies saved implementation work awaiting replay, if any.
func PendingReplay(root, change string) (*Challenge, error) {
	return lifecycle.PendingReplay(root, change)
}

// ResumeReplay restores the saved implementation for a pending replay.
func ResumeReplay(ctx context.Context, root, change string) (State, error) {
	return lifecycle.ResumeReplay(ctx, root, change)
}

func Context(root, change string, full bool) (string, error) {
	return lifecycle.Context(root, change, full)
}
func Costs(root string) ([]CostSnapshot, error) { return lifecycle.Costs(root) }
func Status(root string) (StatusReport, error)  { return lifecycle.Status(root) }

// QueueSummary reports the pending queue counts before approval admission.
func QueueSummary(root string) (QueueCounts, error) { return lifecycle.QueueSummary(root) }

func PRBody(root, revisionRange string) (PRBodyReport, error) {
	return lifecycle.PRBody(root, revisionRange)
}
func IsEndpointConfigError(err error) bool { return lifecycle.IsEndpointConfigError(err) }
func GC(ctx context.Context, request GCRequest) (GCResult, error) {
	return lifecycle.GC(ctx, request)
}
