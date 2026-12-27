package model

import "time"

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
	InvocationPending   InvocationStatus = "pending"
	InvocationCancelled InvocationStatus = "cancelled"
	InvocationExpired   InvocationStatus = "expired"
	InvocationConsumed  InvocationStatus = "consumed"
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
}
