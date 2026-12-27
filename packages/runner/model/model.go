package model

import (
	"time"

	"github.com/lurkshark/fireweed/packages/checks"
	"github.com/lurkshark/fireweed/packages/project"
	"github.com/lurkshark/fireweed/packages/workflow"
)

type AgentRequest struct {
	Snapshot project.Snapshot
	Role     string
	Prompt   string
	Bin      string
	Timeout  time.Duration
	LogRoot  string
	Run      string
	Phase    string
	Attempt  int
}

type AgentResult struct {
	Stdout      string
	Stderr      string
	ExitCode    int
	UsageLimit  bool
	LogPath     string
	Transport   project.PromptTransport
	PromptBytes int
}

type NextRequest struct {
	Root          string
	Bin           string
	AllowUnmerged bool
	Timeout       time.Duration
}

type StepResult struct {
	Phase string
	Role  string
	Agent AgentResult
}

type NextResult struct {
	State    workflow.State
	Empty    bool
	Steps    []StepResult
	Outcomes []PhaseOutcome
	Queue    QueueSummary
}

type RunRequest struct {
	Root          string
	Bin           string
	AllowUnmerged bool
	Timeout       time.Duration
	Max           int
	For           time.Duration
	// ObserveVerification, when set, is called synchronously once per budget
	// verification record before the next agent invocation or Run returns.
	ObserveVerification func(VerificationRecord)
}

type RunResult struct {
	Applied  []NextResult
	Empty    bool
	Limited  bool
	Outcomes []PhaseOutcome
	Queue    QueueSummary
	Stop     RunStop
	Stopped  *NextResult // The selected change on which execution stopped, if any.
}

type DrillRequest struct {
	Root       string
	Module     string
	Bin        string
	Timeout    time.Duration
	AgentAlias string
}

type DrillResult struct {
	Module     string
	Base       string
	Date       string
	Agent      string
	Model      string
	Result     string
	ReportPath string
	Ref        string
	Own        checks.Report
	Dependents map[string]checks.Report
	Steps      []AgentResult
}

type ReviewChallengeRequest struct {
	Root   string
	Change string
	Bin    string
}

type ReviewChallengeResult struct {
	Disposition string
	Rationale   string
	State       workflow.State
	AttemptRef  string
}
