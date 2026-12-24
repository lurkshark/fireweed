package lifecycle

import (
	"slices"

	"github.com/lurkshark/fireweed/packages/contracts"
)

func AuditScope(root, change string) (requiredIDs, findingIDs []string, err error) {
	state, held, err := loadHeldApproval(root, change)
	if err != nil {
		return nil, nil, err
	}
	if state.Phase != "audit" {
		return nil, nil, failure("P01", held.Path, "audit scope requires a held audit phase, current phase is %s", state.Phase)
	}
	approved, err := parseChange(state.Change, state.Change.Document)
	if err != nil {
		return nil, nil, coded("P02", held.Path, err)
	}
	module := moduleNamed(state.Snapshot, approved.Module)
	specs, err := items(module.Document, "Specs")
	if err != nil {
		return nil, nil, err
	}
	requiredIDs = changedIDs(approved, specs)
	if integer(approved.Document.Frontmatter["audit_rounds"], 0) == 0 {
		return requiredIDs, slices.Clone(requiredIDs), nil
	}
	return requiredIDs, priorFindingIDs(approved.Document), nil
}

func priorFindingIDs(approved contracts.Document) []string {
	var ids []string
	for _, finding := range recordedAuditFindings(approved) {
		if !slices.Contains(ids, finding.ID) {
			ids = append(ids, finding.ID)
		}
	}
	return ids
}
