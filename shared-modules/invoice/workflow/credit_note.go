package workflow

import (
	"errors"
	"fmt"
	"strings"
)

type CreditNoteType string

const (
	CreditNoteTypeInvoiceCorrection CreditNoteType = "invoice_correction"
	CreditNoteTypePriceAllowance    CreditNoteType = "price_allowance"
	CreditNoteTypeCancellation      CreditNoteType = "cancellation"
	CreditNoteTypePartialCredit     CreditNoteType = "partial_credit"
	CreditNoteTypeGoodwill          CreditNoteType = "goodwill"
)

func ValidateCreditNoteType(value string) error {
	switch CreditNoteType(value) {
	case CreditNoteTypeInvoiceCorrection,
		CreditNoteTypePriceAllowance,
		CreditNoteTypeCancellation,
		CreditNoteTypePartialCredit,
		CreditNoteTypeGoodwill:
		return nil
	default:
		return errors.New("invalid credit note type")
	}
}

func ValidateCreditNoteAmount(amount, available float64, creditType CreditNoteType) error {
	const cent = 100.0
	amount = float64(int64((amount*cent)+0.5)) / cent
	available = float64(int64((available*cent)+0.5)) / cent
	if amount <= 0 {
		return errors.New("credit note amount must be positive")
	}
	const epsilon = 0.005
	if amount > available+epsilon {
		return fmt.Errorf("credit note amount %.2f exceeds the available invoice amount %.2f", amount, available)
	}
	if creditType == CreditNoteTypeCancellation && (amount < available-epsilon || amount > available+epsilon) {
		return errors.New("a cancellation credit note must match the available invoice amount")
	}
	return nil
}

func ValidateCreditNoteReason(reason string) error {
	if strings.TrimSpace(reason) == "" {
		return errors.New("credit note reason is required")
	}
	return nil
}

// ValidateCreditNoteStatus checks whether an original invoice may receive a credit note.
func ValidateCreditNoteStatus(status Status) error {
	if status.In(StatusSent, StatusPaid, StatusOverdue) {
		return nil
	}
	return errors.New("can only create credit notes for invoices in sent, paid, or overdue status")
}
