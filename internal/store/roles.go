package store

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/Pacho-Chris/gestion-empleados/internal/model"
)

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

// ListRolesForPeriod returns the role record for every employee that has one
// in the given month, ordered by employee ID.
func (s *Store) ListRolesForPeriod(period string) ([]model.EmployeeRole, error) {
	rows, err := s.db.Query(`SELECT id, user_id, period, original_name, mime, size,
		review_status, review_note, reviewed_at, uploaded_at
		FROM employee_roles WHERE period = ? ORDER BY user_id ASC`, period)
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

// SaveAdminRole stores a monthly role uploaded by the admin directly as
// approved and locked. A pending or rejected role for the same month is
// replaced, returning its stored name. An approved role is immutable, even
// for the admin, and returns ErrRoleLocked.
func (s *Store) SaveAdminRole(userID int64, period, storedName, originalName, mime, sha string, size int64) (model.EmployeeRole, string, error) {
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
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, '', ?, ?)`,
			userID, period, storedName, originalName, mime, size, sha, model.ReviewApproved, now, now)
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
			review_status = ?, review_note = '', reviewed_at = ?, uploaded_at = ?
			WHERE id = ?`,
			storedName, originalName, mime, size, sha, model.ReviewApproved, now, now, id); err != nil {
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
