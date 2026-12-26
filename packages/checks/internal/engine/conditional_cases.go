package engine

import (
	"fmt"

	"github.com/lurkshark/fireweed/packages/checks/model"
	"github.com/lurkshark/fireweed/packages/contracts"
	"github.com/lurkshark/fireweed/packages/project"
)

func RequireConditionalCases(report model.Report, declarations []project.ConditionalCase) ([]model.ConditionalCaseResult, error) {
	results := make([]model.ConditionalCaseResult, 0, len(declarations))
	var firstErr error
	for _, declaration := range declarations {
		result, err := checkConditionalCase(report.Cases, declaration)
		results = append(results, result)
		if firstErr == nil {
			firstErr = err
		}
	}
	return results, firstErr
}

func checkConditionalCase(cases []model.Case, declaration project.ConditionalCase) (model.ConditionalCaseResult, error) {
	result := model.ConditionalCaseResult{Declaration: declaration}
	var match *model.Case
	var siblingExecuted bool
	for i := range cases {
		c := &cases[i]
		if c.Classname == declaration.Classname && c.Name == declaration.Name {
			if match != nil {
				return result, conditionalCaseError(declaration, "C10", "multiple exact testcase matches")
			}
			match = c
		} else if !declaration.Due && references(*c, declaration.ID) && (c.Result == "pass" || c.Result == "fail") {
			siblingExecuted = true
		}
	}
	if match == nil {
		return result, conditionalCaseError(declaration, "C10", "testcase missing from the JUnit report")
	}
	if !references(*match, declaration.ID) {
		return result, conditionalCaseError(declaration, "C10", "testcase does not reference the declared requirement")
	}

	result.Case = *match
	result.Deferred = !declaration.Due && match.Result == "skip"
	switch {
	case !declaration.Due && !siblingExecuted:
		return result, conditionalCaseError(declaration, "C10", "no other executed testcase references the requirement")
	case declaration.Due && match.Result == "fail":
		return result, conditionalCaseError(declaration, "E01", "due testcase failed")
	case declaration.Due && match.Result == "skip":
		return result, conditionalCaseError(declaration, "C10", "due testcase skipped")
	case declaration.Due && match.Result != "pass":
		return result, conditionalCaseError(declaration, "C10", "due testcase must execute and pass")
	}
	return result, nil
}

func conditionalCaseError(declaration project.ConditionalCase, code, detail string) error {
	return contracts.CodedError{
		Code:    code,
		Subject: declaration.ID,
		Cause: fmt.Errorf("conditional testcase with classname %q and name %q for %s, declared by %q and requiring %q: %s",
			declaration.Classname, declaration.Name, declaration.ID, declaration.Change, declaration.Requires, detail),
	}
}
