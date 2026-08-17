package application

import (
	"context"
	"testing"

	"github.com/welfare/settlement-resolver/internal/domain"
)

func TestExceptionCollaboration_ResubmitReleasesOwnershipAndReviewStaysSeparated(t *testing.T) {
	clk := newFakeClock()
	ex := makeException()
	ex.Status = domain.ExceptionStatusProcessing
	ex.AssigneeID = "worker-a"
	repo := &exceptionRepoFake{items: []domain.Exception{ex}}
	audit := &auditRepoFake{}
	app := NewExceptionsApp(repo, audit, clk)
	ctx := context.Background()

	resubmitted, err := app.Resubmit(ctx, ResubmitInput{
		TenantID: "t1", ExceptionID: "ex-1", AuthorID: "reviewer-a", Note: "请补充原始凭证",
	})
	if err != nil {
		t.Fatalf("request resubmit: %v", err)
	}
	if resubmitted.Status != domain.ExceptionStatusPending || resubmitted.AssigneeID != "" {
		t.Fatalf("resubmit must return to an unowned pending queue, got status=%s assignee=%q", resubmitted.Status, resubmitted.AssigneeID)
	}

	claimed, err := app.Claim(ctx, ClaimInput{
		TenantID: "t1", ExceptionID: "ex-1", AssigneeID: "worker-b", Note: "接手补件",
	})
	if err != nil {
		t.Fatalf("new worker claim after resubmit: %v", err)
	}
	if claimed.AssigneeID != "worker-b" || claimed.Status != domain.ExceptionStatusProcessing {
		t.Fatalf("claim did not establish the new owner: %+v", claimed)
	}

	withEvidence, err := app.AttachEvidence(ctx, AttachInput{
		TenantID: "t1", ExceptionID: "ex-1", AuthorID: "worker-b",
		Attachment: domain.Attachment{ID: "att-1", OriginalName: "receipt.pdf", ContentType: "application/pdf", Size: 128, SHA256: "sha-receipt"},
	})
	if err != nil {
		t.Fatalf("attach evidence: %v", err)
	}
	if len(withEvidence.Attachments) != 1 || withEvidence.Attachments[0].UploadedBy != "worker-b" {
		t.Fatalf("evidence uploader was not traced: %+v", withEvidence.Attachments)
	}

	if _, err := app.SubmitForReview(ctx, ReviewInput{
		TenantID: "t1", ExceptionID: "ex-1", AuthorID: "collaborator-c", Note: "代提交",
	}); err == nil || !domain.IsPermissionDenied(err) {
		t.Fatalf("non-owner must not submit the exception for review, got %v", err)
	}

	inReview, err := app.SubmitForReview(ctx, ReviewInput{
		TenantID: "t1", ExceptionID: "ex-1", AuthorID: "worker-b", Note: "材料已齐",
	})
	if err != nil {
		t.Fatalf("owner submit for review: %v", err)
	}
	if inReview.Status != domain.ExceptionStatusReview || inReview.AssigneeID != "worker-b" {
		t.Fatalf("review handoff lost the handler identity: %+v", inReview)
	}

	if _, err := app.Resolve(ctx, ResolveInput{
		TenantID: "t1", ExceptionID: "ex-1", ReviewerID: "worker-b", Note: "自审",
	}); err == nil || !domain.IsPermissionDenied(err) {
		t.Fatalf("handler must not approve their own work, got %v", err)
	}
	resolved, err := app.Resolve(ctx, ResolveInput{
		TenantID: "t1", ExceptionID: "ex-1", ReviewerID: "reviewer-b", Note: "复核通过",
	})
	if err != nil {
		t.Fatalf("independent resolve: %v", err)
	}
	if resolved.Status != domain.ExceptionStatusResolved {
		t.Fatalf("expected resolved status, got %s", resolved.Status)
	}
}
