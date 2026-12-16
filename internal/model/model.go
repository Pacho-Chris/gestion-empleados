package model

import (
	"strings"
	"time"
)

const (
	MaxFileSize          = 10 << 20 // 10 MB per file
	MaxRequestSize       = 50 << 20 // 50 MB per upload request
	MaxImageDocumentSize = 6 << 20  // 6 MB per captured image
	MaxPdfDocumentSize   = 15 << 20 // 15 MB per PDF document
	MaxDocumentSize      = MaxImageDocumentSize
	DefaultShareTTLHours = 24
	MaxShareTTLHours     = 168 // 7 days
	SessionTTL           = 2 * time.Hour
	StatusActive         = "active"
	StatusDisabled       = "disabled"

	// Relationship values used by dependents.
	RelationshipChild   = "Hijo/a"
	RelationshipSpouse  = "Cónyuge/Pareja"
	RelationshipParent  = "Padre/Madre"
	RelationshipOther   = "Otro"
	DependentAgeMax     = 130
	DependentNameMaxLen = 160

	// Dependent identity document types and limits.
	DependentDocCedula           = "cedula"
	DependentDocBirthCertificate = "birth_certificate"
	MaxDependentDocumentSize     = 15 << 20

	// Monthly roles.
	MaxRoleDocumentSize = 15 << 20
)

// SingleMaritalStatusValues lists the normalized values treated as single.
// The store SQL uses the same values when computing required-document counts.
var SingleMaritalStatusValues = []string{"SOLTERO", "SOLTERA", "SOLTERO/A", "SOLTERA/O"}

// IsSingleMaritalStatus reports whether a stored marital status means single.
// It tolerates case, surrounding spaces and extra spaces around the slash.
func IsSingleMaritalStatus(value string) bool {
	normalized := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(value), " ", ""))
	for _, candidate := range SingleMaritalStatusValues {
		if normalized == candidate {
			return true
		}
	}
	return false
}

// User is the admin-facing representation of an employee. It never contains
// password material: plaintext passwords are only returned by an explicit
// admin action.
type User struct {
	ID       int64
	Username string
	// FullName keeps the full name as a single value; the source table does not
	// reliably separate first names from last names.
	FullName         string
	CedulaNumber     string
	PassportNumber   string
	Email            string // correo empresarial (principal)
	Phone            string // celular personal
	BirthDate        string
	Address          string
	Gender           string
	Nationality      string
	EducationLevel   string
	Profession       string
	MaritalStatus    string
	MarriageDate     string
	HomePhone        string
	PersonalEmail    string
	EmergencyName    string
	EmergencyPhone   string
	ConadisCard      string
	EmploymentStatus string
	FunctionalArea   string
	Position         string
	ManagerName      string
	ManagerPhone     string
	HireDate         string
	WorkPhone        string
	City             string
	OfficeAddress    string
	Notes            string
	Status           string
	CreatedAt        string
	UpdatedAt        string
	DependentCount   int
	DocsUploaded     int
	DocsApproved     int
	DocsPending      int
}

// DependentDocument is one submitted identity document for a dependent.
// For cedula documents, the primary fields are the front side and the Back*
// fields hold the reverse side.
type DependentDocument struct {
	ID               int64
	DependentID      int64
	UserID           int64
	Type             string
	OriginalName     string
	Mime             string
	Size             int64
	BackOriginalName string
	BackMime         string
	BackSize         int64
	HasBack          bool
	Source           string
	ReviewStatus     string
	ReviewNote       string
	ReviewedAt       string
	UploadedAt       string
	SupersededAt     string
}

// Dependent is a family member registered under an employee (the "Cargas"
// section of the ficha).
type Dependent struct {
	ID               int64
	UserID           int64
	FullName         string
	Relationship     string
	BirthDate        string
	DeclaredAge      int
	Notes            string
	CreatedAt        string
	UpdatedAt        string
	Document         *DependentDocument
	PendingDocument  *DependentDocument
	RejectedDocument *DependentDocument
}

type DependentInput struct {
	FullName               string
	Relationship           string
	BirthDate              string
	DeclaredAge            int
	Notes                  string
	DocumentType           string
	DocumentName           string
	DocumentMime           string
	DocumentDataBase64     string
	DocumentBackName       string
	DocumentBackMime       string
	DocumentBackDataBase64 string
}

func IsValidDependentDocumentType(value string) bool {
	return value == DependentDocCedula || value == DependentDocBirthCertificate
}

func DependentDocumentLabel(value string) string {
	switch value {
	case DependentDocCedula:
		return "Cédula"
	case DependentDocBirthCertificate:
		return "Acta de nacimiento"
	default:
		return "Documento"
	}
}

// DependentDocumentBaseName returns the canonical base file name for a
// dependent document side.
func DependentDocumentBaseName(docType, side string) string {
	switch docType {
	case DependentDocCedula:
		if side == "back" {
			return "cedula_reverso"
		}
		return "cedula_anverso"
	case DependentDocBirthCertificate:
		return "acta_nacimiento"
	default:
		return "documento"
	}
}

// DependentDocumentFileName returns the canonical stored name for a dependent
// document, including its extension.
func DependentDocumentFileName(docType, side, ext string) string {
	return DependentDocumentBaseName(docType, side) + ext
}

// RoleDocumentFileName returns the canonical stored name for a monthly role.
func RoleDocumentFileName(period, ext string) string {
	return "rol_" + period + ext
}

var DependentDocumentExtensions = map[string]string{
	"application/pdf": ".pdf",
	"image/jpeg":      ".jpg",
	"image/png":       ".png",
	"image/webp":      ".webp",
}

func DependentDocumentExtension(mime string) (string, bool) {
	ext, ok := DependentDocumentExtensions[mime]
	return ext, ok
}

// EmployeeRole is one monthly payroll role uploaded by the employee.
type EmployeeRole struct {
	ID           int64
	UserID       int64
	Period       string
	OriginalName string
	Mime         string
	Size         int64
	ReviewStatus string
	ReviewNote   string
	UploadedAt   string
	ReviewedAt   string
}

func RoleDocumentExtension(mime string) (string, bool) {
	ext, ok := DependentDocumentExtensions[mime]
	return ext, ok
}

// PortalCredentials is the admin-only view of an employee's portal access.
// Password is the stored plaintext copy, so the admin can always copy it.
type PortalCredentials struct {
	Username string
	Password string
}

// ImportResult summarizes a successful one-time import.
type ImportResult struct {
	Employees  int
	Dependents int
	ImportedAt string
}

// ImportIssue is a validated problem from an import file, surfaced in the
// preview. Employee labels the affected employee.
type ImportIssue struct {
	Row      int
	Employee string
	Message  string
}

// ImportRowPreview is one employee row as it would be imported.
type ImportRowPreview struct {
	Row            int
	CedulaNumber   string
	PassportNumber string
	FullName       string
	Dependents     int
	Username       string
}

// ImportPreview is the non-destructive result shown before confirming the
// one-time import.
type ImportPreview struct {
	AlreadyImported bool
	ImportedAt      string
	Employees       int
	Dependents      int
	Rows            []ImportRowPreview
	Errors          []ImportIssue
	Warnings        []ImportIssue
}

// ImportStatus tells the UI whether the one-time load already happened.
type ImportStatus struct {
	Imported   bool
	ImportedAt string
}

// File is metadata for a stored document version.
type File struct {
	ID                int64
	UserID            int64
	Username          string
	Category          string
	OriginalName      string
	Mime              string
	Size              int64
	SHA256            string
	Source            string
	ReviewStatus      string
	ReviewNote        string
	ReviewedAt        string
	UploadedAt        string
	SupersededAt      string
	UpdateRequestedAt string
	UpdateRequestNote string
}

const (
	TunnelModeQuick = "quick"
	TunnelModeNamed = "named"
)

// ShareState describes whether the public tunnel is currently sharing and,
// if so, its public URL and expiry.
type ShareState struct {
	Active     bool
	Connecting bool
	Mode       string
	Link       string
	CreatedAt  string
	ExpiresAt  string
	Error      string
}

// TunnelConfig is the persisted tunnel selection. NamedToken is accepted as
// input but is never sent back to the frontend.
type TunnelConfig struct {
	Mode       string
	NamedToken string
	PublicURL  string
}

// TunnelConfigInput is what the admin form submits. An empty NamedToken keeps
// the token already stored.
type TunnelConfigInput struct {
	Mode       string
	NamedToken string
	PublicURL  string
}

// TunnelBinaryStatus describes the cloudflared binary the app will use.
type TunnelBinaryStatus struct {
	Installed bool
	Path      string
	Version   string
	Message   string
}

// TunnelSettings is the combined configuration shown in the admin UI.
type TunnelSettings struct {
	Mode      string
	PublicURL string
	HasToken  bool
	Binary    TunnelBinaryStatus
}

// CreatedUser is returned when the admin creates an account. Password is
// shown exactly once.
type CreatedUser struct {
	User     User
	Password string
}

// ResetPasswordResult is returned after generating a new password.
type ResetPasswordResult struct {
	Password string
}

// TunnelStatus describes the cloudflared child process.
type TunnelStatus struct {
	State      string // not_installed | stopped | starting | running | error
	URL        string
	Message    string
	BinaryPath string
}
