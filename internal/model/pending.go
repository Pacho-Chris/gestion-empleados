package model

// Obligation kinds shown in the "quién debe qué" overview.
const (
	PendingKindDocument  = "document"
	PendingKindDependent = "dependent"
	PendingKindRole      = "role"

	PendingStatusMissing  = "missing"
	PendingStatusPending  = "pending"
	PendingStatusRejected = "rejected"
)

// PendingItem is one document, dependent document or monthly role that is
// missing, rejected or waiting for admin review for an employee.
type PendingItem struct {
	Kind      string
	Key       string // document category, dependent ID or role period
	Label     string
	Status    string // missing | pending | rejected
	Note      string // rejection reason when available
	UpdatedAt string
}

// PendingEmployee summarizes the outstanding obligations of one employee.
// Items with status pending are for the admin to review; missing and rejected
// items are for the employee to supply.
type PendingEmployee struct {
	UserID         int64
	Username       string
	FullName       string
	CedulaNumber   string
	Position       string
	FunctionalArea string
	Status         string
	PortalAccess   bool
	Items          []PendingItem
}

// PendingOverview is the admin view of who owes what for the current month.
type PendingOverview struct {
	Period    string
	Employees []PendingEmployee
}
