package lifecycle

import (
	"context"
	"errors"

	"github.com/lurkshark/fireweed/packages/workflow/model"
)

func FinishInvocation(context.Context, model.FinishInvocationRequest) (model.FinishInvocationResult, error) {
	return model.FinishInvocationResult{}, errors.New("FinishInvocation is not implemented")
}
