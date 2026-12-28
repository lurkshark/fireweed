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
	var record workflow.InvocationRecord
	var found bool
	if request.InvocationID != "" {
		var err error
		record, found, err = workflow.Invocation(request.Root, request.InvocationID)
		if err != nil {
			return result, err
		}
		if !found {
			return result, hostPrecondition(request.Change, "unknown hosted invocation %q", request.InvocationID)
		}
		if record.Status != workflow.InvocationPending {
			return result, hostPrecondition(record.Change, "invocation %q is %s. Inspect its status", record.ID, record.Status)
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
	if request.InvocationID == "" {
		record, found, err = workflow.Invocation(state.Snapshot.Root, "")
		if err != nil {
			return result, err
		}
	}
	repo, err := gitstore.Inspect(state.Snapshot.Root)
	if err != nil {
		return result, err
	}
	if found {
		if record.Status != workflow.InvocationPending {
			return result, hostPrecondition(record.Change, "invocation %q is %s. Inspect its status", record.ID, record.Status)
		}
		return recoverHost(ctx, repo, state, role, promptPolicy, request, record)
	}

	protected, err := hostProtectedInputs(state)
	if err != nil {
		return result, err
	}
	base, feedback, err := hostPrompt(repo, state, request.RetryOf, promptPolicy.Mode)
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
	metadata := hostPayloadMetadata{BaseBytes: len(base), Protected: protected, RetryOf: request.RetryOf}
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
		return result, policy.WithSecondary(err, discard())
	}
	// The ledger now owns the payload reference. Keep it even if this call
	// is interrupted before the coordinator receives the reply.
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
	metadata, prompt, payload, err := readHostPayload(repo, record)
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
	return record.Worktree == state.Snapshot.Root && record.Run == state.Run && record.Change == state.Change.Path &&
		record.Phase == state.Phase && record.Role == "worker" && record.ClaimOID == state.ClaimOID && record.PhaseBase == state.PhaseBase
}

func hostPrompt(repo gitstore.Repository, state workflow.State, retryOf, mode string) (base, feedback string, err error) {
	if retryOf == "" {
		context, err := workflow.Context(repo.Root, state.Change.Path, mode == "full")
		if err != nil {
			return "", "", err
		}
		return context + hostZones(state), "", nil
	}

	record, found, err := workflow.Invocation(repo.Root, retryOf)
	if err != nil {
		return "", "", err
	}
	if !found || !matchesHostedWorker(state, record) || record.Status != workflow.InvocationConsumed ||
		record.Outcome == nil || record.Outcome.Disposition != workflow.InvocationVerificationFailed || record.Outcome.Failure == nil {
		return "", "", hostPrecondition(state.Change.Path, "retry requires a settled verification failure for this held worker phase")
	}
	metadata, prompt, _, err := readHostPayload(repo, record)
	if err != nil {
		return "", "", err
	}
	return prompt[:metadata.BaseBytes], verificationFeedback(record.Outcome.Result, errors.New(record.Outcome.Failure.Message)), nil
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
