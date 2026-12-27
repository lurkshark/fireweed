package run

import (
	"context"
	"errors"

	"github.com/lurkshark/fireweed/packages/runner/internal/next"
	"github.com/lurkshark/fireweed/packages/runner/internal/policy"
	"github.com/lurkshark/fireweed/packages/runner/model"
	"github.com/lurkshark/fireweed/packages/workflow"
)

func IsTimeStop(err error) bool { return policy.IsTimeStop(err) }

func Execute(ctx context.Context, request model.RunRequest) (result model.RunResult, err error) {
	var budget policy.Budget
	ctx, cancel := budget.Bound(ctx, request.For)
	defer cancel()

	defer func() {
		// The last Next inspected the queue after its final transition. If
		// inspection failed, preserve any execution error as the primary cause.
		if !result.Queue.Available && err == nil {
			result.Queue.Pending, err = workflow.QueueSummary(request.Root)
			result.Queue.Available = err == nil
		}
		if result.Stop != "" {
			return
		}
		switch {
		case !result.Queue.Available:
			result.Stop = model.RunFailed
		case result.Queue.Pending.Total == 0:
			result.Stop, result.Empty = model.RunCompleted, true
		case request.Max > 0 && len(result.Applied) == request.Max:
			result.Stop, result.Limited = model.RunMaxReached, true
		default:
			result.Stop = model.RunExhausted
		}
	}()

	var blocked error
	for request.Max <= 0 || len(result.Applied) < request.Max {
		step, err := next.WithBudget(ctx, model.NextRequest{
			Root: request.Root, Bin: request.Bin, AllowUnmerged: request.AllowUnmerged, Timeout: request.Timeout,
		}, &budget, request.ObserveVerification)
		result.Outcomes = append(result.Outcomes, step.Outcomes...)
		result.Queue.Applied += step.Queue.Applied
		result.Queue.Pending, result.Queue.Available = step.Queue.Pending, step.Queue.Available
		if err != nil {
			var saved next.Blocked
			if errors.As(err, &saved) {
				blocked = policy.WithSecondary(blocked, err)
				continue
			}
			if step.State.Change.Path != "" || step.State.ClaimOID != "" {
				result.Stopped = &step
			}
			err = stop(&result, blocked, err)
			return result, err
		}
		if step.Empty {
			break
		}
		result.Applied = append(result.Applied, step)
	}
	if ctx.Err() != nil {
		err := stop(&result, blocked, context.Cause(ctx))
		return result, err
	}
	return result, blocked
}

func stop(result *model.RunResult, blocked, err error) error {
	stop := model.RunFailed
	switch {
	case policy.IsTimeStop(err):
		if blocked == nil {
			stop = model.RunTimeStop
		}
	case policy.IsUsageStop(err):
		if blocked == nil {
			stop = model.RunUsageStop
		}
	case result.Stopped != nil && result.Stopped.State.ClaimOID != "":
		stop = model.RunHeldFailure
	}
	result.Stop = stop
	return policy.WithSecondary(blocked, err)
}
