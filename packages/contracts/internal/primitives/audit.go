package primitives

import (
	"errors"

	"github.com/lurkshark/fireweed/packages/contracts/model"
)

var errAuditStub = errors.New("audit Markdown is not implemented")

func ParseAudit(string) (model.Audit, error) {
	return model.Audit{}, errAuditStub
}

func RenderAudit(model.Audit) (string, error) {
	return "", errAuditStub
}
