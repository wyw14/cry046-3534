package application

import (
	"context"
	"testing"

	"github.com/welfare/settlement-resolver/internal/domain"
)

type isolatedAnnualRepoFake struct {
	acc         map[string]domain.AnnualAccumulator
	adjustments map[string][]domain.Adjustment
	seen        map[string]struct{}
}

func newIsolatedAnnualRepoFake() *isolatedAnnualRepoFake {
	return &isolatedAnnualRepoFake{
		acc: map[string]domain.AnnualAccumulator{}, adjustments: map[string][]domain.Adjustment{}, seen: map[string]struct{}{},
	}
}

func annualScope(tenantID, projectID string, year int) string {
	return tenantID + "|" + projectID + "|" + itoa(year)
}

func (r *isolatedAnnualRepoFake) Get(_ context.Context, tenantID, projectID string, year int) (domain.AnnualAccumulator, error) {
	acc, ok := r.acc[annualScope(tenantID, projectID, year)]
	if !ok {
		return domain.AnnualAccumulator{}, domain.NewErr(domain.CodeNotFound, "annual accumulator not found")
	}
	return acc, nil
}

func (r *isolatedAnnualRepoFake) ApplyAdjustment(_ context.Context, adj domain.Adjustment) (domain.AnnualAccumulator, error) {
	scope := annualScope(adj.TenantID, adj.ProjectID, adj.Year)
	if adj.IdempotencyKey != "" {
		idempotencyScope := adj.TenantID + "|" + adj.IdempotencyKey
		if _, exists := r.seen[idempotencyScope]; exists {
			return r.acc[scope], nil
		}
		r.seen[idempotencyScope] = struct{}{}
	}
	acc := r.acc[scope]
	acc.TenantID = adj.TenantID
	acc.ProjectID = adj.ProjectID
	acc.Year = adj.Year
	acc = acc.ApplyAdjustment(adj)
	r.acc[scope] = acc
	r.adjustments[scope] = append(r.adjustments[scope], adj)
	return acc, nil
}

func (r *isolatedAnnualRepoFake) ListAdjustments(_ context.Context, tenantID, projectID string, year int) ([]domain.Adjustment, error) {
	return append([]domain.Adjustment(nil), r.adjustments[annualScope(tenantID, projectID, year)]...), nil
}

func TestAnnualAdjustment_IsTenantScopedAndIdempotent(t *testing.T) {
	repo := newIsolatedAnnualRepoFake()
	app := NewSummaryApp(&cycleRepoFake{}, &entryRepoFake{}, &exceptionRepoFake{}, &ruleVersionRepoFake{},
		&summaryRepoFake{}, &recalcRepoFake{}, repo, &auditRepoFake{}, newFakeClock())
	ctx := context.Background()

	first := AdjustAnnualInput{TenantID: "tenant-a", ProjectID: "shared-project", Year: 2026, DeltaCents: 1000, Reason: "补录一季度拨款", ActorID: "operator-a", IdempotencyKey: "adjustment-a-001"}
	accA, err := app.ApplyAdjustment(ctx, first)
	if err != nil {
		t.Fatalf("first tenant-a adjustment: %v", err)
	}
	if accA.TenantID != "tenant-a" || accA.DisbursedCents != 1000 {
		t.Fatalf("unexpected tenant-a accumulator: %+v", accA)
	}
	retried, err := app.ApplyAdjustment(ctx, first)
	if err != nil {
		t.Fatalf("retry tenant-a adjustment: %v", err)
	}
	if retried.DisbursedCents != 1000 {
		t.Fatalf("idempotent retry must not consume quota twice, got %d", retried.DisbursedCents)
	}

	accB, err := app.ApplyAdjustment(ctx, AdjustAnnualInput{TenantID: "tenant-b", ProjectID: "shared-project", Year: 2026, DeltaCents: 3000, Reason: "租户 B 年度调整", ActorID: "operator-b", IdempotencyKey: "adjustment-b-001"})
	if err != nil {
		t.Fatalf("tenant-b adjustment: %v", err)
	}
	if accB.TenantID != "tenant-b" || accB.DisbursedCents != 3000 {
		t.Fatalf("unexpected tenant-b accumulator: %+v", accB)
	}

	storedA, err := app.GetAnnual(ctx, "tenant-a", "shared-project", 2026)
	if err != nil || storedA.DisbursedCents != 1000 {
		t.Fatalf("tenant-a balance changed by another tenant: acc=%+v err=%v", storedA, err)
	}
	adjustmentsA, err := app.ListAdjustments(ctx, "tenant-a", "shared-project", 2026)
	if err != nil || len(adjustmentsA) != 1 || adjustmentsA[0].IdempotencyKey != "adjustment-a-001" {
		t.Fatalf("tenant-a adjustment history is not isolated: items=%+v err=%v", adjustmentsA, err)
	}
}
