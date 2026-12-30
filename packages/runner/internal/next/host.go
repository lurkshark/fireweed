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

const (
	strictAuditMode  = "strict"
	trustedAuditMode = "trusted"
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
	if _, err := resumePublishedHostBlock(repo, history); err != nil {
		return result, err
	}
	var record workflow.InvocationRecord
	if request.InvocationID != "" {
		record, err = lookupHost(repo.Root, request.InvocationID)
		if err != nil {
			return result, err
		}
		if record.Status != workflow.InvocationPending {
			closeErr := closeKnownHostDelivery(repo, record, history, history.find(record.ID))
			if exhaustedVerification(record) {
				if state, err := delegatedState(repo.Root, request.Change); err == nil {
					if _, err := resumeHostExhaustion(repo, state, history, record); err != nil {
						return result, policy.WithSecondary(err, closeErr)
					}
				}
			}
			return result, policy.WithSecondary(hostUnavailable(record), closeErr)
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
	state, err := delegatedState(repo.Root, request.Change)
	if err != nil {
		return result, err
	}
	if err := requireApproval(ctx, state.Snapshot, state.Change.Path); err != nil {
		return result, err
	}
	var retry workflow.InvocationRecord
	if record.ID == "" {
		retry, err = hostRetry(repo, state, history)
		if err != nil {
			return result, err
		}
		if _, err := resumeHostExhaustion(repo, state, history, retry); err != nil {
			return result, err
		}
	}
	role, auditMode, err := hostedRolePolicy(state, request.Capabilities)
	if err != nil {
		return result, err
	}
	promptPolicy, err := policy.PromptPolicy(state.Snapshot.Config)
	if err != nil {
		return result, err
	}
	if state.Phase == "audit" {
		promptPolicy.Mode = "full"
	}
	if record.ID != "" {
		delivery, err := recoverHost(ctx, repo, state, role, promptPolicy.Mode, auditMode, request, record)
		if err != nil {
			return result, err
		}
		if err := history.remember(repo, record, promptPolicy.Mode, delivery.Envelope.PromptBytes); err != nil {
			return result, err
		}
		return delivery, nil
	}

	if request.RetryOf != "" && request.RetryOf != retry.ID {
		return result, hostPrecondition(state.Change.Path, "retry requires the latest settled verification failure for this held phase")
	}
	metadata := hostPayloadMetadata{
		RetryOf: retry.ID, ContextMode: promptPolicy.Mode, Model: role.Model, Effort: role.Effort,
	}
	var prompt string
	if state.Phase == "audit" {
		input, err := prepareAuditInput(state, promptPolicy.Mode)
		if err != nil {
			return result, err
		}
		feedback, repair, err := auditRetry(repo, state, retry)
		if err != nil {
			return result, err
		}
		if repair != nil {
			metadata.AuditRepair = repair.Findings
		}
		metadata.Protected = hostDigest([]byte(input.prompt))
		prompt = auditPrompt(input.prompt+hostAuditInstructions(auditMode), feedback, repair)
		metadata.BaseBytes = len(prompt)
	} else {
		protected, err := hostProtectedInputs(state)
		if err != nil {
			return result, err
		}
		base, feedback, err := hostPrompt(repo, state, retry, promptPolicy.Mode)
		if err != nil {
			return result, err
		}
		metadata.Protected, metadata.BaseBytes = protected, len(base)
		prompt = base + feedback
	}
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
	record, payload, err := reserveHostInvocation(repo, state, role, metadata, prompt, retry, timeout)
	if err != nil {
		return result, err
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
	return hostDelivery(record, role, promptPolicy.Mode, auditMode, request.Capabilities, payload, len(prompt)), nil
}

func reserveHostInvocation(repo gitstore.Repository, state workflow.State, role project.HostRole, metadata hostPayloadMetadata, prompt string, retry workflow.InvocationRecord, timeout time.Duration) (workflow.InvocationRecord, string, error) {
	promptID, payload, discard, err := saveHostPayload(repo, metadata, prompt)
	if err != nil {
		return workflow.InvocationRecord{}, "", err
	}
	record, err := workflow.ReserveInvocation(workflow.ReserveInvocationRequest{
		Root: repo.Root, Change: state.Change.Path, ClaimOID: state.ClaimOID,
		Role: delegatedRole(state.Phase), AgentAlias: role.Alias, PromptID: promptID,
		AttemptLimit: policy.Attempts(state.Snapshot.Config), Timeout: timeout,
	})
	if err != nil {
		cleanup := discard()
		// Workflow owns the persistent allowance and reopening after Recover.
		if code, _, _ := contracts.ErrorCode(err); code == "P01" && err.Error() == state.Phase+" invocation allowance exhausted" {
			var failure *project.Diagnostic
			if retry.Outcome != nil {
				failure = retry.Outcome.Failure
			}
			err = blockHostExhaustion(state, failure)
		}
		return record, "", policy.WithSecondary(err, cleanup)
	}
	return record, payload, nil
}

func delegatedRole(phase string) string {
	if phase == "audit" {
		return "audit"
	}
	return "worker"
}

func delegatedState(root, change string) (workflow.State, error) {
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
	if state.Phase != "evals" && state.Phase != "impl" && state.Phase != "audit" {
		return state, hostPrecondition(state.Change.Path, "delegation does not support phase %s. Use Next", state.Phase)
	}
	return state, nil
}

func hostedRolePolicy(state workflow.State, capabilities model.HostCapabilities) (project.HostRole, string, error) {
	config := state.Snapshot.Config
	host, err := project.ResolveHostPolicy(config)
	if err != nil {
		return project.HostRole{}, "", err
	}
	if !host.Enabled {
		return project.HostRole{}, "", hostPrecondition("agent.host.worker", "delegation is disabled. Enable agent.host.worker in the approved configuration or use Next")
	}
	role := host.Worker
	setting := "agent.host.worker"
	var auditMode string
	if state.Phase == "audit" {
		setting = "agent.host.audit"
		role = host.Auditor
		switch host.AuditDelivery {
		case project.AuditCommand:
			return role, "", hostPrecondition(setting, "the approved delegation requires command audit. Use RunCommandAudit")
		case project.AuditToolFree:
			if !capabilities.ToolsDisabled || !capabilities.FilesystemDisabled {
				return role, "", hostPrecondition(setting, "strict audit requires enforced absence of tools and filesystem access. Choose a host that enforces both")
			}
			auditMode = strictAuditMode
		case project.AuditTrusted:
			auditMode = trustedAuditMode
		default:
			return role, "", hostPrecondition(setting, "audit delivery is disabled. Check the approved audit configuration")
		}
	} else if err := checkWorkerPolicies(config); err != nil {
		return role, "", err
	}
	switch {
	case !capabilities.FreshHistory:
		return role, "", hostPrecondition(setting, "fresh history support is required. Choose a host that starts a fresh session per attempt")
	case state.Phase != "audit" && !capabilities.Cancellation:
		return role, "", hostPrecondition(setting, "cancellation support is required. Choose a host that can cancel a session")
	case role.Model != "" && !slices.Contains(capabilities.Models, role.Model):
		return role, "", hostPrecondition(setting+".model", "the host does not offer the required model %q. Choose a host that offers it", role.Model)
	case role.Effort != "" && !slices.Contains(capabilities.Efforts, role.Effort):
		return role, "", hostPrecondition(setting+".effort", "the host does not offer the required effort %q. Choose a host that offers it", role.Effort)
	}
	return role, auditMode, nil
}

func checkWorkerPolicies(config map[string]any) error {
	wrap, err := invoke.Strings(invoke.Mapping(config["agent"])["wrap"])
	if err != nil {
		return contracts.CodedError{Code: "C01", Subject: "agent.wrap", Cause: err}
	}
	build, err := project.ResolveBuildPolicy(config)
	if err != nil {
		return err
	}
	switch {
	case len(wrap) > 0:
		return hostPrecondition("agent.wrap", "hosted workers cannot enforce agent.wrap. Use Next to run the approved wrapper")
	case len(build.Env) > 0:
		return hostPrecondition("build.env", "hosted workers cannot enforce build.env. Use Next to apply the approved environment")
	case build.Cache != nil:
		return hostPrecondition("build.cache", "hosted workers cannot enforce build.cache. Use Next to use the approved cache")
	}
	return nil
}

func recoverHost(ctx context.Context, repo gitstore.Repository, state workflow.State, role project.HostRole, contextMode, auditMode string, request model.HostRequest, record workflow.InvocationRecord) (model.HostResult, error) {
	var result model.HostResult
	if !time.Now().Before(record.Deadline) {
		return result, hostPrecondition(state.Change.Path, "invocation %q is no longer pending. Inspect its status", record.ID)
	}
	if !matchesHostInvocation(state, record) || record.AgentAlias != role.Alias {
		return result, hostPrecondition(state.Change.Path, "invocation %q does not match the held phase. Inspect its status", record.ID)
	}
	metadata, prompt, payload, err := readHostPayload(repo, record, deliveryPrompt)
	if err != nil {
		return result, err
	}
	if request.RetryOf != "" && request.RetryOf != metadata.RetryOf {
		return result, hostPrecondition(state.Change.Path, "invocation %q is already pending. Reconnect to it or settle it before retrying", record.ID)
	}
	if err := checkHostInputs(state, metadata); err != nil {
		return result, err
	}
	if ctx.Err() != nil {
		return result, context.Cause(ctx)
	}
	// Check again after reading the inputs, which can take time on a large
	// checkout. Reconnection never calls ReserveInvocation.
	if err := requirePendingHost(repo.Root, record); err != nil {
		return result, err
	}
	return hostDelivery(record, role, contextMode, auditMode, request.Capabilities, payload, len(prompt)), nil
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

func matchesHostInvocation(state workflow.State, record workflow.InvocationRecord) bool {
	return sameHostSequence(state, record) && record.ClaimOID == state.ClaimOID
}

func sameHostSequence(state workflow.State, record workflow.InvocationRecord) bool {
	return record.Worktree == state.Snapshot.Root && record.Run == state.Run && record.Change == state.Change.Path &&
		record.Phase == state.Phase && record.Role == delegatedRole(state.Phase) && record.PhaseBase == state.PhaseBase
}

func hostRetry(repo gitstore.Repository, state workflow.State, history hostHistory) (workflow.InvocationRecord, error) {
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
		return record, nil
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

func checkHostInputs(state workflow.State, metadata hostPayloadMetadata) error {
	var protected string
	if state.Phase == "audit" {
		if err := checkHostZones(state); err != nil {
			return err
		}
		input, err := prepareAuditInput(state, "full")
		if err != nil {
			return err
		}
		protected = hostDigest([]byte(input.prompt))
	} else {
		var err error
		protected, err = hostProtectedInputs(state)
		if err != nil {
			return err
		}
	}
	if protected != metadata.Protected {
		return hostPrecondition(state.Change.Path, "protected %s inputs changed since dispatch. Restore the approved inputs and reconnect", delegatedRole(state.Phase))
	}
	return nil
}

func hostDelivery(record workflow.InvocationRecord, role project.HostRole, contextMode, auditMode string, declared model.HostCapabilities, payload string, size int) model.HostResult {
	declared.Models, declared.Efforts = slices.Clone(declared.Models), slices.Clone(declared.Efforts)
	var workspace string
	if record.Role == "worker" {
		workspace = record.Worktree
	}
	return model.HostResult{
		Envelope: model.HostEnvelope{
			InvocationID: record.ID, Run: record.Run, Change: record.Change, Phase: record.Phase,
			Role: record.Role, Attempt: record.Attempt, Workspace: workspace, Alias: record.AgentAlias,
			RequiredModel: role.Model, RequiredEffort: role.Effort, ContextMode: contextMode, AuditMode: auditMode, PromptBytes: size,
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
