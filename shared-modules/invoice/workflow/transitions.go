package workflow

import "fmt"

// Action is a status-dependent operation in the invoice workflow.
type Action string

const (
	ActionEdit        Action = "edit"
	ActionFinalize    Action = "finalize"
	ActionSend        Action = "send"
	ActionSendEmail   Action = "send_email"
	ActionMarkPaid    Action = "mark_paid"
	ActionMarkOverdue Action = "mark_overdue"
	ActionReminder    Action = "reminder"
	ActionCreditNote  Action = "credit_note"
	ActionPDF         Action = "pdf"
	ActionCancel      Action = "cancel"
)

var allowedTransitions = map[Status][]Status{
	StatusDraft:     {StatusFinalized, StatusCancelled},
	StatusFinalized: {StatusSent, StatusCancelled},
	StatusSent:      {StatusPaid, StatusOverdue, StatusCancelled},
	StatusOverdue:   {StatusPaid, StatusCancelled},
	StatusPaid:      {},
	StatusCancelled: {},
}

var allowedActions = map[Status][]Action{
	StatusDraft:     {ActionEdit, ActionFinalize, ActionCancel},
	StatusFinalized: {ActionSend, ActionPDF, ActionCancel},
	StatusSent:      {ActionSendEmail, ActionMarkPaid, ActionMarkOverdue, ActionCreditNote, ActionPDF, ActionCancel},
	StatusOverdue:   {ActionSendEmail, ActionMarkPaid, ActionReminder, ActionCreditNote, ActionPDF, ActionCancel},
	StatusPaid:      {ActionSendEmail, ActionCreditNote, ActionPDF},
	StatusCancelled: {},
}

// CanTransition reports whether an invoice may change from one status to another.
func CanTransition(from, to Status) bool {
	if from == to {
		return true
	}
	for _, candidate := range allowedTransitions[from] {
		if candidate == to {
			return true
		}
	}
	return false
}

// CanPerformAction reports whether an action is allowed from the current status.
func CanPerformAction(status Status, action Action) bool {
	for _, candidate := range allowedActions[status] {
		if candidate == action {
			return true
		}
	}
	return false
}

// ValidateTransition returns a unified error for an invalid status transition.
func ValidateTransition(from, to Status) error {
	if !CanTransition(from, to) {
		return fmt.Errorf("invalid invoice status transition: %s -> %s", from, to)
	}
	return nil
}

// ValidateAction returns a unified error for an action prohibited by status.
func ValidateAction(status Status, action Action) error {
	if !CanPerformAction(status, action) {
		return fmt.Errorf("invoice action %s is not allowed from status %s", action, status)
	}
	return nil
}
