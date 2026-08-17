package application

import (
	"context"
	"testing"
	"time"

	"github.com/welfare/settlement-resolver/internal/domain"
)

func TestImportEntries_CanonicalIdentityKeepsCountsAndTenantsIsolated(t *testing.T) {
	clk := newFakeClock()
	repo := &entryRepoFake{}
	audit := &auditRepoFake{}
	app := NewImportsApp(repo, audit, clk)
	instant := time.Date(2026, 8, 17, 9, 30, 0, 0, time.FixedZone("CST", 8*60*60))

	base := ImportEntryInput{
		TenantID: "tenant-a", CycleID: "cycle-1", BatchID: "batch-1", ProjectID: "project-1",
		SourceID: " S-001 ", Source: domain.EntrySourceImport,
		PayeePartyID: " BENEFICIARY-7 ", PayerPartyID: " DONOR-3 ",
		Amount: 125_00, Currency: "cny", OccurredAt: instant,
		Metadata: map[string]string{"file": "settlement-a.csv"},
	}
	variant := base
	variant.SourceID = "s-001"
	variant.PayeePartyID = "beneficiary-7"
	variant.PayerPartyID = "donor-3"
	variant.Currency = " CNY "
	variant.OccurredAt = instant.UTC()
	variant.Metadata = map[string]string{"file": "settlement-b.csv"}

	summary, accepted, err := app.ImportEntries(context.Background(), "operator-1", []ImportEntryInput{base, variant})
	if err != nil {
		t.Fatalf("import equivalent rows: %v", err)
	}
	if summary.Created != 1 || summary.Updated != 0 || summary.Skipped != 1 {
		t.Fatalf("equivalent rows must create once and count one skipped row, got %+v", summary)
	}
	if len(accepted) != 1 {
		t.Fatalf("expected one accepted entry, got %d", len(accepted))
	}
	if accepted[0].SourceID != "S-001" || accepted[0].Currency != "CNY" {
		t.Fatalf("entry fields were not normalized: source=%q currency=%q", accepted[0].SourceID, accepted[0].Currency)
	}
	if accepted[0].Metadata["source_id_original"] != " S-001 " {
		t.Fatalf("original source identifier was not retained: %+v", accepted[0].Metadata)
	}
	if len(audit.entries) != 1 {
		t.Fatalf("expected one audit event, got %d", len(audit.entries))
	}
	if got := audit.entries[0].Detail; got["rows"] != "2" || got["created"] != "1" || got["updated"] != "0" || got["skipped"] != "1" {
		t.Fatalf("audit counts do not match persistence result: %+v", got)
	}

	retry := variant
	retry.SourceID = "  s-001  "
	retry.Metadata = map[string]string{"file": "settlement-retry.csv"}
	retrySummary, _, err := app.ImportEntries(context.Background(), "operator-2", []ImportEntryInput{retry})
	if err != nil {
		t.Fatalf("retry import: %v", err)
	}
	if retrySummary.Created != 0 || retrySummary.Updated != 1 {
		t.Fatalf("format-only retry must update the existing row, got %+v", retrySummary)
	}

	otherTenant := base
	otherTenant.TenantID = "tenant-b"
	otherSummary, _, err := app.ImportEntries(context.Background(), "operator-3", []ImportEntryInput{otherTenant})
	if err != nil {
		t.Fatalf("other tenant import: %v", err)
	}
	if otherSummary.Created != 1 || otherSummary.Updated != 0 {
		t.Fatalf("another tenant must receive an independent entry, got %+v", otherSummary)
	}
}
