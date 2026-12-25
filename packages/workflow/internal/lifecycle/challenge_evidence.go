package lifecycle

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/lurkshark/fireweed/packages/checks"
	"github.com/lurkshark/fireweed/packages/workflow/model"
)

func correctionReportPath(state model.State, challenge model.Challenge, step string) string {
	dir := runPath(state.Snapshot.Root, state.Run, "evals")
	return reportPath(filepath.Join(dir, "challenge-"+challenge.AttemptOID, step), state.Change.Module)
}

func preserveFailFirst(state model.State, challenge model.Challenge) error {
	dir := runPath(state.Snapshot.Root, state.Run, "evals")
	report, err := loadEvidenceReport(reportPath(dir, state.Change.Module))
	if err != nil {
		return err
	}
	specs, err := items(moduleNamed(state.Snapshot, state.Change.Module).Document, "Specs")
	if err != nil {
		return err
	}
	if err := checks.RequireFailFirst(report, changedIDs(state.Change, specs), stringsOf(state.Change.Document.Frontmatter["already_satisfied"])); err != nil {
		return err
	}
	return writeJSON(correctionReportPath(state, challenge, "original"), report)
}

func loadEvidenceReport(file string) (checks.Report, error) {
	var report checks.Report
	data, err := os.ReadFile(file)
	if err == nil {
		err = json.Unmarshal(data, &report)
	}
	if err != nil {
		return report, fmt.Errorf("read retained fail-first evidence: %w", err)
	}
	return report, nil
}

func requireRetainedPassingCoverage(state model.State, scope *evalCorrection, report checks.Report) error {
	original, err := loadEvidenceReport(correctionReportPath(state, scope.Challenge, "original"))
	if err != nil {
		return err
	}
	type coverage struct{ class, name, id string }
	passing := make(map[coverage]int)
	for _, c := range report.Cases {
		if c.Result == "pass" {
			for _, id := range c.IDs {
				passing[coverage{c.Classname, c.Name, id}]++
			}
		}
	}
	for _, c := range original.Cases {
		if c.Result != "pass" {
			continue
		}
		for _, id := range c.IDs {
			if id == scope.ID {
				continue
			}
			key := coverage{c.Classname, c.Name, id}
			if passing[key] == 0 {
				return failure("E01", id, "correction lost passing case %q for %s", c.Name, id)
			}
			passing[key]--
		}
	}
	return nil
}
