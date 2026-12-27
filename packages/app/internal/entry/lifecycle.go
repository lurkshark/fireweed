package entry

import (
	"fmt"
	"io"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/lurkshark/fireweed/packages/checks"
	"github.com/lurkshark/fireweed/packages/contracts"
	"github.com/lurkshark/fireweed/packages/project"
	"github.com/lurkshark/fireweed/packages/runner"
	"github.com/lurkshark/fireweed/packages/workflow"
)

func (c command) workflowCommand(root string) response {
	selector := c.arg(0)
	action := "Use fireweed list and fireweed context to check the change and correct its state."
	var recoveryErr error
	switch c.name {
	case "status":
		return status(root)
	case "review-challenge":
		return reviewChallenge(root, selector)
	case "verify", "done":
		return c.verifyCommand(root, selector)
	case "pr-body":
		report, err := workflow.PRBody(root, selector)
		if err != nil {
			if workflow.IsEndpointConfigError(err) {
				return configFailure(err)
			}
			return operationFailure(err, "Use a range whose endpoints resolve to local commits.")
		}
		result := verbatim(report.Body)
		result.diagnostics = report.Diagnostics
		return result
	case "context":
		body, err := workflow.Context(root, selector, c.has("--full"))
		if err == nil {
			return verbatim(body)
		}
		recoveryErr = err
	case "release":
		err := workflow.Release(root, selector)
		if err == nil {
			return message("Released " + selector + ".")
		}
		recoveryErr = err
		action = "Use fireweed release from the worktree that owns the claim and check the change selector."
	}
	// Recovery can succeed independently of live configuration. On failure,
	// retain the configuration diagnostic when the live project is invalid.
	if _, err := project.Load(root); err != nil && cause(err, "") == "C01" {
		return configFailure(err)
	}
	if recoveryErr != nil {
		return configuredOperationFailure(recoveryErr, action)
	}
	switch c.name {
	case "start":
		var state workflow.State
		var err error
		if c.attempt > 0 {
			state, err = workflow.StartFromAttempt(root, selector, c.attempt)
		} else {
			state, err = workflow.Start(root, selector)
		}
		var result response
		if err == nil {
			var body string
			body, err = workflow.Context(root, selector, false)
			result = verbatim(body)
		}
		if err != nil {
			result = configuredOperationFailure(err, action)
		}
		result.diagnostics = append(result.diagnostics, state.Diagnostics...)
		return result
	case "recover":
		return recoverChange(root, selector, c.attempt, c.options["--reason"])
	case "commits", "abandon":
		var err error
		if c.name == "commits" {
			var commits []string
			commits, err = workflow.Commits(root, selector)
			if err == nil {
				var plain strings.Builder
				for _, commit := range commits {
					fmt.Fprintln(&plain, commit)
				}
				return output(plain.String(), array(commits))
			}
		} else {
			var commit string
			commit, err = workflow.Abandon(root, selector)
			if err == nil {
				return message(fmt.Sprintf("Abandoned %s in commit %s.", selector, commit))
			}
		}
		if cause(err, "") == "U02" {
			return failed(2, err, "U02", "Use fireweed list to check the change selector.")
		}
		return configuredOperationFailure(err, action)
	case "gc":
		if _, err := project.Load(root); err != nil {
			return configFailure(err)
		}
		result, err := workflow.GC(background(), workflow.GCRequest{Root: root})
		if err != nil {
			return configuredOperationFailure(err, "Correct the reported cleanup problem and run fireweed gc again.")
		}
		slices.Sort(result.Pruned)
		var plain strings.Builder
		if len(result.Pruned) == 0 {
			fmt.Fprintln(&plain, "No refs pruned.")
		}
		for _, ref := range result.Pruned {
			fmt.Fprintln(&plain, ref)
		}
		return output(plain.String(), struct {
			Pruned []string `json:"pruned"`
		}{array(result.Pruned)})
	}
	panic("unexpected workflow command: " + c.name)
}

func recoverChange(root, selector string, attempt int, reason string) response {
	state, err := workflow.Recover(background(), workflow.RecoverRequest{
		Root: root, Change: selector, Attempt: attempt, Reason: reason,
	})
	var result response
	switch {
	case err == nil:
		next := "fireweed verify " + changeArgument(state.Change.Slug, state.Change.Path)
		data := struct {
			changeSummary
			Attempt    int    `json:"attempt"`
			NextAction string `json:"next_action"`
		}{summarize(state), attempt, next}
		result = output(fmt.Sprintf("Recovered %s (run %s, phase %s) from attempt %d.\n"+
			"Correct the issue in the restored work, then run %s.\n", data.Change, data.Run, data.Phase, attempt, next), data)
	case cause(err, "") == "U02":
		result = failed(2, err, "U02", "Use fireweed status to check the change selector.")
	default:
		result = configuredOperationFailure(err, "Correct the reported issue and use fireweed status to check recovery options.")
	}
	for _, diagnostic := range state.Diagnostics {
		if diagnostic.Warning {
			result.diagnostics = append(result.diagnostics, diagnostic)
		}
	}
	return result
}

func reviewChallenge(root, selector string) response {
	var review runner.ReviewChallengeResult
	_, err := project.Load(root)
	if cause(err, "") == "C01" {
		// Saved evidence can still be identified from the committed change.
		evidence, _ := workflow.SavedChallenge(root, selector)
		review.AttemptRef = evidence.AttemptRef
	} else {
		review, err = runner.ReviewChallenge(background(), runner.ReviewChallengeRequest{
			Root: root, Change: selector, Bin: invokingBin(),
		})
	}
	attempt, _ := strconv.Atoi(path.Base(review.AttemptRef))
	change := review.State.Change
	if err != nil {
		status := 1
		action := "Use fireweed status to check the pending review and correct the reported issue."
		switch cause(err, "") {
		case "C01", "C02":
			status = 2
			action = "Correct the project configuration and retry the review."
		case "U02":
			status = 2
			action = "Use fireweed status to check the change selector."
		}
		if review.Disposition == "spec" {
			action = fmt.Sprintf("Review of %s attempt %d returned spec. Rationale: %s\nUse the change's Questions section to resolve the conflict.",
				change.Slug, attempt, review.Rationale)
		}
		if review.AttemptRef != "" {
			action += " Saved attempt: " + review.AttemptRef + "."
		}
		return failed(status, err, "P01", action)
	}

	next := "Run fireweed next to continue the scoped eval correction."
	if review.Disposition == "implementation" {
		next = "Correct the restored implementation, then run fireweed verify " + changeArgument(change.Slug, change.Path) + "."
	}
	data := struct {
		Change      string `json:"change"`
		Attempt     int    `json:"attempt"`
		Disposition string `json:"disposition"`
		Rationale   string `json:"rationale"`
		NextAction  string `json:"next_action"`
	}{change.Slug, attempt, review.Disposition, review.Rationale, next}
	return output(fmt.Sprintf("Review of %s attempt %d returned %s.\nRationale: %s\n%s\n",
		data.Change, data.Attempt, data.Disposition, data.Rationale, data.NextAction), data)
}

// Use the path when a slug could be parsed as an option or help request.
func changeArgument(slug, path string) string {
	if slug == "help" || strings.HasPrefix(slug, "-") {
		return path
	}
	return slug
}

func (c command) verifyCommand(root, selector string) response {
	action := "Correct the reported issue and run fireweed " + c.name + " again."
	state, err := workflow.Current(root, selector)
	switch {
	case state.Snapshot.Config != nil:
		if err := project.CheckCompatibility(state.Snapshot.Config); err != nil {
			return approvedConfigFailure(err, state.Change.Slug)
		}
	case state.ClaimOID == "":
		if _, err := project.Load(root); err != nil && cause(err, "") == "C01" {
			return configFailure(err)
		}
	}
	if err != nil {
		return configuredOperationFailure(err, action)
	}

	request := workflow.Request{Root: root, Change: selector, Bin: invokingBin(), Quick: c.has("--quick")}
	check := workflow.Verify
	if c.name == "done" {
		check = workflow.Done
	}
	report, err := check(background(), request)
	diagnostics := slices.Concat(report.Diagnostics, report.State.Diagnostics)
	if err != nil {
		result := configuredOperationFailure(err, action)
		// The workflow can return the same cause both as a diagnostic and
		// as the command error. Retain the report without repeating it.
		for i, d := range diagnostics {
			if !d.Warning && d.Code == result.diagnostics[0].Code && strings.Contains(err.Error(), d.Message) {
				result.diagnostics = nil
				if c.name == "done" {
					diagnostics[i].Message += ". " + action
				}
				break
			}
		}
		result.diagnostics = append(result.diagnostics, diagnostics...)
		if c.name == "done" {
			result.diagnostics = append(result.diagnostics, failedCaseDiagnostics(report.Reports)...)
		}
		return result
	}
	var plain strings.Builder
	fmt.Fprintf(&plain, "%s passed (%s).\n", c.name, report.State.Phase)
	if c.name == "done" {
		writeCaseCounts(&plain, report.Reports)
	}
	result := output(plain.String(), report)
	result.diagnostics = diagnostics
	return result
}

func failedCaseDiagnostics(reports map[string]checks.Report) []project.Diagnostic {
	var diagnostics []project.Diagnostic
	for _, module := range slices.Sorted(maps.Keys(reports)) {
		for _, testcase := range reports[module].Cases {
			if testcase.Result != "fail" && testcase.Result != "error" {
				continue
			}
			message := fmt.Sprintf("%s failed testcase %q", module, testcase.Name)
			if len(testcase.IDs) > 0 {
				message += " (" + strings.Join(testcase.IDs, ", ") + ")"
			}
			if testcase.Failure != "" {
				message += "\n" + testcase.Failure
			}
			diagnostics = append(diagnostics, project.Diagnostic{Code: "E01", Message: message})
		}
	}
	return diagnostics
}

func writeCaseCounts(plain *strings.Builder, reports map[string]checks.Report) {
	for _, module := range slices.Sorted(maps.Keys(reports)) {
		cases := reports[module].Cases
		failed, skipped := 0, 0
		for _, testcase := range cases {
			switch testcase.Result {
			case "fail", "error":
				failed++
			case "skip":
				skipped++
			}
		}
		fmt.Fprintf(plain, "%s  %d executed, %d failed, %d skipped\n", module, len(cases)-skipped, failed, skipped)
	}
}

type changeSummary struct {
	Change string `json:"change"`
	Run    string `json:"run"`
	Phase  string `json:"phase"`
}

func summarize(state workflow.State) changeSummary {
	return changeSummary{state.Change.Slug, state.Run, state.Phase}
}

func (c command) runCommand(root string, runDiagnostics io.Writer) response {
	if c.name == "drill" {
		return drill(root, c.arg(0), c.options["--agent"])
	}
	bin, allow := invokingBin(), c.has("--allow-unmerged")
	action := "Correct the reported problem and use fireweed " + c.name + " to resume."
	approved, held, err := workflow.Approved(root)
	if err != nil {
		return configuredOperationFailure(err, action)
	}
	if held {
		if err := project.CheckCompatibility(approved.Snapshot.Config); err != nil {
			return approvedConfigFailure(err, approved.Slug)
		}
	}
	if c.name == "next" {
		step, err := runner.Next(background(), runner.NextRequest{Root: root, Bin: bin, AllowUnmerged: allow})
		execution := summarizeExecution(step.Outcomes, step.Queue, "", err)
		var reason string
		var plain strings.Builder
		status := 0
		switch {
		case runner.IsUsageStop(err):
			status, reason = 3, err.Error()
			fmt.Fprintf(&plain, "Stopped on %s. %s. Use fireweed next to resume.\n", step.State.Change.Slug, reason)
		case err != nil:
			result := execution.failure(err, action)
			result.diagnostics = append(result.diagnostics, step.State.Diagnostics...)
			return result
		case !step.Empty:
			fmt.Fprintf(&plain, "Applied %s.\n", step.State.Change.Slug)
		}
		execution.writeText(&plain)
		data := struct {
			changeSummary
			executionSummary
			Empty  bool   `json:"empty"`
			Reason string `json:"reason,omitempty"`
		}{summarize(step.State), execution, step.Empty, reason}
		return response{status: status, plain: plain.String(), data: data, diagnostics: step.State.Diagnostics}
	}

	request := runner.RunRequest{Root: root, Bin: bin, AllowUnmerged: allow, Max: c.max, For: c.duration}
	if runDiagnostics != nil {
		budgets := runBudgetWarnings{out: runDiagnostics, warnings: make(map[budgetWarningID]budgetWarningState)}
		request.ObserveVerification = budgets.observe
		defer budgets.summarize()
	}
	run, err := runner.Run(background(), request)
	execution := summarizeExecution(run.Outcomes, run.Queue, run.Stop, err)
	if runDiagnostics == nil {
		for _, outcome := range run.Outcomes {
			if outcome.Verification != nil {
				execution.Verifications = append(execution.Verifications, *outcome.Verification)
			}
		}
	}
	var diagnostics []project.Diagnostic
	for _, step := range run.Applied {
		diagnostics = append(diagnostics, step.State.Diagnostics...)
	}
	if run.Stopped != nil {
		diagnostics = append(diagnostics, run.Stopped.State.Diagnostics...)
	}
	if runDiagnostics != nil {
		// The observer already presented the budget warnings in verification order.
		diagnostics = slices.DeleteFunc(diagnostics, func(d project.Diagnostic) bool {
			return d.Warning && isRunBudgetCode(d.Code)
		})
	}
	status, reason := 0, ""
	switch {
	case runner.IsUsageStop(err) || runner.IsTimeStop(err):
		status, reason = 3, err.Error()
	case err != nil:
		result := execution.failure(err, action)
		result.diagnostics = append(result.diagnostics, diagnostics...)
		return result
	}
	applied := make([]changeSummary, 0, len(run.Applied))
	var plain strings.Builder
	for _, step := range run.Applied {
		summary := summarize(step.State)
		applied = append(applied, summary)
		fmt.Fprintf(&plain, "Applied %s.\n", summary.Change)
	}
	switch {
	case status == 3:
		fmt.Fprintf(&plain, "Stopped. %s. Use fireweed run to resume.\n", reason)
	case run.Limited:
		fmt.Fprintln(&plain, "Changes remain queued.")
	}
	execution.writeText(&plain)
	data := struct {
		executionSummary
		Applied []changeSummary `json:"applied"`
		Empty   bool            `json:"empty"`
		Limited bool            `json:"limited"`
		Reason  string          `json:"reason,omitempty"`
	}{execution, applied, run.Empty, run.Limited, reason}
	return response{status: status, plain: plain.String(), data: data, diagnostics: diagnostics}
}

func drill(root, name, agentAlias string) response {
	snapshot, err := loadGraph(root)
	if err != nil {
		return configFailure(err)
	}
	if _, found := moduleByName(snapshot, name); !found {
		return failure(2, "U02", "", fmt.Sprintf("Unknown module %q. Use fireweed modules to list modules.", name))
	}
	result, err := runner.Drill(background(), runner.DrillRequest{Root: root, Module: name, Bin: invokingBin(), AgentAlias: agentAlias})
	if code, subject, _ := contracts.ErrorCode(err); code == "U02" && agentAlias != "" && subject == agentAlias {
		return failed(2, err, "U02", "Choose an alias from agent.commands in fireweed.yaml.")
	}
	data := struct {
		Module string `json:"module"`
		Result string `json:"result"`
		Report string `json:"report"`
		Ref    string `json:"ref"`
		Base   string `json:"base_commit"`
		Reason string `json:"reason,omitempty"`
	}{result.Module, result.Result, result.ReportPath, result.Ref, result.Base, ""}
	var artifacts string
	if result.ReportPath != "" {
		artifacts += " Report: " + result.ReportPath + "."
	}
	if result.Ref != "" {
		artifacts += " Rebuilt ref: " + result.Ref + "."
	}
	if runner.IsUsageStop(err) && result.Result == "stopped" {
		data.Reason = err.Error()
		return response{status: 3, data: data, plain: fmt.Sprintf("Drill %s stopped: %s.%s\n", name, data.Reason, artifacts)}
	}
	if err != nil {
		return configuredOperationFailure(err, "Correct the reported issue before retrying."+artifacts)
	}
	return output(fmt.Sprintf("Drill %s: %s.%s\n", name, result.Result, artifacts), data)
}
