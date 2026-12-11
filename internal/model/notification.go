package model

const (
	AudienceAdmin = "admin"
	AudienceUser  = "user"

	NotificationDocumentUploaded     = "document_uploaded"
	NotificationDocumentApproved     = "document_approved"
	NotificationDocumentRejected     = "document_rejected"
	NotificationDocumentUpdateNeeded = "document_update_needed"
	NotificationProfileUpdated       = "profile_updated"
)

// Notification is a persisted inbox item for the admin or an employee.
type Notification struct {
	ID         int64
	Audience   string
	UserID     int64
	Kind       string
	Title      string
	Body       string
	Link       string
	EntityType string
	EntityID   int64
	Read       bool
	CreatedAt  string
}

// NewNotification is the internal payload used to create or deduplicate an
// unread notification.
type NewNotification struct {
	Audience   string
	UserID     int64
	Kind       string
	Title      string
	Body       string
	Link       string
	EntityType string
	EntityID   int64
	DedupeKey  string
}
