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

	"github.com/lurkshark/fireweed/packages/gitstore"
	"github.com/lurkshark/fireweed/packages/workflow"
)

type hostPayloadMetadata struct {
	BaseBytes int
	Protected string
	RetryOf   string
	PromptSum string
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
	data, err := json.Marshal(metadata)
	if err != nil {
		return "", "", discard, err
	}
	payload = filepath.Join(dir, "prompt")
	if err := os.WriteFile(payload, []byte(prompt), 0600); err != nil {
		return "", "", discard, err
	}
	if err := os.WriteFile(filepath.Join(dir, "metadata.json"), data, 0600); err != nil {
		return "", "", discard, err
	}
	return filepath.Base(dir) + "." + hostDigest(data), payload, discard, nil
}

func readHostPayload(repo gitstore.Repository, record workflow.InvocationRecord) (hostPayloadMetadata, string, string, error) {
	var metadata hostPayloadMetadata
	damaged := hostPrecondition(record.Change, "invocation %q has a missing or damaged local payload. Restore the original payload or inspect the invocation", record.ID)
	name, checksum, ok := strings.Cut(record.PromptID, ".")
	if !ok || filepath.Base(name) != name || !strings.HasPrefix(name, "request-") || !validHostDigest(checksum) {
		return metadata, "", "", damaged
	}
	dir := filepath.Join(hostPayloadDir(repo), name)
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return metadata, "", "", damaged
	}
	data, err := readPrivateHostFile(filepath.Join(dir, "metadata.json"))
	if err != nil || hostDigest(data) != checksum || json.Unmarshal(data, &metadata) != nil {
		return metadata, "", "", damaged
	}
	path := filepath.Join(dir, "prompt")
	prompt, err := readPrivateHostFile(path)
	if err != nil || hostDigest(prompt) != metadata.PromptSum || !utf8.Valid(prompt) ||
		metadata.BaseBytes <= 0 || metadata.BaseBytes > len(prompt) {
		return metadata, "", "", damaged
	}
	return metadata, string(prompt), path, nil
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
