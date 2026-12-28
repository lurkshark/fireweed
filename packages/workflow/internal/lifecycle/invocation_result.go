package lifecycle

import (
	"errors"

	"github.com/lurkshark/fireweed/packages/contracts"
	"github.com/lurkshark/fireweed/packages/project"
	"github.com/lurkshark/fireweed/packages/workflow/model"
	"gopkg.in/yaml.v3"
)

// Keep YAML values in their original types across a ledger round trip.
type invocationResult struct {
	model.FinishInvocationResult
	Snapshot     snapshotRecord
	Frontmatter  string
	Verification bool
}

func recordInvocationResult(result model.FinishInvocationResult, err error) (*invocationResult, error) {
	stored := &invocationResult{FinishInvocationResult: result, Verification: IsVerificationFailure(err)}
	if err != nil {
		code, subject, _ := contracts.ErrorCode(err)
		stored.Failure = &project.Diagnostic{Code: code, Path: subject, Message: err.Error()}
	}
	state := &stored.State
	var encodeErr error
	stored.Snapshot, encodeErr = recordSnapshot(state.Snapshot)
	if encodeErr != nil {
		return nil, encodeErr
	}
	fields, encodeErr := yaml.Marshal(snapshotYAMLValue(state.Change.Document.Frontmatter))
	if encodeErr != nil {
		return nil, encodeErr
	}
	stored.Frontmatter = string(fields)
	state.Snapshot = project.Snapshot{Root: state.Snapshot.Root}
	state.Change.Document.Frontmatter = nil
	return stored, nil
}

func (stored *invocationResult) result() (model.FinishInvocationResult, error) {
	result := stored.FinishInvocationResult
	state := &result.State
	var err error
	state.Snapshot, err = stored.Snapshot.snapshot(state.Snapshot.Root)
	if err == nil {
		err = yaml.Unmarshal([]byte(stored.Frontmatter), &state.Change.Document.Frontmatter)
	}
	return result, err
}

func (stored *invocationResult) failure() error {
	if stored.Failure == nil {
		return nil
	}
	failure := stored.Failure
	err := errors.New(failure.Message)
	if failure.Code != "" {
		err = coded(failure.Code, failure.Path, err)
	}
	if stored.Verification {
		err = verificationFailure{err}
	}
	return err
}
