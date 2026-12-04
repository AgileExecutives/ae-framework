// Package workflow contains the entity-agnostic invoice workflow core shared
// by all products: the status vocabulary, the canonical status transition
// guards, GoBD cancellation rules, and VAT calculation/validation.
//
// The package deliberately has no persistence or framework dependencies so it
// can be used by any consumer (unburdy, timelogly, the generic invoice module)
// against its own invoice entity.
package workflow

// Status represents the lifecycle status of an invoice.
type Status string

const (
	StatusDraft     Status = "draft"
	StatusFinalized Status = "finalized"
	StatusSent      Status = "sent"
	StatusPaid      Status = "paid"
	StatusOverdue   Status = "overdue"
	StatusCancelled Status = "cancelled"
)

// In reports whether the status is one of the given statuses.
func (s Status) In(statuses ...Status) bool {
	for _, candidate := range statuses {
		if s == candidate {
			return true
		}
	}
	return false
}
