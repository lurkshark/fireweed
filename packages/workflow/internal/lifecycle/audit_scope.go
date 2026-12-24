package lifecycle

import "errors"

func AuditScope(root, change string) (requiredIDs, findingIDs []string, err error) {
	return nil, nil, errors.New("audit scope is not implemented")
}
