package lifecycle

import (
	"context"

	"github.com/lurkshark/fireweed/packages/workflow/model"
)

func Recover(_ context.Context, request model.RecoverRequest) (model.State, error) {
	return model.State{}, failure("P01", request.Change, "recovery is unavailable")
}
