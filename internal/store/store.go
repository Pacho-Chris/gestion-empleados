package store

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"wailsangular/internal/model"
)

var (
	ErrNotFound        = errors.New("not found")
	ErrAlreadyImported = errors.New("la carga inicial ya se realizó")
	ErrRoleLocked      = errors.New("el rol de este mes ya está aprobado y no se puede modificar")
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
// older development schemas are recreated.
func (s *Store) migrate() error {
	var version int
	_ = s.db.QueryRow(`PRAGMA user_version`).Scan(&version)
	if version != 0 && version != 3 && version != 4 && version != 5 && version != schemaVersion {
		log.Printf("store: esquema antiguo (v%d), recreando base de datos", version)
		if _, err := s.db.Exec(`
			DROP TABLE IF EXISTS employee_roles;
			DROP TABLE IF EXISTS dependent_documents;
			DROP TABLE IF EXISTS notifications;
			DROP TABLE IF EXISTS dependents;
			DROP TABLE IF EXISTS files;
			DROP TABLE IF EXISTS sessions;
			DROP TABLE IF EXISTS audit_events;
			DROP TABLE IF EXISTS app_meta;
			DROP TABLE IF EXISTS users;
		`); err != nil {
			return err
		}
	}

	if _, err := s.db.Exec(`
CREATE TABLE IF NOT EXISTS users (
	id                INTEGER PRIMARY KEY AUTOINCREMENT,
	username          TEXT NOT NULL UNIQUE COLLATE NOCASE,
	full_name         TEXT NOT NULL DEFAULT '',
	cedula_number     TEXT NOT NULL DEFAULT '',
	passport_number   TEXT NOT NULL DEFAULT '',
	email             TEXT NOT NULL DEFAULT '',
	phone             TEXT NOT NULL DEFAULT '',
	birth_date        TEXT NOT NULL DEFAULT '',
	address           TEXT NOT NULL DEFAULT '',
	gender            TEXT NOT NULL DEFAULT '',
	nationality       TEXT NOT NULL DEFAULT '',
	education_level   TEXT NOT NULL DEFAULT '',
	profession        TEXT NOT NULL DEFAULT '',
	marital_status    TEXT NOT NULL DEFAULT '',
	marriage_date     TEXT NOT NULL DEFAULT '',
	home_phone        TEXT NOT NULL DEFAULT '',
	personal_email    TEXT NOT NULL DEFAULT '',
	emergency_name    TEXT NOT NULL DEFAULT '',
	emergency_phone   TEXT NOT NULL DEFAULT '',
	conadis_card      TEXT NOT NULL DEFAULT '',
	employment_status TEXT NOT NULL DEFAULT '',
	functional_area   TEXT NOT NULL DEFAULT '',
	position          TEXT NOT NULL DEFAULT '',
	manager_name      TEXT NOT NULL DEFAULT '',
	manager_phone     TEXT NOT NULL DEFAULT '',
	hire_date         TEXT NOT NULL DEFAULT '',
	work_phone        TEXT NOT NULL DEFAULT '',
	city              TEXT NOT NULL DEFAULT '',
	office_address    TEXT NOT NULL DEFAULT '',
	notes             TEXT NOT NULL DEFAULT '',
	password_hash     TEXT NOT NULL,
	password_plain    TEXT NOT NULL DEFAULT '',
	status            TEXT NOT NULL DEFAULT 'active',
	created_at        INTEGER NOT NULL,
	updated_at        INTEGER NOT NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_users_cedula ON users(cedula_number) WHERE cedula_number <> '';
CREATE UNIQUE INDEX IF NOT EXISTS idx_users_passport ON users(passport_number) WHERE passport_number <> '';
CREATE INDEX IF NOT EXISTS idx_users_name ON users(full_name COLLATE NOCASE);

CREATE TABLE IF NOT EXISTS dependents (
	id            INTEGER PRIMARY KEY AUTOINCREMENT,
	user_id       INTEGER NOT NULL,
	full_name     TEXT NOT NULL DEFAULT '',
	relationship  TEXT NOT NULL DEFAULT '',
	birth_date    TEXT NOT NULL DEFAULT '',
	declared_age  INTEGER NOT NULL DEFAULT 0,
	notes         TEXT NOT NULL DEFAULT '',
	created_at    INTEGER NOT NULL,
	updated_at    INTEGER NOT NULL,
	FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS idx_dependents_user ON dependents(user_id);

CREATE TABLE IF NOT EXISTS dependent_documents (
	id            INTEGER PRIMARY KEY AUTOINCREMENT,
	dependent_id  INTEGER NOT NULL,
	user_id       INTEGER NOT NULL,
	doc_type      TEXT NOT NULL DEFAULT '',
	stored_name   TEXT NOT NULL,
	original_name TEXT NOT NULL,
	mime          TEXT NOT NULL DEFAULT 'application/octet-stream',
	size          INTEGER NOT NULL,
	sha256        TEXT NOT NULL,
	back_stored_name   TEXT NOT NULL DEFAULT '',
	back_original_name TEXT NOT NULL DEFAULT '',
	back_mime          TEXT NOT NULL DEFAULT '',
	back_size          INTEGER NOT NULL DEFAULT 0,
	back_sha256        TEXT NOT NULL DEFAULT '',
	source        TEXT NOT NULL DEFAULT 'portal',
	review_status TEXT NOT NULL DEFAULT 'pending',
	review_note   TEXT NOT NULL DEFAULT '',
	reviewed_at   INTEGER NOT NULL DEFAULT 0,
	uploaded_at   INTEGER NOT NULL,
	superseded_at INTEGER NOT NULL DEFAULT 0,
	FOREIGN KEY (dependent_id) REFERENCES dependents(id) ON DELETE CASCADE,
	FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS idx_dependent_documents_dependent ON dependent_documents(dependent_id);
CREATE INDEX IF NOT EXISTS idx_dependent_documents_user ON dependent_documents(user_id);
CREATE UNIQUE INDEX IF NOT EXISTS uq_dependent_documents_current ON dependent_documents(dependent_id)
	WHERE review_status = 'approved' AND superseded_at = 0;
CREATE UNIQUE INDEX IF NOT EXISTS uq_dependent_documents_pending ON dependent_documents(dependent_id)
	WHERE review_status = 'pending';

CREATE TABLE IF NOT EXISTS employee_roles (
	id            INTEGER PRIMARY KEY AUTOINCREMENT,
	user_id       INTEGER NOT NULL,
	period        TEXT NOT NULL,
	stored_name   TEXT NOT NULL,
	original_name TEXT NOT NULL,
	mime          TEXT NOT NULL DEFAULT 'application/octet-stream',
	size          INTEGER NOT NULL,
	sha256        TEXT NOT NULL,
	review_status TEXT NOT NULL DEFAULT 'pending',
	review_note   TEXT NOT NULL DEFAULT '',
	reviewed_at   INTEGER NOT NULL DEFAULT 0,
	uploaded_at   INTEGER NOT NULL,
	FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS idx_employee_roles_user ON employee_roles(user_id, period);
CREATE UNIQUE INDEX IF NOT EXISTS uq_employee_roles_period ON employee_roles(user_id, period);

CREATE TABLE IF NOT EXISTS files (
	id            INTEGER PRIMARY KEY AUTOINCREMENT,
	user_id       INTEGER NOT NULL,
	category      TEXT NOT NULL DEFAULT '',
	stored_name   TEXT NOT NULL,
	original_name TEXT NOT NULL,
	mime          TEXT NOT NULL DEFAULT 'application/octet-stream',
	size          INTEGER NOT NULL,
	sha256        TEXT NOT NULL,
	source        TEXT NOT NULL DEFAULT 'portal',
	review_status TEXT NOT NULL DEFAULT 'pending',
	review_note   TEXT NOT NULL DEFAULT '',
	reviewed_at   INTEGER NOT NULL DEFAULT 0,
	uploaded_at   INTEGER NOT NULL,
	superseded_at INTEGER NOT NULL DEFAULT 0,
	update_requested_at INTEGER NOT NULL DEFAULT 0,
	update_request_note  TEXT NOT NULL DEFAULT '',
	FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS idx_files_user ON files(user_id);
CREATE INDEX IF NOT EXISTS idx_files_category ON files(user_id, category);
CREATE UNIQUE INDEX IF NOT EXISTS uq_files_current ON files(user_id, category)
	WHERE review_status = 'approved' AND superseded_at = 0;
CREATE UNIQUE INDEX IF NOT EXISTS uq_files_pending ON files(user_id, category)
	WHERE review_status = 'pending';

CREATE TABLE IF NOT EXISTS app_meta (
	key   TEXT PRIMARY KEY,
	value TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS sessions (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	user_id    INTEGER NOT NULL,
	token_hash TEXT NOT NULL UNIQUE,
	csrf_token TEXT NOT NULL,
	expires_at INTEGER NOT NULL,
	created_at INTEGER NOT NULL,
	ip         TEXT NOT NULL DEFAULT '',
	user_agent TEXT NOT NULL DEFAULT '',
	FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS audit_events (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	actor_type TEXT NOT NULL DEFAULT 'system',
	action     TEXT NOT NULL,
	entity     TEXT NOT NULL DEFAULT '',
	detail     TEXT NOT NULL DEFAULT '',
	created_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS notifications (
	id          INTEGER PRIMARY KEY AUTOINCREMENT,
	audience    TEXT NOT NULL,
	user_id     INTEGER,
	kind        TEXT NOT NULL,
	title       TEXT NOT NULL DEFAULT '',
	body        TEXT NOT NULL DEFAULT '',
	link        TEXT NOT NULL DEFAULT '',
	entity_type TEXT NOT NULL DEFAULT '',
	entity_id   INTEGER NOT NULL DEFAULT 0,
	dedupe_key  TEXT NOT NULL DEFAULT '',
	read_at     INTEGER NOT NULL DEFAULT 0,
	created_at  INTEGER NOT NULL,
	FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_files_uploaded ON files(uploaded_at);
CREATE INDEX IF NOT EXISTS idx_audit_created ON audit_events(created_at);
CREATE INDEX IF NOT EXISTS idx_notifications_admin ON notifications(audience, read_at, created_at);
CREATE INDEX IF NOT EXISTS idx_notifications_user ON notifications(user_id, read_at, created_at);
CREATE INDEX IF NOT EXISTS idx_notifications_dedupe ON notifications(audience, user_id, dedupe_key, read_at);

PRAGMA user_version = 6;
`); err != nil {
		return err
	}
	if err := s.ensureDependentBackColumns(); err != nil {
		return err
	}
	return nil
}

// ensureDependentBackColumns upgrades version 5 databases in place adding the
// reverse-side columns to dependent_documents.
func (s *Store) ensureDependentBackColumns() error {
	rows, err := s.db.Query(`PRAGMA table_info(dependent_documents)`)
	if err != nil {
		return err
	}
	existing := map[string]bool{}
	for rows.Next() {
		var cid int
		var name, colType string
		var notNull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &colType, &notNull, &dflt, &pk); err != nil {
			rows.Close()
			return err
		}
		existing[name] = true
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	columns := []struct{ name, ddl string }{
		{"back_stored_name", "TEXT NOT NULL DEFAULT ''"},
		{"back_original_name", "TEXT NOT NULL DEFAULT ''"},
		{"back_mime", "TEXT NOT NULL DEFAULT ''"},
		{"back_size", "INTEGER NOT NULL DEFAULT 0"},
		{"back_sha256", "TEXT NOT NULL DEFAULT ''"},
	}
	for _, col := range columns {
		if existing[col.name] {
			continue
		}
		if _, err := s.db.Exec(`ALTER TABLE dependent_documents ADD COLUMN ` + col.name + ` ` + col.ddl); err != nil {
			return err
		}
	}
	return nil
}

const userColumns = `u.id, u.username, u.full_name, u.cedula_number, u.passport_number,
	u.email, u.phone, u.birth_date, u.address, u.gender, u.nationality, u.education_level,
	u.profession, u.marital_status, u.marriage_date, u.home_phone, u.personal_email,
	u.emergency_name, u.emergency_phone, u.conadis_card, u.employment_status,
	u.functional_area, u.position, u.manager_name, u.manager_phone, u.hire_date,
	u.work_phone, u.city, u.office_address, u.notes, u.status, u.created_at, u.updated_at,
	COALESCE(f.cnt, 0), COALESCE(f.approved, 0), COALESCE(f.pending, 0), COALESCE(d.cnt, 0)`

func sqlStringList(values []string) string {
	quoted := make([]string, 0, len(values))
	for _, value := range values {
		quoted = append(quoted, "'"+strings.ReplaceAll(value, "'", "''")+"'")
	}
	return strings.Join(quoted, ", ")
}

func singleStatusSQL(column string) string {
	return "UPPER(REPLACE(TRIM(" + column + "), ' ', '')) IN (" + sqlStringList(model.SingleMaritalStatusValues) + ")"
}

// buildUserJoin builds the user query joins, computing document counts only
// from the required documents that apply to each employee.
func buildUserJoin() string {
	var all, unconditional, conditional []string
	for _, doc := range model.DocumentCatalog {
		if !doc.Required {
			continue
		}
		all = append(all, doc.Key)
		if doc.ExemptIfSingle {
			conditional = append(conditional, doc.Key)
		} else {
			unconditional = append(unconditional, doc.Key)
		}
	}
	conditions := make([]string, 0, 2)
	if len(unconditional) > 0 {
		conditions = append(conditions, "files.category IN ("+sqlStringList(unconditional)+")")
	}
	if len(conditional) > 0 {
		conditions = append(conditions, "(files.category IN ("+sqlStringList(conditional)+") AND NOT ("+singleStatusSQL("u2.marital_status")+"))")
	}
	requiredClause := "0 = 1"
	if len(conditions) > 0 {
		requiredClause = "(" + strings.Join(conditions, " OR ") + ")"
	}
	allFilter := "0 = 1"
	if len(all) > 0 {
		allFilter = "files.category IN (" + sqlStringList(all) + ")"
	}

	return ` FROM users u
	LEFT JOIN (SELECT files.user_id,
		COUNT(DISTINCT CASE WHEN ((files.review_status = 'approved' AND files.superseded_at = 0) OR files.review_status = 'pending') AND ` + requiredClause + ` THEN files.category END) AS cnt,
		COUNT(DISTINCT CASE WHEN files.review_status = 'approved' AND files.superseded_at = 0 AND ` + requiredClause + ` THEN files.category END) AS approved,
		COUNT(DISTINCT CASE WHEN files.review_status = 'pending' AND ` + requiredClause + ` THEN files.category END) AS pending
		FROM files JOIN users u2 ON u2.id = files.user_id
		WHERE ` + allFilter + ` GROUP BY files.user_id) f
	ON f.user_id = u.id
	LEFT JOIN (SELECT user_id, COUNT(*) AS cnt FROM dependents GROUP BY user_id) d
	ON d.user_id = u.id`
}

var userJoin = buildUserJoin()

const insertUserColumns = `username, full_name, cedula_number, passport_number, email, phone,
	birth_date, address, gender, nationality, education_level, profession, marital_status,
	marriage_date, home_phone, personal_email, emergency_name, emergency_phone, conadis_card,
	employment_status, functional_area, position, manager_name, manager_phone, hire_date,
	work_phone, city, office_address, notes, password_hash, password_plain, status,
	created_at, updated_at`

const insertUserPlaceholders = `?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?,
	?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?`

func userInsertArgs(n NewUser, status string, now int64) []any {
	return []any{
		n.Username, n.FullName, n.CedulaNumber, n.PassportNumber, n.Email, n.Phone,
		n.BirthDate, n.Address, n.Gender, n.Nationality, n.EducationLevel, n.Profession,
		n.MaritalStatus, n.MarriageDate, n.HomePhone, n.PersonalEmail, n.EmergencyName,
		n.EmergencyPhone, n.ConadisCard, n.EmploymentStatus, n.FunctionalArea, n.Position,
		n.ManagerName, n.ManagerPhone, n.HireDate, n.WorkPhone, n.City, n.OfficeAddress,
		n.Notes, n.PasswordHash, n.PasswordPlain, status, now, now,
	}
}

func (s *Store) CreateUser(n NewUser) (model.User, error) {
	now := time.Now().Unix()
	res, err := s.db.Exec(`INSERT INTO users (`+insertUserColumns+`) VALUES (`+insertUserPlaceholders+`)`,
		userInsertArgs(n, model.StatusActive, now)...)
	if err != nil {
		return model.User{}, err
	}
	id, _ := res.LastInsertId()
	return s.GetUser(id)
}

const updateUserSet = `username = ?, full_name = ?, cedula_number = ?, passport_number = ?,
	email = ?, phone = ?, birth_date = ?, address = ?, gender = ?, nationality = ?,
	education_level = ?, profession = ?, marital_status = ?, marriage_date = ?,
	home_phone = ?, personal_email = ?, emergency_name = ?, emergency_phone = ?,
	conadis_card = ?, employment_status = ?, functional_area = ?, position = ?,
	manager_name = ?, manager_phone = ?, hire_date = ?, work_phone = ?, city = ?,
	office_address = ?, notes = ?, updated_at = ?`

func (s *Store) UpdateUser(u model.User) error {
	res, err := s.db.Exec(`UPDATE users SET `+updateUserSet+` WHERE id = ?`,
		u.Username, u.FullName, u.CedulaNumber, u.PassportNumber, u.Email, u.Phone,
		u.BirthDate, u.Address, u.Gender, u.Nationality, u.EducationLevel, u.Profession,
		u.MaritalStatus, u.MarriageDate, u.HomePhone, u.PersonalEmail, u.EmergencyName,
		u.EmergencyPhone, u.ConadisCard, u.EmploymentStatus, u.FunctionalArea, u.Position,
		u.ManagerName, u.ManagerPhone, u.HireDate, u.WorkPhone, u.City, u.OfficeAddress,
		u.Notes, time.Now().Unix(), u.ID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// UpdatePortalProfile writes only the fields the employee is allowed to edit.
func (s *Store) UpdatePortalProfile(userID int64, update PortalProfileUpdate) error {
	sets := make([]string, 0, 10)
	args := make([]any, 0, 11)

	add := func(column string, value *string) {
		if value == nil {
			return
		}
		sets = append(sets, column+" = ?")
		args = append(args, *value)
	}
	add("personal_email", update.PersonalEmail)
	add("phone", update.Phone)
	add("home_phone", update.HomePhone)
	add("address", update.Address)
	add("city", update.City)
	add("marital_status", update.MaritalStatus)
	add("profession", update.Profession)
	add("education_level", update.EducationLevel)
	add("emergency_name", update.EmergencyName)
	add("emergency_phone", update.EmergencyPhone)

	if len(sets) == 0 {
		return nil
	}
	sets = append(sets, "updated_at = ?")
	args = append(args, time.Now().Unix(), userID)

	res, err := s.db.Exec(`UPDATE users SET `+strings.Join(sets, ", ")+` WHERE id = ?`, args...)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) UpdatePassword(id int64, hash, plain string) error {
	res, err := s.db.Exec(`UPDATE users SET password_hash = ?, password_plain = ?, updated_at = ? WHERE id = ?`,
		hash, plain, time.Now().Unix(), id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) SetUserStatus(id int64, status string) error {
	res, err := s.db.Exec(`UPDATE users SET status = ?, updated_at = ? WHERE id = ?`, status, time.Now().Unix(), id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) DeleteUser(id int64) error {
	res, err := s.db.Exec(`DELETE FROM users WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) GetUser(id int64) (model.User, error) {
	row := s.db.QueryRow(`SELECT `+userColumns+userJoin+` WHERE u.id = ?`, id)
	return scanUser(row)
}

func (s *Store) GetPasswordPlain(id int64) (string, error) {
	var plain string
	err := s.db.QueryRow(`SELECT password_plain FROM users WHERE id = ?`, id).Scan(&plain)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return plain, err
}

func (s *Store) GetCredentials(username string) (Credentials, error) {
	var c Credentials
	err := s.db.QueryRow(`SELECT id, username, password_hash, status FROM users WHERE username = ?`, username).
		Scan(&c.ID, &c.Username, &c.PasswordHash, &c.Status)
	if errors.Is(err, sql.ErrNoRows) {
		return c, ErrNotFound
	}
	return c, err
}

func (s *Store) ListUsers() ([]model.User, error) {
	rows, err := s.db.Query(`SELECT ` + userColumns + userJoin + ` ORDER BY u.full_name COLLATE NOCASE ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	users := make([]model.User, 0)
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		users = append(users, u)
	}
	return users, rows.Err()
}

func (s *Store) UsernameExists(username string, exceptID int64) (bool, error) {
	var count int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM users WHERE username = ? AND id <> ?`, username, exceptID).Scan(&count)
	return count > 0, err
}

func (s *Store) CedulaExists(cedula string, exceptID int64) (bool, error) {
	return s.numberExists("cedula_number", cedula, exceptID)
}

func (s *Store) PassportExists(passport string, exceptID int64) (bool, error) {
	return s.numberExists("passport_number", passport, exceptID)
}

func (s *Store) numberExists(column, value string, exceptID int64) (bool, error) {
	if value == "" {
		return false, nil
	}
	var count int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM users WHERE `+column+` = ? AND id <> ?`, value, exceptID).Scan(&count)
	return count > 0, err
}

// ListUsernames returns every username so the importer can pick unique ones.
func (s *Store) ListUsernames() (map[string]bool, error) {
	rows, err := s.db.Query(`SELECT username FROM users`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		out[name] = true
	}
	return out, rows.Err()
}

type scanner interface {
	Scan(dest ...any) error
}

func scanUser(row scanner) (model.User, error) {
	var u model.User
	var created, updated int64
	err := row.Scan(&u.ID, &u.Username, &u.FullName, &u.CedulaNumber, &u.PassportNumber,
		&u.Email, &u.Phone, &u.BirthDate, &u.Address, &u.Gender, &u.Nationality,
		&u.EducationLevel, &u.Profession, &u.MaritalStatus, &u.MarriageDate, &u.HomePhone,
		&u.PersonalEmail, &u.EmergencyName, &u.EmergencyPhone, &u.ConadisCard,
		&u.EmploymentStatus, &u.FunctionalArea, &u.Position, &u.ManagerName,
		&u.ManagerPhone, &u.HireDate, &u.WorkPhone, &u.City, &u.OfficeAddress, &u.Notes,
		&u.Status, &created, &updated, &u.DocsUploaded, &u.DocsApproved, &u.DocsPending, &u.DependentCount)
	if errors.Is(err, sql.ErrNoRows) {
		return u, ErrNotFound
	}
	if err != nil {
		return u, err
	}
	u.CreatedAt = formatTime(created)
	u.UpdatedAt = formatTime(updated)
	return u, nil
}

// --- dependents ---

func (s *Store) CreateDependent(userID int64, n NewDependent) (model.Dependent, error) {
	now := time.Now().Unix()
	res, err := s.db.Exec(`INSERT INTO dependents
		(user_id, full_name, relationship, birth_date, declared_age, notes, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		userID, n.FullName, n.Relationship, n.BirthDate, n.DeclaredAge, n.Notes, now, now)
	if err != nil {
		return model.Dependent{}, err
	}
	id, _ := res.LastInsertId()
	return s.GetDependent(id)
}

func (s *Store) UpdateDependent(userID int64, d model.Dependent) error {
	res, err := s.db.Exec(`UPDATE dependents SET
		full_name = ?, relationship = ?, birth_date = ?, declared_age = ?, notes = ?, updated_at = ?
		WHERE id = ? AND user_id = ?`,
		d.FullName, d.Relationship, d.BirthDate, d.DeclaredAge, d.Notes, time.Now().Unix(), d.ID, userID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) DeleteDependent(userID, id int64) error {
	res, err := s.db.Exec(`DELETE FROM dependents WHERE id = ? AND user_id = ?`, id, userID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) ListDependents(userID int64) ([]model.Dependent, error) {
	rows, err := s.db.Query(`SELECT id, user_id, full_name, relationship, birth_date, declared_age,
		notes, created_at, updated_at FROM dependents WHERE user_id = ? ORDER BY birth_date ASC, id ASC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]model.Dependent, 0)
	for rows.Next() {
		d, err := scanDependent(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, d)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	for i := range items {
		if err := s.attachDependentDocuments(&items[i]); err != nil {
			return nil, err
		}
	}
	return items, nil
}

func (s *Store) GetDependent(id int64) (model.Dependent, error) {
	row := s.db.QueryRow(`SELECT id, user_id, full_name, relationship, birth_date, declared_age,
		notes, created_at, updated_at FROM dependents WHERE id = ?`, id)
	d, err := scanDependent(row)
	if err != nil {
		return d, err
	}
	if err := s.attachDependentDocuments(&d); err != nil {
		return d, err
	}
	return d, nil
}

func scanDependent(row scanner) (model.Dependent, error) {
	var d model.Dependent
	var created, updated int64
	err := row.Scan(&d.ID, &d.UserID, &d.FullName, &d.Relationship, &d.BirthDate,
		&d.DeclaredAge, &d.Notes, &created, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return d, ErrNotFound
	}
	if err != nil {
		return d, err
	}
	d.CreatedAt = formatTime(created)
	d.UpdatedAt = formatTime(updated)
	return d, nil
}

const dependentDocumentColumns = `id, dependent_id, user_id, doc_type,
	original_name, mime, size, back_original_name, back_mime, back_size,
	source, review_status, review_note, reviewed_at, uploaded_at, superseded_at,
	stored_name, back_stored_name`

func scanDependentDocumentRecord(row scanner) (DependentDocumentRecord, error) {
	var rec DependentDocumentRecord
	var reviewed, uploaded, superseded int64
	err := row.Scan(&rec.ID, &rec.DependentID, &rec.UserID, &rec.Type,
		&rec.OriginalName, &rec.Mime, &rec.Size, &rec.BackOriginalName, &rec.BackMime, &rec.BackSize,
		&rec.Source, &rec.ReviewStatus, &rec.ReviewNote, &reviewed, &uploaded, &superseded,
		&rec.StoredName, &rec.BackStoredName)
	if errors.Is(err, sql.ErrNoRows) {
		return rec, ErrNotFound
	}
	if err != nil {
		return rec, err
	}
	rec.HasBack = rec.BackStoredName != ""
	rec.ReviewedAt = formatTime(reviewed)
	rec.UploadedAt = formatTime(uploaded)
	rec.SupersededAt = formatTime(superseded)
	return rec, nil
}

func (s *Store) attachDependentDocuments(d *model.Dependent) error {
	rows, err := s.db.Query(`SELECT `+dependentDocumentColumns+`
		FROM dependent_documents WHERE dependent_id = ? ORDER BY uploaded_at DESC, id DESC`, d.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		rec, err := scanDependentDocumentRecord(rows)
		if err != nil {
			return err
		}
		doc := rec.DependentDocument
		switch {
		case doc.ReviewStatus == model.ReviewApproved && doc.SupersededAt == "" && d.Document == nil:
			d.Document = &doc
		case doc.ReviewStatus == model.ReviewPending && d.PendingDocument == nil:
			d.PendingDocument = &doc
		case doc.ReviewStatus == model.ReviewRejected && d.RejectedDocument == nil:
			d.RejectedDocument = &doc
		}
	}
	return rows.Err()
}

func (s *Store) GetDependentDocument(id int64) (model.DependentDocument, error) {
	rec, err := s.GetDependentDocumentRecord(id)
	if err != nil {
		return model.DependentDocument{}, err
	}
	return rec.DependentDocument, nil
}

func (s *Store) GetDependentDocumentRecord(id int64) (DependentDocumentRecord, error) {
	row := s.db.QueryRow(`SELECT `+dependentDocumentColumns+`
		FROM dependent_documents WHERE id = ?`, id)
	return scanDependentDocumentRecord(row)
}

func (s *Store) ListDependentDocumentRecords(dependentID int64) ([]DependentDocumentRecord, error) {
	rows, err := s.db.Query(`SELECT `+dependentDocumentColumns+`
		FROM dependent_documents WHERE dependent_id = ? ORDER BY id ASC`, dependentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]DependentDocumentRecord, 0)
	for rows.Next() {
		rec, err := scanDependentDocumentRecord(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, rows.Err()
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

func (s *Store) StageDependentDocument(userID, dependentID int64, in DependentDocumentInput) (model.DependentDocument, []string, error) {
	var owner int64
	if err := s.db.QueryRow(`SELECT user_id FROM dependents WHERE id = ?`, dependentID).Scan(&owner); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return model.DependentDocument{}, nil, ErrNotFound
		}
		return model.DependentDocument{}, nil, err
	}
	if owner != userID {
		return model.DependentDocument{}, nil, ErrNotFound
	}

	tx, err := s.db.Begin()
	if err != nil {
		return model.DependentDocument{}, nil, err
	}
	defer tx.Rollback()

	now := time.Now().Unix()
	var oldFiles []string
	if in.Status == model.ReviewApproved {
		oldFiles, err = collectStoredFiles(tx, `SELECT stored_name, back_stored_name FROM dependent_documents WHERE dependent_id = ?`, dependentID)
		if err != nil {
			return model.DependentDocument{}, nil, err
		}
		if _, err := tx.Exec(`DELETE FROM dependent_documents WHERE dependent_id = ?`, dependentID); err != nil {
			return model.DependentDocument{}, nil, err
		}
	} else {
		var pending int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM dependent_documents WHERE dependent_id = ? AND review_status = ?`,
			dependentID, model.ReviewPending).Scan(&pending); err != nil {
			return model.DependentDocument{}, nil, err
		}
		if pending > 0 {
			return model.DependentDocument{}, nil, fmt.Errorf("ya hay un documento en revisión para esta carga")
		}
		oldFiles, err = collectStoredFiles(tx, `SELECT stored_name, back_stored_name FROM dependent_documents WHERE dependent_id = ? AND review_status = ?`, dependentID, model.ReviewRejected)
		if err != nil {
			return model.DependentDocument{}, nil, err
		}
		if _, err := tx.Exec(`DELETE FROM dependent_documents WHERE dependent_id = ? AND review_status = ?`, dependentID, model.ReviewRejected); err != nil {
			return model.DependentDocument{}, nil, err
		}
	}

	reviewedAt := int64(0)
	if in.Status == model.ReviewApproved {
		reviewedAt = now
	}
	res, err := tx.Exec(`INSERT INTO dependent_documents
		(dependent_id, user_id, doc_type, stored_name, original_name, mime, size, sha256,
		 back_stored_name, back_original_name, back_mime, back_size, back_sha256,
		 source, review_status, review_note, reviewed_at, uploaded_at, superseded_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, '', ?, ?, 0)`,
		dependentID, userID, in.Type,
		in.Front.StoredName, in.Front.OriginalName, in.Front.Mime, in.Front.Size, in.Front.SHA256,
		in.Back.StoredName, in.Back.OriginalName, in.Back.Mime, in.Back.Size, in.Back.SHA256,
		in.Source, in.Status, reviewedAt, now)
	if err != nil {
		return model.DependentDocument{}, nil, err
	}
	id, _ := res.LastInsertId()
	if err := tx.Commit(); err != nil {
		return model.DependentDocument{}, nil, err
	}
	doc, err := s.GetDependentDocument(id)
	return doc, oldFiles, err
}

func (s *Store) ApproveDependentDocument(id int64) (model.DependentDocument, []string, error) {
	rec, err := s.GetDependentDocumentRecord(id)
	if err != nil {
		return model.DependentDocument{}, nil, err
	}
	if rec.ReviewStatus != model.ReviewPending {
		return model.DependentDocument{}, nil, fmt.Errorf("el documento no está pendiente de revisión")
	}
	tx, err := s.db.Begin()
	if err != nil {
		return model.DependentDocument{}, nil, err
	}
	defer tx.Rollback()
	oldFiles, err := collectStoredFiles(tx, `SELECT stored_name, back_stored_name FROM dependent_documents WHERE dependent_id = ? AND id <> ?`, rec.DependentID, id)
	if err != nil {
		return model.DependentDocument{}, nil, err
	}
	if _, err := tx.Exec(`DELETE FROM dependent_documents WHERE dependent_id = ? AND id <> ?`, rec.DependentID, id); err != nil {
		return model.DependentDocument{}, nil, err
	}
	if _, err := tx.Exec(`UPDATE dependent_documents
		SET review_status = ?, review_note = '', reviewed_at = ?, superseded_at = 0 WHERE id = ?`,
		model.ReviewApproved, time.Now().Unix(), id); err != nil {
		return model.DependentDocument{}, nil, err
	}
	if err := tx.Commit(); err != nil {
		return model.DependentDocument{}, nil, err
	}
	doc, err := s.GetDependentDocument(id)
	return doc, oldFiles, err
}

func (s *Store) RejectDependentDocument(id int64, note string) (model.DependentDocument, error) {
	rec, err := s.GetDependentDocumentRecord(id)
	if err != nil {
		return model.DependentDocument{}, err
	}
	if rec.ReviewStatus != model.ReviewPending {
		return model.DependentDocument{}, fmt.Errorf("el documento no está pendiente de revisión")
	}
	if _, err := s.db.Exec(`UPDATE dependent_documents
		SET review_status = ?, review_note = ?, reviewed_at = ? WHERE id = ?`,
		model.ReviewRejected, note, time.Now().Unix(), id); err != nil {
		return model.DependentDocument{}, err
	}
	return s.GetDependentDocument(id)
}

// --- monthly roles ---

func scanRole(row scanner) (model.EmployeeRole, error) {
	var r model.EmployeeRole
	var reviewed, uploaded int64
	err := row.Scan(&r.ID, &r.UserID, &r.Period, &r.OriginalName, &r.Mime, &r.Size,
		&r.ReviewStatus, &r.ReviewNote, &reviewed, &uploaded)
	if errors.Is(err, sql.ErrNoRows) {
		return r, ErrNotFound
	}
	if err != nil {
		return r, err
	}
	r.ReviewedAt = formatTime(reviewed)
	r.UploadedAt = formatTime(uploaded)
	return r, nil
}

func (s *Store) ListRoles(userID int64) ([]model.EmployeeRole, error) {
	rows, err := s.db.Query(`SELECT id, user_id, period, original_name, mime, size,
		review_status, review_note, reviewed_at, uploaded_at
		FROM employee_roles WHERE user_id = ? ORDER BY period DESC, id DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.EmployeeRole, 0)
	for rows.Next() {
		r, err := scanRole(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) GetRole(id int64) (model.EmployeeRole, error) {
	row := s.db.QueryRow(`SELECT id, user_id, period, original_name, mime, size,
		review_status, review_note, reviewed_at, uploaded_at FROM employee_roles WHERE id = ?`, id)
	return scanRole(row)
}

func (s *Store) GetRoleRecord(id int64) (RoleRecord, error) {
	row := s.db.QueryRow(`SELECT id, user_id, period, original_name, mime, size,
		review_status, review_note, reviewed_at, uploaded_at, stored_name
		FROM employee_roles WHERE id = ?`, id)
	var rec RoleRecord
	var reviewed, uploaded int64
	err := row.Scan(&rec.ID, &rec.UserID, &rec.Period, &rec.OriginalName, &rec.Mime, &rec.Size,
		&rec.ReviewStatus, &rec.ReviewNote, &reviewed, &uploaded, &rec.StoredName)
	if errors.Is(err, sql.ErrNoRows) {
		return rec, ErrNotFound
	}
	if err != nil {
		return rec, err
	}
	rec.ReviewedAt = formatTime(reviewed)
	rec.UploadedAt = formatTime(uploaded)
	return rec, nil
}

func (s *Store) GetRoleForPeriod(userID int64, period string) (model.EmployeeRole, error) {
	row := s.db.QueryRow(`SELECT id, user_id, period, original_name, mime, size,
		review_status, review_note, reviewed_at, uploaded_at
		FROM employee_roles WHERE user_id = ? AND period = ?`, userID, period)
	return scanRole(row)
}

// SaveRoleUpload inserts a pending role or replaces a pending/rejected role
// for the same month. Approved roles are immutable. It returns the previous
// stored file name when an existing pending/rejected upload is replaced.
func (s *Store) SaveRoleUpload(userID int64, period, storedName, originalName, mime, sha string, size int64) (model.EmployeeRole, string, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return model.EmployeeRole{}, "", err
	}
	defer tx.Rollback()

	now := time.Now().Unix()
	var id int64
	var status, oldStored string
	err = tx.QueryRow(`SELECT id, review_status, stored_name FROM employee_roles WHERE user_id = ? AND period = ?`, userID, period).Scan(&id, &status, &oldStored)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		res, err := tx.Exec(`INSERT INTO employee_roles
			(user_id, period, stored_name, original_name, mime, size, sha256, review_status,
			 review_note, reviewed_at, uploaded_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, '', 0, ?)`,
			userID, period, storedName, originalName, mime, size, sha, model.ReviewPending, now)
		if err != nil {
			return model.EmployeeRole{}, "", err
		}
		id, _ = res.LastInsertId()
		oldStored = ""
	case err != nil:
		return model.EmployeeRole{}, "", err
	case status == model.ReviewApproved:
		return model.EmployeeRole{}, "", ErrRoleLocked
	default:
		if _, err := tx.Exec(`UPDATE employee_roles SET
			stored_name = ?, original_name = ?, mime = ?, size = ?, sha256 = ?,
			review_status = ?, review_note = '', reviewed_at = 0, uploaded_at = ?
			WHERE id = ?`,
			storedName, originalName, mime, size, sha, model.ReviewPending, now, id); err != nil {
			return model.EmployeeRole{}, "", err
		}
	}
	if err := tx.Commit(); err != nil {
		return model.EmployeeRole{}, "", err
	}
	role, err := s.GetRole(id)
	if err != nil {
		return model.EmployeeRole{}, "", err
	}
	return role, oldStored, nil
}

func (s *Store) ApproveRole(id int64) (model.EmployeeRole, error) {
	role, err := s.GetRole(id)
	if err != nil {
		return model.EmployeeRole{}, err
	}
	if role.ReviewStatus != model.ReviewPending {
		return model.EmployeeRole{}, fmt.Errorf("el rol no está pendiente de revisión")
	}
	if _, err := s.db.Exec(`UPDATE employee_roles SET review_status = ?, review_note = '', reviewed_at = ? WHERE id = ?`,
		model.ReviewApproved, time.Now().Unix(), id); err != nil {
		return model.EmployeeRole{}, err
	}
	return s.GetRole(id)
}

func (s *Store) RejectRole(id int64, note string) (model.EmployeeRole, error) {
	role, err := s.GetRole(id)
	if err != nil {
		return model.EmployeeRole{}, err
	}
	if role.ReviewStatus != model.ReviewPending {
		return model.EmployeeRole{}, fmt.Errorf("el rol no está pendiente de revisión")
	}
	if _, err := s.db.Exec(`UPDATE employee_roles SET review_status = ?, review_note = ?, reviewed_at = ? WHERE id = ?`,
		model.ReviewRejected, note, time.Now().Unix(), id); err != nil {
		return model.EmployeeRole{}, err
	}
	return s.GetRole(id)
}

// --- app meta ---

func (s *Store) GetMeta(key string) (string, bool, error) {
	var value string
	err := s.db.QueryRow(`SELECT value FROM app_meta WHERE key = ?`, key).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return value, true, nil
}

func (s *Store) SetMeta(key, value string) error {
	_, err := s.db.Exec(`INSERT INTO app_meta (key, value) VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}

// --- one-time import ---

// metaImportKey keeps its historical name so databases imported before the
// JSON format are still recognized as already loaded.
const metaImportKey = "csv_imported_at"

// ImportStatus reports whether the initial load already happened.
func (s *Store) ImportStatus() (bool, string, error) {
	value, ok, err := s.GetMeta(metaImportKey)
	if err != nil {
		return false, "", err
	}
	return ok && value != "", value, nil
}

// ImportEmployees inserts every employee and dependent in a single
// transaction and records the one-time import marker. If anything fails the
// whole import is rolled back.
func (s *Store) ImportEmployees(employees []ImportEmployee) (int, int, string, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return 0, 0, "", err
	}
	defer func() { _ = tx.Rollback() }()

	var existing string
	err = tx.QueryRow(`SELECT value FROM app_meta WHERE key = ?`, metaImportKey).Scan(&existing)
	if err == nil && existing != "" {
		return 0, 0, "", ErrAlreadyImported
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, 0, "", err
	}

	now := time.Now().Unix()
	dependents := 0
	for _, item := range employees {
		status := item.Status
		if status != model.StatusDisabled {
			status = model.StatusActive
		}
		res, err := tx.Exec(`INSERT INTO users (`+insertUserColumns+`) VALUES (`+insertUserPlaceholders+`)`,
			userInsertArgs(item.User, status, now)...)
		if err != nil {
			return 0, 0, "", fmt.Errorf("empleado %s: %w", item.User.FullName, err)
		}
		userID, _ := res.LastInsertId()
		for _, dep := range item.Dependents {
			if _, err := tx.Exec(`INSERT INTO dependents
				(user_id, full_name, relationship, birth_date, declared_age, notes, created_at, updated_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
				userID, dep.FullName, dep.Relationship, dep.BirthDate, dep.DeclaredAge, dep.Notes, now, now); err != nil {
				return 0, 0, "", fmt.Errorf("carga de %s: %w", item.User.FullName, err)
			}
			dependents++
		}
	}

	importedAt := time.Now().UTC().Format(time.RFC3339)
	if _, err := tx.Exec(`INSERT INTO app_meta (key, value) VALUES (?, ?)`, metaImportKey, importedAt); err != nil {
		return 0, 0, "", err
	}
	if err := tx.Commit(); err != nil {
		return 0, 0, "", err
	}
	return len(employees), dependents, importedAt, nil
}

// --- documents ---

func (s *Store) CreateFile(userID int64, category, storedName, originalName, mime, sha string, size int64, source, reviewStatus string) (model.File, error) {
	now := time.Now().Unix()
	res, err := s.db.Exec(`INSERT INTO files
		(user_id, category, stored_name, original_name, mime, size, sha256, source, review_status, uploaded_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		userID, category, storedName, originalName, mime, size, sha, source, reviewStatus, now)
	if err != nil {
		return model.File{}, err
	}
	id, _ := res.LastInsertId()
	return s.GetFile(id)
}

// StageDocument stores a new pending version for a category. It discards any
// previous pending or rejected attempt, but never touches the current approved
// version. The returned stored names are the old bytes that the caller can
// remove from disk after the transaction succeeds.
func (s *Store) StageDocument(userID int64, category, storedName, originalName, mime, sha string, size int64, source, reviewStatus string) (model.File, []string, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return model.File{}, nil, err
	}
	defer func() { _ = tx.Rollback() }()

	rows, err := tx.Query(`SELECT stored_name FROM files
		WHERE user_id = ? AND category = ? AND review_status IN ('pending', 'rejected')`,
		userID, category)
	if err != nil {
		return model.File{}, nil, err
	}
	var oldStored []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			rows.Close()
			return model.File{}, nil, err
		}
		if name != "" {
			oldStored = append(oldStored, name)
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return model.File{}, nil, err
	}
	rows.Close()

	if _, err := tx.Exec(`DELETE FROM files
		WHERE user_id = ? AND category = ? AND review_status IN ('pending', 'rejected')`,
		userID, category); err != nil {
		return model.File{}, nil, err
	}

	now := time.Now().Unix()
	res, err := tx.Exec(`INSERT INTO files
		(user_id, category, stored_name, original_name, mime, size, sha256, source, review_status, uploaded_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		userID, category, storedName, originalName, mime, size, sha, source, reviewStatus, now)
	if err != nil {
		return model.File{}, nil, err
	}
	id, _ := res.LastInsertId()
	if err := tx.Commit(); err != nil {
		return model.File{}, nil, err
	}
	file, err := s.GetFile(id)
	return file, oldStored, err
}

// ApproveDocument promotes a pending version to current. The previous current
// version is kept in history by setting superseded_at.
func (s *Store) ApproveDocument(id int64) (model.File, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return model.File{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var userID int64
	var category, status string
	err = tx.QueryRow(`SELECT user_id, category, review_status FROM files WHERE id = ?`, id).
		Scan(&userID, &category, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return model.File{}, ErrNotFound
	}
	if err != nil {
		return model.File{}, err
	}
	if status != model.ReviewPending {
		return model.File{}, fmt.Errorf("el documento no está pendiente de revisión")
	}

	now := time.Now().Unix()
	if _, err := tx.Exec(`UPDATE files
		SET superseded_at = ?, update_requested_at = 0, update_request_note = ''
		WHERE user_id = ? AND category = ? AND review_status = 'approved' AND superseded_at = 0`,
		now, userID, category); err != nil {
		return model.File{}, err
	}
	if _, err := tx.Exec(`UPDATE files
		SET review_status = 'approved', review_note = '', reviewed_at = ?, superseded_at = 0,
			update_requested_at = 0, update_request_note = ''
		WHERE id = ?`, now, id); err != nil {
		return model.File{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.File{}, err
	}
	return s.GetFile(id)
}

// RejectDocument marks a pending version as rejected. The current approved
// version, if any, remains valid.
func (s *Store) RejectDocument(id int64, note string) (model.File, error) {
	now := time.Now().Unix()
	res, err := s.db.Exec(`UPDATE files
		SET review_status = 'rejected', review_note = ?, reviewed_at = ?
		WHERE id = ? AND review_status = 'pending'`, note, now, id)
	if err != nil {
		return model.File{}, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return model.File{}, fmt.Errorf("el documento no está pendiente de revisión")
	}
	return s.GetFile(id)
}

// CurrentDocument returns the current approved version for a category.
func (s *Store) CurrentDocument(userID int64, category string) (model.File, error) {
	row := s.db.QueryRow(`SELECT `+fileColumns+` FROM files f
		JOIN users u ON u.id = f.user_id
		WHERE f.user_id = ? AND f.category = ? AND f.review_status = 'approved' AND f.superseded_at = 0`,
		userID, category)
	return scanFile(row)
}

// RequestDocumentUpdate flags the current approved version as needing a new
// version without invalidating it.
func (s *Store) RequestDocumentUpdate(userID int64, category, note string) (model.File, error) {
	file, err := s.CurrentDocument(userID, category)
	if err != nil {
		return model.File{}, err
	}
	if _, err := s.db.Exec(`UPDATE files
		SET update_requested_at = ?, update_request_note = ?
		WHERE id = ?`, time.Now().Unix(), note, file.ID); err != nil {
		return model.File{}, err
	}
	return s.GetFile(file.ID)
}

// CancelDocumentUpdate clears a pending update request from the current version.
func (s *Store) CancelDocumentUpdate(userID int64, category string) (model.File, error) {
	file, err := s.CurrentDocument(userID, category)
	if err != nil {
		return model.File{}, err
	}
	if _, err := s.db.Exec(`UPDATE files
		SET update_requested_at = 0, update_request_note = ''
		WHERE id = ?`, file.ID); err != nil {
		return model.File{}, err
	}
	return s.GetFile(file.ID)
}

const fileColumns = `f.id, f.user_id, u.username, f.category, f.original_name, f.mime, f.size,
	f.source, f.review_status, f.review_note, f.reviewed_at, f.uploaded_at,
	f.superseded_at, f.update_requested_at, f.update_request_note`

func scanFile(row scanner) (model.File, error) {
	var f model.File
	var reviewed, uploaded, superseded, requested int64
	err := row.Scan(&f.ID, &f.UserID, &f.Username, &f.Category, &f.OriginalName, &f.Mime,
		&f.Size, &f.Source, &f.ReviewStatus, &f.ReviewNote, &reviewed, &uploaded,
		&superseded, &requested, &f.UpdateRequestNote)
	if errors.Is(err, sql.ErrNoRows) {
		return f, ErrNotFound
	}
	if err != nil {
		return f, err
	}
	f.ReviewedAt = formatTime(reviewed)
	f.UploadedAt = formatTime(uploaded)
	f.SupersededAt = formatTime(superseded)
	f.UpdateRequestedAt = formatTime(requested)
	return f, nil
}

func (s *Store) GetFile(id int64) (model.File, error) {
	row := s.db.QueryRow(`SELECT `+fileColumns+` FROM files f JOIN users u ON u.id = f.user_id WHERE f.id = ?`, id)
	return scanFile(row)
}

func (s *Store) GetFileRecord(id int64) (FileRecord, error) {
	var f FileRecord
	var reviewed, uploaded, superseded, requested int64
	err := s.db.QueryRow(`SELECT `+fileColumns+`, f.stored_name, f.sha256 FROM files f
		JOIN users u ON u.id = f.user_id WHERE f.id = ?`, id).
		Scan(&f.ID, &f.UserID, &f.Username, &f.Category, &f.OriginalName, &f.Mime, &f.Size,
			&f.Source, &f.ReviewStatus, &f.ReviewNote, &reviewed, &uploaded,
			&superseded, &requested, &f.UpdateRequestNote, &f.StoredName, &f.SHA256)
	if errors.Is(err, sql.ErrNoRows) {
		return f, ErrNotFound
	}
	if err != nil {
		return f, err
	}
	f.ReviewedAt = formatTime(reviewed)
	f.UploadedAt = formatTime(uploaded)
	f.SupersededAt = formatTime(superseded)
	f.UpdateRequestedAt = formatTime(requested)
	return f, nil
}

// GetDocumentRecord returns the current approved record for a category.
func (s *Store) GetDocumentRecord(userID int64, category string) (FileRecord, error) {
	var id int64
	err := s.db.QueryRow(`SELECT id FROM files
		WHERE user_id = ? AND category = ? AND review_status = 'approved' AND superseded_at = 0`,
		userID, category).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return FileRecord{}, ErrNotFound
	}
	if err != nil {
		return FileRecord{}, err
	}
	return s.GetFileRecord(id)
}

func (s *Store) ListFilesByUser(userID int64) ([]model.File, error) {
	rows, err := s.db.Query(`SELECT `+fileColumns+` FROM files f JOIN users u ON u.id = f.user_id
		WHERE f.user_id = ? ORDER BY f.category ASC, f.uploaded_at DESC, f.id DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	files := make([]model.File, 0)
	for rows.Next() {
		f, err := scanFile(rows)
		if err != nil {
			return nil, err
		}
		files = append(files, f)
	}
	return files, rows.Err()
}

func (s *Store) DeleteFile(id int64) (int64, string, error) {
	var userID int64
	var stored string
	err := s.db.QueryRow(`SELECT user_id, stored_name FROM files WHERE id = ?`, id).Scan(&userID, &stored)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, "", ErrNotFound
	}
	if err != nil {
		return 0, "", err
	}
	if _, err := s.db.Exec(`DELETE FROM files WHERE id = ?`, id); err != nil {
		return 0, "", err
	}
	return userID, stored, nil
}

// --- notifications ---

func notificationScope(audience string, userID int64) (string, []any) {
	if audience == model.AudienceAdmin {
		return "audience = ? AND user_id IS NULL", []any{audience}
	}
	return "audience = ? AND user_id = ?", []any{audience, userID}
}

// UpsertNotification creates a notification, or updates the latest unread one
// with the same dedupe key instead of creating duplicates.
func (s *Store) UpsertNotification(n model.NewNotification) (model.Notification, error) {
	now := time.Now().Unix()
	var userID any
	if n.Audience == model.AudienceUser {
		userID = n.UserID
	}

	if n.DedupeKey != "" {
		where, args := notificationScope(n.Audience, n.UserID)
		queryArgs := append(append([]any{}, args...), n.DedupeKey)
		var id int64
		err := s.db.QueryRow(`SELECT id FROM notifications WHERE `+where+
			` AND dedupe_key = ? AND read_at = 0 ORDER BY id DESC LIMIT 1`, queryArgs...).Scan(&id)
		if err == nil {
			if _, err := s.db.Exec(`UPDATE notifications SET kind = ?, title = ?, body = ?, link = ?,
				entity_type = ?, entity_id = ?, created_at = ? WHERE id = ?`,
				n.Kind, n.Title, n.Body, n.Link, n.EntityType, n.EntityID, now, id); err != nil {
				return model.Notification{}, err
			}
			return s.GetNotification(id)
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return model.Notification{}, err
		}
	}

	res, err := s.db.Exec(`INSERT INTO notifications
		(audience, user_id, kind, title, body, link, entity_type, entity_id, dedupe_key, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		n.Audience, userID, n.Kind, n.Title, n.Body, n.Link, n.EntityType, n.EntityID, n.DedupeKey, now)
	if err != nil {
		return model.Notification{}, err
	}
	id, _ := res.LastInsertId()
	return s.GetNotification(id)
}

func (s *Store) GetNotification(id int64) (model.Notification, error) {
	row := s.db.QueryRow(`SELECT id, audience, user_id, kind, title, body, link,
		entity_type, entity_id, read_at, created_at FROM notifications WHERE id = ?`, id)
	return scanNotification(row)
}

func (s *Store) ListNotifications(audience string, userID int64, limit int) ([]model.Notification, error) {
	if limit <= 0 {
		limit = 100
	}
	if limit > 200 {
		limit = 200
	}
	where, args := notificationScope(audience, userID)
	args = append(args, limit)
	rows, err := s.db.Query(`SELECT id, audience, user_id, kind, title, body, link,
		entity_type, entity_id, read_at, created_at FROM notifications WHERE `+where+
		` ORDER BY created_at DESC, id DESC LIMIT ?`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]model.Notification, 0)
	for rows.Next() {
		n, err := scanNotification(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, n)
	}
	return items, rows.Err()
}

func (s *Store) UnreadNotificationCount(audience string, userID int64) (int, error) {
	where, args := notificationScope(audience, userID)
	var count int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM notifications WHERE `+where+` AND read_at = 0`, args...).Scan(&count)
	return count, err
}

func (s *Store) MarkNotificationRead(id int64, audience string, userID int64) error {
	where, scopeArgs := notificationScope(audience, userID)
	args := append([]any{time.Now().Unix(), id}, scopeArgs...)
	res, err := s.db.Exec(`UPDATE notifications SET read_at = ? WHERE id = ? AND `+where, args...)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) MarkAllNotificationsRead(audience string, userID int64) error {
	where, args := notificationScope(audience, userID)
	args = append([]any{time.Now().Unix()}, args...)
	_, err := s.db.Exec(`UPDATE notifications SET read_at = ? WHERE read_at = 0 AND `+where, args...)
	return err
}

func (s *Store) CleanupReadNotifications(olderThan time.Time) error {
	_, err := s.db.Exec(`DELETE FROM notifications WHERE read_at > 0 AND read_at < ?`, olderThan.Unix())
	return err
}

func scanNotification(row scanner) (model.Notification, error) {
	var n model.Notification
	var userID sql.NullInt64
	var readAt, createdAt int64
	err := row.Scan(&n.ID, &n.Audience, &userID, &n.Kind, &n.Title, &n.Body, &n.Link,
		&n.EntityType, &n.EntityID, &readAt, &createdAt)
	if errors.Is(err, sql.ErrNoRows) {
		return n, ErrNotFound
	}
	if err != nil {
		return n, err
	}
	if userID.Valid {
		n.UserID = userID.Int64
	}
	n.Read = readAt > 0
	n.CreatedAt = formatTime(createdAt)
	return n, nil
}

// --- sessions ---

func (s *Store) CreateSession(userID int64, tokenHash, csrf string, expiresAt int64, ip, ua string) error {
	_, err := s.db.Exec(`INSERT INTO sessions
		(user_id, token_hash, csrf_token, expires_at, created_at, ip, user_agent)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		userID, tokenHash, csrf, expiresAt, time.Now().Unix(), ip, ua)
	return err
}

func (s *Store) GetSession(tokenHash string) (SessionInfo, error) {
	var info SessionInfo
	now := time.Now().Unix()
	err := s.db.QueryRow(`SELECT se.id, se.user_id, se.csrf_token, u.username, u.full_name
		FROM sessions se
		JOIN users u ON u.id = se.user_id
		WHERE se.token_hash = ? AND se.expires_at > ? AND u.status = 'active'`, tokenHash, now).
		Scan(&info.SessionID, &info.UserID, &info.CSRF, &info.Username, &info.FullName)
	if errors.Is(err, sql.ErrNoRows) {
		return info, ErrNotFound
	}
	return info, err
}

func (s *Store) DeleteSession(tokenHash string) error {
	_, err := s.db.Exec(`DELETE FROM sessions WHERE token_hash = ?`, tokenHash)
	return err
}

func (s *Store) DeleteSessionsForUser(userID int64) error {
	_, err := s.db.Exec(`DELETE FROM sessions WHERE user_id = ?`, userID)
	return err
}

func (s *Store) DeleteAllSessions() error {
	_, err := s.db.Exec(`DELETE FROM sessions`)
	return err
}

// --- audit ---

func (s *Store) AddAudit(actorType, action, entity, detail string) error {
	_, err := s.db.Exec(`INSERT INTO audit_events (actor_type, action, entity, detail, created_at)
		VALUES (?, ?, ?, ?, ?)`, actorType, action, entity, detail, time.Now().Unix())
	return err
}

func formatTime(unix int64) string {
	if unix <= 0 {
		return ""
	}
	return time.Unix(unix, 0).UTC().Format(time.RFC3339)
}
