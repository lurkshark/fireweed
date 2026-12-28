package next

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/lurkshark/fireweed/packages/contracts"
	"github.com/lurkshark/fireweed/packages/gitstore"
	"github.com/lurkshark/fireweed/packages/workflow"
)

type hostPayloadMetadata struct {
	Command     bool
	AuditRepair []contracts.AuditFindingIdentity
	BaseBytes   int
	Protected   string
	RetryOf     string
	PromptSum   string
	PromptBytes int
	ContextMode string
	Model       string
	Effort      string
}

func hostPayloadDir(repo gitstore.Repository) string {
	return filepath.Join(repo.CommonDir, "fireweed", "host-payloads")
}

func hostDigest(data []byte) string {
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

func saveHostPayload(repo gitstore.Repository, metadata hostPayloadMetadata, prompt string) (id, payload string, discard func() error, err error) {
	parent := hostPayloadDir(repo)
	if err := os.MkdirAll(parent, 0700); err != nil {
		return "", "", nil, err
	}
	dir, err := os.MkdirTemp(parent, "request-")
	if err != nil {
		return "", "", nil, err
	}
	discard = func() error { return os.RemoveAll(dir) }
	defer func() {
		if err != nil {
			err = errors.Join(err, discard())
		}
	}()
	metadata.PromptSum = hostDigest([]byte(prompt))
	metadata.PromptBytes = len(prompt)
	data, err := json.Marshal(metadata)
	if err != nil {
		return "", "", discard, err
	}
	if !metadata.Command {
		payload = filepath.Join(dir, deliveryPrompt)
		if err := os.WriteFile(payload, []byte(prompt), 0600); err != nil {
			return "", "", discard, err
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "metadata.json"), data, 0600); err != nil {
		return "", "", discard, err
	}
	return filepath.Base(dir) + "." + hostDigest(data), payload, discard, nil
}

func hostPayloadLocation(repo gitstore.Repository, record workflow.InvocationRecord) (string, string, error) {
	name, checksum, ok := strings.Cut(record.PromptID, ".")
	if !ok || filepath.Base(name) != name || !strings.HasPrefix(name, "request-") || !validHostDigest(checksum) {
		return "", "", damagedHostPayload(record)
	}
	return filepath.Join(hostPayloadDir(repo), name), checksum, nil
}

func damagedHostPayload(record workflow.InvocationRecord) error {
	return hostPrecondition(record.Change, "invocation %q has a missing or damaged local payload. Restore the original payload or inspect the invocation", record.ID)
}

func readHostMetadata(repo gitstore.Repository, record workflow.InvocationRecord) (hostPayloadMetadata, string, error) {
	var metadata hostPayloadMetadata
	dir, checksum, err := hostPayloadLocation(repo, record)
	if err != nil {
		return metadata, "", err
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return metadata, "", damagedHostPayload(record)
	}
	data, err := readPrivateHostFile(filepath.Join(dir, "metadata.json"))
	if err != nil || hostDigest(data) != checksum || json.Unmarshal(data, &metadata) != nil {
		return metadata, "", damagedHostPayload(record)
	}
	return metadata, dir, nil
}

func readHostPayload(repo gitstore.Repository, record workflow.InvocationRecord, name string) (hostPayloadMetadata, string, string, error) {
	metadata, dir, err := readHostMetadata(repo, record)
	if err != nil {
		return metadata, "", "", err
	}
	path := filepath.Join(dir, name)
	prompt, err := readPrivateHostFile(path)
	if err != nil || hostDigest(prompt) != metadata.PromptSum || !utf8.Valid(prompt) ||
		metadata.BaseBytes <= 0 || metadata.BaseBytes > len(prompt) {
		return metadata, "", "", damagedHostPayload(record)
	}
	return metadata, string(prompt), path, nil
}

const (
	deliveryPrompt = "prompt"
	retryPrompt    = "retry-context"
)

func closeHostPayload(repo gitstore.Repository, record workflow.InvocationRecord) error {
	dir, _, err := hostPayloadLocation(repo, record)
	if err != nil {
		return err
	}
	info, err := os.Lstat(dir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return damagedHostPayload(record)
	}
	prompt := filepath.Join(dir, deliveryPrompt)
	if record.Role == "worker" && record.Outcome != nil && record.Outcome.Disposition == workflow.InvocationVerificationFailed {
		// Keep the sequence context privately for a retry, at a different path
		// from the one returned to the coordinator.
		err = os.Rename(prompt, filepath.Join(dir, retryPrompt))
	} else {
		err = os.Remove(prompt)
	}
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

func validHostDigest(text string) bool {
	_, err := hex.DecodeString(text)
	return len(text) == sha256.Size*2 && err == nil
}

func readPrivateHostFile(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		return nil, errors.New("host payload must be a private regular file")
	}
	return os.ReadFile(path)
}
