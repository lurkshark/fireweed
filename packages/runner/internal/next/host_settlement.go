package next

import (
	"context"

	"github.com/lurkshark/fireweed/packages/runner/model"
)

func CompleteHost(_ context.Context, request model.CompleteHostRequest) (model.HostSettlement, error) {
	return model.HostSettlement{}, hostPrecondition(request.InvocationID, "host completion is unavailable")
}

func HostStatus(_ context.Context, request model.HostInvocationRequest) (model.HostSettlement, error) {
	return model.HostSettlement{}, hostPrecondition(request.InvocationID, "host status is unavailable")
}

func CancelHost(_ context.Context, request model.HostInvocationRequest) (model.HostSettlement, error) {
	return model.HostSettlement{}, hostPrecondition(request.InvocationID, "host cancellation is unavailable")
}
