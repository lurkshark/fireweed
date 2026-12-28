package lifecycle

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"path"
	"strings"
	"time"

	"github.com/lurkshark/fireweed/packages/assets"
	"github.com/lurkshark/fireweed/packages/gitstore"
	"github.com/lurkshark/fireweed/packages/workflow/model"
)

func ReserveInvocation(request model.ReserveInvocationRequest) (model.InvocationRecord, error) {
	var record model.InvocationRecord
	repo, err := gitstore.Inspect(request.Root)
	if err != nil {
		return record, err
	}
	state, held, err := loadHeld(repo.Root, request.Change)
	if err != nil {
		return record, err
	}
	if request.ClaimOID == "" || request.ClaimOID != state.ClaimOID {
		return record, failure("P02", held.Path, "invocation requires the exact held claim")
	}
	if err := supported(state); err != nil {
		return record, err
	}
	role := "worker"
	if state.Phase == "audit" {
		role = "audit"
	}
	if state.Run == "" || request.Role != role || strings.TrimSpace(request.AgentAlias) == "" ||
		strings.TrimSpace(request.PromptID) == "" || request.AttemptLimit <= 0 || request.Timeout <= 0 {
		return record, failure("P01", held.Path, "invocation requires a run, %s role, alias, prompt identity, positive attempt limit and timeout", role)
	}

	key := invocationRunKey(state.Run)
	unlock, err := lockInvocations(repo, key)
	if err != nil {
		return record, err
	}
	defer unlock()
	running, err := invocationRunning(repo, key)
	if err != nil {
		return record, err
	}
	if running {
		return record, failure("P01", held.Path, "a phase operation is already running")
	}
	input, err := invocationInputs(state, held, false)
	if err != nil {
		return record, err
	}
	claimName := claimsPrefix + held.Slug
	if err := checkInvocationClaim(repo.Root, claimName, state.ClaimOID); err != nil {
		return record, err
	}
	ledger, err := readInvocationLedger(repo.Root, key)
	if err != nil {
		return record, err
	}
	if latest := ledger.latest(); latest != nil {
		current, err := invocationStatus(repo, *latest)
		if err != nil {
			return record, err
		}
		switch current.Status {
		case model.InvocationCompleting, model.InvocationInterrupted:
			return record, failure("P01", held.Path, "resolve the outstanding invocation before reserving another")
		case model.InvocationPending:
			if current.ClaimOID == state.ClaimOID && current.InputID == input &&
				current.Role == request.Role && current.AgentAlias == request.AgentAlias &&
				current.PromptID == request.PromptID && latest.Limit == request.AttemptLimit &&
				latest.Timeout == request.Timeout {
				return current, nil
			}
			return record, failure("P02", held.Path, "another invocation is already pending for the run")
		}
		latest.Status = current.Status
	}

	attempt, remaining, err := invocationAllowance(state, ledger, request.AttemptLimit)
	if err != nil {
		return record, err
	}
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return record, err
	}
	record = model.InvocationRecord{
		ID: fmt.Sprintf("%s.%x", key, nonce), Worktree: repo.Root, ClaimOID: state.ClaimOID,
		Run: state.Run, Change: held.Path, Phase: state.Phase, PhaseBase: state.PhaseBase, InputID: input,
		Role: request.Role, AgentAlias: request.AgentAlias, PromptID: request.PromptID,
		Attempt: attempt, AttemptsRemaining: remaining, Deadline: time.Now().UTC().Add(request.Timeout),
		Status: model.InvocationPending,
	}
	ledger.entries = append(ledger.entries, invocationEntry{InvocationRecord: record, Limit: request.AttemptLimit, Timeout: request.Timeout})
	commands := fmt.Sprintf("verify HEAD %s\nverify %s %s\n", state.PhaseBase, claimName, state.ClaimOID)
	if err := ledger.save(repo.Root, commands); err != nil {
		return model.InvocationRecord{}, coded("P02", held.Path, err)
	}
	return atInvocationTime(record), nil
}

func checkInvocationClaim(root, name, expected string) error {
	oid, _, err := gitstore.Ref(root, name)
	if err != nil {
		return coded("P02", "", err)
	}
	if oid != expected {
		return failure("P02", "", "invocation claim is no longer held")
	}
	return nil
}

func invocationInputs(state model.State, held claim, declaringBlock bool) (string, error) {
	if _, err := verifyApproval(state, held, declaringBlock); err != nil {
		return "", err
	}
	input, err := invocationInputID(state, held)
	if err != nil {
		return "", err
	}
	if _, err := checkZones(&model.Result{State: state}); err != nil {
		return "", err
	}
	return input, nil
}

func invocationInputID(state model.State, held claim) (string, error) {
	book, err := approvedInvocationPlaybook(state)
	if err != nil {
		return "", err
	}
	inputs := struct {
		Base, Approved, Playbook string
		Projection               snapshotRecord
	}{held.Base, held.Approved, book, held.Projection}
	data, err := json.Marshal(inputs)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", sha256.Sum256(data)), nil
}

func approvedInvocationPlaybook(state model.State) (string, error) {
	root, name := state.Snapshot.Root, playbookName(state)
	file := path.Join(".fireweed/playbooks", name+".md")
	live, err := playbook(root, name)
	if err != nil {
		return "", err
	}
	entry, err := git(root, "--literal-pathspecs", "ls-tree", state.PhaseBase, "--", file)
	if err != nil {
		return "", err
	}
	var approved string
	if entry == "" {
		approved, err = assets.Playbook(name)
	} else {
		var data []byte
		data, err = gitstore.ReadAt(root, state.PhaseBase, file)
		approved = string(data)
	}
	if err != nil {
		return "", err
	}
	if approved != live {
		return "", failure("P03", file, "approved playbook changed: %s", file)
	}
	return approved, nil
}

func invocationAllowance(state model.State, ledger invocationLedger, limit int) (int, int, error) {
	for i := len(ledger.entries) - 1; i >= 0; i-- {
		prior := ledger.entries[i]
		if prior.Phase != state.Phase || prior.Change != state.Change.Path {
			continue
		}
		reopened, err := invocationBlockCleared(state, prior.PhaseBase)
		if err != nil {
			return 0, 0, err
		}
		if reopened {
			return prior.Attempt + 1, limit - 1, nil
		}
		if prior.AttemptsRemaining == 0 {
			return 0, 0, failure("P01", state.Change.Path, "%s invocation allowance exhausted", state.Phase)
		}
		if limit != prior.Limit {
			return 0, 0, failure("P01", state.Change.Path, "%s invocation allowance already established", state.Phase)
		}
		return prior.Attempt + 1, prior.AttemptsRemaining - 1, nil
	}
	return 1, limit - 1, nil
}

// Inspect committed block removal so Recover, Review and an owner's edit
// open the allowance exactly once, even if the next reservation is elsewhere.
func invocationBlockCleared(state model.State, from string) (bool, error) {
	if state.PhaseBase == from {
		return false, nil
	}
	root, change := state.Snapshot.Root, state.Change
	out, err := git(root, "log", "--first-parent", "--format=%H %P", from+".."+state.PhaseBase, "--", change.Path)
	if err != nil {
		return false, err
	}
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		after, exists, err := pathAt(root, fields[0], change)
		if err != nil {
			return false, err
		}
		if !exists || str(after.Document.Frontmatter["run"]) != state.Run ||
			strings.TrimSpace(str(after.Document.Frontmatter["blocked"])) != "" {
			continue
		}
		before, exists, err := pathAt(root, fields[1], change)
		if err != nil {
			return false, err
		}
		if exists && str(before.Document.Frontmatter["run"]) == state.Run &&
			strings.TrimSpace(str(before.Document.Frontmatter["blocked"])) != "" &&
			(str(before.Document.Frontmatter["phase"]) == state.Phase || str(after.Document.Frontmatter["phase"]) == state.Phase) {
			return true, nil
		}
	}
	return false, nil
}

func Invocation(root, id string) (model.InvocationRecord, bool, error) {
	repo, err := gitstore.Inspect(root)
	if err != nil {
		return model.InvocationRecord{}, false, err
	}
	return lookupInvocation(repo, id)
}

func lookupInvocation(repo gitstore.Repository, id string) (model.InvocationRecord, bool, error) {
	var empty model.InvocationRecord
	var key string
	var claimOID string
	if id == "" {
		held, oid, err := ownedClaim(repo.Root)
		if err != nil {
			return empty, false, err
		}
		if oid == "" {
			return lookupUnsettledCompletion(repo)
		}
		doc, err := held.approvedDocument()
		if err != nil {
			return empty, false, err
		}
		key, claimOID = invocationRunKey(str(doc.Frontmatter["run"])), oid
	} else if key = invocationKey(id); key == "" {
		return empty, false, nil
	}
	ledger, err := readInvocationLedger(repo.Root, key)
	if err != nil {
		return empty, false, err
	}
	entry := ledger.entry(id)
	if id == "" {
		entry = ledger.latest()
		if entry == nil || entry.ClaimOID != claimOID && entry.Status != model.InvocationCompleting {
			return empty, false, nil
		}
	}
	if entry == nil {
		return empty, false, nil
	}
	if entry.Worktree != repo.Root {
		return empty, false, failure("P02", "", "invocation belongs to another worktree")
	}
	record, err := invocationStatus(repo, *entry)
	if err != nil || id == "" && !invocationOutstanding(record.Status) {
		return empty, false, err
	}
	return record, true, nil
}

// Publication can release the claim before completion has recorded its reply.
func lookupUnsettledCompletion(repo gitstore.Repository) (model.InvocationRecord, bool, error) {
	var record model.InvocationRecord
	all, err := refs(repo.Root, invocationPrefix)
	if err != nil {
		return record, false, err
	}
	for _, ref := range all {
		ledger, err := readInvocationLedger(repo.Root, strings.TrimPrefix(ref.name, invocationPrefix))
		if err != nil {
			return model.InvocationRecord{}, false, err
		}
		entry := ledger.latest()
		if entry == nil || entry.Worktree != repo.Root || entry.Status != model.InvocationCompleting {
			continue
		}
		if record.ID != "" {
			return model.InvocationRecord{}, false, failure("P01", "", "multiple outstanding invocations, look up an exact ID")
		}
		record, err = invocationStatus(repo, *entry)
		if err != nil {
			return model.InvocationRecord{}, false, err
		}
	}
	return record, record.ID != "", nil
}

func invocationStatus(repo gitstore.Repository, entry invocationEntry) (model.InvocationRecord, error) {
	record := atInvocationTime(entry.InvocationRecord)
	if entry.Settled != nil {
		result, err := entry.Settled.result()
		if err != nil {
			return model.InvocationRecord{}, err
		}
		record.Outcome = &result
		record.RecoveryAction = result.RecoveryAction
	}
	if record.Status == model.InvocationCompleting {
		running, err := invocationRunning(repo, invocationKey(record.ID))
		if err != nil {
			return model.InvocationRecord{}, err
		}
		record.RecoveryAction = model.InvocationInspect
		if !running {
			record.Status = model.InvocationInterrupted
			record.RecoveryAction = model.InvocationCancel
			if entry.Verification == nil && entry.Transition == nil {
				record.AttemptsRemaining++
			}
		}
	}
	if record.Status != model.InvocationPending {
		return record, nil
	}
	name := claimsPrefix + changeIdentity(record.Change).Slug
	oid, _, err := gitstore.Ref(repo.Root, name)
	if err != nil {
		return model.InvocationRecord{}, coded("P02", "", err)
	}
	if oid != record.ClaimOID {
		record.Status, record.Remaining = model.InvocationCancelled, 0
	}
	return atInvocationTime(record), nil
}

func invocationOutstanding(status model.InvocationStatus) bool {
	return status == model.InvocationPending || status == model.InvocationCompleting || status == model.InvocationInterrupted
}

func atInvocationTime(record model.InvocationRecord) model.InvocationRecord {
	record.Remaining = 0
	if record.Status == model.InvocationPending {
		if remaining := time.Until(record.Deadline); remaining > 0 {
			record.Remaining = remaining
		} else {
			record.Status = model.InvocationExpired
		}
	}
	return record
}

func CancelInvocation(root, id string) error {
	key := invocationKey(id)
	if key == "" {
		return failure("P01", "", "unknown invocation")
	}
	repo, err := gitstore.Inspect(root)
	if err != nil {
		return err
	}
	// A foreign or unknown ID must be rejected before taking the writer lock.
	record, found, err := lookupInvocation(repo, id)
	if err != nil {
		return err
	}
	if !found {
		return failure("P01", "", "unknown invocation")
	}
	if !invocationOutstanding(record.Status) {
		return nil
	}
	finish, err := lockInvocationOperation(repo, key)
	if err != nil {
		return coded("P01", record.Change, fmt.Errorf("invocation completion is busy: %w", err))
	}
	defer finish()
	unlock, err := lockInvocations(repo, key)
	if err != nil {
		return err
	}
	defer unlock()
	ledger, err := readInvocationLedger(repo.Root, key)
	if err != nil {
		return err
	}
	entry := ledger.entry(id)
	if entry == nil || entry.Worktree != repo.Root {
		return failure("P02", "", "invocation ownership changed")
	}
	if entry.Status == model.InvocationCompleting {
		return cancelCompletion(repo.Root, &ledger, entry)
	}
	record, err = invocationStatus(repo, *entry)
	if err != nil || record.Status != model.InvocationPending {
		return err
	}
	entry.Status = model.InvocationCancelled
	return ledger.save(repo.Root, "")
}
