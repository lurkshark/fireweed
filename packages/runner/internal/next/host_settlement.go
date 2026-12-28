package next

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"slices"
	"strings"

	"github.com/lurkshark/fireweed/packages/contracts"
	"github.com/lurkshark/fireweed/packages/gitstore"
	"github.com/lurkshark/fireweed/packages/project"
	"github.com/lurkshark/fireweed/packages/runner/internal/policy"
	"github.com/lurkshark/fireweed/packages/runner/internal/workspace"
	"github.com/lurkshark/fireweed/packages/runner/model"
	"github.com/lurkshark/fireweed/packages/workflow"
)

func CompleteHost(ctx context.Context, request model.CompleteHostRequest) (model.HostSettlement, error) {
	var empty model.HostSettlement
	if ctx.Err() != nil {
		return empty, context.Cause(ctx)
	}
	repo, err := gitstore.Inspect(request.Root)
	if err != nil {
		return empty, err
	}
	unlock, err := lockHostWorktree(repo)
	if err != nil {
		return empty, err
	}
	defer unlock()
	record, err := lookupHost(repo.Root, request.InvocationID)
	if err != nil {
		return empty, err
	}
	history, err := readHostHistory(repo)
	if err != nil {
		return empty, err
	}
	if record.Status != workflow.InvocationPending && record.Status != workflow.InvocationConsumed {
		err := closeKnownHostDelivery(repo, record, history, history.find(record.ID))
		return empty, policy.WithSecondary(hostUnavailable(record), err)
	}
	metadata, err := settlementMetadata(repo, record, history.find(record.ID))
	if err != nil {
		return empty, err
	}
	termination, err := validateHostReport(request, record, metadata)
	if err != nil {
		return empty, err
	}
	finish := workflow.FinishInvocationRequest{
		Root: repo.Root, ID: record.ID, ClaimOID: record.ClaimOID, Role: record.Role,
		AgentAlias: record.AgentAlias, PromptID: record.PromptID, Bin: request.Bin,
		Host: workflow.InvocationHostReport{
			Succeeded: request.Outcome == model.OutcomeSuccess, Session: request.Session,
			Model: request.Model, Termination: termination,
		},
	}
	if record.Status == workflow.InvocationPending {
		if err := prepareHostCompletion(ctx, repo, record, request, metadata, &history); err != nil {
			return empty, err
		}
	} else if delivery := history.find(record.ID); delivery != nil &&
		delivery.ReportID == hostDigest([]byte(request.Session)) && delivery.Effort != request.Effort {
		return empty, hostPrecondition(record.Change, "invocation %q report differs from the settled effort", record.ID)
	}

	checked, finishErr := workflow.FinishInvocation(ctx, finish)
	if checked.Disposition == "" && record.Status == workflow.InvocationConsumed {
		return empty, finishErr
	}
	record, err = lookupHost(repo.Root, record.ID)
	if err != nil {
		return empty, policy.WithSecondary(finishErr, err)
	}
	delivery := history.find(record.ID)
	err = closeKnownHostDelivery(repo, record, history, delivery)
	result := hostSettlement(repo, record, metadata, delivery)
	return result, policy.WithSecondary(finishErr, err)
}

func HostStatus(ctx context.Context, request model.HostInvocationRequest) (model.HostSettlement, error) {
	return inspectHost(ctx, request, false)
}

func CancelHost(ctx context.Context, request model.HostInvocationRequest) (model.HostSettlement, error) {
	return inspectHost(ctx, request, true)
}

func inspectHost(ctx context.Context, request model.HostInvocationRequest, cancel bool) (model.HostSettlement, error) {
	var empty model.HostSettlement
	if ctx.Err() != nil {
		return empty, context.Cause(ctx)
	}
	repo, err := gitstore.Inspect(request.Root)
	if err != nil {
		return empty, err
	}
	if cancel {
		unlock, err := lockHostWorktree(repo)
		if err != nil {
			return empty, err
		}
		defer unlock()
	}
	record, err := lookupHost(repo.Root, request.InvocationID)
	if err != nil {
		return empty, err
	}
	history, err := readHostHistory(repo)
	if err != nil {
		return empty, err
	}
	delivery := history.find(record.ID)
	var metadata hostPayloadMetadata
	if delivery == nil {
		metadata, err = settlementMetadata(repo, record, nil)
	}
	if !cancel {
		return hostSettlement(repo, record, metadata, delivery), err
	}
	// Cancellation must remain available when the prompt has been damaged.
	var cancelErr error
	if delivery == nil {
		cancelErr = history.remember(repo, record, metadata.ContextMode, metadata.PromptBytes)
		delivery = history.find(record.ID)
	}
	if cancelErr == nil {
		cancelErr = workflow.CancelInvocation(repo.Root, record.ID)
	}
	record, err = lookupHost(repo.Root, record.ID)
	if err != nil {
		return empty, policy.WithSecondary(cancelErr, err)
	}
	closeErr := closeKnownHostDelivery(repo, record, history, delivery)
	return hostSettlement(repo, record, metadata, delivery), policy.WithSecondary(cancelErr, closeErr)
}

func lookupHost(root, id string) (workflow.InvocationRecord, error) {
	if id == "" {
		return workflow.InvocationRecord{}, hostPrecondition(id, "a hosted invocation ID is required")
	}
	record, found, err := workflow.Invocation(root, id)
	if err == nil && (!found || record.Role != "worker" || record.Phase != "evals" && record.Phase != "impl") {
		err = hostPrecondition(id, "unknown hosted worker invocation %q", id)
	}
	return record, err
}

func settlementMetadata(repo gitstore.Repository, record workflow.InvocationRecord, delivery *hostDeliveryState) (hostPayloadMetadata, error) {
	metadata, _, err := readHostMetadata(repo, record)
	if err != nil || metadata.ContextMode != "" {
		return metadata, err
	}
	// Earlier payloads derived their settings from the approved phase and
	// their size from the delivery file.
	snapshot, err := project.LoadAt(repo.Root, record.PhaseBase)
	if err != nil {
		return metadata, err
	}
	config, err := project.ResolveHostPolicy(snapshot.Config)
	if err != nil {
		return metadata, err
	}
	promptPolicy, err := policy.PromptPolicy(snapshot.Config)
	if err != nil {
		return metadata, err
	}
	metadata.Model, metadata.Effort, metadata.ContextMode = config.Worker.Model, config.Worker.Effort, promptPolicy.Mode
	if delivery != nil {
		metadata.PromptBytes = delivery.PromptBytes
	} else if record.Status == workflow.InvocationPending {
		_, prompt, _, err := readHostPayload(repo, record, deliveryPrompt)
		if err != nil {
			return metadata, err
		}
		metadata.PromptBytes = len(prompt)
	}
	return metadata, nil
}

func validateHostReport(request model.CompleteHostRequest, record workflow.InvocationRecord, metadata hostPayloadMetadata) (string, error) {
	if strings.TrimSpace(request.Session) == "" {
		return "", hostPrecondition(record.Change, "invocation %q requires a fresh host session identifier", record.ID)
	}
	if request.Role != record.Role ||
		metadata.Model != "" && request.Model != metadata.Model ||
		metadata.Effort != "" && request.Effort != metadata.Effort {
		return "", hostPrecondition(record.Change, "invocation %q report must match its reserved role and required model and effort", record.ID)
	}
	switch request.Outcome {
	case model.OutcomeSuccess:
		return "", nil
	case model.OutcomeLaunchFailure, model.OutcomeExitFailure, model.OutcomeCanceled, model.OutcomeTimeout, model.OutcomeUsageLimit:
		return string(request.Outcome), nil
	default:
		return "", hostPrecondition(record.Change, "invocation %q requires a terminal worker outcome", record.ID)
	}
}

func prepareHostCompletion(ctx context.Context, repo gitstore.Repository, record workflow.InvocationRecord, request model.CompleteHostRequest, metadata hostPayloadMetadata, history *hostHistory) error {
	state, err := workflow.Current(repo.Root, "")
	if err != nil {
		return err
	}
	if !matchesHostedWorker(state, record) {
		return hostPrecondition(record.Change, "invocation %q no longer matches the held worker phase", record.ID)
	}
	if state.Head != state.PhaseBase {
		_, err := workspace.Git(ctx, repo.Root, "merge-base", "--is-ancestor", state.PhaseBase, state.Head)
		if err != nil {
			var exit *exec.ExitError
			if errors.As(err, &exit) && exit.ExitCode() == 1 {
				return hostPrecondition(record.Change, "invocation %q HEAD does not descend from the phase base", record.ID)
			}
			return err
		}
	}
	if err := requirePendingHost(repo.Root, record); err != nil {
		return err
	}
	if err := history.remember(repo, record, metadata.ContextMode, metadata.PromptBytes); err != nil {
		return err
	}
	sessionID := hostDigest([]byte(request.Session))
	fresh, err := bindHostSession(repo, record.ID, sessionID)
	if err != nil {
		return err
	}
	if !fresh {
		return hostPrecondition(record.Change, "invocation %q requires a fresh host session", record.ID)
	}
	delivery := history.find(record.ID)
	delivery.ReportID, delivery.Effort = sessionID, request.Effort
	if state.Head != state.PhaseBase {
		if ctx.Err() != nil {
			return context.Cause(ctx)
		}
		if err := requirePendingHost(repo.Root, record); err != nil {
			return err
		}
		// Move only HEAD, as with a soft reset. Comparing the old HEAD
		// protects a phase commit published by a different controller.
		if err := gitstore.CASRef(repo.Root, "HEAD", state.Head, state.PhaseBase); err != nil {
			return err
		}
		delivery.Reset = true
	}
	return history.save(repo)
}

func closeKnownHostDelivery(repo gitstore.Repository, record workflow.InvocationRecord, history hostHistory, delivery *hostDeliveryState) error {
	if record.Status == workflow.InvocationPending {
		return nil
	}
	if delivery == nil {
		return closeHostPayload(repo, record)
	}
	closed := delivery.Closed
	if err := delivery.close(repo, record); err != nil {
		return err
	}
	if delivery.Closed != closed {
		return history.save(repo)
	}
	return nil
}

func hostSettlement(repo gitstore.Repository, record workflow.InvocationRecord, metadata hostPayloadMetadata, delivery *hostDeliveryState) model.HostSettlement {
	result := model.HostSettlement{InvocationID: record.ID, Status: record.Status, AttemptsRemaining: record.AttemptsRemaining,
		NextAction: model.ActionStop}
	if delivery != nil && delivery.Reset {
		result.Diagnostics = append(result.Diagnostics, workerResetWarning(record.Change, record.Phase))
	}
	switch record.Status {
	case workflow.InvocationPending, workflow.InvocationCompleting:
		result.NextAction = model.ActionWait
	case workflow.InvocationInterrupted:
		result.NextAction = model.ActionCancel
	case workflow.InvocationExpired, workflow.InvocationCancelled:
		result.NeedsStopReport = delivery == nil || !delivery.Closed || delivery.NeedsStop
	}
	checked := record.Outcome
	if record.Status != workflow.InvocationConsumed || checked == nil {
		return result
	}
	outcome := model.PhaseOutcome{
		Change: record.Change, Run: record.Run, Phase: record.Phase, Alias: record.AgentAlias,
		Attempt: record.Attempt, ClaimOID: checked.State.ClaimOID, Action: model.ActionStop, Kind: model.OutcomeStepFailure,
		Transport: project.PromptFile, ContextMode: metadata.ContextMode, PromptBytes: metadata.PromptBytes,
	}
	if delivery != nil {
		outcome.ContextMode, outcome.PromptBytes = delivery.Mode, delivery.PromptBytes
	}
	switch checked.Disposition {
	case workflow.InvocationAdvanced:
		outcome.Kind, outcome.Action = model.OutcomeSuccess, model.ActionAdvance
		if checked.State.Phase == "applied" {
			outcome.Action = model.ActionApplied
		}
	case workflow.InvocationBlocked:
		outcome.Action = model.ActionBlocked
		outcome.SavedRef = hostedBlockRef(repo.Root, record, *checked)
	case workflow.InvocationVerificationFailed:
		outcome.Kind = model.OutcomeVerificationFailure
		if record.AttemptsRemaining > 0 {
			outcome.Action = model.ActionRetry
		}
	case workflow.InvocationHostFailed:
		outcome.Kind = hostFailureKind(record.Host)
	}
	if measured := verificationRecord(outcome, checked.Result); measured != nil {
		report := path.Join(".fireweed/runs", record.Run, record.Phase, "costs.json")
		if info, err := os.Lstat(workspace.Path(repo.Root, report)); err == nil && info.Mode().IsRegular() {
			measured.ReportPath = report
		}
		outcome.Verification = measured
	}
	for _, diagnostic := range slices.Concat(checked.State.Diagnostics, checked.Diagnostics) {
		if !slices.Contains(result.Diagnostics, diagnostic) {
			result.Diagnostics = append(result.Diagnostics, diagnostic)
		}
	}
	if checked.Failure != nil && checked.Failure.Code != "" && !slices.Contains(result.Diagnostics, *checked.Failure) {
		result.Diagnostics = append(result.Diagnostics, *checked.Failure)
	}
	result.Outcome, result.NextAction = &outcome, outcome.Action
	return result
}

func hostFailureKind(report *workflow.InvocationHostReport) model.OutcomeKind {
	if report != nil {
		switch kind := model.OutcomeKind(report.Termination); kind {
		case model.OutcomeLaunchFailure, model.OutcomeExitFailure, model.OutcomeCanceled, model.OutcomeTimeout, model.OutcomeUsageLimit:
			return kind
		}
	}
	return model.OutcomeExitFailure
}

func hostedBlockRef(root string, record workflow.InvocationRecord, outcome workflow.FinishInvocationResult) string {
	if outcome.PendingChallenge != nil {
		return outcome.PendingChallenge.AttemptRef
	}
	// A lifecycle block retains a separate attempt with the held phase base
	// as its parent. Use the retained refs even after an identical replay.
	ctx := context.Background()
	state := outcome.State
	for _, ref := range attemptRefs(ctx, state) {
		parent, err := workspace.Git(ctx, root, "rev-parse", "--verify", ref+"^")
		if err == nil && strings.TrimSpace(parent) == record.PhaseBase {
			return ref
		}
	}
	return ""
}

func blockHostExhaustion(state workflow.State, failure *project.Diagnostic) error {
	cause := fmt.Errorf("%s hosted attempt allowance exhausted", state.Phase)
	var primary error = cause
	if failure != nil {
		detail := errors.New(failure.Message)
		if failure.Code != "" {
			detail = contracts.CodedError{Code: failure.Code, Subject: failure.Path, Cause: detail}
		}
		primary = fmt.Errorf("%v: %w", cause, detail)
	}
	block, err := workflow.Block(workflow.BlockRequest{Root: state.Snapshot.Root, Change: state.Change.Path, Reason: primary.Error()})
	if block.AttemptRef != "" {
		primary = fmt.Errorf("%w (saved attempt %s)", primary, block.AttemptRef)
	}
	return policy.WithSecondary(primary, err)
}
