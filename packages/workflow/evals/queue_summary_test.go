package evals_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/lurkshark/fireweed/packages/workflow"
)

func assertQueueSummary(t *testing.T, root string, want workflow.QueueCounts) workflow.StatusReport {
	t.Helper()
	counts, err := workflow.QueueSummary(root)
	if err != nil || counts != want {
		t.Errorf("QueueSummary = %+v, %v; want %+v", counts, err, want)
	}
	report := status(t, root)
	if report.QueueSummary != want || len(report.Queue) != want.Total {
		t.Errorf("Status summary = %+v with %d entries; want %+v", report.QueueSummary, len(report.Queue), want)
	}
	return report
}

func Test_FLOW_157_QueueSummaryPartitionsPendingChanges(t *testing.T) {
	root := eligibilityBase(t, "gamma")
	archivedImpl(t, root, "0000-prior", "alpha", "2026-06-01T12:00:00Z")
	eligibilityChange(t, root, 2, "same", "gamma", "", "")
	eligibilityChange(t, root, 3, "interface", "alpha", "", "Alpha API changes.\n")
	eligibilityChange(t, root, 4, "held", "beta", "eval_fix: [BET-001]\n", "")
	eligibilityChange(t, root, 5, "projected-dependent", "delta", "set:\n  depends_on: [gamma]\n", "")
	eligibilityChange(t, root, 6, "independent", "delta", "set:\n  depends_on: []\n", "")
	readyEligibilityFixture(t, root)

	linked := filepath.Join(t.TempDir(), "linked")
	git(t, root, "worktree", "add", "-b", "linked", linked, "HEAD")
	if _, err := workflow.Start(linked, "held"); err != nil {
		t.Fatalf("Start in linked worktree: %v", err)
	}
	req := request(linked)
	req.Change = "held"
	if result, err := workflow.Done(context.Background(), req); err != nil || result.State.Phase != "audit" {
		t.Fatalf("fixture Done = phase %q, error %v; want committed audit phase", result.State.Phase, err)
	}

	active := workflow.QueueCounts{Eligible: 1, Active: 1, Waiting: 3, Blocked: 1, Total: 6}
	assertQueueSummary(t, root, active)
	assertQueueSummary(t, linked, active)

	// The linked claim predates a new interface declaration in this checkout.
	eligibilityChange(t, root, 4, "held", "beta", "", "Beta API changes.\n")
	report := assertQueueSummary(t, root, active)
	waiting(t, report, "0004-held", "0001-manual", "interface_dependency")

	// The block in this checkout takes precedence over the linked claim.
	eligibilityChange(t, root, 4, "held", "beta", "blocked: operator paused beta\n", "")
	assertQueueSummary(t, root, workflow.QueueCounts{Eligible: 1, Waiting: 3, Blocked: 2, Total: 6})

	if err := workflow.Release(linked, "held"); err != nil {
		t.Fatalf("Release in linked worktree: %v", err)
	}
	released := workflow.QueueCounts{Eligible: 2, Waiting: 3, Blocked: 1, Total: 6}
	report = assertQueueSummary(t, linked, released)
	if entry := statusEntry(t, report, "0004-held"); entry.Phase != "audit" {
		t.Errorf("released phase = %q; want audit", entry.Phase)
	}
}

func Test_FLOW_158_QueueSummaryAvailabilityUsesProjectionThroughEachChange(t *testing.T) {
	root := eligibilityBase(t, "alpha")
	git(t, root, "checkout", "-b", "feature")
	write(t, root, "fireweed.yaml", readFile(t, root, "fireweed.yaml")+"authoring:\n  max_unapproved: 1\n")
	archivedImpl(t, root, "0000-prior", "alpha", "2026-06-01T12:00:00Z")
	eligibilityChange(t, root, 2, "dependent", "beta", "", "")
	eligibilityChange(t, root, 4, "transitive", "gamma", "", "")
	readyEligibilityFixture(t, root)
	assertQueueSummary(t, root, workflow.QueueCounts{Waiting: 2, Blocked: 1, Total: 3})

	// Detaching beta affects both this candidate and the subsequent gamma
	// candidate. The earlier beta change still sees the dependency on alpha.
	eligibilityChange(t, root, 3, "detach", "beta", "set:\n  depends_on: []\n", "")
	readyEligibilityFixture(t, root)
	report := assertQueueSummary(t, root, workflow.QueueCounts{Eligible: 2, Waiting: 1, Blocked: 1, Total: 4})
	if report.Unapproved != 1 {
		t.Errorf("Status unapproved count = %d; want 1", report.Unapproved)
	}
	_, err := workflow.Start(root, "detach")
	assertErrorCode(t, "Start at the archive approval limit", err, "P07")

	git(t, root, "rm", "--", pendingCommitChange, "changes/0002-dependent.md", "changes/0003-detach.md", "changes/0004-transitive.md")
	commit(t, root, "empty the pending queue while retaining the archive")
	assertQueueSummary(t, root, workflow.QueueCounts{})
}
