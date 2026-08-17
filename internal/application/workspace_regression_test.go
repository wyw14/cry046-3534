package application

import (
	"context"
	"testing"
	"time"

	"github.com/welfare/settlement-resolver/internal/domain"
)

type reminderCapture struct{ ids []string }

func (r *reminderCapture) Send(_ context.Context, recipient, _, _, _ string) error {
	r.ids = append(r.ids, recipient)
	return nil
}

// Escalated work no longer belongs to the assignee's active queue. The
// periodic reminder must not keep notifying the old assignee after escalation.
func TestRemindOverdueSkipsEscalatedExceptions(t *testing.T) {
	clk := fixedClock{t: time.Date(2026, 8, 18, 10, 0, 0, 0, time.UTC)}
	repo := &fakeExceptionRepo{}
	for _, ex := range []domain.Exception{
		{ID: "active", TenantID: "tenant-1", AssigneeID: "alice", Status: domain.ExceptionStatusProcessing, DeadlineAt: clk.t.Add(-time.Hour)},
		{ID: "escalated", TenantID: "tenant-1", AssigneeID: "alice", Status: domain.ExceptionStatusEscalated, DeadlineAt: clk.t.Add(-time.Hour)},
	} {
		ex.RuleCode, ex.RuleVersionID, ex.CycleID, ex.EntryID, ex.Title = "R", "v1", "c1", ex.ID, ex.ID
		ex.Severity = domain.SeverityHigh
		ex.Snapshot.SnapshotAt = clk.t.Add(-2 * time.Hour)
		if _, err := repo.Create(context.Background(), ex); err != nil {
			t.Fatal(err)
		}
	}
	capture := &reminderCapture{}
	app := NewWorkspaceApp(repo, capture, clk)
	if _, err := app.RemindOverdue(context.Background(), "tenant-1", []string{"alice"}); err != nil {
		t.Fatal(err)
	}
	if len(capture.ids) != 1 || capture.ids[0] != "alice" {
		t.Fatalf("expected one reminder for active exception only, got %#v", capture.ids)
	}
}
