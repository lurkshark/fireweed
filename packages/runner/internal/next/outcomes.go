package next

import (
	"context"
	"path/filepath"
	"slices"
	"strings"

	"github.com/lurkshark/fireweed/packages/contracts"
	"github.com/lurkshark/fireweed/packages/runner/internal/invoke"
	"github.com/lurkshark/fireweed/packages/runner/internal/workspace"
	"github.com/lurkshark/fireweed/packages/runner/model"
	"github.com/lurkshark/fireweed/packages/workflow"
)

func phaseOutcome(state workflow.State, attempt int, agent invoke.AttemptResult, mode string) model.PhaseOutcome {
	outcome := model.PhaseOutcome{
		Change: state.Change.Path, Run: state.Run, Phase: state.Phase, Alias: agent.Alias,
		Attempt: attempt, Kind: agent.Kind, ClaimOID: state.ClaimOID, Action: model.ActionStop,
		Transport: agent.Transport, ContextMode: mode, PromptBytes: agent.PromptBytes, ExitCode: agent.ExitStatus,
	}
	// A successful process still has to pass step checks and verification.
	if outcome.Kind == model.OutcomeSuccess {
		outcome.Kind = model.OutcomeStepFailure
	}
	if agent.LogPath != "" {
		if relative, err := filepath.Rel(state.Snapshot.Root, agent.LogPath); err == nil && filepath.IsLocal(relative) {
			outcome.LogPath = filepath.ToSlash(relative)
		}
	}
	return outcome
}

func verificationRecord(outcome model.PhaseOutcome, result workflow.Result) *model.VerificationRecord {
	if len(result.BudgetObservations) == 0 {
		return nil
	}
	record := &model.VerificationRecord{
		Change: outcome.Change, Run: outcome.Run, Phase: outcome.Phase, Attempt: outcome.Attempt,
		BudgetObservations: result.BudgetObservations,
	}
	for _, diagnostic := range result.Diagnostics {
		switch diagnostic.Code {
		case "B01", "B02", "B03":
			record.Diagnostics = append(record.Diagnostics, diagnostic)
		}
	}
	return record
}

// Give the observer its own copy so it cannot alter the returned history.
func cloneVerification(record model.VerificationRecord) model.VerificationRecord {
	record.Diagnostics = slices.Clone(record.Diagnostics)
	record.BudgetObservations = slices.Clone(record.BudgetObservations)
	for i := range record.BudgetObservations {
		observation := &record.BudgetObservations[i]
		observation.Modules = slices.Clone(observation.Modules)
		if observation.Observed != nil {
			value := *observation.Observed
			observation.Observed = &value
		}
	}
	return record
}

func interruptionKind(ctx context.Context) model.OutcomeKind {
	if ctx.Err() == context.DeadlineExceeded {
		return model.OutcomeTimeout
	}
	return model.OutcomeCanceled
}

// A worker can declare a block through Done, which saves the attempt but
// only returns the lifecycle state. Inspect its refs around that transition.
func attemptsBeforeWorkerBlock(ctx context.Context, state workflow.State) []string {
	if state.Phase == "audit" {
		return nil
	}
	file, err := workspace.Read(state.Snapshot.Root, state.Change.Path)
	if err != nil || !file.Mode.IsRegular() {
		return nil
	}
	doc, err := contracts.ParseDocument(file.Data)
	if err != nil {
		return nil
	}
	reason, _ := doc.Frontmatter["blocked"].(string)
	questions, _ := contracts.Section(doc.Body, "Questions")
	if strings.TrimSpace(reason) == "" || strings.TrimSpace(questions) == "" {
		return nil
	}
	return attemptRefs(ctx, state)
}

func newAttemptRef(ctx context.Context, state workflow.State, prior []string) string {
	for _, ref := range attemptRefs(ctx, state) {
		if !slices.Contains(prior, ref) {
			return ref
		}
	}
	return ""
}

func attemptRefs(ctx context.Context, state workflow.State) []string {
	refs, err := workspace.Git(ctx, state.Snapshot.Root, "for-each-ref", "--format=%(refname)", "refs/fireweed/attempts/"+state.Change.Slug+"/")
	if err != nil {
		return nil
	}
	return strings.Fields(refs)
}
