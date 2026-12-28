package lifecycle

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/lurkshark/fireweed/packages/contracts"
	"github.com/lurkshark/fireweed/packages/gitstore"
	"github.com/lurkshark/fireweed/packages/project"
	"github.com/lurkshark/fireweed/packages/workflow/model"
	"gopkg.in/yaml.v3"
)

type claim struct {
	Acquisition string           `json:"acquisition,omitempty"`
	Worktree    string           `json:"worktree"`
	Slug        string           `json:"change"`
	Path        string           `json:"path"`
	Base        string           `json:"base"`
	Approved    string           `json:"approved"`
	Projection  snapshotRecord   `json:"projection"`
	Recovery    *pendingRecovery `json:"recovery,omitempty"`
}

func encodeClaim(root string, c claim) (string, error) {
	data, err := json.Marshal(c)
	if err != nil {
		return "", err
	}
	return gitstore.WriteBlob(root, data)
}

func encodeNewClaim(root string, c *claim) (string, error) {
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return "", err
	}
	c.Acquisition = fmt.Sprintf("%x", nonce)
	return encodeClaim(root, *c)
}

func readClaim(root string, r ref) (claim, error) {
	var c claim
	data, err := gitstore.ReadBlob(root, r.oid)
	if err == nil {
		err = json.Unmarshal(data, &c)
	}
	if err == nil && (c.Worktree == "" || c.Slug == "" || c.Slug != strings.TrimPrefix(r.name, claimsPrefix)) {
		err = errors.New("invalid claim identity")
	}
	if err != nil {
		return c, coded("P02", r.name, fmt.Errorf("read claim %s: %w", r.name, err))
	}
	return c, nil
}

// YAML stores configuration and document values. JSON preserves the typed
// module fields, including absent and empty zone lists.
type snapshotRecord struct {
	Config           string
	Modules          []moduleRecord
	ConditionalCases []project.ConditionalCase
}

type moduleRecord struct {
	Module      project.Module
	Frontmatter string
}

func recordSnapshot(snapshot project.Snapshot) (snapshotRecord, error) {
	config, err := yaml.Marshal(snapshotYAMLValue(snapshot.Config))
	if err != nil {
		return snapshotRecord{}, err
	}
	record := snapshotRecord{Config: string(config), Modules: make([]moduleRecord, 0, len(snapshot.Modules))}
	for _, module := range snapshot.Modules {
		fields, err := yaml.Marshal(snapshotYAMLValue(module.Document.Frontmatter))
		if err != nil {
			return record, err
		}
		module.Document.Frontmatter = nil
		record.Modules = append(record.Modules, moduleRecord{Module: module, Frontmatter: string(fields)})
	}
	return record, nil
}

// Wrap floats in the YAML value tree without changing the approved snapshot.
func snapshotYAMLValue(value any) any {
	switch value := value.(type) {
	case map[string]any:
		fields := maps.Clone(value)
		for key, entry := range value {
			fields[key] = snapshotYAMLValue(entry)
		}
		return fields
	case map[any]any:
		fields := make(map[any]any, len(value))
		for key, entry := range value {
			fields[snapshotYAMLValue(key)] = snapshotYAMLValue(entry)
		}
		return fields
	case []any:
		items := slices.Clone(value)
		for i, entry := range value {
			items[i] = snapshotYAMLValue(entry)
		}
		return items
	case float64:
		return snapshotFloat(value)
	default:
		return value
	}
}

type snapshotFloat float64

func (value snapshotFloat) MarshalYAML() (any, error) {
	var node yaml.Node
	if err := node.Encode(float64(value)); err != nil {
		return nil, err
	}
	// yaml.v3 can emit a whole float as an integer literal.
	if node.Tag == "!!int" {
		node.Tag = "!!float"
		node.Value += ".0"
	}
	return &node, nil
}

func (c claim) snapshot(root string) (project.Snapshot, error) {
	if len(c.Projection.Modules) == 0 || c.Base == "" ||
		changeIdentity(c.Path).Slug != c.Slug || path.Dir(c.Path) != pendingDir {
		return project.Snapshot{Root: root}, failure("P02", c.Slug, "invalid approved snapshot or phase base")
	}
	snapshot, err := c.Projection.snapshot(root)
	if err != nil {
		return snapshot, coded("P02", c.Slug, err)
	}
	if snapshot.Config == nil {
		return snapshot, failure("P02", c.Slug, "missing approved configuration")
	}
	return snapshot, nil
}

func (s snapshotRecord) snapshot(root string) (project.Snapshot, error) {
	snapshot := project.Snapshot{Root: root}
	if err := yaml.Unmarshal([]byte(s.Config), &snapshot.Config); err != nil {
		return snapshot, err
	}
	for _, record := range s.Modules {
		module := record.Module
		if err := yaml.Unmarshal([]byte(record.Frontmatter), &module.Document.Frontmatter); err != nil {
			return snapshot, err
		}
		snapshot.Modules = append(snapshot.Modules, module)
	}
	return snapshot, nil
}

func (c claim) approvedDocument() (contracts.Document, error) {
	doc, err := contracts.ParseDocument(c.Approved)
	if err != nil {
		return doc, coded("P02", c.Slug, fmt.Errorf("read approved change: %w", err))
	}
	return doc, nil
}

func (c claim) conditionalCases(root string) ([]project.ConditionalCase, error) {
	if c.Projection.ConditionalCases != nil {
		return c.Projection.ConditionalCases, nil
	}
	// Claims recorded before conditional cases were captured can reconstruct
	// the registry from their committed phase base and approved change.
	scratch, err := os.MkdirTemp("", "fireweed-projection-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(scratch)
	err = tempIndex(root, c.Base, func(index map[string]string) error {
		files, err := gitInput(root, nil, index, "ls-files", "-z", "--", "fireweed.yaml", "changes", ":(glob)**/SPEC.md")
		if err != nil {
			return err
		}
		_, err = gitInput(root, []byte(files), index, "checkout-index", "--prefix="+scratch+string(filepath.Separator), "-z", "--stdin")
		return err
	})
	if err != nil {
		return nil, err
	}
	file := disk(scratch, c.Path)
	if err := os.Remove(file); err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	if err := writeFile(file, []byte(c.Approved)); err != nil {
		return nil, err
	}
	return project.ConditionalCases(scratch, c.Path, false)
}

func ownedClaim(root string) (claim, string, error) {
	all, err := refs(root, claimsPrefix)
	if err != nil {
		return claim{}, "", coded("P02", "", err)
	}
	for _, r := range all {
		c, err := readClaim(root, r)
		if err != nil {
			return c, "", err
		}
		if c.Worktree == root {
			return c, r.oid, nil
		}
	}
	return claim{}, "", nil
}

func Approved(root string) (model.ApprovedSnapshot, bool, error) {
	repo, err := gitstore.Inspect(root)
	if err != nil {
		return model.ApprovedSnapshot{}, false, err
	}
	c, oid, err := ownedClaim(repo.Root)
	if err != nil || oid == "" {
		return model.ApprovedSnapshot{}, false, err
	}
	snapshot, err := c.snapshot(repo.Root)
	if err == nil {
		_, err = c.approvedDocument()
	}
	if err != nil {
		return model.ApprovedSnapshot{}, false, err
	}
	return model.ApprovedSnapshot{Snapshot: snapshot, Slug: c.Slug, Path: c.Path}, true, nil
}

func loadHeld(root, selector string) (model.State, claim, error) {
	state, held, err := loadHeldApproval(root, selector)
	if err != nil {
		return state, held, err
	}
	state.Change, err = readChange(state.Snapshot.Root, "", changeIdentity(held.Path))
	if err != nil {
		return state, held, coded("P03", held.Path, fmt.Errorf("read active change: %w", err))
	}
	return state, held, nil
}

func loadHeldApproval(root, selector string) (model.State, claim, error) {
	var state model.State
	var held claim
	repo, err := gitstore.Inspect(root)
	if err != nil {
		return state, held, err
	}
	if selector == "" {
		held, state.ClaimOID, err = ownedClaim(repo.Root)
		if err != nil {
			return state, held, err
		}
		if state.ClaimOID == "" {
			return state, held, failure("P02", "", "worktree holds no change")
		}
	} else {
		paths, err := changePaths(repo.Root, "", pendingDir)
		if err != nil {
			return state, held, err
		}
		ch, err := selectChange(paths, selector)
		if err != nil {
			return state, held, err
		}
		name := claimsPrefix + ch.Slug
		oid, found, err := gitstore.Ref(repo.Root, name)
		if err != nil {
			return state, held, coded("P02", ch.Slug, err)
		}
		if !found {
			if err := checkPendingChallengeTransition(repo.Root, repo.Head, ch); err != nil {
				return state, held, err
			}
			return state, held, failure("P02", ch.Slug, "change has no claim: %s", ch.Slug)
		}
		held, err = readClaim(repo.Root, ref{name, oid})
		if err != nil {
			return state, held, err
		}
		if held.Worktree != repo.Root {
			return state, held, failure("P02", ch.Slug, "claim belongs to another worktree: %s", held.Worktree)
		}
		if held.Path != ch.Path {
			return state, held, failure("P02", ch.Slug, "claim belongs to a different change path: %s", held.Path)
		}
		state.ClaimOID = oid
	}
	if held.Recovery != nil {
		return state, held, held.restorationPendingError()
	}
	state.Head, state.PhaseBase = repo.Head, held.Base
	state.Snapshot, err = held.snapshot(repo.Root)
	if err != nil {
		return state, held, err
	}
	approved, err := held.approvedDocument()
	if err != nil {
		return state, held, err
	}
	state.Run, state.Phase = str(approved.Frontmatter["run"]), str(approved.Frontmatter["phase"])
	if pendingChallenge(approved) != nil {
		return state, held, pendingReviewError(held.Path)
	}
	state.Change = changeIdentity(held.Path)
	state.Change.Document = approved
	return state, held, nil
}

func Current(root, selector string) (model.State, error) {
	state, _, err := loadHeld(root, selector)
	return state, err
}

func Release(root, selector string) error {
	repo, err := gitstore.Inspect(root)
	if err != nil {
		return err
	}
	if selector == "" {
		held, oid, err := ownedClaim(repo.Root)
		if err != nil {
			return err
		}
		if oid == "" {
			return failure("P02", "", "worktree holds no change")
		}
		if held.Recovery != nil {
			return held.restorationPendingError()
		}
		return releaseOwnedClaim(repo, held, oid)
	}
	paths, err := changePaths(repo.Root, "", pendingDir)
	if err != nil {
		return err
	}
	ch, err := selectChange(paths, selector)
	if err != nil {
		return err
	}
	name := claimsPrefix + ch.Slug
	oid, found, err := gitstore.Ref(repo.Root, name)
	if err != nil {
		return coded("P02", ch.Slug, err)
	}
	if !found {
		return failure("P02", ch.Slug, "change has no claim: %s", ch.Slug)
	}
	held, err := readClaim(repo.Root, ref{name, oid})
	if err != nil {
		return err
	}
	if held.Worktree != repo.Root || held.Path != ch.Path {
		return failure("P02", ch.Slug, "claim belongs to another worktree or change")
	}
	if held.Recovery != nil {
		return held.restorationPendingError()
	}
	return releaseOwnedClaim(repo, held, oid)
}

func releaseOwnedClaim(repo gitstore.Repository, held claim, oid string) error {
	return invalidateClaimInvocation(repo, held, oid, func(updates []refUpdate) error {
		if len(updates) == 0 {
			return releaseClaim(repo.Root, held.Slug, oid)
		}
		commands := fmt.Sprintf("delete %s %s\n", claimsPrefix+held.Slug, oid) + updates[0].command()
		if _, err := gitInput(repo.Root, []byte(commands), nil, "update-ref", "--stdin"); err != nil {
			return coded("P02", held.Slug, err)
		}
		return nil
	})
}

func releaseClaim(root, slug, oid string) error {
	if err := gitstore.CASRef(root, claimsPrefix+slug, oid, ""); err != nil {
		return coded("P02", slug, err)
	}
	return nil
}

func queuedStatus(root string, queue []project.Change) ([]model.StatusEntry, error) {
	var blocked []project.Change
	result := make([]model.StatusEntry, 0, len(queue))
	for _, change := range queue {
		fields := change.Document.Frontmatter
		entry := model.StatusEntry{Slug: change.Slug, Path: change.Path, Module: change.Module,
			Phase: str(fields["phase"]), Blocked: str(fields["blocked"]), AuditRounds: integer(fields["audit_rounds"], 0),
			PendingChallenge: pendingChallenge(change.Document)}
		if entry.PendingChallenge != nil && entry.Blocked == "" {
			entry.Blocked = pendingReviewReason
		}
		if entry.Phase == "" {
			entry.Phase = "queued"
		}
		if entry.Blocked != "" {
			blocked = append(blocked, change)
		} else if len(blocked) != 0 {
			snapshot, err := project.Project(root, change.Path)
			if err != nil {
				return nil, err
			}
			for _, earlier := range blocked {
				switch {
				case earlier.Module == change.Module:
					entry.WaitingRule = "same_module"
				case dependsOn(snapshot, change.Module, earlier.Module, true):
					entry.WaitingRule = "depends_on_blocked"
				case strings.TrimSpace(section(change.Document, "Interface")) != "" &&
					dependsOn(snapshot, earlier.Module, change.Module, true):
					entry.WaitingRule = "interface_dependency"
				}
				if entry.WaitingRule != "" {
					entry.WaitingOn = numberedName(earlier)
					break
				}
			}
		}
		result = append(result, entry)
	}
	return result, nil
}

func Eligible(root string) ([]project.Change, error) {
	queue, err := project.Queue(root)
	if err != nil {
		return nil, err
	}
	return eligibleChanges(root, queue)
}

func eligibleChanges(root string, queue []project.Change) ([]project.Change, error) {
	entries, err := queuedStatus(root, queue)
	if err != nil {
		return nil, err
	}
	var result []project.Change
	for i, entry := range entries {
		if entry.Blocked == "" && entry.WaitingOn == "" {
			result = append(result, queue[i])
		}
	}
	return result, nil
}

func Start(root, selector string) (model.State, error) { return start(root, selector, 0) }

func StartFromAttempt(root, selector string, attempt int) (model.State, error) {
	if attempt <= 0 {
		return model.State{}, failure("P01", selector, "attempt must be positive: %d", attempt)
	}
	return start(root, selector, attempt)
}

func start(root, selector string, attempt int) (model.State, error) {
	var state model.State
	repo, err := gitstore.Inspect(root)
	if err != nil {
		return state, err
	}
	root = repo.Root
	if err := clean(root, "start"); err != nil {
		return state, err
	}
	if selector != "" {
		paths, err := changePaths(root, "", pendingDir)
		if err != nil {
			return state, err
		}
		identity, err := selectChange(paths, selector)
		if err != nil {
			return state, err
		}
		if err := checkPendingChallengeTransition(root, repo.Head, identity); err != nil {
			return state, err
		}
	}
	queue, err := project.Queue(root)
	if err != nil {
		return state, err
	}
	eligible, err := eligibleChanges(root, queue)
	if err != nil {
		return state, err
	}
	if len(eligible) == 0 {
		return state, failure("P01", selector, "no eligible change")
	}
	change := eligible[0]
	if selector != "" && selector != change.Path && selector != path.Base(change.Path) && selector != change.Slug {
		return state, failure("P01", selector, "change is not eligible queue head: %s", selector)
	}

	state.Head, state.PhaseBase, state.Change = repo.Head, repo.Head, change
	if selector == "" {
		if err := checkPendingChallengeTransition(root, repo.Head, change); err != nil {
			return state, err
		}
	}
	fields := change.Document.Frontmatter
	state.Phase, state.Run = str(fields["phase"]), str(fields["run"])
	regenerate, _ := fields["regenerate"].(bool)
	unstarted := state.Phase == ""
	var saved savedAttempt
	if attempt != 0 {
		if unstarted {
			return state, failure("P01", change.Path, "attempt requires a committed phase")
		}
		saved, err = loadAttempt(root, change, attempt)
		if err != nil {
			return state, err
		}
	}

	if err := staticFailure(project.Check(root)); err != nil {
		return state, err
	}
	state.Snapshot, err = project.Project(root, change.Path)
	if err != nil {
		return state, err
	}
	if err := checkStartBase(&state); err != nil {
		return state, err
	}
	if regenerate {
		latest, err := latestImplementation(root, change.Module)
		if err != nil {
			return state, err
		}
		date, result := drillDate(root, change.Module)
		if result != "pass" || !date.After(latest) {
			state.Diagnostics = append(state.Diagnostics, warning("P10", change.Path, "%s has no passing drill newer than its latest applied implementation", change.Module))
		}
	}

	// Prepare the claim and complete document before making any working-tree edits.
	original, err := os.ReadFile(disk(root, change.Path))
	if err != nil {
		return state, err
	}
	approved := change.Document
	declarations, err := project.ConditionalCases(root, change.Path, false)
	if err != nil {
		return state, err
	}
	if unstarted {
		approved, err = assignIDs(root, change, &state.Snapshot, declarations)
		if err != nil {
			return state, err
		}
		approved.Frontmatter = maps.Clone(approved.Frontmatter)
		state.Phase = initialPhase(change)
		if state.Run == "" {
			var nonce [12]byte
			if _, err := rand.Read(nonce[:]); err != nil {
				return state, err
			}
			state.Run = fmt.Sprintf("%s-%x", time.Now().UTC().Format("20060102T150405"), nonce)
		}
		approved.Frontmatter["phase"], approved.Frontmatter["run"] = state.Phase, state.Run
	}
	approvedText, err := contracts.RenderDocument(approved)
	if err != nil {
		return state, err
	}
	projection, err := recordSnapshot(state.Snapshot)
	if err != nil {
		return state, err
	}
	projection.ConditionalCases = declarations
	if held, oid, err := ownedClaim(root); err != nil {
		return state, err
	} else if oid != "" && held.Slug != change.Slug {
		return state, failure("P02", held.Slug, "worktree already holds change %s", held.Slug)
	}

	c := claim{Worktree: root, Slug: change.Slug, Path: change.Path, Base: repo.Head, Approved: approvedText, Projection: projection}
	oid, err := encodeNewClaim(root, &c)
	if err != nil {
		return state, coded("P02", change.Slug, err)
	}
	if err := gitstore.CASRef(root, claimsPrefix+change.Slug, "", oid); err != nil {
		return state, coded("P02", change.Slug, fmt.Errorf("claim already held: %w", err))
	}
	state.ClaimOID = oid

	head, err := git(root, "rev-parse", "--verify", "HEAD")
	if err != nil || strings.TrimSpace(head) != state.PhaseBase {
		if err == nil {
			err = fmt.Errorf("phase base %s differs from HEAD %s", state.PhaseBase, strings.TrimSpace(head))
		}
		return state, errors.Join(coded("P05", change.Path, err), releaseClaim(root, change.Slug, oid))
	}
	if unstarted {
		err = writeFile(disk(root, change.Path), []byte(approvedText))
	}
	if err == nil && unstarted && regenerate {
		err = removeDisposable(state)
	}
	if err == nil && attempt != 0 {
		err = restoreAttempt(root, change, saved)
	}
	if err != nil {
		restoreErr := writeFile(disk(root, change.Path), original)
		releaseErr := releaseClaim(root, change.Slug, oid)
		return state, errors.Join(err, restoreErr, releaseErr)
	}
	state.Change, err = readChange(root, "", change)
	return state, err
}

func checkStartBase(state *model.State) error {
	root, file := state.Snapshot.Root, state.Change.Path
	local, shared, err := baseRefs(state.Snapshot)
	if err != nil {
		return err
	}
	count, err := unapprovedCount(root, state.Head, shared)
	if err != nil {
		return err
	}
	limit := integer(mapping(state.Snapshot.Config["authoring"])["max_unapproved"], 5)
	if count >= limit {
		d := project.Diagnostic{Code: "P07", Path: file, Message: fmt.Sprintf("%d unapproved applied changes reaches the limit of %d", count, limit)}
		state.Diagnostics = append(state.Diagnostics, d)
		return diagnosticError(d)
	}
	if !atRevision(root, local, file) && !atRevision(root, shared, file) {
		state.Diagnostics = append(state.Diagnostics, warning("P04", file, "change is absent from the local and shared base"))
	}
	if _, err := git(root, "merge-base", "--is-ancestor", shared, state.Head); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != 1 {
			return fmt.Errorf("check ancestry of base ref %s: %w", shared, err)
		}
		state.Diagnostics = append(state.Diagnostics, warning("P05", file, "HEAD is missing the tip of %s. The queue may be stale.", shared))
	}
	return nil
}

func initialPhase(change project.Change) string {
	fields := change.Document.Frontmatter
	regenerate, _ := fields["regenerate"].(bool)
	if !regenerate && (len(change.Added)+len(change.Modified)+len(change.Removed) > 0 ||
		len(stringsOf(fields["fixes"]))+len(stringsOf(fields["eval_fix"])) > 0) {
		return "evals"
	}
	return "impl"
}

var handle = regexp.MustCompile(`new:[a-z0-9-]+`)

func assignIDs(root string, change project.Change, snapshot *project.Snapshot, declarations []project.ConditionalCase) (contracts.Document, error) {
	doc := change.Document
	if len(change.Added) == 0 {
		return doc, nil
	}
	live, err := project.Load(root)
	if err != nil {
		return doc, err
	}
	module := moduleNamed(live, change.Module)
	current, err := items(module.Document, "Specs")
	if err != nil {
		return doc, err
	}
	maxID := 0
	reserve := func(list []contracts.Item) {
		for _, item := range list {
			if suffix, ok := strings.CutPrefix(item.ID, module.IDPrefix+"-"); ok {
				if number, err := strconv.Atoi(suffix); err == nil && number > maxID {
					maxID = number
				}
			}
		}
	}
	reserve(current)
	reserve(change.Added)
	archived, err := changePaths(root, "", archiveDir)
	if err != nil {
		return doc, err
	}
	for _, identity := range archived {
		archived, err := readChange(root, "", identity)
		if err != nil {
			return doc, err
		}
		if archived.Module == change.Module {
			reserve(archived.Removed)
		}
	}
	replacements := make(map[string]string)
	for _, item := range change.Added {
		if strings.HasPrefix(item.ID, "new:") {
			maxID++
			replacements[item.ID] = fmt.Sprintf("%s-%03d", module.IDPrefix, maxID)
		}
	}
	replace := func(text string) string {
		return handle.ReplaceAllStringFunc(text, func(token string) string {
			if id, ok := replacements[token]; ok {
				return id
			}
			return token
		})
	}
	raw, err := contracts.RenderDocument(doc)
	if err != nil {
		return doc, err
	}
	doc, err = contracts.ParseDocument(replace(raw))
	for i, candidate := range snapshot.Modules {
		if candidate.Name == change.Module {
			snapshot.Modules[i].Document.Body = replace(candidate.Document.Body)
		}
	}
	for i := range declarations {
		declaration := &declarations[i]
		if declaration.Change == change.Slug && declaration.Module == change.Module {
			declaration.ID = replace(declaration.ID)
			declaration.Classname = replace(declaration.Classname)
			declaration.Name = replace(declaration.Name)
			declaration.Reason = replace(declaration.Reason)
		}
	}
	return doc, err
}

func atRevision(root, revision, file string) bool {
	out, err := git(root, "ls-tree", "--name-only", revision, "--", file)
	return err == nil && out != ""
}

func removeDisposable(state model.State) error {
	root := state.Snapshot.Root
	module := moduleNamed(state.Snapshot, state.Change.Module)
	out, err := git(root, "ls-files", "-z", "--", module.Dir)
	if err != nil {
		return err
	}
	var removed []string
	for _, file := range gitFields(out) {
		if fileZone(state.Snapshot, module, file) != "disposable" {
			continue
		}
		if err := os.Remove(disk(root, file)); err != nil {
			var restoreErr error
			if len(removed) > 0 {
				_, restoreErr = git(root, append([]string{"restore", "--worktree", "--source", state.PhaseBase, "--"}, removed...)...)
			}
			return errors.Join(err, restoreErr)
		}
		removed = append(removed, file)
	}
	return nil
}

func verifyApproval(state model.State, c claim, declaringBlock bool) (string, error) {
	approved, err := c.approvedDocument()
	if err != nil {
		return "", err
	}
	actual := state.Change.Document
	for _, key := range []string{"run", "phase"} {
		if !reflect.DeepEqual(actual.Frontmatter[key], approved.Frontmatter[key]) {
			return "", failure("P03", c.Path, "approved run or phase changed")
		}
	}
	if !reflect.DeepEqual(actual.Frontmatter["audit_rounds"], approved.Frontmatter["audit_rounds"]) ||
		state.Phase != "audit" && !sameSection(approved, actual, "Audit") {
		return "", failure("P03", c.Path, "approved audit state changed")
	}
	a, b := maps.Clone(approved.Frontmatter), maps.Clone(actual.Frontmatter)
	for _, key := range []string{"run", "phase", "audit_rounds"} {
		delete(a, key)
		delete(b, key)
	}
	if declaringBlock {
		delete(b, "blocked")
	}
	if !reflect.DeepEqual(a, b) {
		return "", failure("P03", c.Path, "approved author metadata changed")
	}

	body := actual.Body
	if state.Phase == "audit" {
		body, err = ApplyAuditEdit(approved.Body, actual.Body)
		if err != nil {
			return "", coded("P03", c.Path, fmt.Errorf("approved author metadata changed: %w", err))
		}
	} else {
		editable := []string{"Decisions", "Questions", "Notes"}
		if immutableBody(approved, editable) != immutableBody(actual, editable) {
			return "", failure("P03", c.Path, "approved author metadata changed")
		}
	}
	if state.Head != c.Base {
		return "", coded("P05", c.Path, fmt.Errorf("phase base %s differs from HEAD %s", c.Base, state.Head))
	}
	return body, nil
}

func sameSection(a, b contracts.Document, name string) bool {
	return strings.TrimSpace(section(a, name)) == strings.TrimSpace(section(b, name))
}

func immutableBody(doc contracts.Document, editable []string) string {
	body := doc.Body
	for _, name := range editable {
		_, exists := contracts.Section(body, name)
		if !exists {
			continue
		}
		// Replace the grammar-recognized section with a marker, then remove its heading.
		const marker = "\x00fireweed-section\x00\n"
		body = contracts.ReplaceSection(body, name, marker)
		index := strings.Index(body, marker)
		start := strings.LastIndex(strings.TrimSuffix(body[:index], "\n"), "\n") + 1
		body = body[:start] + body[index+len(marker):]
	}
	lines := strings.Split(body, "\n")
	lines = slices.DeleteFunc(lines, func(line string) bool { return strings.TrimSpace(line) == "" })
	return strings.Join(lines, "\n")
}
