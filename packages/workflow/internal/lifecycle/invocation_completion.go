package lifecycle

import (
	"time"

	"github.com/lurkshark/fireweed/packages/gitstore"
	"github.com/lurkshark/fireweed/packages/workflow/model"
)

type invocationCompletion struct {
	repo   gitstore.Repository
	record model.InvocationRecord
	ledger invocationLedger
}

func prepareInvocationCompletion(state model.State, held claim, request model.Request) (*invocationCompletion, error) {
	if request.InvocationID == "" {
		return nil, nil
	}
	root := state.Snapshot.Root
	repo, err := gitstore.Inspect(root)
	if err != nil {
		return nil, err
	}
	record, found, err := lookupInvocation(repo, request.InvocationID)
	if err != nil {
		return nil, err
	}
	if !found || record.ClaimOID != state.ClaimOID || record.PhaseBase != state.PhaseBase ||
		record.Run != state.Run || record.Change != held.Path || record.Phase != state.Phase ||
		record.AgentAlias != request.AgentAlias {
		return nil, failure("P02", held.Path, "invocation does not match the held phase and agent")
	}
	if record.Status != model.InvocationPending {
		return nil, failure("P02", held.Path, "invocation is %s", record.Status)
	}
	input, err := invocationInputID(state, held)
	if err != nil {
		return nil, err
	}
	if input != record.InputID {
		return nil, failure("P03", held.Path, "approved invocation inputs changed")
	}
	return &invocationCompletion{repo: repo, record: record}, nil
}

// Verification can take time. Recheck the request under the writer lock
// before changing the checkout or publishing the new phase.
func (completion *invocationCompletion) lock(state model.State) (func(), error) {
	if completion == nil {
		return func() {}, nil
	}
	root, record := completion.repo.Root, completion.record
	key := invocationKey(record.ID)
	unlock, err := lockInvocations(completion.repo, key)
	if err != nil {
		return nil, err
	}
	ledger, err := readInvocationLedger(root, key)
	if err == nil {
		entry := ledger.entry(record.ID)
		if entry == nil || entry.Status != model.InvocationPending {
			err = failure("P02", record.Change, "invocation is no longer pending")
		} else {
			var current model.InvocationRecord
			current, err = invocationStatus(root, *entry)
			if err == nil && current.Status != model.InvocationPending {
				err = failure("P02", record.Change, "invocation is %s", current.Status)
			}
		}
	}
	if err == nil {
		_, err = approvedInvocationPlaybook(state)
	}
	if err != nil {
		unlock()
		return nil, err
	}
	completion.ledger = ledger
	return unlock, nil
}

func (completion *invocationCompletion) publish(root, oldHead, newHead, name, oldClaim, newClaim string, updates ...refUpdate) error {
	if completion != nil {
		ledger, record := completion.ledger, completion.record
		ledger.entry(record.ID).Status = model.InvocationConsumed
		oid, err := ledger.write(root)
		if err != nil {
			return err
		}
		if !time.Now().Before(record.Deadline) {
			return failure("P02", record.Change, "invocation is expired")
		}
		updates = append(updates, refUpdate{ledger.name, ledger.oid, oid})
	}
	return publish(root, oldHead, newHead, name, oldClaim, newClaim, updates...)
}
