package app

import "testing"

func TestWorkMetricsCountVisibleLeavesOnce(t *testing.T) {
	child := Object{"id": "child", "type": "TASK", "status": "TODO", "parent_id": "parent", "blocked": true, "target_date": "2000-01-01"}
	metrics := workMetrics(Rows{{"id": "parent", "type": "TASK", "status": "DONE"}, child, child, {"id": "done", "type": "TASK", "status": "DONE"}, {"id": "cancelled", "type": "TASK", "status": "CANCELLED"}, {"id": "bug", "type": "BUG", "status": "VERIFYING"}})
	if metrics.Int("effectiveLeafTasks") != 2 || metrics.Int("completedLeafTasks") != 1 || metrics.Int("blockedItems") != 1 || metrics.Int("overdueItems") != 1 || metrics.Int("openBugs") != 1 {
		t.Fatal("nested or duplicate items distorted progress and risk counts", metrics)
	}
	if empty := workMetrics(Rows{}); empty.Int("completedLeafTasks") != 0 || empty.Int("effectiveLeafTasks") != 0 {
		t.Fatal("empty project appeared complete")
	}
}

func TestReleaseChecksRequireAcceptanceAndRegressionEvidence(t *testing.T) {
	checks := releaseChecks(Rows{
		{"id": "accepted", "type": "TASK", "status": "DONE"},
		{"id": "waiting", "type": "TASK", "status": "IN_ACCEPTANCE"},
		{"id": "verified", "type": "BUG", "status": "READY_TO_DEPLOY", "verificationNote": "已回归通过"},
		{"id": "legacy", "type": "BUG", "status": "CLOSED"},
		{"id": "blocked", "type": "TASK", "status": "DONE", "blocked": true},
	})
	if !checks[0].Bool("passed") || checks[1].Bool("passed") || !checks[2].Bool("passed") || checks[3].Bool("passed") || checks[4].Bool("passed") {
		t.Fatal("release check accepted missing evidence or unresolved work", checks)
	}
}
