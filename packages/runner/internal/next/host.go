package next

import (
	"context"
	"errors"

	"github.com/lurkshark/fireweed/packages/runner/model"
)

func RequestHost(_ context.Context, _ model.HostRequest) (model.HostResult, error) {
	return model.HostResult{}, errors.New("host worker requests are not implemented")
}
