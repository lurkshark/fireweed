package next

import (
	"context"
	"math"
	"time"

	"github.com/lurkshark/fireweed/packages/contracts"
	"github.com/lurkshark/fireweed/packages/gitstore"
	"github.com/lurkshark/fireweed/packages/project"
	"github.com/lurkshark/fireweed/packages/runner/internal/policy"
	"github.com/lurkshark/fireweed/packages/runner/model"
	"github.com/lurkshark/fireweed/packages/workflow"
)

func RunCommandAudit(ctx context.Context, request model.CommandAuditRequest) (model.HostSettlement, error) {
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

	history, err := readHostHistory(repo)
	if err != nil {
		return empty, err
	}
	if result, err := resumePublishedHostBlock(repo, history); err != nil {
		return result, err
	}
	state, err := delegatedState(repo.Root, request.Change)
	if err != nil {
		return empty, err
	}
	if err := requireApproval(ctx, state.Snapshot, state.Change.Path); err != nil {
		return empty, err
	}
	if err := history.reconcile(repo, ""); err != nil {
		return empty, err
	}
	if active, found, err := workflow.Invocation(repo.Root, ""); err != nil {
		return empty, err
	} else if found {
		return empty, hostUnavailable(active)
	}
	retry, err := hostRetry(repo, state, history)
	if err != nil {
		return empty, err
	}
	if result, err := resumeHostExhaustion(repo, state, history, retry); err != nil {
		return result, err
	}
	if state.Phase != "audit" {
		return empty, hostPrecondition(state.Change.Path, "command audit requires a held audit phase")
	}
	config := state.Snapshot.Config
	host, err := project.ResolveHostPolicy(config)
	if err != nil {
		return empty, err
	}
	if !host.Enabled || host.AuditDelivery != project.AuditCommand {
		return empty, hostPrecondition("agent.host.audit", "command audit is unavailable in the approved delegation mode. Check the approved audit configuration")
	}
	profile, err := project.ResolveAgentProfile(config, "audit", "")
	if err != nil {
		return empty, err
	}
	promptPolicy, err := policy.PromptPolicy(config)
	if err != nil {
		return empty, err
	}
	timeout, err := policy.Timeout(config, request.Timeout)
	if err != nil {
		return empty, err
	}
	input, err := prepareAuditInput(state, promptPolicy.Mode)
	if err != nil {
		return empty, err
	}
	feedback, repair, err := auditRetry(repo, state, retry)
	if err != nil {
		return empty, err
	}
	prompt := auditPrompt(input.prompt, feedback, repair)
	if err := promptPolicy.CheckSize(state.Phase, len(prompt)); err != nil {
		return empty, err
	}
	if ctx.Err() != nil {
		return empty, context.Cause(ctx)
	}

	metadata := hostPayloadMetadata{Command: true, ContextMode: promptPolicy.Mode, PromptBytes: len(prompt)}
	if repair != nil {
		metadata.AuditRepair = repair.Findings
	}
	// The command has its own timeout. Leave time on the reservation to
	// clean up and record its terminal result even when it uses that bound.
	const settlementTime = 30 * time.Second
	lifetime := min(timeout, time.Duration(math.MaxInt64)-settlementTime) + settlementTime
	record, _, err := reserveHostInvocation(repo, state, host.Auditor, metadata, prompt, retry, lifetime)
	if err != nil {
		return empty, err
	}
	history = append(history, hostDeliveryState{
		ID: record.ID, PhaseBase: record.PhaseBase, Mode: promptPolicy.Mode, PromptBytes: len(prompt),
		Command: &commandAuditOutcome{Transport: profile.Transport},
	})
	if err := history.save(repo); err != nil {
		return empty, policy.WithSecondary(err, workflow.CancelInvocation(repo.Root, record.ID))
	}

	agent, invoked, agentErr, stepErr := runAudit(ctx, state, model.AgentRequest{
		Snapshot: state.Snapshot, Role: "audit", Bin: request.Bin, Timeout: timeout,
		LogRoot: repo.Root, Run: state.Run, Phase: state.Phase, Attempt: record.Attempt,
	}, promptPolicy, input, prompt, repair)
	outcome := phaseOutcome(state, record.Attempt, agent, promptPolicy.Mode)
	if invoked {
		history.find(record.ID).Command = &commandAuditOutcome{
			Transport: outcome.Transport, ExitCode: outcome.ExitCode, LogPath: outcome.LogPath,
		}
	}
	// Record safe process metadata before the workflow publishes a phase.
	journalErr := history.save(repo)
	finish := hostFinishRequest(repo.Root, record, request.Bin, workflow.InvocationHostReport{})
	finishCtx := ctx
	var primary error
	code, _, _ := contracts.ErrorCode(stepErr)
	switch {
	case ctx.Err() != nil:
		finish.Host.Termination = string(interruptionKind(ctx))
		primary = policy.WithSecondary(context.Cause(ctx), stepErr)
	case agentErr != nil:
		finish.Host.Termination = string(agent.Kind)
		if agent.Kind == model.OutcomeSuccess {
			finish.Host.Termination = string(model.OutcomeStepFailure)
		}
		primary = policy.WithSecondary(stepErr, agentErr)
	case code == "P09":
		finish.Host.Succeeded = true
		finish.AuditBody = rejectedAuditBody(state.Change.Document.Body, stepErr.Error())
	case stepErr != nil:
		finish.Host.Termination = string(model.OutcomeStepFailure)
		primary = stepErr
	default:
		finish.Host.Succeeded = true
	}
	if !finish.Host.Succeeded {
		// The child has exited. Cancellation must still record its outcome.
		finishCtx = context.WithoutCancel(ctx)
	}
	checked, finishErr := workflow.FinishInvocation(finishCtx, finish)
	failed := checked.Disposition == workflow.InvocationVerificationFailed
	return recordHostSettlement(repo, record.ID, metadata, history, failed, policy.WithSecondary(policy.WithSecondary(primary, finishErr), journalErr))
}

type commandAuditOutcome struct {
	Transport project.PromptTransport
	ExitCode  *int
	LogPath   string
}
