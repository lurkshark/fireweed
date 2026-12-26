package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path"
	"reflect"
	"strconv"
	"strings"

	"github.com/lurkshark/fireweed/packages/contracts"
	"github.com/lurkshark/fireweed/packages/gitstore"
	"github.com/lurkshark/fireweed/packages/project"
	"github.com/lurkshark/fireweed/packages/workflow/model"
)

// The pending claim is published with HEAD. The saved attempt and the
// recovery commit's parent supply the inputs needed to repeat restoration.
type pendingRecovery struct {
	Attempt   int
	OID       string
	Original  string
	Reason    string
	Challenge *model.Challenge `json:",omitempty"`
}

func (held claim) restorationPendingError() error {
	if held.Recovery.Challenge != nil {
		return pendingReplayError(held.Path)
	}
	return failure("P02", held.Path, "recovery of attempt %d is pending", held.Recovery.Attempt)
}

func Recover(ctx context.Context, request model.RecoverRequest) (model.State, error) {
	var state model.State
	if request.Change == "" || request.Attempt <= 0 || strings.TrimSpace(request.Reason) == "" {
		return state, failure("P01", request.Change, "recovery requires a change, positive attempt and nonblank reason")
	}
	if err := ctx.Err(); err != nil {
		return state, err
	}
	repo, err := gitstore.Inspect(request.Root)
	if err != nil {
		return state, coded("P01", request.Change, err)
	}
	root := repo.Root
	identity, err := selectPendingOrArchived(root, request.Change)
	if err != nil {
		return state, err
	}
	if path.Dir(identity.Path) != pendingDir {
		return state, failure("P01", identity.Path, "recovery requires a pending change")
	}
	if err := checkPendingChallengeTransition(root, repo.Head, identity); err != nil {
		return state, err
	}
	held, claimOID, err := recoveryClaim(root, identity)
	if err != nil {
		return state, err
	}
	if claimOID != "" {
		if held.Recovery.Challenge != nil {
			return state, pendingReplayError(identity.Path)
		}
		return resumeRecovery(ctx, repo, held, claimOID, request)
	}
	if err := clean(root, "recovery"); err != nil {
		return state, err
	}

	state, err = recoveryState(repo, identity, false)
	if err != nil {
		return state, err
	}
	refName := attemptName(identity, request.Attempt)
	oid, exists, err := gitstore.Ref(root, refName)
	if err != nil {
		return state, coded("P01", refName, err)
	}
	if !exists {
		return state, failure("P01", refName, "saved attempt not found: %s", refName)
	}
	saved, err := compatibleAttempt(state, ref{refName, oid})
	if err != nil {
		return state, err
	}
	// Check the checkout too, including any ignored paths the patch would add.
	if saved.patch != "" {
		if _, err := gitInput(root, []byte(saved.patch), nil, "apply", "--check", "--"); err != nil {
			return state, incompatiblePatch(identity.Path, err)
		}
	}

	doc := state.Change.Document
	doc.Frontmatter = maps.Clone(doc.Frontmatter)
	reason := str(doc.Frontmatter["blocked"])
	delete(doc.Frontmatter, "blocked")
	record := fmt.Sprintf("- Recovered %s from attempt %d (%s).\n  Blocked reason: %s\n  Rationale: %s",
		state.Phase, request.Attempt, oid, recoveryRecordText(reason), recoveryRecordText(request.Reason))
	if questions := strings.TrimSpace(section(doc, "Questions")); questions != "" {
		record += "\n  Committed Questions:\n"
		for _, line := range strings.Split(questions, "\n") {
			record += "  > " + line + "\n"
		}
	}
	doc.Body = appendSection(doc, "Recovery", record)
	approved, err := contracts.RenderDocument(doc)
	if err != nil {
		return state, err
	}
	projection, err := recordSnapshot(state.Snapshot)
	if err != nil {
		return state, err
	}
	commit, target, err := recoveryTrees(root, repo.Head, identity, approved, saved, "recover: "+numberedName(identity))
	if err != nil {
		return state, err
	}
	held = claim{Worktree: root, Slug: identity.Slug, Path: identity.Path, Base: commit, Approved: approved,
		Projection: projection, Recovery: &pendingRecovery{Attempt: request.Attempt, OID: oid, Original: repo.Head, Reason: request.Reason}}
	claimOID, err = encodeClaim(root, held)
	if err != nil {
		return state, err
	}
	if _, existing, err := recoveryClaim(root, identity); err != nil {
		return state, err
	} else if existing != "" {
		return state, failure("P02", identity.Path, "claim already held")
	}
	if err := clean(root, "recovery"); err != nil {
		return state, err
	}
	if err := ctx.Err(); err != nil {
		return state, err
	}
	if err := publish(root, repo.Head, commit, claimsPrefix+held.Slug, "", claimOID); err != nil {
		return state, recoveryPublishError(repo, identity, err)
	}
	return finishRecovery(ctx, state, held, claimOID, target)
}

func recoveryClaim(root string, change project.Change) (claim, string, error) {
	held, oid, err := ownedClaim(root)
	if err != nil {
		return claim{}, "", err
	}
	if oid != "" {
		if held.Path == change.Path && held.Recovery != nil {
			return held, oid, nil
		}
		return claim{}, "", failure("P02", held.Slug, "worktree already holds change %s", held.Slug)
	}
	if _, found, err := gitstore.Ref(root, claimsPrefix+change.Slug); err != nil {
		return claim{}, "", coded("P02", change.Slug, err)
	} else if found {
		return claim{}, "", failure("P02", change.Slug, "claim already held for %s", change.Slug)
	}
	return claim{}, "", nil
}

func recoveryRecordText(text string) string {
	return strings.ReplaceAll(strings.TrimSpace(text), "\n", "\n    ")
}

func recoveryState(repo gitstore.Repository, identity project.Change, challengeTransition bool) (model.State, error) {
	root := repo.Root
	state := model.State{Head: repo.Head, PhaseBase: repo.Head}
	queue, err := project.Queue(root)
	if err != nil {
		return state, coded("P01", identity.Path, err)
	}
	change, err := selectChange(queue, identity.Path)
	if err != nil {
		return state, err
	}
	state.Change = change
	fields := change.Document.Frontmatter
	if !challengeTransition && strings.TrimSpace(str(fields["blocked"])) == "" {
		return state, failure("P01", change.Path, "recovery requires a blocked change")
	}
	state.Phase, state.Run = str(fields["phase"]), str(fields["run"])
	if err := supported(state); err != nil {
		return state, err
	}
	if state.Run == "" {
		return state, failure("P01", change.Path, "change has no recorded run")
	}
	if err := recoveryStaticError(root, change.Path); err != nil {
		return state, err
	}

	for i := range queue {
		if queue[i].Path == change.Path {
			queue[i].Document.Frontmatter = maps.Clone(fields)
			delete(queue[i].Document.Frontmatter, "blocked")
			if challengeTransition {
				delete(queue[i].Document.Frontmatter, pendingChallengeField)
			}
			break
		}
	}
	eligible, err := eligibleChanges(root, queue)
	if err != nil {
		return state, coded("P01", change.Path, err)
	}
	if len(eligible) == 0 || eligible[0].Path != change.Path {
		return state, failure("P01", change.Path, "change is not eligible queue head: %s", change.Path)
	}
	state.Snapshot, err = project.Project(root, change.Path)
	if err != nil {
		return state, coded("P01", change.Path, err)
	}
	err = checkStartBase(&state)
	if err != nil {
		if _, _, assigned := contracts.ErrorCode(err); !assigned {
			err = coded("P01", change.Path, err)
		}
	}
	return state, err
}

func recoveryStaticError(root, file string) error {
	err := staticFailure(project.Check(root))
	if err != nil {
		if code, _, _ := contracts.ErrorCode(err); code != "P05" {
			return coded("P01", file, err)
		}
	}
	return err
}

func attemptName(change project.Change, attempt int) string {
	return attemptsPrefix + change.Slug + "/" + strconv.Itoa(attempt)
}

func compatibleAttempt(state model.State, attempt ref) (savedAttempt, error) {
	return compatibleAttemptFor(state, attempt, false)
}

func compatibleAttemptFor(state model.State, attempt ref, reviewing bool) (savedAttempt, error) {
	root, change := state.Snapshot.Root, state.Change
	saved, err := readAttempt(root, change, attempt.name, attempt.oid)
	if err != nil {
		return saved, coded("P01", attempt.name, err)
	}
	currentFields, savedFields := maps.Clone(change.Document.Frontmatter), maps.Clone(saved.doc.Frontmatter)
	delete(currentFields, "blocked")
	delete(savedFields, "blocked")
	if reviewing {
		delete(currentFields, pendingChallengeField)
	}
	excluded := []string{"Recovery", "Questions", "Provenance"}
	if state.Phase == "audit" {
		excluded = append(excluded, "Audit")
	} else {
		excluded = append(excluded, "Decisions", "Notes")
	}
	if !reflect.DeepEqual(currentFields, savedFields) ||
		immutableBody(change.Document, excluded) != immutableBody(saved.doc, excluded) {
		return saved, failure("P03", change.Path, "saved attempt has different approved obligations")
	}
	if _, err := git(root, "merge-base", "--is-ancestor", saved.base, state.Head); err != nil {
		return saved, coded("P05", change.Path, fmt.Errorf("saved attempt base %s is not an ancestor of %s: %w", saved.base, state.Head, err))
	}
	if err := recoveryPhaseInputs(state, saved.base); err != nil {
		return saved, err
	}
	if saved.patch != "" {
		err = tempIndex(root, state.Head, func(env map[string]string) error {
			_, err := gitInput(root, []byte(saved.patch), env, "apply", "--cached", "--check", "--")
			return err
		})
		if err != nil {
			return saved, incompatiblePatch(change.Path, err)
		}
	}
	return saved, nil
}

func recoveryPhaseInputs(state model.State, base string) error {
	return checkPhaseInputs(state, base, nil)
}

func checkPhaseInputs(state model.State, base string, correction *model.Challenge) error {
	root := state.Snapshot.Root
	files, err := revisionChanges(root, base, state.Head)
	if err != nil {
		return err
	}
	module := moduleNamed(state.Snapshot, state.Change.Module)
	for _, edit := range files {
		if edit.file == state.Change.Path {
			continue
		}
		owner := ownerOf(state.Snapshot, edit.file)
		zone := fileZone(state.Snapshot, owner, edit.file)
		target := owner.Name == module.Name
		dependency := dependsOn(state.Snapshot, module.Name, owner.Name, true)
		if correction != nil && edit.file == correction.Path && target && zone == "evals" {
			continue
		}
		switch {
		case correction != nil && (target || zone == "worker_writable"),
			edit.file == "fireweed.yaml",
			strings.HasPrefix(edit.file, ".fireweed/") && !isRunArtifact(edit.file) && !strings.HasPrefix(edit.file, ".fireweed/drills/"),
			(target || dependency) && edit.file == path.Join(owner.Dir, "SPEC.md"),
			dependency && zone == "interface",
			target && state.Phase != "evals" && (zone == "evals" || zone == "interface"):
			return failure("P01", edit.file, "phase input changed since the saved attempt: %s", edit.file)
		}
	}
	return nil
}

func incompatiblePatch(file string, err error) error {
	return coded("P01", file, fmt.Errorf("apply saved attempt: %w", err))
}

// recoveryTrees builds the approved state-only commit and the separate
// working tree. Only the approved commit will become the phase base.
func recoveryTrees(root, base string, change project.Change, approved string, saved savedAttempt, subject string) (commit, target string, err error) {
	err = tempIndex(root, base, func(env map[string]string) error {
		if err := stageRecoveryDocument(root, base, change.Path, approved, env); err != nil {
			return err
		}
		var err error
		commit, err = commitIndex(root, base, subject, env)
		if err != nil {
			return err
		}
		target, err = recoveryTree(root, base, change.Path, approved, saved, env)
		return err
	})
	return
}

func recoveryTree(root, base, file, approved string, saved savedAttempt, env map[string]string) (string, error) {
	doc, err := contracts.ParseDocument(approved)
	if err != nil {
		return "", err
	}
	working, err := contracts.RenderDocument(restoreAttemptDocument(doc, saved.doc))
	if err != nil {
		return "", err
	}
	if err := stageRecoveryDocument(root, base, file, working, env); err != nil {
		return "", err
	}
	if saved.patch != "" {
		if _, err := gitInput(root, []byte(saved.patch), env, "apply", "--cached", "--"); err != nil {
			return "", incompatiblePatch(file, err)
		}
	}
	out, err := gitInput(root, nil, env, "write-tree")
	return strings.TrimSpace(out), err
}

func stageRecoveryDocument(root, base, file, text string, env map[string]string) error {
	entry, err := git(root, "--literal-pathspecs", "ls-tree", base, "--", file)
	if err != nil {
		return err
	}
	mode, _, _ := strings.Cut(entry, " ")
	if mode != "100644" && mode != "100755" {
		return failure("P01", file, "recovery requires a regular tracked change document")
	}
	blob, err := gitstore.WriteBlob(root, []byte(text))
	if err != nil {
		return err
	}
	_, err = gitInput(root, nil, env, "update-index", "--cacheinfo", mode, blob, file)
	return err
}

func resumeRecovery(ctx context.Context, repo gitstore.Repository, held claim, claimOID string, request model.RecoverRequest) (model.State, error) {
	var state model.State
	pending := held.Recovery
	if pending.Attempt != request.Attempt || pending.Reason != request.Reason {
		return state, failure("P02", held.Path, "recovery of attempt %d is already pending with a different request", pending.Attempt)
	}
	if repo.Head != held.Base {
		return state, failure("P05", held.Path, "HEAD changed during recovery from %s to %s", held.Base, repo.Head)
	}
	snapshot, err := held.snapshot(repo.Root)
	if err != nil {
		return state, err
	}
	state.Snapshot = snapshot
	doc, err := held.approvedDocument()
	if err != nil {
		return state, err
	}
	state.Change, err = parseChange(changeIdentity(held.Path), doc)
	if err != nil {
		return state, err
	}
	state.Phase, state.Run = str(doc.Frontmatter["phase"]), str(doc.Frontmatter["run"])
	saved, err := readAttempt(repo.Root, state.Change, attemptName(state.Change, pending.Attempt), pending.OID)
	if err != nil {
		return state, coded("P01", held.Path, err)
	}
	var target string
	err = tempIndex(repo.Root, pending.Original, func(env map[string]string) error {
		var err error
		target, err = recoveryTree(repo.Root, pending.Original, held.Path, held.Approved, saved, env)
		return err
	})
	if err != nil {
		return state, err
	}
	return finishRecovery(ctx, state, held, claimOID, target)
}

func recoveryPublishError(repo gitstore.Repository, change project.Change, cause error) error {
	if _, _, err := recoveryClaim(repo.Root, change); err != nil {
		return errors.Join(err, cause)
	}
	if _, found, err := gitstore.Ref(repo.Root, claimsPrefix+change.Slug); err == nil && found {
		return coded("P02", change.Path, cause)
	}
	head, err := git(repo.Root, "rev-parse", "--verify", "HEAD")
	if err == nil && strings.TrimSpace(head) != repo.Head {
		return coded("P05", change.Path, cause)
	}
	return cause
}

func finishRecovery(ctx context.Context, state model.State, held claim, claimOID, target string) (model.State, error) {
	root, original := held.Worktree, held.Recovery.Original
	state.Head, state.PhaseBase, state.ClaimOID = held.Base, held.Base, claimOID
	if err := ctx.Err(); err != nil {
		return state, err
	}
	// The index can be at the original or the restored state on retry.
	// Replay also stages restored additions that Git otherwise ignores.
	index, err := restorationIndex(held, target)
	if err != nil {
		return state, err
	}
	if err := checkRecoveryIndex(root, original, held.Base, index); err != nil {
		return state, err
	}
	err = tempIndex(root, original, func(env map[string]string) error {
		if err := stageWorktree(root, env); err != nil {
			return err
		}
		if err := stageRecoveryAdditions(root, original, target, env); err != nil {
			return err
		}
		actual, err := gitInput(root, nil, env, "write-tree")
		if err != nil {
			return err
		}
		actual = strings.TrimSpace(actual)
		if err := checkRecoveryEdits(root, original, actual, target); err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		// A two-tree checkout leaves the real index alone and checks for
		// intervening edits and untracked files at the paths it updates.
		_, err = gitInput(root, nil, env, "read-tree", "-u", "-m", actual, target)
		return err
	})
	if err != nil {
		return state, err
	}
	if err := ctx.Err(); err != nil {
		return state, err
	}
	if err := checkRecoveryIndex(root, original, held.Base, index); err != nil {
		return state, err
	}
	if held.Recovery.Challenge == nil {
		_, err = git(root, "--literal-pathspecs", "reset", "-q", held.Base, "--", held.Path)
	} else {
		index, err = restorationIndex(held, target)
		if err == nil {
			_, err = git(root, "read-tree", index)
		}
	}
	if err != nil {
		return state, err
	}
	state.Change, err = readChange(root, "", changeIdentity(held.Path))
	if err != nil {
		return state, err
	}
	held.Recovery = nil
	finishedOID, err := encodeClaim(root, held)
	if err != nil {
		return state, err
	}
	if err := gitstore.CASRef(root, claimsPrefix+held.Slug, claimOID, finishedOID); err != nil {
		return state, coded("P02", held.Path, err)
	}
	state.ClaimOID = finishedOID
	return state, nil
}

func restorationIndex(held claim, target string) (string, error) {
	if held.Recovery.Challenge == nil {
		return held.Base, nil
	}
	root := held.Worktree
	var tree string
	err := tempIndex(root, held.Base, func(env map[string]string) error {
		if err := stageRecoveryAdditions(root, held.Base, target, env); err != nil {
			return err
		}
		out, err := gitInput(root, nil, env, "write-tree")
		tree = strings.TrimSpace(out)
		return err
	})
	return tree, err
}

// Saved additions can be ignored if they were staged before Block. Include
// any such paths already restored when comparing a retry with its target.
func stageRecoveryAdditions(root, original, target string, env map[string]string) error {
	edits, err := revisionChanges(root, original, target)
	if err != nil {
		return err
	}
	added := make(map[string]bool)
	for _, edit := range edits {
		if edit.status == "A" {
			added[edit.file] = true
		}
	}
	if len(added) == 0 {
		return nil
	}
	ignored, err := gitInput(root, nil, env, "ls-files", "--others", "--ignored", "--exclude-standard", "-z")
	if err != nil {
		return err
	}
	var paths strings.Builder
	for _, name := range gitFields(ignored) {
		if added[name] {
			paths.WriteString(name)
			paths.WriteByte(0)
		}
	}
	if paths.Len() == 0 {
		return nil
	}
	_, err = gitInput(root, []byte(paths.String()), env, "--literal-pathspecs", "add", "-f",
		"--pathspec-from-file=-", "--pathspec-file-nul")
	return err
}

func checkRecoveryIndex(root, original, recovered, restored string) error {
	head, err := git(root, "rev-parse", "--verify", "HEAD")
	if err != nil {
		return err
	}
	if strings.TrimSpace(head) != recovered {
		return failure("P05", "", "HEAD changed during recovery from %s to %s", recovered, strings.TrimSpace(head))
	}
	for _, base := range []string{original, recovered, restored} {
		staged, err := git(root, "diff", "--cached", "--name-only", base, "--")
		if err != nil {
			return err
		}
		if staged == "" {
			return nil
		}
	}
	return failure("P01", "", "index changed during recovery")
}

func checkRecoveryEdits(root, original, actual, target string) error {
	edited, err := revisionChanges(root, original, actual)
	if err != nil {
		return err
	}
	if len(edited) == 0 {
		return nil
	}
	remaining, err := revisionChanges(root, actual, target)
	if err != nil {
		return err
	}
	different := make(map[string]bool, len(remaining))
	for _, edit := range remaining {
		different[edit.file] = true
	}
	for _, edit := range edited {
		if different[edit.file] {
			return failure("P01", edit.file, "working file changed during recovery: %s", edit.file)
		}
	}
	return nil
}
