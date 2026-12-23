package model

// DashboardOverview is the admin home summary. Its obligation metrics are
// derived from the same rules used by the Pendientes page for the current
// monthly role period.
type DashboardOverview struct {
	Period      string
	GeneratedAt string

	TotalEmployees    int
	ActiveEmployees   int
	DisabledEmployees int
	CompleteFichas    int

	EmployeesUpToDate      int
	EmployeesWithDebt      int
	EmployeesPendingReview int
	PendingReviewItems     int

	RolesApproved int
	RolesPending  int
	RolesRejected int
	RolesMissing  int

	DependentsTotal        int
	DependentsWithDocument int

	DocumentsApproved int
	DocumentsPending  int
	DocumentsRejected int

	Areas              []DashboardArea
	AttentionEmployees []DashboardAttentionEmployee
}

// DashboardAttentionEmployee summarizes one employee with outstanding
// obligations or documents waiting for admin review.
type DashboardAttentionEmployee struct {
	UserID             int64
	Username           string
	FullName           string
	FunctionalArea     string
	Position           string
	PortalAccess       bool
	DebtItems          int
	PendingReviewItems int
	TotalItems         int
}

// DashboardArea groups compliance metrics by functional area. Empty areas are
// grouped under "Sin área".
type DashboardArea struct {
	Area string

	TotalEmployees  int
	ActiveEmployees int
	CompleteFichas  int
	UpToDate        int
	WithDebt        int
	PendingReview   int

	PendingReviewItems int

	RolesApproved int
	RolesPending  int
	RolesRejected int
	RolesMissing  int
}
