package workflow

import (
	"testing"
)

func TestTransitionGuards(t *testing.T) {
	cases := []struct {
		name    string
		guard   func(Status) error
		allowed []Status
	}{
		{"finalize", ValidateFinalize, []Status{StatusDraft}},
		{"mark sent", ValidateMarkSent, []Status{StatusFinalized}},
		{"send email", ValidateSendEmail, []Status{StatusSent, StatusPaid, StatusOverdue}},
		{"mark paid", ValidateMarkPaid, []Status{StatusSent, StatusOverdue}},
		{"mark overdue", ValidateMarkOverdue, []Status{StatusSent}},
		{"send reminder", ValidateSendReminder, []Status{StatusOverdue}},
		{"cancel draft", ValidateCancelDraft, []Status{StatusDraft}},
	}

	all := []Status{StatusDraft, StatusFinalized, StatusSent, StatusPaid, StatusOverdue, StatusCancelled}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for _, status := range all {
				err := tc.guard(status)
				if status.In(tc.allowed...) {
					if err != nil {
						t.Errorf("expected %s to be allowed from %s, got %v", tc.name, status, err)
					}
				} else if err == nil {
					t.Errorf("expected %s to be rejected from %s", tc.name, status)
				}
			}
		})
	}
}

func TestValidateDirectCancellation(t *testing.T) {
	if err := ValidateDirectCancellation(StatusFinalized, true, true); err == nil {
		t.Error("sent invoices must not be cancellable directly")
	}
	if err := ValidateDirectCancellation(StatusDraft, false, false); err == nil {
		t.Error("invoices without a number must not be cancellable")
	}
	if err := ValidateDirectCancellation(StatusCancelled, false, true); err == nil {
		t.Error("cancelled invoices must not be cancellable again")
	}
	if err := ValidateDirectCancellation(StatusFinalized, false, true); err != nil {
		t.Errorf("never-sent numbered invoice must be cancellable, got %v", err)
	}
}

func TestTransitionTableAndActions(t *testing.T) {
	if !CanTransition(StatusDraft, StatusFinalized) {
		t.Error("draft -> finalized must be allowed")
	}
	if CanTransition(StatusPaid, StatusSent) {
		t.Error("paid -> sent must be rejected")
	}
	if !CanPerformAction(StatusOverdue, ActionReminder) {
		t.Error("reminder must be allowed for overdue invoices")
	}
	if CanPerformAction(StatusSent, ActionReminder) {
		t.Error("reminder must be rejected for sent invoices")
	}
	if !CanPerformAction(StatusPaid, ActionCreditNote) {
		t.Error("credit note must be allowed for paid invoices")
	}
}

func TestCalculateVAT(t *testing.T) {
	lines := []VATLine{
		{Description: "Therapy", NetAmount: 100, Exempt: true},
		{Description: "Material", NetAmount: 50, Rate: 19},
		{Description: "Book", NetAmount: 10, Rate: 7},
	}
	summary := CalculateVAT(lines)

	if summary.SubtotalAmount != 160 {
		t.Errorf("expected subtotal 160, got %v", summary.SubtotalAmount)
	}
	expectedTax := 50*0.19 + 10*0.07
	if summary.TaxAmount != expectedTax {
		t.Errorf("expected tax %v, got %v", expectedTax, summary.TaxAmount)
	}
	if summary.TotalAmount != 160+expectedTax {
		t.Errorf("expected total %v, got %v", 160+expectedTax, summary.TotalAmount)
	}
	if len(summary.VATBreakdown) != 3 {
		t.Fatalf("expected 3 breakdown groups, got %d", len(summary.VATBreakdown))
	}
	for _, item := range summary.VATBreakdown {
		if item.IsExempt && item.ExemptionText != DefaultVATExemptionTextDE {
			t.Errorf("exempt line without text must fall back to default exemption text, got %q", item.ExemptionText)
		}
	}
}

func TestValidateVATLines(t *testing.T) {
	if err := ValidateVATLines([]VATLine{{Description: "x", Exempt: true}}); err == nil {
		t.Error("exempt line without exemption text must fail validation")
	}
	if err := ValidateVATLines([]VATLine{{Description: "x", Rate: 0}}); err == nil {
		t.Error("taxable line with 0% rate must fail validation")
	}
	if err := ValidateVATLines([]VATLine{{Description: "x", Rate: 120}}); err == nil {
		t.Error("rate above 100% must fail validation")
	}
	if err := ValidateVATLines([]VATLine{{Description: "x", Rate: 19}, {Description: "y", Exempt: true, ExemptionText: "exempt"}}); err != nil {
		t.Errorf("valid lines must pass, got %v", err)
	}
}

func TestVATCategories(t *testing.T) {
	if got := VATCategoryForRate(19, false); got != VATCategoryStandard {
		t.Errorf("expected standard category, got %s", got)
	}
	if got := VATCategoryForRate(7, false); got != VATCategoryReduced {
		t.Errorf("expected reduced category, got %s", got)
	}
	if got := VATCategoryForRate(5, false); got != VATCategoryCustom {
		t.Errorf("expected custom category, got %s", got)
	}
	if got := VATCategoryForRate(19, true); got != VATCategoryExemptHealthcare {
		t.Errorf("expected exempt category, got %s", got)
	}
	if _, err := VATCategoryByName("unknown"); err == nil {
		t.Error("unknown category must return error")
	}
	info, err := VATCategoryByName(VATCategoryExemptHealthcare)
	if err != nil || !info.IsExempt || info.ExemptionText != DefaultVATExemptionTextDE {
		t.Errorf("unexpected healthcare category info: %+v, err %v", info, err)
	}
}
