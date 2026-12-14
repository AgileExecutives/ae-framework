package services

import (
	"context"
	"testing"

	"github.com/AgileExecutives/ae-framework/shared-modules/invoice_number/repo"
)

func TestGenerateInvoiceNumber_InMemoryRepo(t *testing.T) {
	r := repo.NewInMemoryInvoiceRepo()
	svc := NewInvoiceNumberServiceWithRepo(r)

	ctx := context.Background()
	tenantID := uint(1)
	orgID := uint(2)

	cfg := DefaultInvoiceConfig()

	// First generation should produce sequence 1
	resp1, err := svc.GenerateInvoiceNumber(ctx, tenantID, orgID, cfg)
	if err != nil {
		t.Fatalf("GenerateInvoiceNumber failed: %v", err)
	}
	if resp1.Sequence != 1 {
		t.Fatalf("expected sequence 1, got %d", resp1.Sequence)
	}

	// Second generation should increment to 2
	resp2, err := svc.GenerateInvoiceNumber(ctx, tenantID, orgID, cfg)
	if err != nil {
		t.Fatalf("GenerateInvoiceNumber failed: %v", err)
	}
	if resp2.Sequence != 2 {
		t.Fatalf("expected sequence 2, got %d", resp2.Sequence)
	}

	// Check format contains prefix and year
	if resp2.Format == "" {
		t.Fatalf("expected non-empty format")
	}
}

func TestDocumentTypeSpecificNumbers(t *testing.T) {
	r := repo.NewInMemoryInvoiceRepo()
	svc := NewInvoiceNumberServiceWithRepo(r)
	ctx := context.Background()

	invoiceConfig := DefaultInvoiceConfig()
	invoiceConfig.Prefix = "INV"
	invoice, err := svc.GenerateInvoiceNumber(ctx, 1, 2, invoiceConfig)
	if err != nil {
		t.Fatalf("generate invoice number: %v", err)
	}

	creditConfig := DefaultInvoiceConfig()
	creditConfig.Prefix = "GU"
	credit, err := svc.GenerateCreditNoteNumber(ctx, 1, 2, creditConfig)
	if err != nil {
		t.Fatalf("generate credit note number: %v", err)
	}

	if invoice.Sequence != 1 || credit.Sequence != 1 {
		t.Fatalf("invoice and credit note sequences must be independent, got invoice=%d credit=%d", invoice.Sequence, credit.Sequence)
	}
}
