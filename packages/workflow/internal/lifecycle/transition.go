package lifecycle

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"maps"
	"os"
	"path"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/lurkshark/fireweed/packages/assets"
	"github.com/lurkshark/fireweed/packages/checks"
	"github.com/lurkshark/fireweed/packages/contracts"
	"github.com/lurkshark/fireweed/packages/gitstore"
	"github.com/lurkshark/fireweed/packages/project"
	"github.com/lurkshark/fireweed/packages/workflow/model"
)

func Done(ctx context.Context, request model.Request) (model.Result, error) {
	state, held, err := loadHeld(request.Root, request.Change)
	result := model.Result{State: state}
	if err != nil {
		return result, err
	}
	if err := supported(state); err != nil {
		return result, err
	}
	if request.InvocationID != "" {
		record, found, err := Invocation(state.Snapshot.Root, request.InvocationID)
		if err != nil {
			return result, err
		}
		if !found || record.ClaimOID != state.ClaimOID || record.Change != held.Path {
			return result, failure("P02", held.Path, "invocation does not match the held phase and agent")
		}
		repo, err := gitstore.Inspect(state.Snapshot.Root)
		if err != nil {
			return result, err
		}
		finished, err := finishInvocation(ctx, repo, model.FinishInvocationRequest{
			ID: record.ID, ClaimOID: state.ClaimOID, Role: record.Role, AgentAlias: request.AgentAlias,
			PromptID: record.PromptID, Bin: request.Bin, Host: model.InvocationHostReport{Succeeded: true},
		}, request.Timeout)
		return finished.Result, err
	}
	unlock, err := lockManualTransition(state)
	if err != nil {
		return result, err
	}
	defer unlock()
	return done(ctx, request, state, held, nil, nil)
}

func declaresBlock(doc contracts.Document) bool {
	return strings.TrimSpace(str(doc.Frontmatter["blocked"])) != "" && strings.TrimSpace(section(doc, "Questions")) != ""
}

func done(ctx context.Context, request model.Request, state model.State, held claim, completion *invocationCompletion, auditBody *string) (model.Result, error) {
	result := model.Result{State: state}
	if completion != nil && ctx.Err() != nil {
		return result, ctx.Err()
	}
	reason := strings.TrimSpace(str(state.Change.Document.Frontmatter["blocked"]))
	questions := section(state.Change.Document, "Questions")
	declaringBlock := declaresBlock(state.Change.Document)
	if state.Phase == "impl" {
		notes := section(state.Change.Document, "Notes")
		if fences := challengeFences(notes); len(fences) > 0 {
			return submitChallenge(result, held, declaringBlock, request.AgentAlias, notes, fences, completion)
		}
	}
	if state.Phase != "audit" && declaringBlock {
		if correction(state.Change.Document) != nil || completion != nil {
			if _, err := checkZones(&result); err != nil {
				return result, verificationFailure{err}
			}
		}
		blocked, err := block(state, held, reason, questions, completion)
		result.State = blocked.State
		if err != nil {
			return result, err
		}
		return result, blockedError(state, reason)
	}

	root := state.Snapshot.Root
	tree, err := worktreeTree(root, state.PhaseBase)
	if err != nil {
		return result, err
	}
	// The submission was read when loading the claim, before capturing the tree.
	captured, err := readChange(root, tree, state.Change)
	if err != nil || !reflect.DeepEqual(captured.Document, state.Change.Document) {
		return result, changedDuringVerification(state.Change.Path)
	}
	if auditBody != nil {
		// Verify the admitted audit body against the captured checkout.
		state.Change.Document.Body = *auditBody
	}
	request.Quick = false
	var submission phaseSubmission
	result, err = verify(ctx, request, state, held, &submission)
	if err != nil {
		err = verificationFailure{err}
	}
	if saveErr := completion.recordVerification(result, err); saveErr != nil {
		return result, saveErr
	}
	if err != nil {
		return result, err
	}

	if err := checkPhaseStillHeld(&result); err != nil {
		return result, err
	}

	doc := state.Change.Document
	doc.Body = submission.body
	doc.Frontmatter = maps.Clone(doc.Frontmatter)
	next, blockReason := "applied", ""
	scope := correction(doc)
	replay := false
	switch state.Phase {
	case "evals":
		next = "audit"
		if scope != nil {
			round := integer(doc.Frontmatter["audit_rounds"], 0)
			report := result.Reports[state.Change.Module]
			if err := writeJSON(correctionReportPath(state, scope.Challenge, fmt.Sprintf("round-%d", round)), report); err != nil {
				return result, err
			}
			// The original pass lives in the review record. A subsequent
			// return to evals keeps its findings for the next audit scope.
			if old, err := contracts.ParseAudit(section(doc, "Audit")); err == nil && old.Pass {
				doc.Body = contracts.ReplaceSection(doc.Body, "Audit", "\n")
			}
		} else if !auditEnabled(state.Snapshot.Config) {
			next = "impl"
		}
	case "audit":
		audit := submission.audit
		next, blockReason = audit.next, audit.blocked
		if scope != nil && next == "impl" {
			doc.Frontmatter[pendingReplayField] = state.PhaseBase
			replay = true
		}
		_, separator := splitTrailingBlankLines(section(doc, "Audit"))
		doc.Body = contracts.ReplaceSection(doc.Body, "Audit", strings.TrimSuffix(audit.text, "\n")+separator)
		if next == "evals" {
			doc.Frontmatter["audit_rounds"] = audit.rounds
		}
		if blockReason != "" {
			doc.Frontmatter["blocked"] = blockReason
			doc.Body = appendSection(doc, "Questions", audit.text)
		}
	}
	doc.Frontmatter["phase"] = next
	line, err := provenance(state, request.Agent, result.Reports, completion)
	if err != nil {
		return result, err
	}
	prior, _ := splitTrailingBlankLines(section(doc, "Provenance"))
	if prior == "" {
		prior = "\n"
	}
	doc.Body = contracts.ReplaceSection(doc.Body, "Provenance", joinAtLineBoundary(prior, line)+"\n\n")
	var blockErr error
	if blockReason != "" {
		blockErr = blockedError(state, blockReason)
	}
	result, err = finishPhase(result, held, doc, tree, next == "applied" || blockReason != "" || replay, blockErr, completion)
	if err == nil && blockReason != "" {
		err = blockErr
	}
	return result, err
}

func blockedError(state model.State, reason string) error {
	return failure("P06", state.Change.Path, "change blocked: %s", reason)
}

func playbook(root, name string) (string, error) {
	data, err := os.ReadFile(disk(root, path.Join(".fireweed/playbooks", name+".md")))
	if err == nil {
		return string(data), nil
	}
	if !os.IsNotExist(err) {
		return "", err
	}
	return assets.Playbook(name)
}

func playbookName(state model.State) string {
	if regenerate, _ := state.Change.Document.Frontmatter["regenerate"].(bool); regenerate && state.Phase == "impl" {
		return "regenerate"
	}
	return state.Phase
}

func provenance(state model.State, agent string, reports map[string]checks.Report, completion *invocationCompletion) (string, error) {
	if agent == "" {
		agent = "manual"
	}
	var book string
	var err error
	delivery := ""
	if completion != nil {
		agent = completion.entry.AgentAlias
		delivery = " delivery=host"
		book, err = approvedInvocationPlaybook(state)
	} else {
		book, err = playbook(state.Snapshot.Root, playbookName(state))
	}
	if err != nil {
		return "", err
	}
	if strings.ContainsAny(agent, "\r\n") {
		agent = strconv.Quote(agent)
	}
	total, failing, passing := 0, 0, 0
	for _, report := range reports {
		for _, c := range report.Cases {
			total++
			switch c.Result {
			case "pass":
				passing++
			case "fail", "error":
				failing++
			}
		}
	}
	return fmt.Sprintf("- %s %s agent=%s%s fireweed=%s playbook=%x tests=%d failing=%d passing=%d",
		state.Phase, time.Now().UTC().Format(time.RFC3339Nano), agent, delivery, assets.Version(),
		sha256.Sum256([]byte(book)), total, failing, passing), nil
}

func finishPhase(result model.Result, held claim, doc contracts.Document, verifiedTree string, release bool, blockErr error, completion *invocationCompletion) (model.Result, error) {
	state := result.State
	root := state.Snapshot.Root
	phase := str(doc.Frontmatter["phase"])
	identity := state.Change
	var files []fileEdit
	var applicationErr error
	if phase == "applied" {
		identity.Path = archivePath(state.Change)
		files, applicationErr = prepareApplication(&result, identity.Path)
	}
	text, err := contracts.RenderDocument(doc)
	if err != nil {
		return result, err
	}
	files = append(files, fileEdit{name: identity.Path, contents: []byte(text)})
	change, err := parseChange(identity, doc)
	if err != nil {
		return result, err
	}
	// Capture the work for the commit before applying the controller's own edits.
	if err := checkVerifiedTree(&result, verifiedTree); err != nil {
		return result, err
	}
	if applicationErr != nil {
		return result, applicationErr
	}
	var commit string
	err = tempIndex(root, verifiedTree, func(index map[string]string) error {
		for _, edit := range files {
			if err := edit.stage(root, index); err != nil {
				return err
			}
		}
		var err error
		commit, err = commitIndex(root, state.PhaseBase, state.Phase+": "+numberedName(change), index)
		return err
	})
	if err != nil {
		return result, err
	}
	var claimOID string
	if !release {
		held.Base, held.Approved = commit, text
		claimOID, err = encodeClaim(root, held)
		if err != nil {
			return result, err
		}
	}
	next := result
	next.State.Change, next.State.Phase = change, phase
	next.State.Head, next.State.PhaseBase, next.State.ClaimOID = commit, commit, claimOID
	if err := completion.prepareTransition(verifiedTree, next, blockErr, "", ""); err != nil {
		return result, err
	}
	rollback, err := editFiles(root, files)
	if err != nil {
		return result, completion.rollback(err, rollback)
	}
	if phase == "applied" {
		diagnostics := project.Check(root)
		if err := staticFailure(diagnostics); err != nil {
			result.Diagnostics = append(result.Diagnostics, diagnostics...)
			return result, completion.rollback(err, rollback)
		}
	}
	if err := completion.checkPublication(state); err != nil {
		return result, completion.rollback(err, rollback)
	}
	if err := completion.publish(root, state.PhaseBase, commit, claimsPrefix+held.Slug, state.ClaimOID, claimOID); err != nil {
		if completion != nil {
			return result, err
		}
		return result, completion.rollback(err, rollback)
	}
	_, err = git(root, "reset", "-q", commit, "--", ".")
	return next, err
}

func prepareApplication(result *model.Result, archive string) ([]fileEdit, error) {
	state := result.State
	root := state.Snapshot.Root
	for _, d := range project.Check(root) {
		if !d.Warning {
			result.Diagnostics = append(result.Diagnostics, d)
			return nil, staticFailure([]project.Diagnostic{d})
		}
	}
	spec, err := appliedSpec(state)
	if err != nil {
		return nil, err
	}
	if _, err := os.Lstat(disk(root, archive)); err == nil {
		return nil, failure("P01", archive, "archive already exists: %s", archive)
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	var files []fileEdit
	if spec.name != "" {
		files = append(files, spec)
	}
	return append(files, fileEdit{name: state.Change.Path, remove: true}), nil
}

func appliedSpec(state model.State) (fileEdit, error) {
	change := state.Change
	addedDecisions := strings.TrimSpace(section(change.Document, "Decisions"))
	removedDecisions := strings.TrimSpace(section(change.Document, "Removed decisions"))
	_, hasSet := change.Document.Frontmatter["set"]
	if len(change.Added)+len(change.Modified)+len(change.Removed) == 0 && !hasSet && addedDecisions == "" && removedDecisions == "" {
		return fileEdit{}, nil
	}
	// Project uses the shared application rules for set values and spec edits.
	snapshot, err := project.Project(state.Snapshot.Root, change.Path)
	if err != nil {
		return fileEdit{}, err
	}
	module := moduleNamed(snapshot, change.Module)
	doc := module.Document
	if addedDecisions != "" || removedDecisions != "" {
		doc.Body = applyDecisions(doc, change.Slug, addedDecisions, removedDecisions)
	}
	text, err := contracts.RenderDocument(doc)
	return fileEdit{name: path.Join(module.Dir, "SPEC.md"), contents: []byte(text)}, err
}

func decisionEntries(body string) []string {
	var entries []string
	for _, paragraph := range strings.Split(strings.TrimSpace(body), "\n\n") {
		var entry string
		for _, line := range strings.Split(paragraph, "\n") {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "- ") && entry != "" {
				entries = append(entries, entry)
				entry = ""
			}
			if entry == "" {
				entry = line
			} else if line != "" {
				entry += "\n" + line
			}
		}
		if entry != "" {
			entries = append(entries, entry)
		}
	}
	return entries
}

func applyDecisions(doc contracts.Document, slug, added, removed string) string {
	entries := decisionEntries(section(doc, "Decisions"))
	remove := decisionEntries(removed)
	entries = slices.DeleteFunc(entries, func(entry string) bool {
		for _, quoted := range remove {
			quote := strings.Trim(strings.TrimPrefix(strings.TrimPrefix(quoted, "- "), "> "), "\"")
			_, body, attributed := strings.Cut(strings.TrimPrefix(entry, "- "), ": ")
			if quote == entry || quote == strings.TrimPrefix(entry, "- ") || attributed && quote == body {
				return true
			}
		}
		return false
	})
	for _, decision := range decisionEntries(added) {
		entries = append(entries, "- "+slug+": "+strings.TrimPrefix(decision, "- "))
	}
	return contracts.ReplaceSection(doc.Body, "Decisions", "\n"+strings.Join(entries, "\n\n")+"\n")
}

type fileEdit struct {
	name     string
	contents []byte
	remove   bool
}

// Stage the controller's edits on the verified tree without rereading the checkout.
func (edit fileEdit) stage(root string, index map[string]string) error {
	if edit.remove {
		_, err := gitInput(root, nil, index, "update-index", "--force-remove", "--", edit.name)
		return err
	}
	entry, err := gitInput(root, nil, index, "--literal-pathspecs", "ls-files", "--stage", "-z", "--", edit.name)
	if err != nil {
		return err
	}
	mode := "100644"
	if strings.HasPrefix(entry, "100755 ") {
		mode = "100755"
	}
	blob, err := gitstore.WriteBlob(root, edit.contents)
	if err != nil {
		return err
	}
	_, err = gitInput(root, nil, index, "update-index", "--add", "--cacheinfo", mode, blob, edit.name)
	return err
}

func (edit fileEdit) apply(root string) error {
	if edit.remove {
		err := os.Remove(disk(root, edit.name))
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	return writeFile(disk(root, edit.name), edit.contents)
}

func editFiles(root string, edits []fileEdit) (func() error, error) {
	var previous []fileEdit
	rollback := func() error {
		var err error
		for i := len(previous) - 1; i >= 0; i-- {
			if restoreErr := previous[i].apply(root); restoreErr != nil {
				err = errors.Join(err, restoreErr)
			}
		}
		return err
	}
	for _, edit := range edits {
		data, err := os.ReadFile(disk(root, edit.name))
		if err != nil && !os.IsNotExist(err) {
			return rollback, err
		}
		previous = append(previous, fileEdit{name: edit.name, contents: data, remove: os.IsNotExist(err)})
		if err := edit.apply(root); err != nil {
			return rollback, err
		}
	}
	return rollback, nil
}

func snapshotWorktree(root, base, message string) (string, error) {
	var commit string
	err := tempIndex(root, base, func(env map[string]string) error {
		if err := stageWorktree(root, env); err != nil {
			return err
		}
		var err error
		commit, err = commitIndex(root, base, message, env)
		return err
	})
	return commit, err
}

func worktreeTree(root, base string) (string, error) {
	var tree string
	err := tempIndex(root, base, func(index map[string]string) error {
		if err := stageWorktree(root, index); err != nil {
			return err
		}
		var err error
		tree, err = writeIndexTree(root, index)
		return err
	})
	return tree, err
}

func stageWorktree(root string, index map[string]string) error {
	tracked, err := gitInput(root, nil, index, "diff", "--name-only", "--no-renames", "-z", "--")
	if err != nil {
		return err
	}
	untracked, err := git(root, "ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return err
	}
	staged, err := git(root, "diff", "--cached", "--diff-filter=A", "--no-renames", "--name-only", "-z", "--")
	if err != nil {
		return err
	}
	// A staged addition is tracked even if it matches an ignore rule.
	for _, name := range gitFields(staged) {
		if name != "" && !isRunArtifact(name) {
			if _, err := os.Lstat(disk(root, name)); err == nil {
				untracked += name + "\x00"
			} else if !os.IsNotExist(err) {
				return err
			}
		}
	}
	var paths strings.Builder
	for _, name := range gitFields(tracked + untracked) {
		if name != "" && !isRunArtifact(name) {
			paths.WriteString(name)
			paths.WriteByte(0)
		}
	}
	if paths.Len() == 0 {
		return nil
	}
	_, err = gitInput(root, []byte(paths.String()), index, "--literal-pathspecs", "add", "-A", "-f",
		"--pathspec-from-file=-", "--pathspec-file-nul")
	return err
}

func writeIndexTree(root string, env map[string]string) (string, error) {
	tree, err := gitInput(root, nil, env, "write-tree")
	return strings.TrimSpace(tree), err
}

func commitIndex(root, parent, message string, env map[string]string) (string, error) {
	tree, err := writeIndexTree(root, env)
	if err != nil {
		return "", err
	}
	commit, err := git(root, "commit-tree", tree, "-p", parent, "-m", message)
	return strings.TrimSpace(commit), err
}

func publish(root, oldHead, newHead, name, oldClaim, newClaim string, updates ...refUpdate) error {
	if name == "" {
		return gitstore.CASRef(root, "HEAD", oldHead, newHead)
	}
	commands := fmt.Sprintf("update HEAD %s %s\n", newHead, oldHead)
	switch {
	case newClaim != "":
		commands += fmt.Sprintf("update %s %s %s\n", name, newClaim, oldClaim)
	case oldClaim != "":
		commands += fmt.Sprintf("delete %s %s\n", name, oldClaim)
	default:
		commands += fmt.Sprintf("verify %s %040d\n", name, 0)
	}
	for _, update := range updates {
		commands += update.command()
	}
	_, err := gitInput(root, []byte(commands), nil, "update-ref", "--stdin")
	return err
}
