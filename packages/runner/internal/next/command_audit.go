package next

import (
	"context"
	"errors"

	"github.com/lurkshark/fireweed/packages/runner/model"
)

func RunCommandAudit(_ context.Context, _ model.CommandAuditRequest) (model.HostSettlement, error) {
	return model.HostSettlement{}, errors.New("command audit is not implemented")
}
