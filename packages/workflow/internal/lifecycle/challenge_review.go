package lifecycle

import (
	"context"

	"github.com/lurkshark/fireweed/packages/workflow/model"
)

func Review(_ context.Context, request model.ReviewRequest) (model.State, error) {
	return model.State{}, failure("P01", request.Change, "saved challenge review is unavailable")
}

func PendingReplay(_, _ string) (*model.Challenge, error) {
	return nil, nil
}

func ResumeReplay(_ context.Context, _, change string) (model.State, error) {
	return model.State{}, failure("P01", change, "saved implementation replay is unavailable")
}
