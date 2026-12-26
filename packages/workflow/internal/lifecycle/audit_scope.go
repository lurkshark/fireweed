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
	findingIDs, restricted := auditFindingScope(approved.Document)
	if !restricted {
		return requiredIDs, slices.Clone(requiredIDs), nil
	}
	return requiredIDs, findingIDs, nil
}

func auditFindingScope(approved contracts.Document) ([]string, bool) {
	if scope := correction(approved); scope != nil {
		prior := priorFindingIDs(approved)
		if len(prior) == 0 || slices.Contains(prior, scope.ID) {
			return []string{scope.ID}, true
		}
		return nil, true
	}
	if integer(approved.Frontmatter["audit_rounds"], 0) != 0 {
		return priorFindingIDs(approved), true
	}
	return nil, false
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
