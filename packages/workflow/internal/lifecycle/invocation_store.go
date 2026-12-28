package lifecycle

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/lurkshark/fireweed/packages/gitstore"
	"github.com/lurkshark/fireweed/packages/workflow/model"
)

const invocationPrefix = "refs/fireweed/invocations/"

type invocationEntry struct {
	model.InvocationRecord
	Limit        int
	Timeout      time.Duration
	Submission   string                `json:",omitempty"`
	Verification *invocationResult     `json:",omitempty"`
	Transition   *invocationTransition `json:",omitempty"`
	Settled      *invocationResult     `json:",omitempty"`
}

type refUpdate struct{ name, old, new string }

func (update refUpdate) command() string {
	old := update.old
	if old == "" {
		old = strings.Repeat("0", 40)
	}
	return fmt.Sprintf("update %s %s %s\n", update.name, update.new, old)
}

// One ref per run makes the outstanding request and spent attempts visible
// from every linked worktree.
type invocationLedger struct {
	name    string
	oid     string
	entries []invocationEntry
}

func invocationRunKey(run string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(run)))
}

func invocationKey(id string) string {
	key, nonce, ok := strings.Cut(id, ".")
	if !ok || len(key) != sha256.Size*2 || len(nonce) != 32 {
		return ""
	}
	if _, err := hex.DecodeString(key + nonce); err != nil {
		return ""
	}
	return key
}

func readInvocationLedger(root, key string) (invocationLedger, error) {
	ledger := invocationLedger{name: invocationPrefix + key}
	oid, found, err := gitstore.Ref(root, ledger.name)
	if err != nil {
		return ledger, coded("P02", "", err)
	}
	if !found {
		return ledger, nil
	}
	ledger.oid = oid
	data, err := gitstore.ReadBlob(root, oid)
	if err == nil {
		err = json.Unmarshal(data, &ledger.entries)
	}
	if err != nil {
		return ledger, coded("P02", "", fmt.Errorf("read invocation records: %w", err))
	}
	return ledger, nil
}

func (ledger invocationLedger) entry(id string) *invocationEntry {
	for i := len(ledger.entries) - 1; i >= 0; i-- {
		if ledger.entries[i].ID == id {
			return &ledger.entries[i]
		}
	}
	return nil
}

func (ledger invocationLedger) latest() *invocationEntry {
	if len(ledger.entries) == 0 {
		return nil
	}
	return &ledger.entries[len(ledger.entries)-1]
}

func (ledger invocationLedger) write(root string) (string, error) {
	data, err := json.Marshal(ledger.entries)
	if err != nil {
		return "", err
	}
	return gitstore.WriteBlob(root, data)
}

func (ledger *invocationLedger) save(root, guards string) error {
	oid, err := ledger.write(root)
	if err != nil {
		return err
	}
	update := refUpdate{ledger.name, ledger.oid, oid}
	if _, err := gitInput(root, []byte(guards+update.command()), nil, "update-ref", "--stdin"); err != nil {
		return err
	}
	ledger.oid = oid
	return nil
}

// Match the departing claim exactly so held work elsewhere in the run
// cannot be invalidated by a release or abandonment.
func invalidateClaimInvocation(repo gitstore.Repository, held claim, claimOID string, publish func([]refUpdate) error) error {
	doc, err := held.approvedDocument()
	if err != nil || str(doc.Frontmatter["run"]) == "" {
		return publish(nil)
	}
	key := invocationRunKey(str(doc.Frontmatter["run"]))
	unlock, err := lockInvocations(repo, key)
	if err != nil {
		return err
	}
	defer unlock()
	ledger, err := readInvocationLedger(repo.Root, key)
	if err != nil {
		return err
	}
	entry := ledger.latest()
	if entry != nil && entry.Status == model.InvocationCompleting {
		return failure("P01", held.Path, "resolve the outstanding invocation before releasing or abandoning its claim")
	}
	if entry == nil || entry.ClaimOID != claimOID || entry.Status != model.InvocationPending {
		return publish(nil)
	}
	entry.Status = atInvocationTime(entry.InvocationRecord).Status
	if entry.Status == model.InvocationPending {
		entry.Status = model.InvocationCancelled
	}
	oid, err := ledger.write(repo.Root)
	if err != nil {
		return err
	}
	return publish([]refUpdate{{ledger.name, ledger.oid, oid}})
}

func lockInvocations(repo gitstore.Repository, key string) (func(), error) {
	return invocationLock(repo, key+".lock", false, true)
}

// The operation lock is held across verification. The OS releases it even
// when the coordinator exits without settling the ledger.
func lockInvocationOperation(repo gitstore.Repository, key string) (func(), error) {
	return invocationLock(repo, key+".completion.lock", true, true)
}

func invocationRunning(repo gitstore.Repository, key string) (bool, error) {
	unlock, err := invocationLock(repo, key+".completion.lock", true, false)
	switch {
	case err == nil:
		unlock()
		return false, nil
	case errors.Is(err, os.ErrNotExist):
		return false, nil
	case errors.Is(err, syscall.EWOULDBLOCK):
		return true, nil
	default:
		return false, err
	}
}

func invocationLock(repo gitstore.Repository, name string, nonblocking, create bool) (func(), error) {
	dir := filepath.Join(repo.CommonDir, "fireweed", "invocations")
	mode := os.O_RDONLY
	if create {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return nil, err
		}
		mode = os.O_CREATE | os.O_RDWR
	}
	lock, err := os.OpenFile(filepath.Join(dir, name), mode, 0600)
	if err != nil {
		return nil, err
	}
	flags := syscall.LOCK_EX
	if nonblocking {
		flags |= syscall.LOCK_NB
	}
	for {
		err = syscall.Flock(int(lock.Fd()), flags)
		if !errors.Is(err, syscall.EINTR) {
			break
		}
	}
	if err != nil {
		lock.Close()
		return nil, err
	}
	return func() { lock.Close() }, nil
}
