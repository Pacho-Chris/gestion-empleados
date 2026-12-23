package model

// BackupInfo summarizes a manual backup archive, either just created or
// inspected before restoring.
type BackupInfo struct {
	Path              string
	Size              int64
	FormatVersion     int
	AppVersion        string
	CreatedAt         string
	Employees         int
	Dependents        int
	Documents         int
	Roles             int
	UploadFiles       int
	Migrations        int
	PendingMigrations int
	Warnings          []string
}

// RestoreResult is returned after a restore has been staged. The application
// closes itself so the pending restore can be applied on the next startup
// before opening the database.
type RestoreResult struct {
	SafetyBackupPath string
	Source           string
	Message          string
}

// IntegrityReport summarizes a live database integrity check and a
// comparison between the database and the uploads directory.
type IntegrityReport struct {
	DatabaseOK      bool
	DatabaseMessage string
	Employees       int
	Dependents      int
	Documents       int
	Roles           int
	ReferencedFiles int
	DiskFiles       int
	MissingCount    int
	OrphanCount     int
	MissingFiles    []string
	OrphanFiles     []string
}
