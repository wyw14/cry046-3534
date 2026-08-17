package application

import (
	"context"
	"strings"
	"time"

	"github.com/welfare/settlement-resolver/internal/domain"
)

// ImportsApp manages the import of settlement entries and the
// associated field validation, duplicate detection and source tracing.
type ImportsApp struct {
	entries EntryRepo
	audit   AuditRepo
	clock   Clock
}

func NewImportsApp(entries EntryRepo, audit AuditRepo, clock Clock) *ImportsApp {
	if clock == nil {
		clock = systemClock{}
	}
	return &ImportsApp{entries: entries, audit: audit, clock: clock}
}

// ImportEntryInput is one row of an import. The IdempotencyKey is
// the deduplication key; two rows with the same key in the same
// import produce a single entry.
type ImportEntryInput struct {
	TenantID     string
	CycleID      string
	BatchID      string
	ProjectID    string
	SourceID     string
	Source       domain.EntrySource
	PayeePartyID string
	PayerPartyID string
	Amount       int64
	Currency     string
	OccurredAt   time.Time
	Metadata     map[string]string
}

// ImportEntries upserts the given rows. Each row is validated and its
// dedup fingerprint is computed; rows with the same fingerprint are
// merged and the resulting UpsertSummary reports the counts.
func (a *ImportsApp) ImportEntries(ctx context.Context, actorID string, in []ImportEntryInput) (UpsertSummary, []domain.SettlementEntry, error) {
	if len(in) == 0 {
		return UpsertSummary{}, nil, domain.NewErr(domain.CodeInvalidArgument, "no rows to import").WithField("rows")
	}
	tenantID := in[0].TenantID
	if strings.TrimSpace(tenantID) == "" {
		return UpsertSummary{}, nil, domain.NewErr(domain.CodeInvalidArgument, "tenant id required").WithField("tenant_id")
	}
	entries := make([]domain.SettlementEntry, 0, len(in))
	seen := make(map[string]struct{}, len(in))
	skipped := 0
	for i, row := range in {
		if row.TenantID != tenantID {
			return UpsertSummary{}, nil, domain.NewErrf(domain.CodeInvalidArgument, "row %d has mismatched tenant id", i).WithField("tenant_id")
		}
		entry, err := a.toEntry(row)
		if err != nil {
			return UpsertSummary{}, nil, err
		}
		if _, ok := seen[entry.SourceFingerprint]; ok {
			skipped++
			continue
		}
		seen[entry.SourceFingerprint] = struct{}{}
		entries = append(entries, entry)
	}
	summary, err := a.entries.UpsertBatch(ctx, entries)
	if err != nil {
		return UpsertSummary{}, nil, err
	}
	summary.Skipped += skipped
	_, _ = a.audit.Append(ctx, domain.AuditEntry{
		ID:         domain.NewID(),
		TenantID:   tenantID,
		ActorID:    actorID,
		Action:     domain.AuditActionImport,
		EntityType: "settlement_entry",
		Detail: map[string]string{
			"created": itoa(summary.Created),
			"updated": itoa(summary.Updated),
			"skipped": itoa(summary.Skipped),
			"rows":    itoa(len(in)),
		},
		CreatedAt: a.clock.Now(),
	})
	return summary, entries, nil
}

func (a *ImportsApp) toEntry(row ImportEntryInput) (domain.SettlementEntry, error) {
	row = normalizeImportRow(row)
	fp := domain.ScopedEntryDedupFingerprint(row.TenantID, row.CycleID, row.BatchID, row.SourceID, row.PayerPartyID, row.PayeePartyID, row.Currency, row.Amount, row.OccurredAt)
	e := domain.SettlementEntry{
		ID:                domain.NewID(),
		TenantID:          row.TenantID,
		CycleID:           row.CycleID,
		BatchID:           row.BatchID,
		ProjectID:         row.ProjectID,
		SourceID:          row.SourceID,
		Source:            row.Source,
		PayeePartyID:      row.PayeePartyID,
		PayerPartyID:      row.PayerPartyID,
		Amount:            row.Amount,
		Currency:          row.Currency,
		OccurredAt:        row.OccurredAt,
		SourceFingerprint: fp,
		Metadata:          row.Metadata,
		CreatedAt:         a.clock.Now(),
		UpdatedAt:         a.clock.Now(),
	}
	if err := e.Validate(); err != nil {
		return domain.SettlementEntry{}, err
	}
	return e, nil
}

func normalizeImportRow(row ImportEntryInput) ImportEntryInput {
	originalSourceID := row.SourceID
	row.TenantID = strings.TrimSpace(row.TenantID)
	row.CycleID = domain.CanonicalEntryIdentifier(row.CycleID)
	row.BatchID = domain.CanonicalEntryIdentifier(row.BatchID)
	row.ProjectID = domain.CanonicalEntryIdentifier(row.ProjectID)
	row.SourceID = domain.CanonicalEntrySourceID(row.SourceID)
	row.PayeePartyID = domain.CanonicalEntryIdentifier(row.PayeePartyID)
	row.PayerPartyID = domain.CanonicalEntryIdentifier(row.PayerPartyID)
	row.Currency = domain.CanonicalEntryCurrency(row.Currency)
	row.OccurredAt = row.OccurredAt.UTC()
	metadata := make(map[string]string, len(row.Metadata)+1)
	for key, value := range row.Metadata {
		metadata[key] = value
	}
	metadata["source_id_original"] = originalSourceID
	row.Metadata = metadata
	return row
}

// ListEntries queries entries.
func (a *ImportsApp) ListEntries(ctx context.Context, q EntryListQuery) ([]domain.SettlementEntry, PageResult, error) {
	if q.TenantID == "" {
		return nil, PageResult{}, domain.NewErr(domain.CodeInvalidArgument, "tenant id required").WithField("tenant_id")
	}
	if q.PageSize <= 0 {
		q.PageSize = 20
	}
	if q.Page <= 0 {
		q.Page = 1
	}
	return a.entries.List(ctx, q)
}

// itoa is a local int->string helper to avoid importing strconv
// (keeps the file imports minimal).
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
