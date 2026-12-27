package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"strings"

	"github.com/lurkshark/fireweed/packages/contracts"
	"github.com/lurkshark/fireweed/packages/gitstore"
	"github.com/lurkshark/fireweed/packages/project"
	"github.com/lurkshark/fireweed/packages/workflow/model"
)

const correctionField = "eval_correction"
const pendingReplayField = "pending_replay"

type evalCorrection struct {
	model.Challenge
	base   string
	worker string
}

func correction(doc contracts.Document) *evalCorrection {
	record, found := doc.Frontmatter[correctionField]
	if !found {
		return nil
	}
	fields := mapping(record)
	return &evalCorrection{Challenge: *challengeIdentity(fields), base: str(fields["base"]), worker: str(fields["worker"])}
}

func pendingReplay(doc contracts.Document) *model.Challenge {
	if _, found := doc.Frontmatter[pendingReplayField]; !found {
		return nil
	}
	if scope := correction(doc); scope != nil {
		return &scope.Challenge
	}
	return &model.Challenge{}
}

func pendingReplayError(file string) error {
	return failure("P06", file, "saved implementation is pending replay")
}

func Review(ctx context.Context, request model.ReviewRequest) (model.State, error) {
	var state model.State
	if err := ctx.Err(); err != nil {
		return state, err
	}
	switch request.Disposition {
	case "implementation", "spec", "eval":
	default:
		return state, failure("P01", request.Change, "unknown review disposition %q", request.Disposition)
	}
	if strings.TrimSpace(request.Rationale) == "" {
		return state, failure("P01", request.Change, "review requires a nonblank rationale")
	}
	repo, change, err := committedPendingChange(request.Root, request.Change)
	if err != nil {
		return state, err
	}
	pending := pendingChallenge(change.Document)
	if pending == nil || pending.AttemptOID == "" || request.AttemptOID != pending.AttemptOID ||
		str(change.Document.Frontmatter["blocked"]) == "" {
		return state, failure("P01", change.Path, "review requires the matching pending challenge and saved attempt OID")
	}
	if err := requireUnclaimed(repo.Root, change); err != nil {
		return state, err
	}
	if err := clean(repo.Root, "review"); err != nil {
		return state, err
	}
	state, err = recoveryState(repo, change, true)
	if err != nil {
		return state, err
	}
	challenge, err := readChallengeAttempt(repo.Root, change, *pending)
	if err != nil {
		return state, err
	}
	saved, err := compatibleAttemptFor(state, ref{challenge.AttemptRef, challenge.AttemptOID}, true)
	if err != nil {
		return state, err
	}
	worker := str(mapping(change.Document.Frontmatter[pendingChallengeField])["worker"])
	if worker == "" {
		worker = str(mapping(state.Snapshot.Config["agent"])["default"])
	}
	reviewer, err := reviewAgent(state.Snapshot.Config, worker)
	if err != nil || request.Reviewer != reviewer.Alias {
		return state, failure("P01", change.Path, "review requires the configured reviewer independent of the implementation worker")
	}

	doc := change.Document
	doc.Frontmatter = maps.Clone(doc.Frontmatter)
	delete(doc.Frontmatter, pendingChallengeField)
	record := fmt.Sprintf("- %s reviewed %s at %s (%s), disposition %s.\n  Rationale: %s",
		request.Reviewer, challenge.ID, challenge.AttemptRef, challenge.AttemptOID,
		request.Disposition, recoveryRecordText(request.Rationale))
	if request.Disposition == "eval" {
		record += "\n  Original audit: " + recoveryRecordText(section(doc, "Audit"))
	}
	doc.Body = appendSection(doc, "Challenge review", record)
	subject := "review: " + numberedName(change)
	switch request.Disposition {
	case "implementation":
		delete(doc.Frontmatter, "blocked")
		return publishRestoration(ctx, state, doc, saved, subject, challenge)
	case "spec":
		reason := fmt.Sprintf("spec conflict for %s", challenge.ID)
		doc.Frontmatter["blocked"] = reason
		doc.Body = appendSection(doc, "Questions", "- "+reason+": "+recoveryRecordText(request.Rationale))
		state, err = publishReview(ctx, state, doc, subject, false)
		if err != nil {
			return state, err
		}
		return state, blockedError(state, reason)
	default: // eval
		if _, err := correctionAuditor(state.Snapshot.Config, worker); err != nil {
			return state, coded("P01", change.Path, err)
		}
		rounds := integer(doc.Frontmatter["audit_rounds"], 0)
		if rounds >= integer(mapping(state.Snapshot.Config["audit"])["max_rounds"], 2) {
			return state, failure("P01", change.Path, "eval correction requires an unused audit return")
		}
		if err := checkPhaseInputs(state, saved.base, pending); err != nil {
			return state, err
		}
		if err := preserveFailFirst(state, challenge); err != nil {
			return state, err
		}
		delete(doc.Frontmatter, "blocked")
		doc.Frontmatter["phase"] = "evals"
		doc.Frontmatter["audit_rounds"] = rounds + 1
		doc.Frontmatter[correctionField] = map[string]any{
			"id": challenge.ID, "path": challenge.Path, "attempt_ref": challenge.AttemptRef,
			"attempt_oid": challenge.AttemptOID, "base": saved.base, "worker": worker,
		}
		return publishReview(ctx, state, doc, subject, true)
	}
}

func committedPendingChange(root, selector string) (gitstore.Repository, project.Change, error) {
	repo, err := gitstore.Inspect(root)
	if err != nil {
		return repo, project.Change{}, err
	}
	paths, err := changePaths(repo.Root, repo.Head, pendingDir)
	if err != nil {
		return repo, project.Change{}, err
	}
	change, err := selectChange(paths, selector)
	if err != nil {
		return repo, change, err
	}
	change, err = readChange(repo.Root, repo.Head, change)
	return repo, change, err
}

func requireUnclaimed(root string, change project.Change) error {
	_, oid, err := recoveryClaim(root, change)
	if err == nil && oid != "" {
		err = failure("P02", change.Path, "claim already held for %s", change.Slug)
	}
	return err
}

func reviewAgent(config map[string]any, worker string) (project.AgentProfile, error) {
	alias := str(mapping(config["challenge"])["reviewer"])
	if alias == "" {
		return project.AgentProfile{}, errors.New("challenge.reviewer must name a configured agent")
	}
	reviewer, err := project.ResolveAgentProfile(config, "worker", alias)
	if err != nil {
		return reviewer, err
	}
	if err := independentOfWorker(config, reviewer, worker); err != nil {
		return reviewer, err
	}
	return reviewer, nil
}

func independentOfWorker(config map[string]any, candidate project.AgentProfile, worker string) error {
	if worker == "" {
		return nil
	}
	command, _, err := project.ResolveAgentCommand(config, "worker", worker)
	if err != nil {
		return err
	}
	if candidate.Alias == worker || sameAgentCommand(candidate.Command, command) {
		return fmt.Errorf("agent %q shares the implementation worker's identity or command", candidate.Alias)
	}
	return nil
}

func sameAgentCommand(a, b any) bool {
	if shell, ok := a.(string); ok {
		other, ok := b.(string)
		return ok && strings.TrimSpace(shell) == strings.TrimSpace(other)
	}
	return reflect.DeepEqual(a, b)
}

func correctionAuditor(config map[string]any, worker string) (project.AgentProfile, error) {
	if !auditEnabled(config) {
		return project.AgentProfile{}, errors.New("eval correction requires enabled independent audit")
	}
	auditor, err := project.ResolveAgentProfile(config, "audit", "")
	if err != nil {
		return auditor, err
	}
	if auditor.UsesWorkerDefault {
		return auditor, errors.New("eval correction requires a separate configured auditor")
	}
	return auditor, independentOfWorker(config, auditor, worker)
}

func publishReview(ctx context.Context, state model.State, doc contracts.Document, subject string, hold bool) (model.State, error) {
	root := state.Snapshot.Root
	change, err := parseChange(state.Change, doc)
	if err != nil {
		return state, err
	}
	approved, err := contracts.RenderDocument(doc)
	if err != nil {
		return state, err
	}
	var commit string
	err = tempIndex(root, state.Head, func(env map[string]string) error {
		if err := stageRecoveryDocument(root, state.Head, change.Path, approved, env); err != nil {
			return err
		}
		var err error
		commit, err = commitIndex(root, state.Head, subject, env)
		return err
	})
	if err != nil {
		return state, err
	}
	var oid string
	if hold {
		held, err := restorationClaim(state, commit, approved)
		if err != nil {
			return state, err
		}
		oid, err = encodeNewClaim(root, &held)
		if err != nil {
			return state, err
		}
	}
	if err := checkRestorationStart(ctx, state); err != nil {
		return state, err
	}
	if _, err := git(root, "read-tree", "-u", "-m", state.Head, commit); err != nil {
		return state, err
	}
	if err := publish(root, state.Head, commit, claimsPrefix+change.Slug, "", oid); err != nil {
		_, rollback := git(root, "read-tree", "-u", "-m", commit, state.Head)
		return state, errors.Join(err, rollback)
	}
	state.Change, state.Phase = change, str(doc.Frontmatter["phase"])
	state.Head, state.PhaseBase, state.ClaimOID = commit, commit, oid
	return state, nil
}

func restorationClaim(state model.State, commit, approved string) (claim, error) {
	declarations, err := project.ConditionalCases(state.Snapshot.Root, state.Change.Path, false)
	if err != nil {
		return claim{}, err
	}
	projection, err := recordSnapshot(state.Snapshot)
	projection.ConditionalCases = declarations
	return claim{Worktree: state.Snapshot.Root, Slug: state.Change.Slug, Path: state.Change.Path,
		Base: commit, Approved: approved, Projection: projection}, err
}

func checkRestorationStart(ctx context.Context, state model.State) error {
	if err := requireUnclaimed(state.Snapshot.Root, state.Change); err != nil {
		return err
	}
	if err := clean(state.Snapshot.Root, "restore"); err != nil {
		return err
	}
	return ctx.Err()
}
