package workflow

import "errors"

// ValidateDirectCancellation enforces the GoBD rules for cancelling a numbered
// invoice in place (without issuing a credit note):
//
//   - An invoice that has already been sent must not be cancelled directly; a
//     credit note (Stornorechnung/Gutschrift) is required instead.
//   - An invoice without a number is still a pure draft and should be deleted,
//     not cancelled, so the number sequence stays gapless.
//   - An already cancelled invoice cannot be cancelled again.
func ValidateDirectCancellation(status Status, hasBeenSent, hasInvoiceNumber bool) error {
	if hasBeenSent {
		return errors.New("cannot cancel invoice that has been sent - create a credit note (Stornorechnung/Gutschrift) instead")
	}
	if !hasInvoiceNumber {
		return errors.New("invoice has no number - use DeleteInvoice for draft invoices without numbers")
	}
	if status == StatusCancelled {
		return errors.New("invoice is already cancelled")
	}
	return nil
}
