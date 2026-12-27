package entry

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/lurkshark/fireweed/packages/checks"
	"github.com/lurkshark/fireweed/packages/contracts"
	"github.com/lurkshark/fireweed/packages/project"
	"github.com/lurkshark/fireweed/packages/workflow"
)

type zoneRow struct {
	Protected  []string `json:"protected"`
	Evals      []string `json:"evals"`
	Interface  []string `json:"interface"`
	AppendOnly []string `json:"append_only"`
	Preserve   []string `json:"preserve"`
	Disposable []string `json:"disposable"`
}

type moduleRow struct {
	Name      string   `json:"name"`
	IDPrefix  string   `json:"id_prefix"`
	Dir       string   `json:"dir"`
	DependsOn []string `json:"depends_on"`
	Zones     zoneRow  `json:"zones"`
}

func moduleRows(modules []project.Module) []moduleRow {
	rows := make([]moduleRow, 0, len(modules))
	for _, m := range modules {
		z := m.Zones
		rows = append(rows, moduleRow{m.Name, m.IDPrefix, m.Dir, array(m.DependsOn), zoneRow{
			Protected: array(z.Protected), Evals: array(z.Evals), Interface: array(z.Interface),
			AppendOnly: array(z.AppendOnly), Preserve: array(z.Preserve), Disposable: array(z.Disposable),
		}})
	}
	return rows
}

func (m moduleRow) text() string {
	z := m.Zones
	return fmt.Sprintf("%s (%s) %s depends_on=%v protected=%v evals=%v interface=%v append_only=%v preserve=%v disposable=%v",
		m.Name, m.IDPrefix, m.Dir, m.DependsOn, z.Protected, z.Evals, z.Interface, z.AppendOnly, z.Preserve, z.Disposable)
}

func modules(root string, approved *workflow.ApprovedSnapshot) response {
	var snapshot project.Snapshot
	var err error
	if approved != nil {
		snapshot = approved.Snapshot
		err = validateGraph(snapshot.Modules)
	} else {
		snapshot, err = loadGraph(root)
	}
	if err != nil {
		return configFailure(err)
	}
	rows := moduleRows(snapshot.Modules)
	var plain strings.Builder
	for _, m := range rows {
		fmt.Fprintln(&plain, m.text())
	}
	return output(plain.String(), rows)
}

type queueRow struct {
	Slug        string `json:"slug"`
	Path        string `json:"path"`
	Module      string `json:"module"`
	Phase       string `json:"phase"`
	Blocked     string `json:"blocked"`
	AuditRounds int    `json:"audit_rounds"`
}

func makeQueueRow(slug, path, module, phase, blocked string, rounds int) queueRow {
	if phase == "" {
		phase = "queued"
	}
	return queueRow{slug, path, module, phase, blocked, rounds}
}

func (q queueRow) text() string {
	return fmt.Sprintf("%s %s module=%s phase=%s blocked=%q audit_rounds=%d",
		q.Slug, q.Path, q.Module, q.Phase, q.Blocked, q.AuditRounds)
}

type statusQueueRow struct {
	queueRow
	WaitingOn      string             `json:"waiting_on"`
	WaitingRule    string             `json:"waiting_rule"`
	SavedAttempts  *[]savedAttemptRow `json:"saved_attempts,omitempty"`
	RecoverCommand string             `json:"recover_command,omitempty"`
	RecoveryReason string             `json:"recovery_reason,omitempty"`

	PendingChallenge *pendingChallengeRow `json:"pending_challenge,omitempty"`
	PendingReplay    *pendingChallengeRow `json:"pending_replay,omitempty"`
}

type pendingChallengeRow struct {
	ID         string `json:"id"`
	Path       string `json:"path"`
	AttemptRef string `json:"attempt_ref"`
	Command    string `json:"command"`
}

func reportPendingChallenge(plain *strings.Builder, pending *workflow.Challenge, label, command string) *pendingChallengeRow {
	if pending == nil {
		return nil
	}
	fmt.Fprintf(plain, "  %s", label)
	if pending.AttemptRef != "" {
		fmt.Fprintf(plain, " (%s)", pending.AttemptRef)
	}
	fmt.Fprintf(plain, ". Run %s.\n", command)
	return &pendingChallengeRow{pending.ID, pending.Path, pending.AttemptRef, command}
}

type savedAttemptRow struct {
	Number     int    `json:"number"`
	Compatible bool   `json:"compatible"`
	Reason     string `json:"reason"`
}

func (row *statusQueueRow) reportRecovery(plain *strings.Builder, saved []workflow.SavedAttempt) {
	attempts := make([]savedAttemptRow, 0, len(saved))
	var latestCompatible int
	for _, attempt := range saved {
		attempts = append(attempts, savedAttemptRow(attempt))
		compatibility := "incompatible"
		if attempt.Compatible {
			compatibility = "compatible"
			latestCompatible = max(latestCompatible, attempt.Number)
		}
		fmt.Fprintf(plain, "  Saved attempt %d (%s)", attempt.Number, compatibility)
		if attempt.Reason != "" {
			fmt.Fprintf(plain, ": %s", attempt.Reason)
		}
		fmt.Fprintln(plain)
	}
	row.SavedAttempts = &attempts
	if row.PendingChallenge != nil || row.PendingReplay != nil {
		return
	}
	switch {
	case latestCompatible > 0:
		row.RecoverCommand = fmt.Sprintf(`fireweed recover %s --attempt %d --reason "Address the recorded block"`,
			changeArgument(row.Slug, row.Path), latestCompatible)
		fmt.Fprintln(plain, "  "+row.RecoverCommand)
	case len(saved) == 0:
		row.RecoveryReason = "No saved attempts are available."
	default:
		row.RecoveryReason = "No compatible saved attempts are available."
	}
	if row.RecoveryReason != "" {
		fmt.Fprintln(plain, "  "+row.RecoveryReason)
	}
}

type quarantineRow struct {
	Module string `json:"module"`
	ID     string `json:"id"`
	Reason string `json:"reason"`
}

type optOutRow struct {
	Module string `json:"module"`
	Reason string `json:"reason"`
}

type metricRow struct {
	Module          string         `json:"module"`
	Seconds         float64        `json:"seconds"`
	CasesPerSpec    map[string]int `json:"cases_per_spec"`
	EvalLines       int            `json:"eval_lines"`
	DisposableLines int            `json:"disposable_lines"`
}

type statusData struct {
	Modules         []moduleRow                      `json:"modules"`
	Queue           []statusQueueRow                 `json:"queue"`
	QueueSummary    queueSummary                     `json:"queue_summary"`
	Quarantines     []quarantineRow                  `json:"quarantines"`
	BoundaryOptOuts []optOutRow                      `json:"boundary_opt_outs"`
	DeferredCases   []workflow.ConditionalCaseStatus `json:"deferred_cases"`
	DueCases        []workflow.ConditionalCaseStatus `json:"due_cases"`
	DriftSinceDrill map[string]int                   `json:"drift_since_drill"`
	Unapproved      int                              `json:"unapproved"`
	PhaseCommits    map[string]int                   `json:"phase_commits"`
	Metrics         []metricRow                      `json:"metrics"`
}

func counts(values map[string]int) map[string]int {
	if values == nil {
		return map[string]int{}
	}
	return values
}

func status(root string) response {
	if _, err := project.Load(root); err != nil {
		return configFailure(err)
	}
	report, err := workflow.Status(root)
	if err != nil {
		result := configuredOperationFailure(err, "Correct the reported project state and check that the configured base ref is available locally.")
		result.diagnostics = append(result.diagnostics, report.Diagnostics...)
		return result
	}

	data := statusData{
		Modules:         moduleRows(report.Modules),
		Queue:           make([]statusQueueRow, 0, len(report.Queue)),
		QueueSummary:    summarizeQueue(report.QueueSummary, true),
		Quarantines:     make([]quarantineRow, 0, len(report.Quarantines)),
		BoundaryOptOuts: make([]optOutRow, 0, len(report.BoundaryOptOuts)),
		DeferredCases:   reportDeferredSkips(root, report),
		DueCases:        array(report.DueCases),
		DriftSinceDrill: counts(report.DriftSinceDrill),
		Unapproved:      report.Unapproved,
		PhaseCommits:    counts(report.PhaseCommits),
		Metrics:         make([]metricRow, 0, len(report.Costs)),
	}
	var plain strings.Builder
	data.QueueSummary.writeText(&plain)
	for _, entry := range report.Queue {
		row := statusQueueRow{
			queueRow:    makeQueueRow(entry.Slug, entry.Path, entry.Module, entry.Phase, entry.Blocked, entry.AuditRounds),
			WaitingOn:   entry.WaitingOn,
			WaitingRule: entry.WaitingRule,
		}
		fmt.Fprintf(&plain, "%s waiting_on=%q waiting_rule=%q\n", row.text(), row.WaitingOn, row.WaitingRule)
		row.PendingChallenge = reportPendingChallenge(&plain, entry.PendingChallenge, "Pending challenge review",
			"fireweed review-challenge "+changeArgument(row.Slug, row.Path))
		row.PendingReplay = reportPendingChallenge(&plain, entry.PendingReplay, "Pending replay", "fireweed next")
		if row.Blocked != "" {
			row.reportRecovery(&plain, entry.SavedAttempts)
		}
		data.Queue = append(data.Queue, row)
	}
	for _, m := range data.Modules {
		fmt.Fprintln(&plain, m.text())
	}
	for _, q := range report.Quarantines {
		data.Quarantines = append(data.Quarantines, quarantineRow(q))
		fmt.Fprintf(&plain, "Quarantine %s %s: %s\n", q.Module, q.ID, q.Reason)
	}
	for _, optOut := range report.BoundaryOptOuts {
		data.BoundaryOptOuts = append(data.BoundaryOptOuts, optOutRow(optOut))
		fmt.Fprintf(&plain, "Boundary opt-out %s: %s\n", optOut.Module, optOut.Reason)
	}
	writeConditionalStatus(&plain, "Deferred", data.DeferredCases)
	writeConditionalStatus(&plain, "Due", data.DueCases)
	for _, name := range slices.Sorted(maps.Keys(data.DriftSinceDrill)) {
		fmt.Fprintf(&plain, "Drift since drill %s: %d\n", name, data.DriftSinceDrill[name])
	}
	fmt.Fprintf(&plain, "Unapproved changes: %d\n", data.Unapproved)
	for _, change := range slices.Sorted(maps.Keys(data.PhaseCommits)) {
		fmt.Fprintf(&plain, "Phase commits %s: %d\n", change, data.PhaseCommits[change])
	}
	for _, cost := range report.Costs {
		data.Metrics = append(data.Metrics, metricRow{cost.Module, cost.Seconds, counts(cost.CasesPerSpec), cost.EvalLines, cost.DisposableLines})
		fmt.Fprintf(&plain, "Cost %s: %gs cases_per_spec=%v eval_lines=%d disposable_lines=%d\n", cost.Module, cost.Seconds, cost.CasesPerSpec, cost.EvalLines, cost.DisposableLines)
	}
	result := output(plain.String(), data)
	result.diagnostics = report.Diagnostics
	return result
}

func writeConditionalStatus(plain *strings.Builder, state string, cases []workflow.ConditionalCaseStatus) {
	for _, testcase := range cases {
		evidence := "Execution evidence unavailable."
		if testcase.Evidence != nil {
			evidence = fmt.Sprintf("Retained testcase result %s.", testcase.Evidence.Result)
		}
		fmt.Fprintf(plain, "%s declaration for %s. %s\n", state, conditionalCaseText(testcase.ConditionalCase), evidence)
	}
}

// Workflow's execution evidence includes passes and failures. A retained skip
// is also a reportable result for a deferred declaration.
func reportDeferredSkips(root string, report workflow.StatusReport) []workflow.ConditionalCaseStatus {
	cases := array(report.DeferredCases)
	if !slices.ContainsFunc(cases, func(c workflow.ConditionalCaseStatus) bool { return c.Evidence == nil }) {
		return cases
	}
	changePaths := make(map[string]string)
	archived, _ := os.ReadDir(filepath.Join(root, "changes", "archive"))
	for _, file := range archived {
		if !file.IsDir() {
			if slug := conditionalChangeSlug(file.Name()); slug != "" {
				changePaths[slug] = filepath.Join("changes", "archive", file.Name())
			}
		}
	}
	for _, change := range report.Queue {
		changePaths[change.Slug] = change.Path
	}
	for i, testcase := range cases {
		if file := changePaths[testcase.Change]; testcase.Evidence == nil && file != "" {
			cases[i].Evidence = retainedSkip(root, file, testcase.ConditionalCase)
		}
	}
	return cases
}

func retainedSkip(root, file string, declaration project.ConditionalCase) *checks.Case {
	body, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(file)))
	if err != nil {
		return nil
	}
	doc, err := contracts.ParseDocument(string(body))
	if err != nil {
		return nil
	}
	run, _ := doc.Frontmatter["run"].(string)
	if !filepath.IsLocal(run) || run == "." || filepath.Base(run) != run {
		return nil
	}
	name := declaration.Module + ".json"
	if filepath.Base(name) != name {
		return nil
	}
	if strings.EqualFold(declaration.Module, "costs") {
		name = filepath.Join("reports", name)
	}
	for _, phase := range []string{"impl", "evals"} {
		data, err := os.ReadFile(filepath.Join(root, ".fireweed", "runs", run, phase, name))
		var report checks.Report
		if err != nil || json.Unmarshal(data, &report) != nil {
			continue
		}
		results, _ := checks.RequireConditionalCases(report, []project.ConditionalCase{declaration})
		if results[0].Deferred {
			return &results[0].Case
		}
	}
	return nil
}
