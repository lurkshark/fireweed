package next

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/lurkshark/fireweed/packages/contracts"
	"github.com/lurkshark/fireweed/packages/gitstore"
	"github.com/lurkshark/fireweed/packages/runner/internal/workspace"
	"github.com/lurkshark/fireweed/packages/workflow"
)

const auditRepairFailure = "explanation repair must preserve every finding's ID, exact quote, order and untestable flag"

func hostAuditInstructions(mode string) string {
	const common = "\n# Hosted audit instructions\n" +
		"These instructions override all conflicting playbook directions.\n" +
		"Return only the Markdown Audit section as your reply. Start with the heading `## Audit`.\n" +
		"Review only the supplied material. Do not edit anything.\n"
	if mode == trustedAuditMode {
		return common + "You may read the designated packet at its supplied path only when needed to receive the packet.\n" +
			"Do not use other tools or access any other files or directories.\n"
	}
	return common + "Do not use tools or access the filesystem.\n"
}

func auditRetry(repo gitstore.Repository, state workflow.State, retry workflow.InvocationRecord) (string, *contracts.MissingAuditExplanationError, error) {
	if retry.Outcome == nil || retry.Outcome.Failure == nil {
		return "", nil, nil
	}
	feedback := "\n## Last audit submission failure\n" + retry.Outcome.Failure.Message + "\n"
	body, _ := contracts.Section(retry.Outcome.State.Change.Document.Body, "Audit")
	_, err := contracts.ParseAudit(body)
	if err == nil {
		return feedback, nil, nil
	}
	var missing *contracts.MissingAuditExplanationError
	if errors.As(err, &missing) {
		return feedback, missing, nil
	}
	body, _ = contracts.Section(state.Change.Document.Body, "Audit")
	_, err = contracts.ParseAudit(body)
	if errors.As(err, &missing) {
		return feedback, missing, nil
	}
	// The earlier repair can still be disputed if the coordinator stopped
	// before retaining the incomplete submission in the working copy.
	metadata, _, err := readHostMetadata(repo, retry)
	if err != nil {
		return "", nil, err
	}
	if len(metadata.AuditRepair) != 0 {
		return feedback, &contracts.MissingAuditExplanationError{Findings: metadata.AuditRepair}, nil
	}
	return feedback, nil, nil
}

func hostedAuditBody(root string, record workflow.InvocationRecord, reply string, repair []contracts.AuditFindingIdentity) (string, error) {
	reply = strings.TrimSpace(reply) + "\n"
	heading, _, _ := strings.Cut(reply, "\n")
	body, found := contracts.Section(reply, "Audit")
	if !found || !utf8.ValidString(reply) || strings.ContainsRune(reply, '\x00') || reply != heading+"\n"+body {
		return "", contracts.CodedError{Code: "P09", Subject: record.Change, Cause: errors.New("auditor reply must contain exactly one Audit section")}
	}
	// Build from the phase base so replaying an identical reply can recover
	// the recorded settlement even after the worktree has moved on.
	data, err := gitstore.ReadAt(root, record.PhaseBase, record.Change)
	if err != nil {
		return "", err
	}
	approved, err := contracts.ParseDocument(string(data))
	if err != nil {
		return "", err
	}
	if len(repair) != 0 && !slices.Equal(auditFindingIdentities(body), repair) {
		return rejectedAuditBody(approved.Body, auditRepairFailure), nil
	}
	return contracts.ReplaceSection(approved.Body, "Audit", body), nil
}

// Submit the rejection for ordinary P09 accounting without replacing the
// working copy's existing Audit. The diagnostic line is never a verdict.
func rejectedAuditBody(change, reason string) string {
	reason = strings.Join(strings.Fields(reason), " ")
	return contracts.ReplaceSection(change, "Audit", "\nAudit submission rejected. "+reason+"\n")
}

func retainFailedAudit(held workflow.State, submitted string) error {
	root, path := held.Snapshot.Root, held.Change.Path
	file, err := readAuditInput(root, path)
	if err != nil {
		return err
	}
	doc, err := contracts.ParseDocument(file.Data)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(doc, held.Change.Document) {
		return hostPrecondition(path, "held Audit changed during settlement")
	}
	body, err := workflow.ApplyAuditEdit(doc.Body, submitted)
	if err != nil {
		return err
	}
	frontmatter := file.Data[:len(file.Data)-len(doc.Body)]
	destination := workspace.Path(root, path)
	temp, err := hostTempFile(filepath.Dir(destination), []byte(frontmatter+body))
	if err != nil {
		return err
	}
	defer os.Remove(temp)
	if err := os.Chmod(temp, file.Mode.Perm()); err != nil {
		return err
	}
	return os.Rename(temp, destination)
}
