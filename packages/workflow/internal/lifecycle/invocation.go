package lifecycle

import "github.com/lurkshark/fireweed/packages/workflow/model"

func ReserveInvocation(request model.ReserveInvocationRequest) (model.InvocationRecord, error) {
	return model.InvocationRecord{}, failure("P01", request.Change, "invocation reservation is unavailable")
}

func Invocation(root, id string) (model.InvocationRecord, bool, error) {
	return model.InvocationRecord{}, false, nil
}

func CancelInvocation(root, id string) error {
	return failure("P01", id, "invocation cancellation is unavailable")
}
