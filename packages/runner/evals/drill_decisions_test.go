package evals_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/lurkshark/fireweed/packages/contracts"
)

func Test_RUN_096_CompactDrillKeepsRetainedDecisionsThroughRetry(t *testing.T) {
	const (
		specPath  = "packages/alpha/SPEC.md"
		shared    = "Normalize each label before storing or displaying it."
		unrelated = "Write timestamps using the original time zone."
		legacy    = "Keep older records in insertion order."
		retired   = "Convert every label to uppercase."
		pending   = "Preserve leading spaces in imported labels."
	)
	f := newDrillFixture(t)
	config := nextRead(t, f.root, "fireweed.yaml")
	nextWrite(t, f.root, "fireweed.yaml", strings.Replace(config, "agent:\n", "agent:\n  context: compact\n", 1))
	spec, _, _ := strings.Cut(nextRead(t, f.root, specPath), "## Decisions\n")
	// Keep the fixture hook focused on the active value check. The two review
	// items give the Decisions distinct scopes without adding eval requirements.
	nextWrite(t, f.root, specPath, spec+`### ALP-002 [review]
Alpha MUST display the stored label.

### ALP-003 [review]
Alpha MUST record each timestamp.

## Decisions

- label-format: @spec(ALP-001,ALP-002) `+shared+`
- time-format: @spec(ALP-003) `+unrelated+`

[0000-legacy-order] `+legacy+"\n")

	// Model the committed inputs after retiring a Decision, with another
	// change still pending against the retained spec.
	nextWrite(t, f.root, "changes/archive/0001-uppercase.md", `---
module: alpha
phase: applied
---

## Motivation
Choose one label format.

## Decisions
@spec(ALP-001) `+retired+"\n")
	nextWrite(t, f.root, "changes/archive/0002-label-format.md", `---
module: alpha
phase: applied
---

## Motivation
Use a common format for stored and displayed labels.

## Decisions
@spec(ALP-001,ALP-002) `+shared+`

## Removed decisions
> "uppercase: @spec(ALP-001) `+retired+"\"\n")
	nextWrite(t, f.root, "changes/0003-import-labels.md", `---
module: alpha
---

## Motivation
Consider how to handle spaces in imported labels.

## Decisions
@spec(ALP-001) `+pending+"\n")
	nextCommit(t, f.root, "compact reconstruction decisions fixture")
	nextWrite(t, f.observations, "base", nextGit(t, f.root, "rev-parse", "HEAD"))

	f.mode(t, "verify_retry")
	agent := nextRead(t, f.observations, "agent.sh")
	const observe = `cp packages/alpha/SPEC.md "$1/spec-$count" || exit 12
find . -path './.git' -prune -o -path './changes' -print > "$1/changes-$count" || exit 12
find . -path './.git' -prune -o -type f -exec cat {} + > "$1/contents-$count" || exit 12
`
	nextWrite(t, f.observations, "agent.sh", strings.Replace(agent, "mode=success\n", observe+"mode=success\n", 1))
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	result, err := f.run(ctx, 5*time.Second)
	if err != nil || result.Result != "pass" || len(result.Steps) != 2 {
		t.Fatalf("compact drill result=%q steps=%+v error=%v, want a pass after one retry", result.Result, result.Steps, err)
	}
	for attempt := 1; attempt <= 2; attempt++ {
		prompt := drillObserved(t, f, fmt.Sprintf("prompt-%d", attempt))
		spec := drillObserved(t, f, fmt.Sprintf("spec-%d", attempt))
		decisions, _ := contracts.Section(spec, "Decisions")
		for _, choice := range []string{shared, unrelated, legacy} {
			if !strings.Contains(prompt, choice) {
				t.Errorf("attempt %d prompt lacks retained Decision %q", attempt, choice)
			}
			if !strings.Contains(decisions, choice) {
				t.Errorf("attempt %d target SPEC.md lacks retained Decision %q", attempt, choice)
			}
		}
		if changes := drillObserved(t, f, fmt.Sprintf("changes-%d", attempt)); changes != "" {
			t.Errorf("attempt %d reconstruction workspace contains changes: %q", attempt, changes)
		}
		contents := drillObserved(t, f, fmt.Sprintf("contents-%d", attempt))
		for _, forbidden := range []string{retired, pending, "OLD_IMPLEMENTATION_SECRET", "INTERNAL_SECRET_alpha"} {
			if strings.Contains(prompt, forbidden) {
				t.Errorf("attempt %d prompt exposed %q", attempt, forbidden)
			}
			if strings.Contains(contents, forbidden) {
				t.Errorf("attempt %d reconstruction files exposed %q", attempt, forbidden)
			}
		}
	}
	drillCleaned(t, f)
}
