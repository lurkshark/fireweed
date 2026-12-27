package entry

import (
	"fmt"
	"strings"

	"github.com/lurkshark/fireweed/packages/project"
)

type decisionRow struct {
	Text        string                `json:"text"`
	IDs         []string              `json:"ids"`
	Scope       project.DecisionScope `json:"scope"`
	Origin      string                `json:"origin"`
	Path        string                `json:"path"`
	Provenance  string                `json:"provenance"`
	Retained    bool                  `json:"retained"`
	RemovedBy   string                `json:"removed_by"`
	RemovedPath string                `json:"removed_path"`
}

func (c command) decisions(root string) response {
	entries, err := project.Decisions(root, c.arg(0), c.options["--id"], c.options["--origin"])
	if err != nil {
		switch cause(err, "") {
		case "C01":
			return configFailure(err)
		case "U02":
			return failed(2, err, "U02", "Use fireweed modules to list modules or fireweed decisions <module> to inspect choices and their links and origins.")
		default:
			return operationFailure(err, "Correct the reported project documents and retry.")
		}
	}
	rows := make([]decisionRow, 0, len(entries))
	var plain strings.Builder
	if len(entries) == 0 {
		fmt.Fprintln(&plain, "No decisions match the selection.")
	}
	for _, entry := range entries {
		row := decisionRow(entry)
		row.IDs = array(row.IDs)
		rows = append(rows, row)
		row.writeText(&plain)
	}
	return output(plain.String(), rows)
}

func (row decisionRow) writeText(plain *strings.Builder) {
	state := "Active"
	if !row.Retained {
		state = "Superseded"
	}
	if row.Scope == project.DecisionUnscoped {
		state += " (unscoped)"
	}
	fmt.Fprintf(plain, "%s\n%s\n", state, row.Text)
	if len(row.IDs) > 0 {
		fmt.Fprintln(plain, "Linked IDs", strings.Join(row.IDs, ", "))
	}
	origin := row.Origin
	if origin == "" {
		origin = "unknown"
	}
	fmt.Fprintln(plain, "Origin", origin)
	if row.Path != "" {
		fmt.Fprintln(plain, "Origin archive", row.Path)
	}
	if row.Provenance != "" {
		fmt.Fprintf(plain, "Provenance\n%s\n", strings.Trim(row.Provenance, "\n"))
	}
	if row.RemovedBy != "" {
		fmt.Fprintln(plain, "Removed by", row.RemovedBy)
	}
	if row.RemovedPath != "" {
		fmt.Fprintln(plain, "Removal archive", row.RemovedPath)
	}
	fmt.Fprintln(plain)
}
