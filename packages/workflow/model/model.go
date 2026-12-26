package model

import (
	"time"

	"github.com/lurkshark/fireweed/packages/checks"
	"github.com/lurkshark/fireweed/packages/project"
)

type State struct {
	Change      project.Change
	Snapshot    project.Snapshot
	Run         string
	Phase       string
	Head        string
	PhaseBase   string
	ClaimOID    string
	Diagnostics []project.Diagnostic
}

type ApprovedSnapshot struct {
	Snapshot project.Snapshot
	Slug     string
	Path     string
}

type Request struct {
	Root   string
	Change string
	Bin    string
	Agent  string
	// AgentAlias identifies the configured agent invoked by the caller for this step.
	AgentAlias string
	Quick      bool
	Timeout    time.Duration
}

type Result struct {
	State            State
	Reports          map[string]checks.Report
	ConditionalCases []checks.ConditionalCaseResult
	Costs            []ModuleCost
	Diagnostics      []project.Diagnostic
	PendingChallenge *Challenge
}

type ModuleCost struct {
	Module          string
	Seconds         float64
	CasesPerSpec    map[string]int
	EvalLines       int
	DisposableLines int
}

type CostSnapshot struct {
	Run         string
	Phase       string
	RecordedAt  time.Time
	Modules     []ModuleCost
	Diagnostics []project.Diagnostic
}

type QueueCounts struct {
	Eligible int
	Active   int
	Waiting  int
	Blocked  int
	Total    int
}

type StatusReport struct {
	Modules         []project.Module
	Queue           []StatusEntry
	QueueSummary    QueueCounts
	Quarantines     []Quarantine
	BoundaryOptOuts []BoundaryOptOut
	DeferredCases   []ConditionalCaseStatus
	DueCases        []ConditionalCaseStatus
	DriftSinceDrill map[string]int
	Unapproved      int
	PhaseCommits    map[string]int
	Costs           []ModuleCost
	Diagnostics     []project.Diagnostic
}

// ConditionalCaseStatus reports activation and any retained testcase evidence.
type ConditionalCaseStatus struct {
	project.ConditionalCase
	Evidence *checks.Case // Nil when execution evidence is unavailable.
}

type PRBodyReport struct {
	Body        string
	Diagnostics []project.Diagnostic
}

type StatusEntry struct {
	Slug             string
	Path             string
	Module           string
	Phase            string
	Blocked          string
	WaitingOn        string
	WaitingRule      string
	AuditRounds      int
	SavedAttempts    []SavedAttempt
	PendingRecovery  int // Attempt number to use when retrying an interrupted recovery, or zero.
	PendingChallenge *Challenge
	PendingReplay    *Challenge
}

// Challenge identifies a disputed eval assertion and its saved implementation attempt.
type Challenge struct {
	ID           string `json:"id"`
	Path         string `json:"path"`
	Assertion    string `json:"assertion"`
	Expected     string `json:"expected"`
	Observed     string `json:"observed"`
	Reproduction string `json:"reproduction"`
	AttemptRef   string `json:"attempt_ref,omitempty"`
	AttemptOID   string `json:"attempt_oid,omitempty"`
}

type ReviewRequest struct {
	Root        string
	Change      string
	Reviewer    string // Configured reviewer alias invoked by the caller.
	AttemptOID  string
	Disposition string // implementation, eval, or spec.
	Rationale   string
}

type SavedAttempt struct {
	Number     int
	Compatible bool
	Reason     string // Refusal reason when incompatible.
}

type Quarantine struct {
	Module string
	ID     string
	Reason string
}

type BoundaryOptOut struct {
	Module string
	Reason string
}

type BlockRequest struct {
	Root   string
	Change string
	Reason string
}

type BlockResult struct {
	State      State
	AttemptRef string
	AttemptOID string
}

type RecoverRequest struct {
	Root    string
	Change  string
	Attempt int
	Reason  string
}

type GCRequest struct {
	Root string
	Now  time.Time
}

type GCResult struct {
	Pruned []string
}
