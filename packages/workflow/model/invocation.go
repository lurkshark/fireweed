package model

import (
	"time"

	"github.com/lurkshark/fireweed/packages/project"
)

// ReserveInvocationRequest identifies the held claim and its controller-approved dispatch.
type ReserveInvocationRequest struct {
	Root         string
	Change       string
	ClaimOID     string // Exact claim from the held workflow state.
	Role         string
	AgentAlias   string
	PromptID     string        // Opaque identity of the controller-prepared prompt.
	AttemptLimit int           // Approved number of attempts for the phase allowance.
	Timeout      time.Duration // Approved lifetime of a new invocation.
}

type InvocationStatus string

const (
	InvocationPending     InvocationStatus = "pending"
	InvocationCancelled   InvocationStatus = "cancelled"
	InvocationExpired     InvocationStatus = "expired"
	InvocationConsumed    InvocationStatus = "consumed"
	InvocationCompleting  InvocationStatus = "completing"
	InvocationInterrupted InvocationStatus = "interrupted"
)

type InvocationRecord struct {
	ID                string
	Worktree          string
	ClaimOID          string
	Run               string
	Change            string // Canonical repository-relative change path.
	Phase             string
	PhaseBase         string
	InputID           string // Identity of the approved inputs for the phase.
	Role              string
	AgentAlias        string
	PromptID          string
	Attempt           int
	AttemptsRemaining int // Unspent attempts after this reservation.
	Deadline          time.Time
	Remaining         time.Duration // Time left to use a pending invocation.
	Status            InvocationStatus
	Host              *InvocationHostReport   // Session facts reported by the host, when recorded.
	Outcome           *FinishInvocationResult // Recorded workflow outcome, when settled.
	RecoveryAction    InvocationRecoveryAction
}

// InvocationHostReport contains the host's account of the delivery.
type InvocationHostReport struct {
	Succeeded   bool
	Session     string
	Model       string
	Termination string
}

// FinishInvocationRequest identifies the reservation and submits the host's outcome.
type FinishInvocationRequest struct {
	Root       string
	ID         string
	ClaimOID   string
	Role       string
	AgentAlias string
	PromptID   string
	Bin        string // Controller executable to supply to verification hooks.
	Host       InvocationHostReport
	AuditBody  string // Proposed Markdown change body for an audit. Only its Audit section may change.
}

type InvocationDisposition string

const (
	InvocationAdvanced           InvocationDisposition = "advanced"
	InvocationBlocked            InvocationDisposition = "blocked"
	InvocationVerificationFailed InvocationDisposition = "verification_failed"
	InvocationHostFailed         InvocationDisposition = "host_failed"
)

type InvocationRecoveryAction string

const (
	InvocationInspect InvocationRecoveryAction = "inspect_invocation"
	InvocationCancel  InvocationRecoveryAction = "cancel_invocation"
	InvocationReserve InvocationRecoveryAction = "reserve_invocation"
)

// FinishInvocationResult carries the workflow outcome and any caller action.
type FinishInvocationResult struct {
	Result
	Disposition    InvocationDisposition
	RecoveryAction InvocationRecoveryAction
	Failure        *project.Diagnostic // Diagnostic from the recorded completion, if it failed.
}
