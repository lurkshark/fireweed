package lifecycle

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/lurkshark/fireweed/packages/gitstore"
	"github.com/lurkshark/fireweed/packages/workflow/model"
)

type invocationCompletion struct {
	ledger        invocationLedger
	entry         *invocationEntry
	needsRecovery bool
}

// Persist the proposed transition before editing the checkout or publishing HEAD.
// The exact commit identifies publication even if the caller died before replying.
type invocationTransition struct {
	Before     string
	IndexID    string
	AttemptRef string
	AttemptOID string
	Outcome    *invocationResult
	Published  bool `json:",omitempty"`
	Cancelling bool `json:",omitempty"`
}

func lockManualTransition(state model.State) (func(), error) {
	if state.Run == "" {
		return func() {}, nil
	}
	repo, err := gitstore.Inspect(state.Snapshot.Root)
	if err != nil {
		return nil, err
	}
	key := invocationRunKey(state.Run)
	unlock, err := lockInvocationOperation(repo, key)
	if err != nil {
		return nil, coded("P01", state.Change.Path, fmt.Errorf("another phase operation is running: %w", err))
	}
	if err := checkManualTransition(repo, key, state); err != nil {
		unlock()
		return nil, err
	}
	return unlock, nil
}

func checkManualTransition(repo gitstore.Repository, key string, state model.State) error {
	unlock, err := lockInvocations(repo, key)
	if err != nil {
		return err
	}
	defer unlock()
	ledger, err := readInvocationLedger(repo.Root, key)
	if err != nil {
		return err
	}
	if entry := ledger.latest(); entry != nil {
		if entry.Status == model.InvocationCompleting ||
			entry.ClaimOID == state.ClaimOID && atInvocationTime(entry.InvocationRecord).Status == model.InvocationPending {
			return failure("P01", state.Change.Path, "resolve the outstanding invocation before completing the phase")
		}
	}
	return checkInvocationClaim(repo.Root, claimsPrefix+state.Change.Slug, state.ClaimOID)
}

func (completion *invocationCompletion) recordVerification(result model.Result, err error) error {
	if completion == nil {
		return nil
	}
	checked, encodeErr := recordInvocationResult(model.FinishInvocationResult{Result: result}, err)
	if encodeErr != nil {
		return encodeErr
	}
	completion.entry.Verification = checked
	return completion.checkpoint(result.State.Snapshot.Root)
}

func (completion *invocationCompletion) prepareTransition(before string, result model.Result, blockErr error, attemptRef, attemptOID string) error {
	if completion == nil {
		return nil
	}
	root := result.State.Snapshot.Root
	outcome, err := recordInvocationResult(finishedInvocation(result, blockErr), blockErr)
	if err != nil {
		return err
	}
	index, err := invocationIndexID(root)
	if err != nil {
		return err
	}
	completion.entry.Transition = &invocationTransition{
		Before: before, IndexID: index, AttemptRef: attemptRef, AttemptOID: attemptOID, Outcome: outcome,
	}
	return completion.checkpoint(root)
}

func (completion *invocationCompletion) checkpoint(root string) error {
	err := completion.ledger.save(root, "")
	if err != nil {
		completion.needsRecovery = true
	}
	return err
}

func (completion *invocationCompletion) rollback(cause error, undo func() error) error {
	if err := undo(); err != nil {
		if completion != nil {
			completion.needsRecovery = true
		}
		return fmt.Errorf("%w (rollback failed: %v)", cause, err)
	}
	return cause
}

func (completion *invocationCompletion) checkPublication(state model.State) error {
	if completion == nil {
		return nil
	}
	if !time.Now().Before(completion.entry.Deadline) {
		return failure("P01", state.Change.Path, "invocation expired during completion")
	}
	_, err := approvedInvocationPlaybook(state)
	return err
}

func (completion *invocationCompletion) publish(root, oldHead, newHead, name, oldClaim, newClaim string, updates ...refUpdate) error {
	if completion == nil {
		return publish(root, oldHead, newHead, name, oldClaim, newClaim, updates...)
	}
	// Mark publication in the ref transaction, and compare the prepared
	// ledger so a Git subprocess that outlives its coordinator cannot
	// publish after cancellation has started.
	completion.entry.Transition.Published = true
	ledger := &completion.ledger
	oid, err := ledger.write(root)
	if err != nil {
		completion.needsRecovery = true
		return err
	}
	updates = append(updates, refUpdate{ledger.name, ledger.oid, oid})
	if err := publish(root, oldHead, newHead, name, oldClaim, newClaim, updates...); err != nil {
		completion.needsRecovery = true
		return err
	}
	ledger.oid = oid
	return nil
}

func invocationIndexID(root string) (string, error) {
	index, err := git(root, "ls-files", "--stage", "-z")
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(index))), nil
}

func cancelCompletion(root string, ledger *invocationLedger, entry *invocationEntry) error {
	if transition := entry.Transition; transition != nil {
		commit := transition.Outcome.State.Head
		head, err := git(root, "rev-parse", "--verify", "HEAD")
		if err != nil {
			return err
		}
		head = strings.TrimSpace(head)
		published := transition.Published
		if !published {
			published, err = invocationCommitExists(root, head, entry.PhaseBase, commit)
			if err != nil {
				return err
			}
		}
		if published {
			if head == commit {
				if err := finishPublishedInvocation(root, entry, transition); err != nil {
					return err
				}
			}
			return settleInvocation(root, ledger, entry, transition.Outcome)
		}
		if !transition.Cancelling {
			transition.Cancelling = true
			if err := ledger.save(root, fmt.Sprintf("verify HEAD %s\n", head)); err != nil {
				return err
			}
		}
		// Only ordinary phase completion makes controller edits before publishing.
		if transition.AttemptRef == "" {
			if err := restoreInvocationPaths(root, commit, transition.Before); err != nil {
				return err
			}
		}
	}
	if entry.Verification == nil {
		entry.AttemptsRemaining++
	}
	entry.Status = model.InvocationCancelled
	entry.RecoveryAction = model.InvocationReserve
	entry.Transition = nil
	return ledger.save(root, "")
}

func invocationCommitExists(root, head, base, commit string) (bool, error) {
	switch head {
	case commit:
		return true, nil
	case base:
		return false, nil
	}
	_, err := git(root, "merge-base", "--is-ancestor", commit, head)
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return false, nil
	}
	return err == nil, err
}

func finishPublishedInvocation(root string, entry *invocationEntry, transition *invocationTransition) error {
	state := transition.Outcome.State
	name := claimsPrefix + state.Change.Slug
	oid, _, err := gitstore.Ref(root, name)
	if err != nil {
		return err
	}
	if oid == entry.ClaimOID {
		if err := gitstore.CASRef(root, name, oid, state.ClaimOID); err != nil {
			return coded("P02", state.Change.Path, err)
		}
	}
	if transition.AttemptRef != "" {
		oid, found, err := gitstore.Ref(root, transition.AttemptRef)
		if err != nil {
			return err
		}
		if !found {
			if err := gitstore.CASRef(root, transition.AttemptRef, "", transition.AttemptOID); err != nil {
				return err
			}
		} else if oid != transition.AttemptOID {
			return failure("P01", transition.AttemptRef, "saved invocation attempt changed")
		}
		if err := restoreInvocationPaths(root, transition.Before, state.Head); err != nil {
			return err
		}
	}
	index, err := invocationIndexID(root)
	if err != nil || index != transition.IndexID {
		return err
	}
	_, err = git(root, "reset", "-q", state.Head, "--", ".")
	return err
}

// Only update paths still at their recorded source. This also handles a
// partially completed checkout and leaves intervening edits in place.
func restoreInvocationPaths(root, from, to string) error {
	changes, err := revisionChanges(root, from, to)
	if err != nil || len(changes) == 0 {
		return err
	}
	return tempIndex(root, from, func(index map[string]string) error {
		var capture strings.Builder
		for _, change := range changes {
			if change.status == "A" {
				// The real index may still track a path absent from this tree,
				// such as the pending document during an interrupted archive.
				_, err := os.Lstat(disk(root, change.file))
				if os.IsNotExist(err) {
					continue
				}
				if err != nil {
					return err
				}
			}
			capture.WriteString(change.file)
			capture.WriteByte(0)
		}
		if capture.Len() != 0 {
			if _, err := gitInput(root, []byte(capture.String()), index, "--literal-pathspecs", "add", "-A", "-f",
				"--pathspec-from-file=-", "--pathspec-file-nul"); err != nil {
				return err
			}
		}
		actual, err := writeIndexTree(root, index)
		if err != nil {
			return err
		}
		changed, err := revisionChanges(root, from, actual)
		if err != nil {
			return err
		}
		edited := make(map[string]bool, len(changed))
		for _, edit := range changed {
			edited[edit.file] = true
		}
		var paths strings.Builder
		for _, change := range changes {
			if !edited[change.file] {
				paths.WriteString(change.file)
				paths.WriteByte(0)
			}
		}
		if paths.Len() == 0 {
			return nil
		}
		var target string
		if err := tempIndex(root, actual, func(targetIndex map[string]string) error {
			if _, err := gitInput(root, []byte(paths.String()), targetIndex, "--literal-pathspecs", "restore", "--source", to,
				"--staged", "--pathspec-from-file=-", "--pathspec-file-nul"); err != nil {
				return err
			}
			var err error
			target, err = writeIndexTree(root, targetIndex)
			return err
		}); err != nil {
			return err
		}
		_, err = gitInput(root, nil, index, "read-tree", "-u", "-m", actual, target)
		return err
	})
}
