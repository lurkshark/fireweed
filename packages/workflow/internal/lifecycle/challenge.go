package lifecycle

import (
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/lurkshark/fireweed/packages/contracts"
	"github.com/lurkshark/fireweed/packages/gitstore"
	"github.com/lurkshark/fireweed/packages/project"
	"github.com/lurkshark/fireweed/packages/workflow/model"
)

const pendingChallengeField = "pending_challenge"
const pendingReviewReason = "eval challenge is pending review"
const challengeLabel = "fireweed-challenge"
const challengeAttemptSubject = "save eval challenge: "

type challengeFence struct {
	start, payload, close, end int
}

// challengeFences finds submissions outside other fenced examples in Notes.
func challengeFences(notes string) []challengeFence {
	var found []challengeFence
	var open string
	var challenge bool
	for offset := 0; offset < len(notes); {
		line, _, _ := strings.Cut(notes[offset:], "\n")
		start := offset
		offset = min(len(notes), offset+len(line)+1)
		content := strings.TrimLeft(line, " ")
		if len(line)-len(content) > 3 || content == "" || content[0] != '`' && content[0] != '~' {
			continue
		}
		info := strings.TrimLeft(content, content[:1])
		marker := content[:len(content)-len(info)]
		if open != "" {
			if strings.HasPrefix(marker, open) && strings.TrimSpace(info) == "" {
				if challenge {
					fence := &found[len(found)-1]
					fence.close, fence.end = start, offset
				}
				open = ""
			}
			continue
		}
		if len(marker) < 3 || marker[0] == '`' && strings.ContainsRune(info, '`') {
			continue
		}
		open, challenge = marker, strings.TrimSpace(info) == challengeLabel
		if challenge {
			found = append(found, challengeFence{start: start, payload: offset})
		}
	}
	return found
}

func parseChallenge(notes string, fences []challengeFence) (model.Challenge, error) {
	if len(fences) != 1 {
		return model.Challenge{}, fmt.Errorf("Notes must contain exactly one %s block", challengeLabel)
	}
	fence := fences[0]
	if fence.end == 0 {
		return model.Challenge{}, fmt.Errorf("unterminated %s block in Notes", challengeLabel)
	}
	var fields map[string]string
	if err := json.Unmarshal([]byte(notes[fence.payload:fence.close]), &fields); err != nil {
		return model.Challenge{}, fmt.Errorf("invalid %s JSON: %w", challengeLabel, err)
	}
	required := []string{"id", "path", "assertion", "expected", "observed", "reproduction"}
	for _, field := range required {
		if strings.TrimSpace(fields[field]) == "" {
			return model.Challenge{}, fmt.Errorf("%s requires a nonempty %q string", challengeLabel, field)
		}
	}
	if len(fields) != len(required) {
		return model.Challenge{}, fmt.Errorf("%s contains an unknown field", challengeLabel)
	}
	return model.Challenge{
		ID: fields["id"], Path: fields["path"], Assertion: fields["assertion"],
		Expected: fields["expected"], Observed: fields["observed"], Reproduction: fields["reproduction"],
	}, nil
}

func submitChallenge(result model.Result, held claim, declaringBlock bool, workerAlias, notes string, fences []challengeFence, completion *invocationCompletion) (model.Result, error) {
	state := result.State
	if _, err := verifyApproval(state, held, declaringBlock); err != nil {
		return result, err
	}
	if _, err := checkZones(&result); err != nil {
		return result, err
	}
	challenge, err := parseChallenge(notes, fences)
	if err != nil {
		return result, coded("P01", state.Change.Path, err)
	}
	if err := validateChallenge(state, held, challenge); err != nil {
		return result, err
	}
	reason := fmt.Sprintf("eval challenge for %s pending review", challenge.ID)
	blocked, err := saveBlock(state, held, reason, "", &challenge, workerAlias, completion)
	result.State = blocked.State
	result.PendingChallenge = pendingChallenge(result.State.Change.Document)
	if err != nil {
		return result, err
	}
	return result, blockedError(state, reason)
}

func validateChallenge(state model.State, held claim, challenge model.Challenge) error {
	change, root := state.Change, state.Snapshot.Root
	switch changeKind(change) {
	case "spec", "fix":
	default:
		return failure("P01", change.Path, "eval challenges require a spec or fix implementation")
	}
	module := moduleNamed(state.Snapshot, change.Module)
	specs, err := items(module.Document, "Specs")
	if err != nil {
		return err
	}
	if !slices.Contains(changedIDs(change, specs), challenge.ID) {
		return failure("P01", change.Path, "eval challenge names an unenforced change ID %q", challenge.ID)
	}
	if path.IsAbs(challenge.Path) || path.Clean(challenge.Path) != challenge.Path ||
		challenge.Path == ".." || strings.HasPrefix(challenge.Path, "../") ||
		fileZone(state.Snapshot, module, challenge.Path) != "evals" {
		return failure("P01", change.Path, "eval challenge path %q is outside the target eval zone", challenge.Path)
	}
	kind, err := git(root, "cat-file", "-t", state.PhaseBase+":"+challenge.Path)
	if err != nil || strings.TrimSpace(kind) != "blob" {
		return failure("P01", change.Path, "no eval file at %q in the phase base", challenge.Path)
	}

	// Validate the committed audit against the held obligations.
	committed, err := readChange(root, state.PhaseBase, change)
	if err != nil {
		return coded("P01", change.Path, err)
	}
	state.Change = committed
	verdict, err := auditSubmission(state, held)
	if err != nil || verdict.next != "impl" || str(committed.Document.Frontmatter["phase"]) != "impl" ||
		str(committed.Document.Frontmatter["run"]) != state.Run {
		return failure("P01", change.Path, "eval challenge requires a committed passing audit for this implementation")
	}
	return nil
}

func pendingChallenge(doc contracts.Document) *model.Challenge {
	fields, found := doc.Frontmatter[pendingChallengeField]
	if !found {
		return nil
	}
	record := mapping(fields)
	return challengeIdentity(record)
}

func challengeIdentity(record map[string]any) *model.Challenge {
	return &model.Challenge{
		ID: str(record["id"]), Path: str(record["path"]),
		AttemptRef: str(record["attempt_ref"]), AttemptOID: str(record["attempt_oid"]),
	}
}

func checkPendingChallengeTransition(root, revision string, identity project.Change) error {
	// Read controller state from the commit even if the change was edited.
	data, err := gitstore.ReadAt(root, revision, identity.Path)
	if err != nil {
		return nil
	}
	doc, err := contracts.ParseDocument(string(data))
	if err != nil {
		return nil
	}
	switch {
	case pendingChallenge(doc) != nil:
		return pendingReviewError(identity.Path)
	case pendingReplay(doc) != nil:
		return pendingReplayError(identity.Path)
	}
	return nil
}

func pendingReviewError(file string) error {
	return failure("P06", file, pendingReviewReason)
}

func SavedChallenge(root, selector string) (model.Challenge, error) {
	var result model.Challenge
	repo, err := gitstore.Inspect(root)
	if err != nil {
		return result, err
	}
	paths, err := changePaths(repo.Root, repo.Head, pendingDir)
	if err != nil {
		return result, err
	}
	identity, err := selectChange(paths, selector)
	if err != nil {
		return result, err
	}
	change, err := readChange(repo.Root, repo.Head, identity)
	if err != nil {
		return result, coded("P01", identity.Path, err)
	}
	pending := pendingChallenge(change.Document)
	if pending == nil {
		return result, failure("P01", change.Path, "change has no pending eval challenge")
	}
	return readChallengeAttempt(repo.Root, change, *pending)
}

func readChallengeAttempt(root string, change project.Change, pending model.Challenge) (model.Challenge, error) {
	var result model.Challenge
	name := pending.AttemptRef
	value, ok := strings.CutPrefix(name, attemptsPrefix+change.Slug+"/")
	number, err := strconv.Atoi(value)
	if !ok || err != nil || number <= 0 || strconv.Itoa(number) != value || pending.AttemptOID == "" {
		return result, failure("P01", change.Path, "invalid saved attempt identity for pending eval challenge")
	}
	oid, exists, err := gitstore.Ref(root, name)
	if err != nil {
		return result, coded("P01", name, err)
	}
	if !exists {
		return result, failure("P01", name, "saved challenge attempt is missing: %s", name)
	}
	if oid != pending.AttemptOID {
		return result, failure("P01", name, "saved challenge attempt OID does not match the pending review: %s", name)
	}
	saved, err := readChange(root, oid, change)
	if err != nil {
		return result, coded("P01", name, err)
	}
	notes := section(saved.Document, "Notes")
	result, err = parseChallenge(notes, challengeFences(notes))
	if err != nil {
		return model.Challenge{}, coded("P01", name, err)
	}
	if result.ID != pending.ID || result.Path != pending.Path ||
		str(saved.Document.Frontmatter["phase"]) != "impl" ||
		str(saved.Document.Frontmatter["run"]) != str(change.Document.Frontmatter["run"]) {
		return model.Challenge{}, failure("P01", name, "saved challenge evidence does not match the pending review: %s", name)
	}
	result.AttemptRef, result.AttemptOID = name, oid
	return result, nil
}
