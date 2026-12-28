package next

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"slices"
	"strings"

	"github.com/lurkshark/fireweed/packages/contracts"
	"github.com/lurkshark/fireweed/packages/gitstore"
	"github.com/lurkshark/fireweed/packages/project"
	"github.com/lurkshark/fireweed/packages/runner/internal/invoke"
	"github.com/lurkshark/fireweed/packages/runner/internal/policy"
	"github.com/lurkshark/fireweed/packages/runner/internal/workspace"
	"github.com/lurkshark/fireweed/packages/runner/model"
	"github.com/lurkshark/fireweed/packages/workflow"
)

func IsUsageStop(err error) bool { return policy.IsUsageStop(err) }

type approvalRequired struct{ path string }

func (e approvalRequired) Error() string {
	return fmt.Sprintf("%s requires approval on the local or shared base", e.path)
}

func IsApprovalRequired(err error) bool {
	var approval approvalRequired
	return errors.As(err, &approval)
}

type Blocked struct{ Cause error }

func (e Blocked) Error() string { return e.Cause.Error() }
func (e Blocked) Unwrap() error { return e.Cause }

func Run(ctx context.Context, request model.NextRequest) (model.NextResult, error) {
	return WithBudget(ctx, request, &policy.Budget{}, nil)
}

func WithBudget(ctx context.Context, request model.NextRequest, budget *policy.Budget, observeVerification func(model.VerificationRecord)) (result model.NextResult, err error) {
	defer func() {
		if result.State.Phase == "applied" {
			result.Queue.Applied = 1
		}
		if pending, err := workflow.QueueSummary(request.Root); err == nil {
			result.Queue.Pending, result.Queue.Available = pending, true
		}
	}()
	if ctx.Err() != nil {
		return result, context.Cause(ctx)
	}
	repo, err := gitstore.Inspect(request.Root)
	if err != nil {
		return result, err
	}
	unlock, err := lockHostWorktree(repo)
	if err != nil {
		state, refusal := queueHostHandoff(repo.Root)
		result.State = state
		return result, policy.WithSecondary(refusal, err)
	}
	defer unlock()
	state, execution, empty, err := acquire(ctx, request)
	result.State, result.Empty = state, empty
	if err != nil || empty {
		return result, err
	}
	config := state.Snapshot.Config
	maxAttempts := policy.Attempts(config)
	evalsAttempts := 0
	var warnings []project.Diagnostic
	for _, diagnostic := range state.Diagnostics {
		if diagnostic.Warning {
			warnings = append(warnings, diagnostic)
		}
	}
	for result.State.Phase != "applied" {
		if ctx.Err() != nil {
			return result, context.Cause(ctx)
		}
		state := result.State
		role := "worker"
		attempt := 1
		switch state.Phase {
		case "audit":
			role = "audit"
		case "evals":
			if evalsAttempts == maxAttempts {
				cause := fmt.Errorf("evals attempt allowance exhausted after %d attempts", maxAttempts)
				// The preceding audit returned to evals, but no worker attempt remains.
				outcome := &result.Outcomes[len(result.Outcomes)-1]
				ref, err := blockStep(&result, outcome, warnings, cause.Error())
				if err != nil {
					return result, policy.WithSecondary(cause, err)
				}
				return result, Blocked{Cause: fmt.Errorf("%w (saved attempt %s)", cause, ref)}
			}
			attempt += evalsAttempts
		case "impl":
		default:
			return result, contracts.CodedError{Code: "P01", Subject: state.Change.Path, Cause: fmt.Errorf("unsupported phase %s", state.Phase)}
		}
		var prompt, feedback string
		var repair *contracts.MissingAuditExplanationError
		if role == "worker" {
			var err error
			prompt, err = workflow.Context(state.Snapshot.Root, state.Change.Path, execution.prompt.Mode == "full")
			if err != nil {
				return result, err
			}
			if _, correcting := state.Change.Document.Frontmatter["eval_correction"]; state.Phase == "evals" && correcting {
				prompt += "\nFollow the rationale in the change's Challenge review section when correcting the disputed assertion.\n"
			}
		}
		for {
			if ctx.Err() != nil {
				return result, context.Cause(ctx)
			}
			agentRequest := model.AgentRequest{
				Snapshot: state.Snapshot, Role: role, Bin: request.Bin, Timeout: request.Timeout,
				LogRoot: state.Snapshot.Root, Run: state.Run, Phase: state.Phase, Attempt: attempt,
			}
			var agent invoke.AttemptResult
			var invocationErr, stepErr error
			var invoked bool
			if role == "audit" {
				agent, invoked, invocationErr, stepErr = audit(ctx, state, agentRequest, execution.prompt, feedback, repair)
			} else {
				agentRequest.Prompt = prompt + feedback
				agent, invoked, invocationErr, stepErr = invokePhase(ctx, agentRequest, execution.prompt)
			}
			if !invoked {
				profile, _ := project.ResolveAgentProfile(config, role, "")
				agent.Alias, agent.Transport, agent.Kind = profile.Alias, profile.Transport, model.OutcomeStepFailure
			} else {
				result.Steps = append(result.Steps, model.StepResult{Phase: state.Phase, Role: role, Agent: agent.AgentResult})
			}
			result.Outcomes = append(result.Outcomes, phaseOutcome(state, attempt, agent, execution.prompt.Mode))
			outcome := &result.Outcomes[len(result.Outcomes)-1]
			if !invoked {
				return result, stepErr
			}
			if role == "worker" {
				var recovered bool
				recovered, stepErr = recoverHead(state)
				if recovered {
					warning := workerResetWarning(state.Change.Path, state.Phase)
					warnings = append(warnings, warning)
					result.State.Diagnostics = append(result.State.Diagnostics, warning)
					result.State.Head = state.PhaseBase
				}
			}
			_, rejectedRepair := stepErr.(auditRepairRejection)
			if stepErr != nil && (!rejectedRepair || invocationErr != nil) {
				return result, policy.WithSecondary(stepErr, invocationErr)
			}
			if ctx.Err() != nil {
				if agent.Kind == model.OutcomeSuccess {
					outcome.Kind = interruptionKind(ctx)
				}
				return result, context.Cause(ctx)
			}
			if invocationErr != nil {
				if !agent.UsageLimit || errors.Is(invocationErr, context.DeadlineExceeded) || errors.Is(invocationErr, context.Canceled) {
					return result, fmt.Errorf("%s: %w", state.Phase, invocationErr)
				}
				if err := budget.Wait(ctx, execution.usage); err != nil {
					return result, err
				}
				outcome.Action = model.ActionWait
				continue
			}

			var done workflow.Result
			err := stepErr
			if !rejectedRepair {
				timeout, timeoutErr := policy.Timeout(config, request.Timeout)
				if timeoutErr != nil {
					return result, timeoutErr
				}
				repair = nil
				priorAttempts := attemptsBeforeWorkerBlock(ctx, state)
				reportPath := path.Join(".fireweed/runs", state.Run, state.Phase, "costs.json")
				reportFile := workspace.Path(state.Snapshot.Root, reportPath)
				previousReport, _ := os.Lstat(reportFile)
				done, err = workflow.Done(ctx, workflow.Request{
					Root: state.Snapshot.Root, Change: state.Change.Path, Bin: request.Bin,
					Agent: invoke.Name(config, role), AgentAlias: agent.Alias, Timeout: timeout,
				})
				if record := verificationRecord(*outcome, done); record != nil {
					// Workflow atomically replaces the report for each measurement.
					if report, statErr := os.Lstat(reportFile); statErr == nil && report.Mode().IsRegular() && !os.SameFile(previousReport, report) {
						record.ReportPath = reportPath
					}
					outcome.Verification = record
					if observeVerification != nil {
						observeVerification(cloneVerification(*record))
					}
				}
				if done.State.Run != "" {
					result.State = done.State
					result.State.Diagnostics = append(result.State.Diagnostics, warnings...)
					result.State.Diagnostics = append(result.State.Diagnostics, done.Diagnostics...)
					outcome.ClaimOID = result.State.ClaimOID
				}
				if priorAttempts != nil && err != nil {
					outcome.SavedRef = newAttemptRef(context.WithoutCancel(ctx), state, priorAttempts)
				}
				if done.PendingChallenge != nil {
					outcome.SavedRef = done.PendingChallenge.AttemptRef
				}
			}
			if err == nil {
				if state.Phase == "evals" {
					evalsAttempts = attempt
				}
				outcome.Kind, outcome.Action = model.OutcomeSuccess, model.ActionAdvance
				switch {
				case state.Phase == "audit" && result.State.Phase == "evals":
					outcome.Kind, outcome.Action = model.OutcomeAuditFindings, model.ActionReturnToEvals
				case result.State.Phase == "applied":
					outcome.Action = model.ActionApplied
				}
				if state.Phase == "audit" && result.State.Phase == "impl" && result.State.ClaimOID == "" {
					pending, err := workflow.PendingReplay(state.Snapshot.Root, state.Change.Path)
					if err != nil {
						outcome.Action = model.ActionStop
						return result, err
					}
					if pending == nil {
						outcome.Action = model.ActionStop
						return result, errors.New("correction audit released the claim without a pending replay")
					}
					replayed, err := resumeReplay(ctx, state.Snapshot.Root, state.Change.Path, *pending)
					if replayed.Run != "" {
						for _, warning := range warnings {
							if !slices.Contains(replayed.Diagnostics, warning) {
								replayed.Diagnostics = append(replayed.Diagnostics, warning)
							}
						}
						result.State = replayed
					}
					if err != nil {
						outcome.Action, outcome.SavedRef = model.ActionStop, pending.AttemptRef
						return result, err
					}
				}
				break
			}
			if ctx.Err() != nil {
				outcome.Kind = interruptionKind(ctx)
				return result, context.Cause(ctx)
			}
			if !rejectedRepair && !workflow.IsVerificationFailure(err) {
				if code, _, _ := contracts.ErrorCode(err); code == "P06" && result.State.ClaimOID == "" {
					if state.Phase == "audit" {
						outcome.Kind = model.OutcomeAuditFindings
					}
					outcome.Action = model.ActionBlocked
					return result, Blocked{Cause: err}
				}
				return result, err
			}
			outcome.Kind = model.OutcomeVerificationFailure
			if attempt == maxAttempts {
				reason := fmt.Sprintf("%s verification failed after %d attempts: %v", state.Phase, attempt, err)
				ref, blockErr := blockStep(&result, outcome, warnings, reason)
				if blockErr != nil {
					return result, policy.WithSecondary(err, blockErr)
				}
				return result, Blocked{Cause: fmt.Errorf("%s verification exhausted (saved attempt %s): %w", state.Phase, ref, err)}
			}
			if role == "audit" {
				if code, _, _ := contracts.ErrorCode(err); code == "P09" {
					errors.As(err, &repair)
				}
			}
			feedback = verificationFeedback(done, err)
			outcome.Action = model.ActionRetry
			attempt++
		}
	}
	return result, nil
}

func invokePhase(ctx context.Context, request model.AgentRequest, promptPolicy policy.Prompt) (agent invoke.AttemptResult, invoked bool, invocationErr, stepErr error) {
	if err := promptPolicy.CheckSize(request.Phase, len(request.Prompt)); err != nil {
		agent.PromptBytes = len(request.Prompt)
		return agent, false, nil, err
	}
	agent, invocationErr = invoke.Attempt(ctx, request)
	var cacheErr invoke.BuildCacheUnavailable
	if errors.As(invocationErr, &cacheErr) {
		return agent, false, nil, fmt.Errorf("%s: %w", request.Phase, invocationErr)
	}
	return agent, true, invocationErr, nil
}

func blockStep(result *model.NextResult, outcome *model.PhaseOutcome, warnings []project.Diagnostic, reason string) (string, error) {
	state := result.State
	block, err := workflow.Block(workflow.BlockRequest{
		Root: state.Snapshot.Root, Change: state.Change.Path, Reason: reason,
	})
	outcome.SavedRef = block.AttemptRef
	if err == nil || block.AttemptRef != "" {
		result.State = block.State
		result.State.Diagnostics = append(result.State.Diagnostics, warnings...)
		outcome.ClaimOID = result.State.ClaimOID
	}
	outcome.Action = model.ActionStop
	if err == nil || block.AttemptRef != "" && outcome.ClaimOID == "" {
		outcome.Action = model.ActionBlocked
	}
	return block.AttemptRef, err
}

type executionPolicy struct {
	usage  policy.Usage
	prompt policy.Prompt
}

func readExecutionPolicy(config map[string]any) (executionPolicy, error) {
	usage, err := policy.UsagePolicy(config)
	if err != nil {
		return executionPolicy{}, err
	}
	prompt, err := policy.PromptPolicy(config)
	return executionPolicy{usage: usage, prompt: prompt}, err
}

func acquire(ctx context.Context, request model.NextRequest) (workflow.State, executionPolicy, bool, error) {
	var execution executionPolicy
	if ctx.Err() != nil {
		return workflow.State{}, execution, false, context.Cause(ctx)
	}
	state, err := queueHostHandoff(request.Root)
	if err != nil {
		return state, execution, false, err
	}
	approved, held, err := workflow.Approved(request.Root)
	if err != nil {
		return state, execution, false, err
	}
	if held {
		state, err = workflow.Current(approved.Snapshot.Root, approved.Path)
		if state.Change.Path == "" {
			state.Change.Path = approved.Path
		}
		if code, _, _ := contracts.ErrorCode(err); code == "P06" {
			pending, pendingErr := workflow.PendingReplay(approved.Snapshot.Root, approved.Path)
			if pendingErr != nil {
				return state, execution, false, pendingErr
			}
			if pending != nil {
				execution, err = readExecutionPolicy(approved.Snapshot.Config)
				if err != nil {
					return state, execution, false, err
				}
				replayed, err := resumeReplay(ctx, approved.Snapshot.Root, approved.Path, *pending)
				if replayed.Run != "" {
					state = replayed
				}
				return state, execution, false, err
			}
		}
		if err == nil {
			execution, err = readExecutionPolicy(state.Snapshot.Config)
		}
		return state, execution, false, err
	}

	eligible, err := workflow.Eligible(request.Root)
	if err != nil || len(eligible) == 0 {
		return state, execution, err == nil, err
	}
	change := eligible[0]
	state.Change = change
	snapshot, err := project.Load(request.Root)
	if err != nil {
		return state, execution, false, err
	}
	execution, err = readExecutionPolicy(snapshot.Config)
	if err != nil {
		return state, execution, false, err
	}
	if !request.AllowUnmerged {
		if err := requireApproval(ctx, snapshot, change.Path); err != nil {
			return state, execution, false, err
		}
	}
	if ctx.Err() != nil {
		return state, execution, false, context.Cause(ctx)
	}
	if _, awaitingReplay := change.Document.Frontmatter["pending_replay"]; awaitingReplay {
		pending, err := workflow.PendingReplay(snapshot.Root, change.Path)
		if err != nil {
			return state, execution, false, err
		}
		if pending != nil {
			state, err = resumeReplay(ctx, snapshot.Root, change.Path, *pending)
			if state.Change.Path == "" {
				state.Change = change
			}
			return state, execution, false, err
		}
	}
	state, err = workflow.Start(snapshot.Root, change.Path)
	if state.Change.Path == "" {
		state.Change = change
	}
	return state, execution, false, err
}

func queueHostHandoff(root string) (workflow.State, error) {
	record, found, err := workflow.Invocation(root, "")
	if err != nil || !found {
		return workflow.State{}, err
	}
	// Publication can release the claim and archive the change before
	// settlement. Preserve the invocation identity even in that case.
	state, err := workflow.Current(root, "")
	if err != nil || state.ClaimOID != record.ClaimOID {
		state = workflow.State{Run: record.Run, Phase: record.Phase,
			Change: project.Change{Path: record.Change}, PhaseBase: record.PhaseBase}
	}
	return state, hostPrecondition(record.Change,
		"invocation %q is %s. Inspect and resolve the hosted handoff before using Next", record.ID, record.Status)
}

func resumeReplay(ctx context.Context, root, change string, pending workflow.Challenge) (workflow.State, error) {
	state, err := workflow.ResumeReplay(ctx, root, change)
	if err != nil {
		if ctx.Err() != nil && errors.Is(err, ctx.Err()) {
			err = context.Cause(ctx)
		}
		return state, fmt.Errorf("replay of saved attempt %s stopped: %w. Resolve the reported issue and retry Next", pending.AttemptRef, err)
	}
	return state, nil
}

func requireApproval(ctx context.Context, snapshot project.Snapshot, change string) error {
	remote, _ := snapshot.Config["remote"].(string)
	base, _ := snapshot.Config["base"].(string)
	if remote == "" {
		remote = "origin"
	}
	shared, err := gitstore.BaseRef(snapshot.Root, remote, base)
	if err != nil {
		return err
	}
	refs := []string{shared}
	if branch, remoteRef := strings.CutPrefix(shared, "refs/remotes/"+remote+"/"); remoteRef {
		refs = append(refs, "refs/heads/"+branch)
	}
	for _, ref := range refs {
		if _, err := workspace.Git(ctx, snapshot.Root, "cat-file", "-e", ref+":"+change); err == nil {
			return nil
		}
	}
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}
	return contracts.CodedError{Code: "P01", Subject: change, Cause: approvalRequired{change}}
}

func recoverHead(state workflow.State) (bool, error) {
	ctx := context.Background()
	root := state.Snapshot.Root
	head, err := workspace.Git(ctx, root, "rev-parse", "--verify", "HEAD")
	if err != nil || strings.TrimSpace(head) == state.PhaseBase {
		return false, err
	}
	// Recover commits made during this invocation. A pre-existing HEAD
	// mismatch must go through workflow's normal stale-base checks.
	if state.Head != state.PhaseBase {
		return false, nil
	}
	_, err = workspace.Git(ctx, root, "reset", "--soft", state.PhaseBase)
	return err == nil, err
}

func workerResetWarning(change, phase string) project.Diagnostic {
	return project.Diagnostic{Code: "P05", Warning: true, Path: change,
		Message: fmt.Sprintf("soft reset %s worker commits to the phase base and retained the work", phase)}
}
