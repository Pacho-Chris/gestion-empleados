package store

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	_ "modernc.org/sqlite"

	"github.com/Pacho-Chris/gestion-empleados/internal/model"
)

var (
	ErrNotFound        = errors.New("not found")
	ErrAlreadyImported = errors.New("la carga inicial ya se realizó")
	ErrRoleLocked      = errors.New("el rol de ese mes ya está aprobado y bloqueado; no se puede modificar")
)

// schemaVersion identifies the current schema. Versions 3-5 are migrated in
// place; older schemas are recreated as before.
const schemaVersion = 6

type Store struct {
	db *sql.DB
}

type NewUser struct {
	Username         string
	FullName         string
	CedulaNumber     string
	PassportNumber   string
	Email            string
	Phone            string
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
	PasswordHash     string
	PasswordPlain    string
}

type NewDependent struct {
	FullName     string
	Relationship string
	BirthDate    string
	DeclaredAge  int
	Notes        string
}

// ImportEmployee is a user plus their family members, inserted in one
// transaction by ImportEmployees.
type ImportEmployee struct {
	User       NewUser
	Status     string
	Dependents []NewDependent
}

// PortalProfileUpdate holds only the fields an employee may edit. Nil pointers
// mean "not submitted"; only non-nil fields are written.
type PortalProfileUpdate struct {
	PersonalEmail  *string
	Phone          *string
	HomePhone      *string
	Address        *string
	City           *string
	MaritalStatus  *string
	Profession     *string
	EducationLevel *string
	EmergencyName  *string
	EmergencyPhone *string
}

type Credentials struct {
	ID           int64
	Username     string
	PasswordHash string
	Status       string
}

type SessionInfo struct {
	SessionID int64
	UserID    int64
	CSRF      string
	Username  string
	FullName  string
}

type FileRecord struct {
	model.File
	StoredName string
}

type DependentDocumentRecord struct {
	model.DependentDocument
	StoredName     string
	BackStoredName string
}

type RoleRecord struct {
	model.EmployeeRole
	StoredName string
}

type DependentFileInput struct {
	StoredName   string
	OriginalName string
	Mime         string
	SHA256       string
	Size         int64
}

type DependentDocumentInput struct {
	Type   string
	Front  DependentFileInput
	Back   DependentFileInput
	Source string
	Status string
}

func Open(path string) (*Store, error) {
	dsn := fmt.Sprintf("file:%s?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)", path)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error { return s.db.Close() }

// migrate creates the current schema. Versions 3 and 4 upgrade in place;

type scanner interface {
	Scan(dest ...any) error
}

type txQueryer interface {
	Query(query string, args ...any) (*sql.Rows, error)
}

func collectStoredFiles(tx *sql.Tx, query string, args ...any) ([]string, error) {
	rows, err := tx.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var front, back string
		if err := rows.Scan(&front, &back); err != nil {
			return nil, err
		}
		if front != "" {
			out = append(out, front)
		}
		if back != "" {
			out = append(out, back)
		}
	}
	return out, rows.Err()
}

func formatTime(unix int64) string {
	if unix <= 0 {
		return ""
	}
	return time.Unix(unix, 0).UTC().Format(time.RFC3339)
}
