package store

import (
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/Pacho-Chris/gestion-empleados/internal/auth"
	"github.com/Pacho-Chris/gestion-empleados/internal/model"
)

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
	work_phone, city, office_address, notes, portal_token_hash, portal_token, status,
	created_at, updated_at`

const insertUserPlaceholders = `?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?,
	?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?`

func userInsertArgs(n NewUser, tokenHash, token, status string, now int64) []any {
	return []any{
		n.Username, n.FullName, n.CedulaNumber, n.PassportNumber, n.Email, n.Phone,
		n.BirthDate, n.Address, n.Gender, n.Nationality, n.EducationLevel, n.Profession,
		n.MaritalStatus, n.MarriageDate, n.HomePhone, n.PersonalEmail, n.EmergencyName,
		n.EmergencyPhone, n.ConadisCard, n.EmploymentStatus, n.FunctionalArea, n.Position,
		n.ManagerName, n.ManagerPhone, n.HireDate, n.WorkPhone, n.City, n.OfficeAddress,
		n.Notes, tokenHash, token, status, now, now,
	}
}

func newPortalToken() (token, hash string, err error) {
	token, err = auth.NewPortalToken()
	if err != nil {
		return "", "", err
	}
	return token, auth.HashToken(token), nil
}

func (s *Store) CreateUser(n NewUser) (model.User, error) {
	token, tokenHash, err := newPortalToken()
	if err != nil {
		return model.User{}, err
	}
	now := time.Now().Unix()
	res, err := s.db.Exec(`INSERT INTO users (`+insertUserColumns+`) VALUES (`+insertUserPlaceholders+`)`,
		userInsertArgs(n, tokenHash, token, model.StatusActive, now)...)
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

func (s *Store) GetPortalAccess(tokenHash string) (PortalAccess, error) {
	var access PortalAccess
	if tokenHash == "" {
		return access, ErrNotFound
	}
	err := s.db.QueryRow(`SELECT id, username, full_name, status FROM users WHERE portal_token_hash = ?`, tokenHash).
		Scan(&access.UserID, &access.Username, &access.FullName, &access.Status)
	if errors.Is(err, sql.ErrNoRows) {
		return access, ErrNotFound
	}
	return access, err
}

// SetPortalToken stores a new fixed portal token for the employee. The hash
// is used for lookups; the plain token is returned to the admin UI.
func (s *Store) SetPortalToken(userID int64, token, tokenHash string) error {
	res, err := s.db.Exec(`UPDATE users SET portal_token_hash = ?, portal_token = ?, updated_at = ? WHERE id = ?`,
		tokenHash, token, time.Now().Unix(), userID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// ListPortalLinks returns every employee with their fixed portal token,
// ordered by name. URL composition happens in the service layer because it
// depends on the active tunnel.
func (s *Store) ListPortalLinks() ([]model.PortalLink, error) {
	rows, err := s.db.Query(`SELECT id, full_name, username, phone, status, portal_token
		FROM users ORDER BY full_name COLLATE NOCASE ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	links := make([]model.PortalLink, 0)
	for rows.Next() {
		var link model.PortalLink
		if err := rows.Scan(&link.UserID, &link.FullName, &link.Username, &link.Phone, &link.Status, &link.Token); err != nil {
			return nil, err
		}
		links = append(links, link)
	}
	return links, rows.Err()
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
