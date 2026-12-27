package entry

import (
	"fmt"
	"io"
	"math"
	"path"
	"slices"
	"strings"

	"github.com/lurkshark/fireweed/packages/project"
	"github.com/lurkshark/fireweed/packages/runner"
	"github.com/lurkshark/fireweed/packages/workflow"
)

type budgetWarningID struct {
	code, scope, specID string
}

func (id budgetWarningID) subject() string {
	return strings.TrimSpace(id.scope + " " + id.specID)
}

type budgetWarningState struct {
	active       bool
	value, limit float64
	repeats      int
	detailsPath  string
}

type runBudgetWarnings struct {
	out      io.Writer
	warnings map[budgetWarningID]budgetWarningState
	order    []budgetWarningID
}

func isRunBudgetCode(code string) bool {
	return code == "B01" || code == "B02" || code == "B03"
}

func (b *runBudgetWarnings) observe(record runner.VerificationRecord) {
	for _, observation := range record.BudgetObservations {
		if !isRunBudgetCode(observation.Code) {
			continue
		}
		modules := slices.Clone(observation.Modules)
		slices.Sort(modules)
		id := budgetWarningID{observation.Code, fmt.Sprintf("%q", modules), observation.SpecID}
		previous, seen := b.warnings[id]
		value := budgetValue(observation)
		switch {
		case !observation.Exceeded:
			if previous.active {
				fmt.Fprintf(b.out, "%s: %s resolved (%s)\n", id.code, id.subject(), budgetReading(observation, value))
				previous.active = false
				b.warnings[id] = previous
			}
		case previous.active && previous.value == value && previous.limit == observation.Limit:
			previous.repeats++
			previous.detailsPath = sharedReportPath(previous.detailsPath, record.ReportPath)
			b.warnings[id] = previous
		default:
			if !seen {
				b.order = append(b.order, id)
			}
			writeDiagnostic(b.out, project.Diagnostic{
				Code: id.code, Warning: true, Message: fmt.Sprintf("%s measured %s", id.subject(), budgetReading(observation, value)),
			})
			previous.active, previous.value, previous.limit = true, value, observation.Limit
			b.warnings[id] = previous
		}
	}
}

func budgetValue(observation workflow.BudgetObservation) float64 {
	if observation.Observed == nil {
		return math.Inf(1) // B03 has eval lines and zero disposable lines.
	}
	return *observation.Observed
}

func budgetReading(observation workflow.BudgetObservation, value float64) string {
	switch observation.Code {
	case "B01":
		return fmt.Sprintf("%g s (limit %g s)", value, observation.Limit)
	case "B02":
		return fmt.Sprintf("%g cases (limit %g)", value, observation.Limit)
	default:
		return fmt.Sprintf("eval/disposable ratio %g (%d/%d lines, limit %g)", value, observation.EvalLines, observation.DisposableLines, observation.Limit)
	}
}

// A summary can cover repetitions from several phases or changes.
func sharedReportPath(current, report string) string {
	if current == "" {
		return report
	}
	if report == "" {
		return current
	}
	for current != "." && current != report && !strings.HasPrefix(report, current+"/") {
		current = path.Dir(current)
	}
	return current
}

func (b *runBudgetWarnings) summarize() {
	for _, id := range b.order {
		warning := b.warnings[id]
		if warning.repeats == 0 {
			continue
		}
		details := "retained details unavailable"
		if warning.detailsPath != "" {
			details = "retained details at " + warning.detailsPath
		}
		fmt.Fprintf(b.out, "%s: warning: %s (repeats=%d, %s)\n", id.code, id.subject(), warning.repeats, details)
	}
}
