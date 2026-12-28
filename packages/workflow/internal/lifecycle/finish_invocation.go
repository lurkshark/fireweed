package lifecycle

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"syscall"
	"time"

	"github.com/lurkshark/fireweed/packages/contracts"
	"github.com/lurkshark/fireweed/packages/gitstore"
	"github.com/lurkshark/fireweed/packages/project"
	"github.com/lurkshark/fireweed/packages/workflow/model"
)

func FinishInvocation(ctx context.Context, request model.FinishInvocationRequest) (model.FinishInvocationResult, error) {
	repo, err := gitstore.Inspect(request.Root)
	if err != nil {
		return model.FinishInvocationResult{}, err
	}
	return finishInvocation(ctx, repo, request, 0)
}

func finishInvocation(ctx context.Context, repo gitstore.Repository, request model.FinishInvocationRequest, timeout time.Duration) (model.FinishInvocationResult, error) {
	key := invocationKey(request.ID)
	if key == "" {
		return refuseDelivery("", model.InvocationInspect, "unknown invocation")
	}
	request.Root = repo.Root
	payload, err := json.Marshal(request)
	if err != nil {
		return model.FinishInvocationResult{}, err
	}
	submission := fmt.Sprintf("%x", sha256.Sum256(payload))
	ledger, err := readInvocationLedger(repo.Root, key)
	if err != nil {
		return model.FinishInvocationResult{}, err
	}
	if result, handled, err := previousDelivery(repo, ledger.entry(request.ID), submission); handled {
		return result, err
	}

	unlock, err := lockInvocationOperation(repo, key)
	if errors.Is(err, syscall.EWOULDBLOCK) {
		return refuseDelivery("", model.InvocationInspect, "an invocation operation is in progress")
	}
	if err != nil {
		return model.FinishInvocationResult{}, err
	}
	defer unlock()
	delivery, result, err := admitDelivery(ctx, repo, key, request, submission)
	if delivery == nil {
		return result, err
	}
	completion, state := &delivery.completion, delivery.state
	if !request.Host.Succeeded {
		result = model.FinishInvocationResult{
			Result: model.Result{State: state}, Disposition: model.InvocationHostFailed, RecoveryAction: model.InvocationReserve,
		}
		if request.Host.Termination == "usage_limit" {
			// Persist the restored attempt together with the consumed outcome.
			completion.entry.AttemptsRemaining++
		}
	} else {
		ctx, cancel := context.WithDeadline(ctx, completion.entry.Deadline)
		defer cancel()
		if timeout == 0 {
			timeout = completion.entry.Timeout
		}
		request := model.Request{Root: repo.Root, Change: state.Change.Path, Bin: request.Bin,
			AgentAlias: completion.entry.AgentAlias, Timeout: timeout}
		doneResult, doneErr := done(ctx, request, state, delivery.held, completion, delivery.auditBody)
		if completion.needsRecovery {
			return model.FinishInvocationResult{Result: doneResult, RecoveryAction: model.InvocationCancel}, doneErr
		}
		if doneErr != nil && doneResult.State.Head != state.PhaseBase {
			if code, _, _ := contracts.ErrorCode(doneErr); code != "P06" {
				return model.FinishInvocationResult{Result: doneResult, RecoveryAction: model.InvocationCancel}, doneErr
			}
		}
		result, err = finishedInvocation(doneResult, doneErr), doneErr
	}
	outcome, encodeErr := recordInvocationResult(result, err)
	if encodeErr == nil {
		encodeErr = settleInvocation(repo.Root, &completion.ledger, completion.entry, outcome)
	}
	if encodeErr != nil {
		result.RecoveryAction = model.InvocationCancel
		return result, encodeErr
	}
	result.Failure = outcome.Failure
	return result, err
}

func previousDelivery(repo gitstore.Repository, entry *invocationEntry, submission string) (model.FinishInvocationResult, bool, error) {
	var result model.FinishInvocationResult
	switch {
	case entry == nil:
		result, err := refuseDelivery("", model.InvocationInspect, "unknown invocation")
		return result, true, err
	case entry.Worktree != repo.Root:
		return result, true, failure("P02", "", "invocation belongs to another worktree")
	}
	if entry.Status == model.InvocationConsumed {
		if entry.Settled == nil || entry.Submission != submission {
			result, err := refuseDelivery(entry.Change, model.InvocationInspect, "delivery differs from the recorded submission")
			return result, true, err
		}
		result, err := entry.Settled.result()
		if err == nil {
			err = entry.Settled.failure()
		}
		return result, true, err
	}
	if entry.Status == model.InvocationCompleting && entry.Submission != submission {
		result, err := refuseDelivery(entry.Change, model.InvocationInspect, "delivery differs from the recorded submission")
		return result, true, err
	}
	return result, false, nil
}

type invocationDelivery struct {
	completion invocationCompletion
	state      model.State
	held       claim
	auditBody  *string
}

func admitDelivery(ctx context.Context, repo gitstore.Repository, key string, request model.FinishInvocationRequest, submission string) (*invocationDelivery, model.FinishInvocationResult, error) {
	var result model.FinishInvocationResult
	unlock, err := lockInvocations(repo, key)
	if err != nil {
		return nil, result, err
	}
	defer unlock()
	ledger, err := readInvocationLedger(repo.Root, key)
	if err != nil {
		return nil, result, err
	}
	entry := ledger.entry(request.ID)
	if result, handled, err := previousDelivery(repo, entry, submission); handled {
		return nil, result, err
	}
	delivery := &invocationDelivery{completion: invocationCompletion{ledger: ledger, entry: entry}}
	result.RecoveryAction, err = delivery.check(repo, request)
	result.State = delivery.state
	if err != nil {
		return nil, result, err
	}
	if err := ctx.Err(); err != nil {
		return nil, result, err
	}
	if !time.Now().Before(entry.Deadline) {
		result.RecoveryAction = model.InvocationReserve
		return nil, result, failure("P01", entry.Change, "invocation is expired")
	}
	entry.Status, entry.Submission, entry.Host = model.InvocationCompleting, submission, &request.Host
	state, claimName := delivery.state, claimsPrefix+delivery.held.Slug
	guards := fmt.Sprintf("verify HEAD %s\nverify %s %s\n", state.PhaseBase, claimName, state.ClaimOID)
	if err := delivery.completion.ledger.save(repo.Root, guards); err != nil {
		return nil, result, deliveryAdmissionError(state, claimName, err)
	}
	return delivery, result, nil
}

func deliveryAdmissionError(state model.State, claimName string, cause error) error {
	root := state.Snapshot.Root
	if err := checkInvocationClaim(root, claimName, state.ClaimOID); err != nil {
		return err
	}
	head, err := git(root, "rev-parse", "--verify", "HEAD")
	if err == nil && strings.TrimSpace(head) != state.PhaseBase {
		return coded("P05", state.Change.Path, cause)
	}
	return cause
}

func (d *invocationDelivery) check(repo gitstore.Repository, request model.FinishInvocationRequest) (model.InvocationRecoveryAction, error) {
	entry := d.completion.entry
	if entry.Status == model.InvocationCompleting {
		return model.InvocationCancel, failure("P01", entry.Change, "invocation completion was interrupted")
	}
	current, err := invocationStatus(repo, *entry)
	if err != nil {
		return model.InvocationInspect, err
	}
	if current.Status != model.InvocationPending {
		return model.InvocationReserve, failure("P01", entry.Change, "invocation is %s", current.Status)
	}
	return model.InvocationInspect, d.checkInputs(repo.Root, request)
}

func (d *invocationDelivery) checkInputs(root string, request model.FinishInvocationRequest) error {
	entry := d.completion.entry
	if request.ClaimOID != entry.ClaimOID {
		return failure("P02", entry.Change, "delivery requires the exact held claim")
	}
	if request.Role != entry.Role || request.AgentAlias != entry.AgentAlias || request.PromptID != entry.PromptID ||
		request.AuditBody != "" && entry.Role != "audit" {
		return failure("P01", entry.Change, "delivery does not match the reserved role, alias or prompt")
	}
	state, held, err := loadHeld(root, "")
	d.state, d.held = state, held
	if err != nil {
		return err
	}
	if state.ClaimOID != entry.ClaimOID || state.Run != entry.Run || state.Phase != entry.Phase ||
		held.Path != entry.Change || state.PhaseBase != entry.PhaseBase {
		return failure("P02", entry.Change, "delivery does not match the held phase")
	}
	profile, err := project.ResolveAgentProfile(state.Snapshot.Config, entry.Role, entry.AgentAlias)
	if err != nil || profile.Alias != entry.AgentAlias {
		return failure("P01", entry.Change, "delivery requires the configured %s alias", entry.Role)
	}
	input, err := invocationInputs(state, held, state.Phase != "audit" && declaresBlock(state.Change.Document))
	if err != nil {
		return err
	}
	if input != entry.InputID {
		return failure("P03", entry.Change, "approved invocation inputs changed")
	}
	if request.AuditBody != "" {
		approved, err := held.approvedDocument()
		if err != nil {
			return err
		}
		body, err := ApplyAuditEdit(approved.Body, request.AuditBody)
		if err != nil {
			return coded("P03", held.Path, err)
		}
		d.auditBody = &body
	}
	return nil
}

func refuseDelivery(change string, action model.InvocationRecoveryAction, message string, args ...any) (model.FinishInvocationResult, error) {
	return model.FinishInvocationResult{RecoveryAction: action}, failure("P01", change, message, args...)
}

func finishedInvocation(result model.Result, err error) model.FinishInvocationResult {
	outcome := model.FinishInvocationResult{Result: result, Disposition: model.InvocationAdvanced}
	if err != nil {
		if code, _, _ := contracts.ErrorCode(err); code == "P06" && result.State.Head == result.State.PhaseBase && result.State.ClaimOID == "" {
			outcome.Disposition = model.InvocationBlocked
		} else {
			outcome.Disposition, outcome.RecoveryAction = model.InvocationVerificationFailed, model.InvocationReserve
		}
	}
	return outcome
}

func settleInvocation(root string, ledger *invocationLedger, entry *invocationEntry, outcome *invocationResult) error {
	entry.Status = model.InvocationConsumed
	entry.Settled, entry.Verification, entry.Transition = outcome, nil, nil
	return ledger.save(root, "")
}
