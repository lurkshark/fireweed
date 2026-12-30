package entry

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path"
	"strings"
	"time"
	"unicode"

	"github.com/lurkshark/fireweed/packages/contracts"
	"github.com/lurkshark/fireweed/packages/gitstore"
	"github.com/lurkshark/fireweed/packages/project"
	"github.com/lurkshark/fireweed/packages/runner"
	"github.com/lurkshark/fireweed/packages/workflow"
)

const delegateRecovery = "Use fireweed delegate status <change> from the original worktree to check the next action."

func delegate(args []string, jsonOptions int, input io.Reader) response {
	if len(args) != 2 || jsonOptions > 1 || strings.TrimSpace(args[1]) == "" || strings.HasPrefix(args[1], "-") {
		return delegateInputFailure("Use fireweed help delegate for valid arguments and options.")
	}
	op, target := args[0], args[1]
	var request runner.HostRequest
	var complete runner.CompleteHostRequest
	switch op {
	case "request":
		c := &request.Capabilities
		if err := readDelegateInput(input, map[string]any{
			"fresh_history": &c.FreshHistory, "cancellation": &c.Cancellation,
			"models": &c.Models, "efforts": &c.Efforts, "workspace_confined": &c.WorkspaceConfined,
			"tools_disabled": &c.ToolsDisabled, "filesystem_disabled": &c.FilesystemDisabled,
			"stopped_invocation_id": &request.StoppedInvocationID,
		}); err != nil {
			return delegateInputFailure(err.Error())
		}
		for _, selection := range append(c.Models, c.Efforts...) {
			if !delegateIdentifier(selection) || strings.TrimSpace(selection) == "" {
				return delegateInputFailure("Provide lists of model and effort identifiers.")
			}
		}
	case "complete":
		fields := map[string]any{
			"session": &complete.Session, "role": &complete.Role, "model": &complete.Model,
			"effort": &complete.Effort, "outcome": &complete.Outcome, "audit": &complete.AuditReply,
		}
		if err := readDelegateInput(input, fields); err != nil {
			return delegateInputFailure(err.Error())
		}
		_, auditOmitted := fields["audit"]
		delete(fields, "audit")
		if len(fields) != 0 {
			return delegateInputFailure("Provide session, role, model, effort and outcome in the completion object.")
		}
		if detail := validateDelegateCompletion(complete, !auditOmitted); detail != "" {
			return delegateInputFailure(detail)
		}
	case "status", "audit", "cancel":
	default:
		return delegateInputFailure("Choose request, status, complete, cancel or audit. See fireweed help delegate.")
	}

	dir, err := os.Getwd()
	if err != nil {
		return delegateFailure(2, "C01", "Open the original worktree and retry.")
	}
	root, err := discover(dir)
	if err != nil {
		return delegateFailure(2, "C01", "Run delegate from a project containing fireweed.yaml.")
	}

	switch op {
	case "status":
		return delegateStatus(root, target)
	case "request", "audit":
		state, err := workflow.Current(root, target)
		if err != nil {
			return delegateStateFailure(root, err)
		}
		if err := project.CheckCompatibility(state.Snapshot.Config); err != nil {
			return delegateOperationFailure(err, "Use a binary compatible with the approved configuration.")
		}
		if op == "audit" {
			settlement, err := runner.RunCommandAudit(background(), runner.CommandAuditRequest{Root: root, Change: target, Bin: invokingBin()})
			return delegateSettled(root, op, settlement, "", err)
		}
		request.Root, request.Change = root, target
		delivery, err := runner.RequestHost(background(), request)
		if err != nil {
			return delegateOperationFailure(err, "Could not prepare the hosted delivery.")
		}
		record, err := delegateInvocation(root, delivery.Envelope.InvocationID)
		if err != nil {
			return delegateOperationFailure(err, "Could not inspect the prepared delivery.")
		}
		data := delegateResultFor(record, runner.HostSettlement{
			Status: record.Status, AttemptsRemaining: record.AttemptsRemaining, NextAction: runner.ActionWait,
		})
		data.Envelope, data.PayloadPath = &delivery.Envelope, delivery.PayloadPath
		data.NextCommand = "fireweed delegate complete " + record.ID
		return data.response(0, nil)
	case "complete", "cancel":
		record, err := delegateInvocation(root, target)
		if err != nil {
			return delegateOperationFailure(err, "Use a recorded invocation ID from this worktree.")
		}
		if op == "cancel" {
			settlement, err := runner.CancelHost(background(), runner.HostInvocationRequest{Root: root, InvocationID: record.ID})
			return delegateSettled(root, op, settlement, "", err)
		}
		if complete.Role != record.Role {
			return delegateInputFailure("Use the role reserved for this invocation.")
		}
		if record.Status == workflow.InvocationPending {
			state, err := workflow.Current(root, record.Change)
			if err != nil {
				return delegateStateFailure(root, err)
			}
			if err := project.CheckCompatibility(state.Snapshot.Config); err != nil {
				return delegateOperationFailure(err, "Use a binary compatible with the approved configuration.")
			}
		}
		complete.Root, complete.InvocationID, complete.Bin = root, record.ID, invokingBin()
		settlement, err := runner.CompleteHost(background(), complete)
		return delegateSettled(root, op, settlement, complete.Effort, err)
	}
	panic("unexpected delegate operation: " + op)
}

// Decode exact field names without echoing the input, including unknown keys.
func readDelegateInput(input io.Reader, fields map[string]any) error {
	decoder := json.NewDecoder(input)
	if token, err := decoder.Token(); err != nil || token != json.Delim('{') {
		return fmt.Errorf("Provide one JSON object on stdin.")
	}
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return fmt.Errorf("Provide valid JSON on stdin.")
		}
		key, _ := token.(string)
		target, ok := fields[key]
		if !ok {
			return fmt.Errorf("Use only the documented JSON fields, each once.")
		}
		delete(fields, key)
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil || bytes.Equal(value, []byte("null")) || json.Unmarshal(value, target) != nil {
			return fmt.Errorf("Provide a valid JSON value for %s.", key)
		}
	}
	if token, err := decoder.Token(); err != nil || token != json.Delim('}') {
		return fmt.Errorf("Provide a complete JSON object on stdin.")
	}
	if _, err := decoder.Token(); err != io.EOF {
		return fmt.Errorf("Provide exactly one JSON object on stdin.")
	}
	return nil
}

func delegateIdentifier(value string) bool {
	return strings.IndexFunc(value, unicode.IsControl) == -1
}

func validateDelegateCompletion(report runner.CompleteHostRequest, hasAudit bool) string {
	if strings.TrimSpace(report.Session) == "" || (report.Role != "worker" && report.Role != "audit") {
		return "Provide a fresh session identifier and a role of worker or audit."
	}
	if !delegateIdentifier(report.Session) || !delegateIdentifier(report.Model) || !delegateIdentifier(report.Effort) {
		return "Provide session, model and effort identifiers as single-line strings."
	}
	switch report.Outcome {
	case runner.OutcomeSuccess, runner.OutcomeLaunchFailure, runner.OutcomeExitFailure,
		runner.OutcomeCanceled, runner.OutcomeTimeout, runner.OutcomeUsageLimit:
	default:
		return "Provide a valid terminal host outcome."
	}
	if report.Role == "audit" && report.Outcome == runner.OutcomeSuccess {
		if strings.TrimSpace(report.AuditReply) == "" {
			return "Provide the successful auditor's Audit Markdown in audit."
		}
	} else if hasAudit {
		return "Include Audit Markdown only for a successful hosted audit."
	}
	return ""
}

func delegateFailure(exit int, code, detail string) response {
	return failure(exit, code, "", detail+" "+delegateRecovery)
}

func delegateInputFailure(detail string) response {
	return delegateFailure(2, "U01", detail)
}

func delegateOperationFailure(err error, detail string) response {
	return delegateDiagnosticFailure(delegateErrorDiagnostic(err), detail)
}

func delegateDiagnosticFailure(d project.Diagnostic, detail string) response {
	exit := 1
	switch d.Code {
	case "U01", "U02", "C01", "C02":
		exit = 2
	}
	return failure(exit, d.Code, d.Path, delegateDiagnosticMessage(d.Message, detail, delegateRecovery))
}

func delegateStateFailure(root string, err error) response {
	if _, configErr := project.Load(root); cause(configErr, "") == "C01" {
		return delegateOperationFailure(configErr, "Check fireweed.yaml and the binary version.")
	}
	return delegateOperationFailure(err, "Select a change held by this worktree.")
}

func delegateInvocation(root, id string) (workflow.InvocationRecord, error) {
	record, found, err := workflow.Invocation(root, id)
	if err == nil && !found {
		err = coded("U02", "", fmt.Errorf("unknown invocation"))
	}
	return record, err
}

type delegateReport struct {
	Session string             `json:"session"`
	Role    string             `json:"role"`
	Model   string             `json:"model"`
	Effort  string             `json:"effort,omitempty"`
	Outcome runner.OutcomeKind `json:"outcome"`
}

type delegateResult struct {
	changeSummary
	InvocationID      string                    `json:"invocation_id"`
	Status            workflow.InvocationStatus `json:"status"`
	Deadline          *time.Time                `json:"deadline,omitempty"`
	ClaimOID          string                    `json:"claim_oid"`
	Attempt           int                       `json:"attempt"`
	AttemptsRemaining int                       `json:"attempts_remaining"`
	NextAction        runner.OutcomeAction      `json:"next_action"`
	NextCommand       string                    `json:"next_command,omitempty"`
	NextDetail        string                    `json:"next_detail,omitempty"`
	NeedsStopReport   bool                      `json:"needs_stop_report"`
	Reported          *delegateReport           `json:"reported,omitempty"`
	Outcome           *runner.PhaseOutcome      `json:"outcome,omitempty"`
	Envelope          *runner.HostEnvelope      `json:"envelope,omitempty"`
	PayloadPath       string                    `json:"payload_path,omitempty"`
	Reason            string                    `json:"reason,omitempty"`
	Cause             *project.Diagnostic       `json:"cause,omitempty"`
}

func delegateResultFor(record workflow.InvocationRecord, settlement runner.HostSettlement) delegateResult {
	result := delegateResult{
		changeSummary: summarize(delegateRecordState(record)),
		InvocationID:  record.ID, Status: settlement.Status, Attempt: record.Attempt,
		ClaimOID: record.ClaimOID, AttemptsRemaining: settlement.AttemptsRemaining, NextAction: settlement.NextAction,
		NeedsStopReport: settlement.NeedsStopReport, Outcome: settlement.Outcome,
	}
	if settlement.Outcome != nil {
		result.ClaimOID = settlement.Outcome.ClaimOID
	}
	if result.Status == workflow.InvocationPending {
		result.Deadline = &record.Deadline
	}
	if report := record.Host; report != nil && report.Session != "" {
		outcome := runner.OutcomeKind(report.Termination)
		if report.Succeeded {
			outcome = runner.OutcomeSuccess
		}
		result.Reported = &delegateReport{Session: report.Session, Role: record.Role, Model: report.Model, Outcome: outcome}
	}
	return result
}

func delegateRecordState(record workflow.InvocationRecord) workflow.State {
	if record.Outcome != nil {
		return record.Outcome.State
	}
	return workflow.State{
		Change: project.Change{Path: record.Change, Slug: conditionalChangeSlug(path.Base(record.Change))},
		Run:    record.Run, Phase: record.Phase, ClaimOID: record.ClaimOID,
	}
}

func delegateSettled(root, op string, settlement runner.HostSettlement, effort string, err error) response {
	rejected := func(d project.Diagnostic, detail string) response {
		result := delegateDiagnosticFailure(d, detail)
		result.diagnostics = append(result.diagnostics, delegateWarnings(settlement.Diagnostics)...)
		return result
	}
	if settlement.InvocationID == "" {
		d := delegateErrorDiagnostic(err)
		if cause(err, "") == "P09" {
			return failure(2, d.Code, d.Path, delegateDiagnosticMessage(d.Message, "Provide only one Audit Markdown section in the audit field.", delegateRecovery))
		}
		return rejected(d, "Could not settle the delivery.")
	}
	record, lookupErr := delegateInvocation(root, settlement.InvocationID)
	if lookupErr != nil {
		return rejected(delegateErrorDiagnostic(lookupErr), "Could not inspect the delivery after the operation.")
	}
	data := delegateResultFor(record, settlement)
	state := delegateRecordState(record)
	if op == "cancel" && err == nil {
		state = delegateCancelState(root, record, &data)
	}
	data.setNextCommand(state)
	if data.Reported != nil {
		data.Reported.Effort = effort
	}
	status := 0
	switch {
	case settlement.Status == workflow.InvocationInterrupted || settlement.Status == workflow.InvocationCompleting:
		return rejected(delegateErrorDiagnostic(err), "Completion was interrupted or is still running.")
	case op != "cancel" && settlement.Outcome != nil:
		switch settlement.Outcome.Kind {
		case runner.OutcomeUsageLimit, runner.OutcomeTimeout:
			if op == "audit" || err == nil {
				status = 3
				data.Reason = delegateOutcomeMessage(settlement.Outcome)
			}
		case runner.OutcomeSuccess, runner.OutcomeAuditFindings:
		default:
			return rejected(delegateSettlementDiagnostic(err, record, settlement.Outcome), delegateOutcomeMessage(settlement.Outcome))
		}
	}
	if err != nil && status == 0 {
		return rejected(delegateSettlementDiagnostic(err, record, settlement.Outcome), delegateOutcomeMessage(settlement.Outcome))
	}
	return data.response(status, settlement.Diagnostics)
}

func delegateWarnings(diagnostics []project.Diagnostic) []project.Diagnostic {
	var warnings []project.Diagnostic
	for _, d := range diagnostics {
		if d.Warning {
			warnings = append(warnings, d)
		}
	}
	return warnings
}

func delegateOutcomeMessage(outcome *runner.PhaseOutcome) string {
	if outcome == nil {
		return "Could not settle the delivery."
	}
	message := fmt.Sprintf("The %s attempt returned %s.", outcome.Phase, strings.ReplaceAll(string(outcome.Kind), "_", " "))
	if outcome.ExitCode != nil && outcome.Kind == runner.OutcomeExitFailure {
		message = fmt.Sprintf("The %s command exited with status %d.", outcome.Phase, *outcome.ExitCode)
	}
	if outcome.LogPath != "" {
		message += fmt.Sprintf(" Inspect the retained log %q.", outcome.LogPath)
	}
	if outcome.SavedRef != "" {
		message += fmt.Sprintf(" Saved attempt %s.", outcome.SavedRef)
	}
	return message
}

func delegateStatus(root, selector string) response {
	// The outstanding lookup also finds a completion that published its
	// phase commit before releasing the claim and settling its result.
	active, found, err := workflow.Invocation(root, "")
	if err != nil {
		return delegateStateFailure(root, err)
	}
	if found && delegateMatches(selector, active.Change) {
		state := delegateRecordState(active)
		if active.Status == workflow.InvocationPending && active.Phase == "audit" {
			// Distinguish a running command audit from a hosted auditor whose
			// report the coordinator still needs to deliver.
			state, _ = workflow.Current(root, active.Change)
		}
		return inspectDelegate(root, active, state, workflow.InvocationRecord{})
	}

	state, err := workflow.Current(root, selector)
	if err != nil {
		terminal, findErr := delegateTerminalState(root, selector)
		if findErr != nil {
			return delegateStateFailure(root, err)
		}
		state = terminal
	}
	latest, inPhase, err := delegateRecordedIDs(root, state.Run, state.Change.Path, state.Phase)
	if err != nil {
		return delegateOperationFailure(err, "Could not look up retained invocation IDs.")
	}
	if latest == "" {
		if state.ClaimOID == "" {
			return delegateFailure(1, "P02", "No retained delegation result is available in this worktree.")
		}
		data := delegateResult{changeSummary: summarize(state), ClaimOID: state.ClaimOID, AttemptsRemaining: delegateAllowance(state)}
		data.setNextCommand(state)
		return data.response(0, state.Diagnostics)
	}

	record, err := delegateInvocation(root, latest)
	if err != nil {
		return delegateOperationFailure(err, "Could not inspect the retained delivery from this worktree.")
	}
	var phaseRecord workflow.InvocationRecord
	if inPhase != "" {
		phaseRecord = record
		if inPhase != latest {
			phaseRecord, err = delegateInvocation(root, inPhase)
			if err != nil {
				return delegateOperationFailure(err, "Could not inspect the current phase's allowance.")
			}
		}
	}
	return inspectDelegate(root, record, state, phaseRecord)
}

func delegateMatches(selector, file string) bool {
	base := path.Base(file)
	return selector == file || selector == base || selector == conditionalChangeSlug(base)
}

// Select only committed terminal changes when the worktree no longer holds
// the claim. Invocation still checks the recorded worktree before disclosure.
func delegateTerminalState(root, selector string) (workflow.State, error) {
	var state workflow.State
	files, err := gitstore.Run(background(), gitstore.Request{
		Dir: root, Timeout: time.Minute,
		Args: []string{"git", "--no-optional-locks", "ls-tree", "-r", "--name-only", "-z", "HEAD", "--", "changes/"},
	})
	if err != nil {
		return state, err
	}
	for _, file := range strings.Split(files.Stdout, "\x00") {
		dir, slug := path.Dir(file), conditionalChangeSlug(path.Base(file))
		if (dir != "changes" && dir != "changes/archive") || slug == "" || !delegateMatches(selector, file) {
			continue
		}
		body, err := gitstore.ReadAt(root, "HEAD", file)
		if err != nil {
			return state, err
		}
		doc, err := contracts.ParseDocument(string(body))
		if err != nil {
			return state, err
		}
		run, _ := doc.Frontmatter["run"].(string)
		phase, _ := doc.Frontmatter["phase"].(string)
		blocked, _ := doc.Frontmatter["blocked"].(string)
		if run != "" && (phase == "applied" || blocked != "") {
			if state.Run != "" {
				return workflow.State{}, fmt.Errorf("ambiguous terminal change")
			}
			state = workflow.State{Change: project.Change{Path: file, Slug: slug, Document: doc}, Run: run, Phase: phase}
		}
	}
	if state.Run == "" {
		return state, fmt.Errorf("no terminal change")
	}
	return state, nil
}

// Invocation's empty-ID query only covers outstanding deliveries. The run
// ref supplies the IDs for settled attempts. All results and ownership checks
// still go through the public workflow and runner operations.
func delegateRecordedIDs(root, run, file, phase string) (latest, inPhase string, err error) {
	ref := fmt.Sprintf("refs/fireweed/invocations/%x", sha256.Sum256([]byte(run)))
	oid, found, err := gitstore.Ref(root, ref)
	if err != nil || !found {
		return "", "", err
	}
	body, err := gitstore.ReadBlob(root, oid)
	if err != nil {
		return "", "", err
	}
	var entries []struct{ ID, Change, Phase string }
	if err := json.Unmarshal(body, &entries); err != nil {
		return "", "", err
	}
	pending := path.Join("changes", path.Base(file))
	for _, entry := range entries {
		if entry.Change == pending {
			latest = entry.ID
			if entry.Phase == phase {
				inPhase = entry.ID
			}
		}
	}
	return latest, inPhase, nil
}

func delegateAllowance(state workflow.State) int {
	if limit, ok := state.Snapshot.Config["attempts"].(int); ok && limit > 0 {
		return limit
	}
	return 2
}

func inspectDelegate(root string, record workflow.InvocationRecord, current workflow.State, phaseRecord workflow.InvocationRecord) response {
	settlement, err := runner.HostStatus(background(), runner.HostInvocationRequest{Root: root, InvocationID: record.ID})
	if err != nil {
		return delegateOperationFailure(err, "Could not inspect the retained delivery.")
	}
	data := delegateResultFor(record, settlement)
	if settlement.Outcome != nil && settlement.Outcome.Kind == runner.OutcomeVerificationFailure {
		d := delegateSettlementDiagnostic(nil, record, settlement.Outcome)
		data.Cause = &d
	}
	state := delegateRecordState(record)
	if current.Run != "" {
		state = current
		data.changeSummary, data.ClaimOID = summarize(current), current.ClaimOID
		if current.ClaimOID != "" && current.Phase != record.Phase {
			data.NextAction = ""
			data.AttemptsRemaining = delegateAllowance(current)
			if phaseRecord.ID != "" {
				data.AttemptsRemaining = phaseRecord.AttemptsRemaining
			}
		}
	}
	data.setNextCommand(state)
	return data.response(0, settlement.Diagnostics)
}

func delegateCancelState(root string, record workflow.InvocationRecord, data *delegateResult) workflow.State {
	state := delegateRecordState(record)
	current, err := workflow.Current(root, record.Change)
	if err != nil || current.Run != record.Run {
		return state
	}
	if current.Phase != record.Phase {
		data.AttemptsRemaining = delegateAllowance(current)
		_, inPhase, err := delegateRecordedIDs(root, current.Run, current.Change.Path, current.Phase)
		if err == nil && inPhase != "" {
			if phaseRecord, err := delegateInvocation(root, inPhase); err == nil {
				data.AttemptsRemaining = phaseRecord.AttemptsRemaining
			}
		}
		data.NextAction = ""
	}
	data.changeSummary, data.ClaimOID = summarize(current), current.ClaimOID
	return current
}

func (d *delegateResult) setNextCommand(state workflow.State) {
	change := changeArgument(state.Change.Slug, state.Change.Path)
	host, _ := project.ResolveHostPolicy(state.Snapshot.Config)
	commandAudit := d.Phase == "audit" && host.AuditDelivery == project.AuditCommand
	switch {
	case d.NextAction == runner.ActionApplied || d.Phase == "applied":
		d.NextAction = runner.ActionApplied
	case d.NextAction == runner.ActionCancel:
		d.NextCommand = "fireweed delegate cancel " + d.InvocationID
	case d.Status == workflow.InvocationPending && !commandAudit:
		d.NextCommand = "fireweed delegate complete " + d.InvocationID
	case d.Status == workflow.InvocationPending || d.Status == workflow.InvocationCompleting:
		d.NextCommand = "fireweed delegate status " + change
	case d.ClaimOID == "" || d.NextAction == runner.ActionBlocked:
		d.NextAction = runner.ActionBlocked
		d.NextCommand = "fireweed status"
	default:
		next := "request"
		if commandAudit {
			next = "audit"
		}
		if d.NextAction == "" {
			d.NextAction = runner.OutcomeAction(next)
		}
		d.NextCommand = "fireweed delegate " + next + " " + change
		if d.AttemptsRemaining == 0 && d.NextAction != runner.ActionAdvance && d.NextAction != runner.ActionReturnToEvals {
			d.NextDetail = "The phase has no attempts left. This command saves and blocks the change and starts no work."
		}
	}
}

func (d delegateResult) response(status int, diagnostics []project.Diagnostic) response {
	var plain strings.Builder
	claim := d.ClaimOID
	if claim == "" {
		claim = "none"
	}
	fmt.Fprintf(&plain, "Change %s  run=%s  phase=%s  claim=%s\n", d.Change, d.Run, d.Phase, claim)
	fmt.Fprintf(&plain, "Invocation %q  status=%q  attempt=%d  attempts remaining=%d\n", d.InvocationID, d.Status, d.Attempt, d.AttemptsRemaining)
	if d.Deadline != nil {
		fmt.Fprintf(&plain, "Deadline %s\n", d.Deadline.Format(time.RFC3339Nano))
	}
	if e := d.Envelope; e != nil {
		fmt.Fprintf(&plain, "Delivery %s as %s, model=%q effort=%q workspace=%q\n", e.Role, e.Alias, e.RequiredModel, e.RequiredEffort, e.Workspace)
		if e.AuditMode != "" {
			fmt.Fprintf(&plain, "Audit mode %s\n", e.AuditMode)
		}
		fmt.Fprintf(&plain, "Payload path %q (%s context, %d bytes)\n", d.PayloadPath, e.ContextMode, e.PromptBytes)
		fmt.Fprintf(&plain, "Permitted operations %s\n", strings.Join(e.PermittedOperations, ", "))
		fmt.Fprintf(&plain, "Host declared fresh_history=%t cancellation=%t models=%q efforts=%q workspace_confined=%t tools_disabled=%t filesystem_disabled=%t\n",
			e.Declared.FreshHistory, e.Declared.Cancellation, e.Declared.Models, e.Declared.Efforts,
			e.Declared.WorkspaceConfined, e.Declared.ToolsDisabled, e.Declared.FilesystemDisabled)
		fmt.Fprintf(&plain, "Fireweed checked approved_change=%t protected_inputs=%t\n", e.Checked.ApprovedChange, e.Checked.ProtectedInputs)
	}
	if r := d.Reported; r != nil {
		fmt.Fprintf(&plain, "Host reported session=%q role=%s model=%q effort=%q outcome=%s\n", r.Session, r.Role, r.Model, r.Effort, r.Outcome)
	}
	if o := d.Outcome; o != nil {
		label := "Recorded outcome"
		switch o.Kind {
		case runner.OutcomeSuccess, runner.OutcomeAuditFindings, runner.OutcomeVerificationFailure:
			label = "Verification outcome"
		}
		fmt.Fprintf(&plain, "%s for %s attempt %d: %s, action %s\n", label, o.Phase, o.Attempt, o.Kind, o.Action)
		if o.LogPath != "" {
			fmt.Fprintf(&plain, "Log %q\n", o.LogPath)
		}
		if o.SavedRef != "" {
			fmt.Fprintf(&plain, "Saved attempt %s\n", o.SavedRef)
		}
	}
	if d.Reason != "" {
		fmt.Fprintln(&plain, d.Reason)
	}
	if d.Cause != nil {
		writeDiagnostic(&plain, *d.Cause)
	}
	if d.NeedsStopReport {
		fmt.Fprintf(&plain, "Confirm the old host session has terminated and provide stopped_invocation_id=%s in the next request.\n", d.InvocationID)
	}
	fmt.Fprintf(&plain, "Next action %s", strings.ReplaceAll(string(d.NextAction), "_", " "))
	if d.NextCommand != "" {
		fmt.Fprintf(&plain, " (%s)", d.NextCommand)
	}
	fmt.Fprintln(&plain)
	if d.NextDetail != "" {
		fmt.Fprintln(&plain, d.NextDetail)
	}
	return response{status: status, plain: plain.String(), data: d, diagnostics: delegateWarnings(diagnostics)}
}
