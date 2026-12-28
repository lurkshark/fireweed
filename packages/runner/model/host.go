package model

import "time"

// HostRequest selects a held change for hosted delivery.
type HostRequest struct {
	Root         string
	Change       string
	Capabilities HostCapabilities
	// InvocationID recovers one exact pending request. An empty ID selects
	// the live handoff or requests a new attempt when the phase allows it.
	InvocationID string
	// RetryOf identifies the preceding settled verification failure whose
	// recorded evidence belongs in a new attempt for this phase.
	RetryOf string
}

// HostCapabilities are declarations from the coordinator about its host.
type HostCapabilities struct {
	FreshHistory      bool
	Cancellation      bool
	Models            []string // Exact model selections the host offers.
	Efforts           []string // Exact effort selections the host offers.
	WorkspaceConfined bool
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
	Workspace      string
	Alias          string
	RequiredModel  string
	RequiredEffort string
	ContextMode    string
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
