package workflow

import "errors"

// Canonical status transition guards for the invoice workflow.
//
// Each guard validates that an invoice in the given status may undergo the
// respective action. The error messages are part of the public API contract
// of consuming products and must not be changed lightly.

// ValidateFinalize checks that an invoice may be finalized (draft -> finalized).
func ValidateFinalize(status Status) error {
	if !CanPerformAction(status, ActionFinalize) {
		return errors.New("can only finalize invoices in draft status")
	}
	return nil
}

// ValidateMarkSent checks that an invoice may be marked as sent (finalized -> sent).
func ValidateMarkSent(status Status) error {
	if !CanPerformAction(status, ActionSend) {
		return errors.New("can only mark finalized invoices as sent")
	}
	return nil
}

// ValidateSendEmail checks that an invoice email may be (re-)sent.
func ValidateSendEmail(status Status) error {
	if !CanPerformAction(status, ActionSendEmail) {
		return errors.New("can only send email for invoices in sent, paid, or overdue status")
	}
	return nil
}

// ValidateMarkPaid checks that an invoice may be marked as paid (sent/overdue -> paid).
func ValidateMarkPaid(status Status) error {
	if !CanPerformAction(status, ActionMarkPaid) {
		return errors.New("can only mark invoices as paid if they are in sent or overdue status")
	}
	return nil
}

// ValidateMarkOverdue checks that an invoice may be marked as overdue (sent -> overdue).
func ValidateMarkOverdue(status Status) error {
	if !CanPerformAction(status, ActionMarkOverdue) {
		return errors.New("can only mark invoices as overdue if they are in sent status")
	}
	return nil
}

// ValidateSendReminder checks that a payment reminder may be sent.
func ValidateSendReminder(status Status) error {
	if !CanPerformAction(status, ActionReminder) {
		return errors.New("can only send reminders for invoices in overdue status")
	}
	return nil
}

// ValidateCancelDraft checks that a draft invoice may be cancelled/discarded.
func ValidateCancelDraft(status Status) error {
	if status != StatusDraft {
		return errors.New("can only cancel invoices in draft status")
	}
	return nil
}
