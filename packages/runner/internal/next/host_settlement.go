package next

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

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
	if metadata.Command {
		return empty, hostPrecondition(record.Change, "invocation %q belongs to RunCommandAudit. Inspect its status", record.ID)
	}
	termination, err := validateHostReport(request, record, metadata)
	if err != nil {
		return empty, err
	}
	finish := hostFinishRequest(repo.Root, record, request.Bin, workflow.InvocationHostReport{
		Succeeded: request.Outcome == model.OutcomeSuccess, Session: request.Session,
		Model: request.Model, Termination: termination,
	})
	if request.Outcome == model.OutcomeSuccess && record.Role == "audit" {
		finish.AuditBody, err = hostedAuditBody(repo.Root, record, request.AuditReply, metadata.AuditRepair)
		if err != nil {
			return empty, err
		}
	}
	var held workflow.State
	if record.Status == workflow.InvocationPending {
		held, err = prepareHostCompletion(ctx, repo, record, request, metadata, &history)
		if err != nil {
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
	// Keep permitted failed edits for the next audit, including incomplete
	// findings. A rejected replacement is checked without writing to disk.
	failed := held.Run != "" && checked.Disposition == workflow.InvocationVerificationFailed
	if failed && record.Role == "audit" && record.AttemptsRemaining > 0 {
		finishErr = policy.WithSecondary(finishErr, retainVerificationAudit(held, checked))
	}
	return recordHostSettlement(repo, record.ID, metadata, history, failed, finishErr)
}

func retainVerificationAudit(held workflow.State, checked workflow.FinishInvocationResult) error {
	if checked.Failure == nil || checked.Failure.Code != "P09" {
		return nil
	}
	submitted := checked.State.Change.Document.Body
	body, _ := contracts.Section(submitted, "Audit")
	current, _ := contracts.Section(held.Change.Document.Body, "Audit")
	if body == current {
		return nil
	}
	_, err := contracts.ParseAudit(body)
	var missing *contracts.MissingAuditExplanationError
	if err == nil || errors.As(err, &missing) {
		return retainFailedAudit(held, submitted)
	}
	return nil
}

func hostFinishRequest(root string, record workflow.InvocationRecord, bin string, report workflow.InvocationHostReport) workflow.FinishInvocationRequest {
	return workflow.FinishInvocationRequest{
		Root: root, ID: record.ID, ClaimOID: record.ClaimOID, Role: record.Role,
		AgentAlias: record.AgentAlias, PromptID: record.PromptID, Bin: bin, Host: report,
	}
}

func recordHostSettlement(repo gitstore.Repository, id string, metadata hostPayloadMetadata, history hostHistory, finishBlock bool, finishErr error) (model.HostSettlement, error) {
	record, err := lookupHost(repo.Root, id)
	if err != nil {
		return model.HostSettlement{}, policy.WithSecondary(finishErr, err)
	}
	delivery := history.find(record.ID)
	closeErr := closeKnownHostDelivery(repo, record, history, delivery)
	if finishBlock && exhaustedVerification(record) {
		_, err = settleHostExhaustion(repo, record, history)
	}
	result := hostSettlement(repo, record, metadata, delivery)
	if exhaustedVerification(record) && result.NextAction == model.ActionBlocked && finishErr != nil {
		finishErr = fmt.Errorf("%w (saved attempt %s)", finishErr, result.Outcome.SavedRef)
	}
	return result, policy.WithSecondary(policy.WithSecondary(finishErr, err), closeErr)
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
	if err == nil && (!found || record.Role != delegatedRole(record.Phase) ||
		record.Phase != "evals" && record.Phase != "impl" && record.Phase != "audit") {
		err = hostPrecondition(id, "unknown delegated invocation %q", id)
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
	if request.AuditReply != "" && (record.Role != "audit" || request.Outcome != model.OutcomeSuccess) {
		return "", hostPrecondition(record.Change, "invocation %q accepts an Audit reply only for a successful auditor report", record.ID)
	}
	switch request.Outcome {
	case model.OutcomeSuccess:
		return "", nil
	case model.OutcomeLaunchFailure, model.OutcomeExitFailure, model.OutcomeCanceled, model.OutcomeTimeout, model.OutcomeUsageLimit:
		return string(request.Outcome), nil
	default:
		return "", hostPrecondition(record.Change, "invocation %q requires a terminal outcome", record.ID)
	}
}

func prepareHostCompletion(ctx context.Context, repo gitstore.Repository, record workflow.InvocationRecord, request model.CompleteHostRequest, metadata hostPayloadMetadata, history *hostHistory) (workflow.State, error) {
	state, err := workflow.Current(repo.Root, "")
	if err != nil {
		return state, err
	}
	if !matchesHostInvocation(state, record) {
		return state, hostPrecondition(record.Change, "invocation %q no longer matches the held phase", record.ID)
	}
	if record.Role == "audit" {
		if err := checkHostInputs(state, metadata); err != nil {
			return state, err
		}
	}
	if state.Head != state.PhaseBase {
		_, err := workspace.Git(ctx, repo.Root, "merge-base", "--is-ancestor", state.PhaseBase, state.Head)
		if err != nil {
			var exit *exec.ExitError
			if errors.As(err, &exit) && exit.ExitCode() == 1 {
				return state, hostPrecondition(record.Change, "invocation %q HEAD does not descend from the phase base", record.ID)
			}
			return state, err
		}
	}
	if err := requirePendingHost(repo.Root, record); err != nil {
		return state, err
	}
	if err := history.remember(repo, record, metadata.ContextMode, metadata.PromptBytes); err != nil {
		return state, err
	}
	sessionID := hostDigest([]byte(request.Session))
	fresh, err := bindHostSession(repo, record.ID, sessionID)
	if err != nil {
		return state, err
	}
	if !fresh {
		return state, hostPrecondition(record.Change, "invocation %q requires a fresh host session", record.ID)
	}
	delivery := history.find(record.ID)
	delivery.ReportID, delivery.Effort = sessionID, request.Effort
	if state.Head != state.PhaseBase {
		if ctx.Err() != nil {
			return state, context.Cause(ctx)
		}
		if err := requirePendingHost(repo.Root, record); err != nil {
			return state, err
		}
		// Move only HEAD, as with a soft reset. Comparing the old HEAD
		// protects a phase commit published by a different controller.
		if err := gitstore.CASRef(repo.Root, "HEAD", state.Head, state.PhaseBase); err != nil {
			return state, err
		}
		delivery.Reset = true
	}
	return state, history.save(repo)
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
		result.NeedsStopReport = !metadata.Command && (delivery == nil || delivery.Command == nil && (!delivery.Closed || delivery.NeedsStop))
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
		if command := delivery.Command; command != nil {
			outcome.Transport, outcome.ExitCode, outcome.LogPath = command.Transport, command.ExitCode, command.LogPath
		}
	}
	switch checked.Disposition {
	case workflow.InvocationAdvanced:
		outcome.Kind, outcome.Action = model.OutcomeSuccess, model.ActionAdvance
		switch {
		case record.Role == "audit" && checked.State.Phase == "evals":
			outcome.Kind, outcome.Action = model.OutcomeAuditFindings, model.ActionReturnToEvals
		case checked.State.Phase == "applied":
			outcome.Action = model.ActionApplied
		}
	case workflow.InvocationBlocked:
		if record.Role == "audit" {
			outcome.Kind = model.OutcomeAuditFindings
		}
		outcome.Action = model.ActionBlocked
		outcome.SavedRef = hostedBlockRef(repo.Root, record, *checked)
	case workflow.InvocationVerificationFailed:
		outcome.Kind = model.OutcomeVerificationFailure
		if record.AttemptsRemaining > 0 {
			outcome.Action = model.ActionRetry
		} else if ref := publishedHostExhaustion(repo, record, delivery); ref != "" {
			outcome.Action, outcome.SavedRef, outcome.ClaimOID = model.ActionBlocked, ref, ""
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
	if checked.Failure != nil && (checked.Failure.Code != "" || outcome.Action == model.ActionBlocked) && !slices.Contains(result.Diagnostics, *checked.Failure) {
		result.Diagnostics = append(result.Diagnostics, *checked.Failure)
	}
	result.Outcome, result.NextAction = &outcome, outcome.Action
	return result
}

func hostFailureKind(report *workflow.InvocationHostReport) model.OutcomeKind {
	if report != nil {
		switch kind := model.OutcomeKind(report.Termination); kind {
		case model.OutcomeLaunchFailure, model.OutcomeExitFailure, model.OutcomeCanceled, model.OutcomeTimeout, model.OutcomeUsageLimit, model.OutcomeStepFailure:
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

// The workflow settlement is durable before Block runs. Keep the attempt
// identity in the delivery journal and recognize a publication that beat it.
type hostExhaustion struct {
	PriorRefs []string
	IndexID   string
	SavedRef  string
}

func exhaustedVerification(record workflow.InvocationRecord) bool {
	return record.Status == workflow.InvocationConsumed && record.AttemptsRemaining == 0 &&
		record.Outcome != nil && record.Outcome.Disposition == workflow.InvocationVerificationFailed
}

func hostBlockReason(record workflow.InvocationRecord) string {
	return fmt.Sprintf("%s (invocation %s)", hostExhaustionError(record.Phase, record.Outcome.Failure), record.ID)
}

func publishedHostExhaustion(repo gitstore.Repository, record workflow.InvocationRecord, delivery *hostDeliveryState) string {
	if delivery == nil || delivery.Exhaustion == nil {
		return ""
	}
	block := delivery.Exhaustion
	if block.SavedRef != "" {
		return block.SavedRef
	}
	return findHostBlock(repo, record, block)
}

func findHostBlock(repo gitstore.Repository, record workflow.InvocationRecord, block *hostExhaustion) string {
	if repo.Head == record.PhaseBase {
		return ""
	}
	data, err := gitstore.ReadAt(repo.Root, repo.Head, record.Change)
	if err != nil {
		return ""
	}
	doc, err := contracts.ParseDocument(string(data))
	if err != nil || doc.Frontmatter["blocked"] != hostBlockReason(record) {
		return ""
	}
	ctx := context.Background()
	for _, ref := range attemptRefs(ctx, record.Outcome.State) {
		if slices.Contains(block.PriorRefs, ref) {
			continue
		}
		parent, err := workspace.Git(ctx, repo.Root, "rev-parse", "--verify", ref+"^")
		if err == nil && strings.TrimSpace(parent) == record.PhaseBase {
			return ref
		}
	}
	return ""
}

func settleHostExhaustion(repo gitstore.Repository, record workflow.InvocationRecord, history hostHistory) (string, error) {
	delivery := history.find(record.ID)
	state, err := workflow.Current(repo.Root, record.Change)
	if err != nil {
		return "", err
	}
	if !matchesHostInvocation(state, record) || state.Head != state.PhaseBase {
		return "", hostPrecondition(record.Change, "invocation %q no longer matches the held phase", record.ID)
	}
	if delivery == nil {
		return "", hostPrecondition(record.Change, "invocation %q has no local delivery record", record.ID)
	}
	if delivery.Command == nil && record.Role == "audit" {
		if err := retainVerificationAudit(state, *record.Outcome); err != nil {
			return "", err
		}
	}
	indexID, err := hostBlockIndexID(repo.Root)
	if err != nil {
		return "", err
	}
	delivery.Exhaustion = &hostExhaustion{PriorRefs: attemptRefs(context.Background(), state), IndexID: indexID}
	if err := history.save(repo); err != nil {
		return "", err
	}
	block, err := workflow.Block(workflow.BlockRequest{Root: repo.Root, Change: record.Change, Reason: hostBlockReason(record)})
	if err != nil {
		return block.AttemptRef, err
	}
	delivery.Exhaustion.SavedRef = block.AttemptRef
	return block.AttemptRef, history.save(repo)
}

func resumeHostExhaustion(repo gitstore.Repository, state workflow.State, history hostHistory, record workflow.InvocationRecord) (model.HostSettlement, error) {
	if !exhaustedVerification(record) || !matchesHostInvocation(state, record) {
		return model.HostSettlement{}, nil
	}
	ref, err := settleHostExhaustion(repo, record, history)
	primary := hostExhaustionError(record.Phase, record.Outcome.Failure)
	if ref != "" {
		primary = fmt.Errorf("%w (saved attempt %s)", primary, ref)
	}
	return hostSettlement(repo, record, hostPayloadMetadata{}, history.find(record.ID)), policy.WithSecondary(primary, err)
}

// Block publishes the attempt, block commit and claim release together, then
// restores the checkout. A lost reply after publication can leave that last
// operation pending even though there is no longer a held claim.
func resumePublishedHostBlock(repo gitstore.Repository, history hostHistory) (model.HostSettlement, error) {
	for i := len(history) - 1; i >= 0; i-- {
		delivery := &history[i]
		block := delivery.Exhaustion
		if block == nil || block.SavedRef != "" || delivery.PhaseBase == repo.Head {
			continue
		}
		record, err := lookupHost(repo.Root, delivery.ID)
		if err != nil {
			return model.HostSettlement{}, err
		}
		if !exhaustedVerification(record) {
			continue
		}
		ref := findHostBlock(repo, record, block)
		if ref == "" {
			continue
		}
		err = restoreHostBlock(repo, record, ref, block.IndexID)
		if err == nil {
			block.SavedRef = ref
			err = history.save(repo)
		}
		primary := fmt.Errorf("%w (saved attempt %s)", hostExhaustionError(record.Phase, record.Outcome.Failure), ref)
		return hostSettlement(repo, record, hostPayloadMetadata{}, delivery), policy.WithSecondary(primary, err)
	}
	return model.HostSettlement{}, nil
}

const hostBlockRunArtifacts = ":(exclude,top).fireweed/runs"

func hostBlockIndexID(root string) (string, error) {
	entries, err := workspace.Git(context.Background(), root, "ls-files", "--stage", "-z", "--", ".", hostBlockRunArtifacts)
	return hostDigest([]byte(entries)), err
}

func restoreHostBlock(repo gitstore.Repository, record workflow.InvocationRecord, savedRef, priorIndex string) error {
	ctx := context.Background()
	root, change := repo.Root, record.Change
	head, err := workspace.Git(ctx, root, "rev-parse", "HEAD", "HEAD^")
	if err != nil {
		return err
	}
	if !slices.Equal(strings.Fields(head), []string{repo.Head, record.PhaseBase}) {
		return hostPrecondition(change, "HEAD changed before the blocked checkout could be restored")
	}
	_, held, err := workflow.Approved(root)
	if err != nil {
		return err
	}
	if held {
		return hostPrecondition(change, "the blocked checkout now holds a claim")
	}
	index, err := hostBlockIndexID(root)
	if err != nil {
		return err
	}
	staged, err := workspace.Git(ctx, root, "diff", "--cached", "--name-only", "HEAD", "--", ".", hostBlockRunArtifacts)
	if err != nil {
		return err
	}
	if staged != "" && index != priorIndex {
		return hostPrecondition(change, "the index changed before the blocked checkout could be restored")
	}

	// Capture the live tree in a temporary index. Every file must match either
	// the saved work or the block commit before restoring over it.
	dir, err := os.MkdirTemp("", "fireweed-host-block-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	git := func(input string, args ...string) (string, error) {
		result, err := gitstore.Run(ctx, gitstore.Request{
			Dir: root, Args: append([]string{"git", "-c", "core.hooksPath=/dev/null"}, args...),
			Env:   map[string]string{"GIT_INDEX_FILE": filepath.Join(dir, "index"), "GIT_NO_LAZY_FETCH": "1"},
			Input: []byte(input), Timeout: 30 * time.Second,
		})
		if err != nil {
			err = fmt.Errorf("inspect interrupted block with git %s: %w: %s", args[0], err, strings.TrimSpace(result.Stderr))
		}
		return result.Stdout, err
	}
	if _, err := git("", "read-tree", savedRef); err != nil {
		return err
	}
	if _, err := git("", "add", "-u", "--", ".", hostBlockRunArtifacts); err != nil {
		return err
	}
	untracked, err := git("", "ls-files", "--others", "--exclude-standard", "-z", "--", ".", hostBlockRunArtifacts)
	if err != nil {
		return err
	}
	if untracked != "" {
		if _, err := git(untracked, "--literal-pathspecs", "add", "--pathspec-from-file=-", "--pathspec-file-nul"); err != nil {
			return err
		}
	}
	changesFrom := func(ref string) (string, error) {
		return git("", "diff", "--cached", "--name-only", "--no-renames", "-z", ref, "--", ".", hostBlockRunArtifacts)
	}
	fromSaved, err := changesFrom(savedRef)
	if err != nil {
		return err
	}
	fromBlock, err := changesFrom(repo.Head)
	if err != nil {
		return err
	}
	savedChanges := make(map[string]bool)
	for _, name := range strings.Split(fromSaved, "\x00") {
		savedChanges[name] = true
	}
	for _, name := range strings.Split(fromBlock, "\x00") {
		if name != "" && savedChanges[name] {
			return hostPrecondition(name, "the file changed before the blocked checkout could be restored")
		}
	}
	if _, err := workspace.Git(ctx, root, "restore", "--staged", "--worktree", "--source", repo.Head, "--", ".", hostBlockRunArtifacts); err != nil {
		return err
	}
	if _, err := workspace.Git(ctx, root, "clean", "-fd", "--", ".", hostBlockRunArtifacts); err != nil {
		return err
	}
	_, err = workspace.Git(ctx, root, "reset", "-q", repo.Head, "--", ".fireweed/runs/")
	return err
}

func hostExhaustionError(phase string, failure *project.Diagnostic) error {
	cause := fmt.Errorf("%s hosted attempt allowance exhausted", phase)
	if failure != nil {
		detail := errors.New(failure.Message)
		if failure.Code != "" {
			detail = contracts.CodedError{Code: failure.Code, Subject: failure.Path, Cause: detail}
		}
		return fmt.Errorf("%v: %w", cause, detail)
	}
	return cause
}

func blockHostExhaustion(state workflow.State, failure *project.Diagnostic) error {
	primary := hostExhaustionError(state.Phase, failure)
	block, err := workflow.Block(workflow.BlockRequest{Root: state.Snapshot.Root, Change: state.Change.Path, Reason: primary.Error()})
	if block.AttemptRef != "" {
		primary = fmt.Errorf("%w (saved attempt %s)", primary, block.AttemptRef)
	}
	return policy.WithSecondary(primary, err)
}
