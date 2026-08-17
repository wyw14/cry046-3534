package application

import (
	"context"
	"testing"

	"github.com/welfare/settlement-resolver/internal/domain"
)

func TestSummaryRecalculation_UsesEveryBlockingStatusAndTraceableDiff(t *testing.T) {
	clk := newFakeClock()
	now := clk.Now()
	cycle := domain.SettlementCycle{ID: "cycle-1", TenantID: "tenant-1", ProjectID: "project-1", FundingBatchID: "batch-1", Year: 2026, Quarter: 2, StartDate: now, EndDate: now}
	rule := domain.RuleVersion{ID: "rule-v1", TenantID: "tenant-1", ProjectID: "project-1", Code: "RULE-V1", Status: domain.RuleVersionStatusPublished,
		Rules: []domain.RuleDefinition{{ID: "rule-1", Code: "MISSING_RECEIPT", Severity: domain.SeverityHigh, Expression: "receipt == missing"}}}
	entries := []domain.SettlementEntry{
		{ID: "entry-1", TenantID: "tenant-1", CycleID: "cycle-1", BatchID: "batch-1", ProjectID: "project-1", Source: domain.EntrySourceImport, PayeePartyID: "payee", PayerPartyID: "payer", Amount: 1000, Currency: "CNY", OccurredAt: now, SourceFingerprint: "fp-1"},
		{ID: "entry-2", TenantID: "tenant-1", CycleID: "cycle-1", BatchID: "batch-1", ProjectID: "project-1", Source: domain.EntrySourceImport, PayeePartyID: "payee", PayerPartyID: "payer", Amount: 2000, Currency: "CNY", OccurredAt: now, SourceFingerprint: "fp-2"},
		{ID: "entry-3", TenantID: "tenant-1", CycleID: "cycle-1", BatchID: "batch-1", ProjectID: "project-1", Source: domain.EntrySourceImport, PayeePartyID: "payee", PayerPartyID: "payer", Amount: 3000, Currency: "CNY", OccurredAt: now, SourceFingerprint: "fp-3"},
	}
	exceptions := &exceptionRepoFake{items: []domain.Exception{
		{ID: "exception-1", TenantID: "tenant-1", CycleID: "cycle-1", EntryID: "entry-1", RuleVersionID: "rule-v1", RuleCode: "MISSING_RECEIPT", Severity: domain.SeverityHigh, Title: "resolved", Status: domain.ExceptionStatusResolved, Snapshot: domain.ExceptionSnapshot{SnapshotAt: now}},
		{ID: "exception-2", TenantID: "tenant-1", CycleID: "cycle-1", EntryID: "entry-2", RuleVersionID: "rule-v1", RuleCode: "MISSING_RECEIPT", Severity: domain.SeverityCritical, Title: "processing", Status: domain.ExceptionStatusProcessing, Snapshot: domain.ExceptionSnapshot{SnapshotAt: now}},
		{ID: "exception-3", TenantID: "tenant-1", CycleID: "cycle-1", EntryID: "entry-3", RuleVersionID: "rule-v1", RuleCode: "MISSING_RECEIPT", Severity: domain.SeverityMedium, Title: "closed", Status: domain.ExceptionStatusClosed, Snapshot: domain.ExceptionSnapshot{SnapshotAt: now}},
	}}
	summaries := &summaryRepoFake{items: []domain.Summary{{
		ID: "summary-1", TenantID: "tenant-1", CycleID: "cycle-1", RuleVersionID: "rule-v1", ComputedAt: now,
		TotalEntries: 3, TotalAmountCents: 6000, ApprovedAmountCents: 6000, Version: 1,
	}}}
	recalcs := &recalcRepoFake{}
	app := NewSummaryApp(&cycleRepoFake{cycle: cycle}, &entryRepoFake{entries: entries}, exceptions,
		&ruleVersionRepoFake{rv: rule}, summaries, recalcs, newAnnualRepoFake(), &auditRepoFake{}, clk)

	first, err := app.Recalculate(context.Background(), RecalcInput{
		TenantID: "tenant-1", CycleID: "cycle-1", RuleVersionID: "rule-v1", ActorID: "operator-1",
		TriggerReason: "exception moved to processing", TriggerExceptionID: "exception-2", TriggerEntryID: "entry-2",
	})
	if err != nil {
		t.Fatalf("first recalculation: %v", err)
	}
	if first.Summary.ApprovedAmountCents != 4000 || first.Summary.PendingAmountCents != 2000 {
		t.Fatalf("processing exception must block its entry, got approved=%d pending=%d", first.Summary.ApprovedAmountCents, first.Summary.PendingAmountCents)
	}
	if first.Summary.ExceptionCountByStatus[domain.ExceptionStatusProcessing] != 1 || first.Summary.ExceptionCountByStatus[domain.ExceptionStatusResolved] != 1 || first.Summary.ExceptionCountByStatus[domain.ExceptionStatusClosed] != 1 {
		t.Fatalf("status counts are incomplete: %+v", first.Summary.ExceptionCountByStatus)
	}
	if first.Summary.DiffBasis.DeltaApprovedCents != -2000 || first.Summary.DiffBasis.TriggerExceptionID != "exception-2" || first.Summary.DiffBasis.TriggerEntryID != "entry-2" {
		t.Fatalf("diff basis does not explain the change: %+v", first.Summary.DiffBasis)
	}
	firstDigest := recalcs.items[len(recalcs.items)-1].InputDigest

	exceptions.items[1].Status = domain.ExceptionStatusResolved
	exceptions.items[1].ResolvedAt = now
	second, err := app.Recalculate(context.Background(), RecalcInput{
		TenantID: "tenant-1", CycleID: "cycle-1", RuleVersionID: "rule-v1", ActorID: "reviewer-1",
		TriggerReason: "exception resolved", TriggerExceptionID: "exception-2", TriggerEntryID: "entry-2",
	})
	if err != nil {
		t.Fatalf("second recalculation: %v", err)
	}
	if second.Summary.ApprovedAmountCents != 6000 || second.Summary.DiffBasis.DeltaApprovedCents != 2000 {
		t.Fatalf("resolved exception must restore eligibility, got %+v", second.Summary)
	}
	secondDigest := recalcs.items[len(recalcs.items)-1].InputDigest
	if firstDigest == secondDigest {
		t.Fatalf("exception status change must alter the recalculation input digest: %s", firstDigest)
	}
}
