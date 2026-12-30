package model

import (
	"time"

	"github.com/lurkshark/fireweed/packages/project"
	"github.com/lurkshark/fireweed/packages/workflow"
)

// HostRequest selects a held change for hosted worker or verdict delivery.
type HostRequest struct {
	Root         string
	Change       string
	Capabilities HostCapabilities
	// InvocationID recovers one exact pending request. An empty ID selects
	// the live handoff or requests a new attempt when the phase allows it.
	InvocationID string
	// RetryOf identifies the preceding settled verification failure whose
	// recorded evidence belongs in a new attempt for this phase. When unset,
	// a retry uses the latest applicable verification failure.
	RetryOf string
	// StoppedInvocationID is the host's report that all worker activity for
	// this earlier delivery has stopped in the checkout.
	StoppedInvocationID string
}

// CompleteHostRequest reports the terminal result of one fresh host session.
type CompleteHostRequest struct {
	Root         string
	InvocationID string
	Bin          string      // Fireweed executable for verification hooks.
	Outcome      OutcomeKind // Terminal outcome reported by the host.
	Session      string      // Fresh session identifier for this delivery.
	Role         string
	Model        string
	Effort       string
	AuditReply   string // Markdown containing one Audit section for a successful verdict.
}

// CommandAuditRequest selects one attempt in the approved command audit mode.
type CommandAuditRequest struct {
	Root    string
	Change  string
	Bin     string
	Timeout time.Duration
}

// HostInvocationRequest identifies the delivery for status or cancellation.
type HostInvocationRequest struct {
	Root         string
	InvocationID string
}

// HostSettlement reports lifecycle metadata for a delivery.
type HostSettlement struct {
	InvocationID      string
	Status            workflow.InvocationStatus
	Outcome           *PhaseOutcome // Available when a terminal outcome is recorded.
	Diagnostics       []project.Diagnostic
	AttemptsRemaining int
	NextAction        OutcomeAction
	// NeedsStopReport means replacement delivery requires a host report
	// confirming the earlier worker has stopped.
	NeedsStopReport bool
}

// ActionCancel directs the coordinator to resolve an interrupted settlement.
const ActionCancel OutcomeAction = "cancel"

// HostCapabilities are declarations from the coordinator about its host.
type HostCapabilities struct {
	FreshHistory       bool
	Cancellation       bool
	Models             []string // Exact model selections the host offers.
	Efforts            []string // Exact effort selections the host offers.
	WorkspaceConfined  bool
	ToolsDisabled      bool // The host enforces that the auditor has no tools.
	FilesystemDisabled bool // The host enforces that the auditor has no filesystem access.
}

type HostResult struct {
	Envelope HostEnvelope
	// PayloadPath is the absolute local path of the private UTF-8 role prompt.
	PayloadPath string
}

// HostEnvelope is for the coordinator. A worker receives only its role prompt
// and the workspace and permissions required to perform the step.
type HostEnvelope struct {
	InvocationID   string
	Run            string
	Change         string
	Phase          string
	Role           string
	Attempt        int
	Workspace      string // Held checkout for worker deliveries.
	Alias          string
	RequiredModel  string
	RequiredEffort string
	ContextMode    string
	AuditMode      string `json:"AuditMode,omitempty"` // strict or trusted for hosted audits only.
	PromptBytes    int
	Deadline       time.Time
	// PermittedOperations names the coordinator operations for this handoff.
	// Worker edit permissions are described in the role prompt.
	PermittedOperations []string
	Declared            HostCapabilities
	Checked             HostChecks
}

// HostChecks records Fireweed's checks at delivery time.
type HostChecks struct {
	ApprovedChange  bool
	ProtectedInputs bool
}
