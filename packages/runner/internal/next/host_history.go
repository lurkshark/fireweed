package next

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"

	"github.com/lurkshark/fireweed/packages/gitstore"
	"github.com/lurkshark/fireweed/packages/workflow"
)

// Workflow records attempts and outcomes. This journal follows delivered
// prompts across claims and runs in the same checkout.
type hostDeliveryState struct {
	Command     *commandAuditOutcome
	Exhaustion  *hostExhaustion `json:",omitempty"`
	ID          string
	PhaseBase   string
	Closed      bool
	NeedsStop   bool
	Reset       bool
	ReportID    string
	Effort      string
	Mode        string
	PromptBytes int
}

type hostHistory []hostDeliveryState

func (history hostHistory) find(id string) *hostDeliveryState {
	for i := range history {
		if history[i].ID == id {
			return &history[i]
		}
	}
	return nil
}

func hostWorktreeFile(repo gitstore.Repository) string {
	return filepath.Join(hostPayloadDir(repo), "worktree-"+hostDigest([]byte(repo.Root)))
}

func lockHostWorktree(repo gitstore.Repository) (func(), error) {
	if err := os.MkdirAll(hostPayloadDir(repo), 0700); err != nil {
		return nil, err
	}
	lock, err := os.OpenFile(hostWorktreeFile(repo)+".lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	for {
		err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if !errors.Is(err, syscall.EINTR) {
			break
		}
	}
	if err != nil {
		lock.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, hostPrecondition(repo.Root, "a delegated invocation or queue operation is in progress")
		}
		return nil, err
	}
	return func() { lock.Close() }, nil
}

func readHostHistory(repo gitstore.Repository) (hostHistory, error) {
	data, err := readPrivateHostFile(hostWorktreeFile(repo) + ".json")
	if os.IsNotExist(err) {
		return nil, nil
	}
	var history hostHistory
	if err == nil {
		err = json.Unmarshal(data, &history)
	}
	return history, err
}

func (history hostHistory) save(repo gitstore.Repository) error {
	data, err := json.Marshal(history)
	if err != nil {
		return err
	}
	file, err := hostTempFile(hostPayloadDir(repo), data)
	if err != nil {
		return err
	}
	defer os.Remove(file)
	return os.Rename(file, hostWorktreeFile(repo)+".json")
}

func hostTempFile(dir string, data []byte) (string, error) {
	file, err := os.CreateTemp(dir, ".host-*")
	if err != nil {
		return "", err
	}
	_, writeErr := file.Write(data)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		os.Remove(file.Name())
		return "", err
	}
	return file.Name(), nil
}

func (history *hostHistory) remember(repo gitstore.Repository, record workflow.InvocationRecord, mode string, size int) error {
	if history.find(record.ID) != nil {
		return nil
	}
	*history = append(*history, hostDeliveryState{ID: record.ID, PhaseBase: record.PhaseBase, Mode: mode, PromptBytes: size})
	return history.save(repo)
}

func (delivery *hostDeliveryState) close(repo gitstore.Repository, record workflow.InvocationRecord) error {
	if delivery.Closed || record.Status == workflow.InvocationPending {
		return nil
	}
	if err := closeHostPayload(repo, record); err != nil {
		return err
	}
	if record.Host != nil && record.Host.Session != "" {
		sessionID := hostDigest([]byte(record.Host.Session))
		if sessionID != delivery.ReportID {
			// A coordinator can submit through workflow directly. Retain a
			// session it already used without changing that recorded result.
			if _, err := bindHostSession(repo, record.ID, sessionID); err != nil {
				return err
			}
		}
	}
	switch record.Status {
	case workflow.InvocationConsumed, workflow.InvocationExpired, workflow.InvocationCancelled:
		delivery.Closed = true
		delivery.NeedsStop = record.Status != workflow.InvocationConsumed && delivery.Command == nil
	}
	return nil
}

// An acknowledgement belongs to a particular delivery, independent of the
// current claim. Close invalidated payloads even for a refused request.
func (history hostHistory) reconcile(repo gitstore.Repository, stoppedID string) error {
	changed := false
	var waiting *hostDeliveryState
	for i := range history {
		delivery := &history[i]
		if !delivery.Closed {
			record, err := lookupHost(repo.Root, delivery.ID)
			if err != nil {
				return err
			}
			if err := delivery.close(repo, record); err != nil {
				return err
			}
			changed = changed || delivery.Closed
		}
		if delivery.NeedsStop && stoppedID == delivery.ID {
			delivery.NeedsStop = false
			changed = true
		}
		if delivery.NeedsStop {
			waiting = delivery
		}
	}
	if changed {
		if err := history.save(repo); err != nil {
			return err
		}
	}
	if waiting != nil {
		return hostPrecondition(waiting.ID, "report that worker activity for invocation %q has stopped before requesting another delivery", waiting.ID)
	}
	return nil
}

// Claim the reported session across linked worktrees before touching HEAD.
// The atomic link also allows a retry of the same ID after a lost reply.
func bindHostSession(repo gitstore.Repository, invocationID, sessionID string) (bool, error) {
	dir := filepath.Join(hostPayloadDir(repo), "sessions")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return false, err
	}
	file, err := hostTempFile(dir, []byte(invocationID))
	if err != nil {
		return false, err
	}
	defer os.Remove(file)
	path := filepath.Join(dir, sessionID)
	if err := os.Link(file, path); !os.IsExist(err) {
		return err == nil, err
	}
	owner, err := readPrivateHostFile(path)
	if err != nil {
		return false, fmt.Errorf("read host session binding: %w", err)
	}
	return string(owner) == invocationID, nil
}
