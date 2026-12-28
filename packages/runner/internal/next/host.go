package next

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/lurkshark/fireweed/packages/contracts"
	"github.com/lurkshark/fireweed/packages/gitstore"
	"github.com/lurkshark/fireweed/packages/project"
	"github.com/lurkshark/fireweed/packages/runner/internal/invoke"
	"github.com/lurkshark/fireweed/packages/runner/internal/policy"
	"github.com/lurkshark/fireweed/packages/runner/model"
	"github.com/lurkshark/fireweed/packages/workflow"
)

func RequestHost(ctx context.Context, request model.HostRequest) (model.HostResult, error) {
	var result model.HostResult
	if ctx.Err() != nil {
		return result, context.Cause(ctx)
	}
	repo, err := gitstore.Inspect(request.Root)
	if err != nil {
		return result, err
	}
	unlock, err := lockHostWorktree(repo)
	if err != nil {
		return result, err
	}
	defer unlock()
	history, err := readHostHistory(repo)
	if err != nil {
		return result, err
	}
	var record workflow.InvocationRecord
	if request.InvocationID != "" {
		record, err = lookupHost(repo.Root, request.InvocationID)
		if err != nil {
			return result, err
		}
		if record.Status != workflow.InvocationPending {
			err := closeKnownHostDelivery(repo, record, history, history.find(record.ID))
			return result, policy.WithSecondary(hostUnavailable(record), err)
		}
	}
	if err := history.reconcile(repo, request.StoppedInvocationID); err != nil {
		return result, err
	}
	if request.InvocationID == "" {
		record, _, err = workflow.Invocation(repo.Root, "")
		if err != nil {
			return result, err
		}
		if record.ID != "" && record.Status != workflow.InvocationPending {
			return result, hostUnavailable(record)
		}
	}
	state, err := hostedWorkerState(request.Root, request.Change)
	if err != nil {
		return result, err
	}
	if err := requireApproval(ctx, state.Snapshot, state.Change.Path); err != nil {
		return result, err
	}
	role, err := hostedWorkerPolicy(state.Snapshot.Config, request.Capabilities)
	if err != nil {
		return result, err
	}
	promptPolicy, err := policy.PromptPolicy(state.Snapshot.Config)
	if err != nil {
		return result, err
	}
	if record.ID != "" {
		delivery, err := recoverHost(ctx, repo, state, role, promptPolicy, request, record)
		if err != nil {
			return result, err
		}
		if err := history.remember(repo, record, promptPolicy.Mode, delivery.Envelope.PromptBytes); err != nil {
			return result, err
		}
		return delivery, nil
	}

	protected, err := hostProtectedInputs(state)
	if err != nil {
		return result, err
	}
	retry, err := hostRetry(repo, state, history, request.RetryOf)
	if err != nil {
		return result, err
	}
	base, feedback, err := hostPrompt(repo, state, retry, promptPolicy.Mode)
	if err != nil {
		return result, err
	}
	prompt := base + feedback
	if err := promptPolicy.CheckSize(state.Phase, len(prompt)); err != nil {
		return result, err
	}
	if !utf8.ValidString(prompt) {
		return result, hostPrecondition(state.Change.Path, "%s prompt must be valid UTF-8. Correct the input encoding and retry", state.Phase)
	}
	timeout, err := policy.Timeout(state.Snapshot.Config, 0)
	if err != nil {
		return result, err
	}
	if ctx.Err() != nil {
		return result, context.Cause(ctx)
	}
	metadata := hostPayloadMetadata{
		BaseBytes: len(base), Protected: protected, RetryOf: retry.ID, ContextMode: promptPolicy.Mode,
		Model: role.Model, Effort: role.Effort,
	}
	promptID, payload, discard, err := saveHostPayload(repo, metadata, prompt)
	if err != nil {
		return result, err
	}
	record, err = workflow.ReserveInvocation(workflow.ReserveInvocationRequest{
		Root: repo.Root, Change: state.Change.Path, ClaimOID: state.ClaimOID,
		Role: "worker", AgentAlias: role.Alias, PromptID: promptID,
		AttemptLimit: policy.Attempts(state.Snapshot.Config), Timeout: timeout,
	})
	if err != nil {
		cleanup := discard()
		// Workflow checks the persistent allowance, including audit returns
		// and any reopening by Recover.
		if code, _, _ := contracts.ErrorCode(err); code == "P01" && err.Error() == state.Phase+" invocation allowance exhausted" {
			var failure *project.Diagnostic
			if retry.Outcome != nil {
				failure = retry.Outcome.Failure
			}
			err = blockHostExhaustion(state, failure)
		}
		return result, policy.WithSecondary(err, cleanup)
	}
	if err := history.remember(repo, record, promptPolicy.Mode, len(prompt)); err != nil {
		return result, err
	}
	if ctx.Err() != nil {
		return result, context.Cause(ctx)
	}
	if err := requirePendingHost(repo.Root, record); err != nil {
		return result, err
	}
	return hostDelivery(record, role, promptPolicy.Mode, request.Capabilities, payload, len(prompt)), nil
}

func hostedWorkerState(root, change string) (workflow.State, error) {
	state, err := workflow.Current(root, change)
	if err != nil {
		if code, _, _ := contracts.ErrorCode(err); code == "P06" {
			pending, replayErr := workflow.PendingReplay(root, change)
			if replayErr != nil {
				return state, replayErr
			}
			if pending != nil {
				return state, hostPrecondition(change, "implementation is awaiting replay. Use Next to resume it")
			}
			if _, reviewErr := workflow.SavedChallenge(root, change); reviewErr == nil {
				return state, hostPrecondition(change, "a challenge is awaiting review. Use ReviewChallenge")
			}
		}
		return state, err
	}
	if _, correcting := state.Change.Document.Frontmatter["eval_correction"]; correcting {
		return state, hostPrecondition(state.Change.Path, "a reviewed eval correction is pending. Use Next")
	}
	if state.Phase != "evals" && state.Phase != "impl" {
		return state, hostPrecondition(state.Change.Path, "hosted worker delivery does not support phase %s. Use Next", state.Phase)
	}
	return state, nil
}

func hostedWorkerPolicy(config map[string]any, capabilities model.HostCapabilities) (project.HostRole, error) {
	host, err := project.ResolveHostPolicy(config)
	role := host.Worker
	if err != nil {
		return role, err
	}
	if !host.Enabled {
		return role, hostPrecondition("agent.host.worker", "worker delegation is disabled. Enable agent.host.worker in the approved configuration or use Next")
	}
	wrap, err := invoke.Strings(invoke.Mapping(config["agent"])["wrap"])
	if err != nil {
		return role, contracts.CodedError{Code: "C01", Subject: "agent.wrap", Cause: err}
	}
	build, err := project.ResolveBuildPolicy(config)
	if err != nil {
		return role, err
	}
	switch {
	case len(wrap) > 0:
		return role, hostPrecondition("agent.wrap", "hosted workers cannot enforce agent.wrap. Use Next to run the approved wrapper")
	case len(build.Env) > 0:
		return role, hostPrecondition("build.env", "hosted workers cannot enforce build.env. Use Next to apply the approved environment")
	case build.Cache != nil:
		return role, hostPrecondition("build.cache", "hosted workers cannot enforce build.cache. Use Next to use the approved cache")
	case !capabilities.FreshHistory:
		return role, hostPrecondition("agent.host.worker", "fresh history support is required. Choose a host that starts a fresh session per attempt")
	case !capabilities.Cancellation:
		return role, hostPrecondition("agent.host.worker", "cancellation support is required. Choose a host that can cancel a worker")
	case role.Model != "" && !slices.Contains(capabilities.Models, role.Model):
		return role, hostPrecondition("agent.host.worker.model", "the host does not offer the required model %q. Choose a host that offers it", role.Model)
	case role.Effort != "" && !slices.Contains(capabilities.Efforts, role.Effort):
		return role, hostPrecondition("agent.host.worker.effort", "the host does not offer the required effort %q. Choose a host that offers it", role.Effort)
	}
	return role, nil
}

func recoverHost(ctx context.Context, repo gitstore.Repository, state workflow.State, role project.HostRole, promptPolicy policy.Prompt, request model.HostRequest, record workflow.InvocationRecord) (model.HostResult, error) {
	var result model.HostResult
	if !time.Now().Before(record.Deadline) {
		return result, hostPrecondition(state.Change.Path, "invocation %q is no longer pending. Inspect its status", record.ID)
	}
	if !matchesHostedWorker(state, record) || record.AgentAlias != role.Alias {
		return result, hostPrecondition(state.Change.Path, "invocation %q does not match the held worker phase. Inspect its status", record.ID)
	}
	metadata, prompt, payload, err := readHostPayload(repo, record, deliveryPrompt)
	if err != nil {
		return result, err
	}
	if request.RetryOf != "" && request.RetryOf != metadata.RetryOf {
		return result, hostPrecondition(state.Change.Path, "invocation %q is already pending. Reconnect to it or settle it before retrying", record.ID)
	}
	protected, err := hostProtectedInputs(state)
	if err != nil {
		return result, err
	}
	if protected != metadata.Protected {
		return result, hostPrecondition(state.Change.Path, "protected worker inputs changed since dispatch. Restore the approved inputs and reconnect")
	}
	if ctx.Err() != nil {
		return result, context.Cause(ctx)
	}
	// Check again after reading the inputs, which can take time on a large
	// checkout. Reconnection never calls ReserveInvocation.
	if err := requirePendingHost(repo.Root, record); err != nil {
		return result, err
	}
	return hostDelivery(record, role, promptPolicy.Mode, request.Capabilities, payload, len(prompt)), nil
}

func requirePendingHost(root string, record workflow.InvocationRecord) error {
	current, found, err := workflow.Invocation(root, record.ID)
	if err != nil {
		return err
	}
	if !found || current.Status != workflow.InvocationPending {
		return hostPrecondition(record.Change, "invocation %q is no longer pending. Inspect its status", record.ID)
	}
	return nil
}

func matchesHostedWorker(state workflow.State, record workflow.InvocationRecord) bool {
	return sameHostSequence(state, record) && record.ClaimOID == state.ClaimOID
}

func sameHostSequence(state workflow.State, record workflow.InvocationRecord) bool {
	return record.Worktree == state.Snapshot.Root && record.Run == state.Run && record.Change == state.Change.Path &&
		record.Phase == state.Phase && record.Role == "worker" && record.PhaseBase == state.PhaseBase
}

func hostRetry(repo gitstore.Repository, state workflow.State, history hostHistory, retryOf string) (workflow.InvocationRecord, error) {
	for i := len(history) - 1; i >= 0; i-- {
		delivery := history[i]
		if delivery.PhaseBase != state.PhaseBase {
			continue
		}
		record, err := lookupHost(repo.Root, delivery.ID)
		if err != nil {
			return record, err
		}
		if !sameHostSequence(state, record) || record.Status != workflow.InvocationConsumed ||
			record.Outcome == nil || record.Outcome.Disposition != workflow.InvocationVerificationFailed || record.Outcome.Failure == nil {
			continue
		}
		if retryOf == "" || retryOf == record.ID {
			return record, nil
		}
		break
	}
	if retryOf != "" {
		return workflow.InvocationRecord{}, hostPrecondition(state.Change.Path, "retry requires the latest settled verification failure for this held worker phase")
	}
	return workflow.InvocationRecord{}, nil
}

func hostPrompt(repo gitstore.Repository, state workflow.State, retry workflow.InvocationRecord, mode string) (base, feedback string, err error) {
	if retry.ID == "" {
		context, err := workflow.Context(repo.Root, state.Change.Path, mode == "full")
		if err != nil {
			return "", "", err
		}
		return context + hostZones(state), "", nil
	}

	metadata, prompt, _, err := readHostPayload(repo, retry, retryPrompt)
	if err != nil {
		return "", "", err
	}
	return prompt[:metadata.BaseBytes], verificationFeedback(retry.Outcome.Result, errors.New(retry.Outcome.Failure.Message)), nil
}

func hostDelivery(record workflow.InvocationRecord, role project.HostRole, mode string, declared model.HostCapabilities, payload string, size int) model.HostResult {
	declared.Models, declared.Efforts = slices.Clone(declared.Models), slices.Clone(declared.Efforts)
	return model.HostResult{
		Envelope: model.HostEnvelope{
			InvocationID: record.ID, Run: record.Run, Change: record.Change, Phase: record.Phase,
			Role: record.Role, Attempt: record.Attempt, Workspace: record.Worktree, Alias: record.AgentAlias,
			RequiredModel: role.Model, RequiredEffort: role.Effort, ContextMode: mode, PromptBytes: size,
			Deadline: record.Deadline, PermittedOperations: []string{"status", "complete", "cancel"},
			Declared: declared, Checked: model.HostChecks{ApprovedChange: true, ProtectedInputs: true},
		},
		PayloadPath: payload,
	}
}

func hostPrecondition(subject, format string, args ...any) error {
	return contracts.CodedError{Code: "P01", Subject: subject, Cause: fmt.Errorf(format, args...)}
}

func hostUnavailable(record workflow.InvocationRecord) error {
	return hostPrecondition(record.Change, "invocation %q is %s. Inspect its status", record.ID, record.Status)
}
