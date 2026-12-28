package lifecycle

import (
	"context"
	"maps"
	"reflect"
	"strings"

	"github.com/lurkshark/fireweed/packages/checks"
	"github.com/lurkshark/fireweed/packages/contracts"
	"github.com/lurkshark/fireweed/packages/gitstore"
	"github.com/lurkshark/fireweed/packages/project"
	"github.com/lurkshark/fireweed/packages/workflow/model"
)

func PendingReplay(root, selector string) (*model.Challenge, error) {
	repo, change, err := committedPendingChange(root, selector)
	if err != nil {
		return nil, err
	}
	if pending := pendingReplay(change.Document); pending != nil {
		return pending, nil
	}
	return interruptedChallengeReplay(repo, change)
}

func interruptedChallengeReplay(repo gitstore.Repository, change project.Change) (*model.Challenge, error) {
	name := claimsPrefix + change.Slug
	oid, found, err := gitstore.Ref(repo.Root, name)
	if !found || err != nil {
		return nil, err
	}
	held, err := readClaim(repo.Root, ref{name, oid})
	if err == nil && held.Path == change.Path && held.Base == repo.Head && held.Recovery != nil {
		return held.Recovery.Challenge, nil
	}
	return nil, err
}

func ResumeReplay(ctx context.Context, root, selector string) (model.State, error) {
	var state model.State
	if err := ctx.Err(); err != nil {
		return state, err
	}
	repo, change, err := committedPendingChange(root, selector)
	if err != nil {
		return state, err
	}
	held, oid, err := recoveryClaim(repo.Root, change)
	if err != nil {
		return state, err
	}
	if oid != "" && held.Recovery.Challenge != nil {
		return resumeChallengeRestoration(ctx, repo, change, held, oid)
	}
	pending := pendingReplay(change.Document)
	if pending == nil || oid != "" || str(change.Document.Frontmatter["blocked"]) != "" {
		return state, failure("P01", change.Path, "change has no implementation awaiting replay")
	}
	if err := clean(repo.Root, "replay"); err != nil {
		return state, err
	}
	state, err = recoveryState(repo, change, true)
	if err != nil {
		return state, err
	}
	auditBase := str(change.Document.Frontmatter[pendingReplayField])
	if err := requireAncestor(state, auditBase); err != nil {
		return state, err
	}
	if err := recoveryPhaseInputs(state, auditBase); err != nil {
		return state, err
	}
	challenge, err := readChallengeAttempt(repo.Root, change, *pending)
	if err != nil {
		return state, err
	}
	saved, err := replayAttempt(state, challenge)
	if err != nil {
		return state, err
	}
	doc := change.Document
	doc.Frontmatter = maps.Clone(doc.Frontmatter)
	delete(doc.Frontmatter, pendingReplayField)
	delete(doc.Frontmatter, correctionField)
	return publishRestoration(ctx, state, doc, saved, "replay: "+numberedName(change), challenge)
}

func replayAttempt(state model.State, challenge model.Challenge) (savedAttempt, error) {
	root, change := state.Snapshot.Root, state.Change
	saved, err := readAttempt(root, change, challenge.AttemptRef, challenge.AttemptOID)
	if err != nil {
		return saved, coded("P01", challenge.AttemptRef, err)
	}
	if scope := correction(change.Document); scope == nil || saved.base != scope.base {
		return saved, failure("P01", change.Path, "reviewed implementation base does not match the saved attempt")
	}
	if err := requireAncestor(state, saved.base); err != nil {
		return saved, err
	}
	original, err := readChange(root, saved.base, change)
	if err != nil {
		return saved, err
	}
	if err := requireOriginalObligations(change, original); err != nil {
		return saved, err
	}

	// Retain correction notes or decisions where both workers edited a section.
	for _, name := range []string{"Decisions", "Questions", "Notes"} {
		if !sameSection(change.Document, original.Document, name) {
			saved.doc.Body = contracts.ReplaceSection(saved.doc.Body, name, section(change.Document, name))
		}
	}
	return saved, nil
}

func requireOriginalObligations(change, original project.Change) error {
	before := maps.Clone(original.Document.Frontmatter)
	after := maps.Clone(change.Document.Frontmatter)
	for _, key := range []string{"phase", "audit_rounds", correctionField, pendingReplayField} {
		delete(before, key)
		delete(after, key)
	}
	editable := []string{"Decisions", "Questions", "Notes", "Audit", "Provenance", "Recovery", "Challenge review"}
	if !reflect.DeepEqual(before, after) || immutableBody(original.Document, editable) != immutableBody(change.Document, editable) {
		return failure("P03", change.Path, "approved obligations differ from the reviewed implementation")
	}
	return nil
}

func requireAncestor(state model.State, base string) error {
	if base == "" {
		return failure("P01", state.Change.Path, "missing reviewed phase base")
	}
	if _, err := git(state.Snapshot.Root, "merge-base", "--is-ancestor", base, state.Head); err != nil {
		return coded("P05", state.Change.Path, err)
	}
	return nil
}

func publishRestoration(ctx context.Context, state model.State, doc contracts.Document, saved savedAttempt, subject string, challenge model.Challenge) (model.State, error) {
	root, change := state.Snapshot.Root, state.Change
	if err := checkRestorationZones(state, saved.base, challenge.AttemptOID); err != nil {
		return state, err
	}
	if saved.patch != "" {
		if _, err := gitInput(root, []byte(saved.patch), nil, "apply", "--check", "--"); err != nil {
			return state, incompatiblePatch(change.Path, err)
		}
	}
	approved, err := contracts.RenderDocument(doc)
	if err != nil {
		return state, err
	}
	commit, target, err := recoveryTrees(root, state.Head, change, approved, saved, subject)
	if err != nil {
		return state, err
	}
	held, err := restorationClaim(state, commit, approved)
	if err != nil {
		return state, err
	}
	// Publish the state-only commit and the retry inputs together. The saved
	// patch is restored into the worktree by the same mechanism as recovery.
	held.Recovery = &pendingRecovery{Original: state.Head, Challenge: &model.Challenge{
		ID: challenge.ID, Path: challenge.Path, AttemptRef: challenge.AttemptRef, AttemptOID: challenge.AttemptOID,
	}}
	oid, err := encodeNewClaim(root, &held)
	if err != nil {
		return state, err
	}
	if err := checkRestorationStart(ctx, state); err != nil {
		return state, err
	}
	if err := publish(root, state.Head, commit, claimsPrefix+change.Slug, "", oid); err != nil {
		return state, err
	}
	return finishRecovery(ctx, state, held, oid, target)
}

func checkRestorationZones(state model.State, base, attempt string) error {
	files, err := revisionChanges(state.Snapshot.Root, base, attempt)
	if err != nil {
		return err
	}
	var changes []gitstore.Change
	for _, edit := range files {
		changes = append(changes, gitstore.Change{Path: edit.file, Status: edit.status})
	}
	return staticFailure(checks.Zones(checks.ZoneRequest{
		Snapshot: state.Snapshot, Module: state.Change.Module, Phase: "impl",
		ChangePath: state.Change.Path, Base: state.Head, Changes: changes,
	}))
}

func resumeChallengeRestoration(ctx context.Context, repo gitstore.Repository, change project.Change, held claim, oid string) (model.State, error) {
	state := model.State{Change: change, Head: repo.Head, PhaseBase: held.Base, ClaimOID: oid,
		Run: str(change.Document.Frontmatter["run"]), Phase: str(change.Document.Frontmatter["phase"])}
	if repo.Head != held.Base {
		return state, failure("P05", change.Path, "HEAD changed during replay")
	}
	var err error
	state.Snapshot, err = held.snapshot(repo.Root)
	if err != nil {
		return state, err
	}
	retry := held.Recovery
	challenge, err := readChallengeAttempt(repo.Root, change, *retry.Challenge)
	if err != nil {
		return state, err
	}
	parent, err := readChange(repo.Root, retry.Original, change)
	if err != nil {
		return state, err
	}
	var saved savedAttempt
	if pendingReplay(parent.Document) != nil {
		earlier := state
		earlier.Change, earlier.Head = parent, retry.Original
		saved, err = replayAttempt(earlier, challenge)
	} else {
		saved, err = readAttempt(repo.Root, change, challenge.AttemptRef, challenge.AttemptOID)
	}
	if err != nil {
		return state, err
	}
	var target string
	err = tempIndex(repo.Root, retry.Original, func(env map[string]string) error {
		var err error
		target, err = recoveryTree(repo.Root, retry.Original, change.Path, held.Approved, saved, env)
		return err
	})
	if err != nil {
		return state, err
	}
	return finishRecovery(ctx, state, held, oid, target)
}

func verifyCorrectionBase(state model.State, scope *evalCorrection) error {
	root := state.Snapshot.Root
	challenge, err := readChallengeAttempt(root, state.Change, scope.Challenge)
	if err != nil {
		return err
	}
	parent, err := git(root, "rev-parse", "--verify", challenge.AttemptOID+"^")
	if err != nil {
		return err
	}
	if strings.TrimSpace(parent) != scope.base {
		return failure("P01", state.Change.Path, "eval correction base differs from the saved implementation base")
	}
	if err := requireAncestor(state, scope.base); err != nil {
		return err
	}
	original, err := readChange(state.Snapshot.Root, scope.base, state.Change)
	if err != nil {
		return err
	}
	if err := requireOriginalObligations(state.Change, original); err != nil {
		return err
	}
	return checkPhaseInputs(state, scope.base, &scope.Challenge)
}

func verifyCorrectionAudit(state model.State, scope *evalCorrection, alias string) error {
	auditor, err := correctionAuditor(state.Snapshot.Config, scope.worker)
	if err != nil {
		return coded("P09", state.Change.Path, err)
	}
	if alias != auditor.Alias {
		return failure("P09", state.Change.Path, "eval correction requires a fresh submission from auditor %q", auditor.Alias)
	}
	return nil
}
