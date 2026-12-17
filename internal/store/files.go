package store

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/Pacho-Chris/gestion-empleados/internal/model"
)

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

// SaveAdminDocument stores a document uploaded by the admin as the current
// approved version. The previous approved version is archived in history,
// any pending or rejected attempt for the category is discarded and pending
// update requests are cleared. The returned stored names are the old bytes
// that the caller can remove from disk after the transaction succeeds.
func (s *Store) SaveAdminDocument(userID int64, category, storedName, originalName, mime, sha string, size int64) (model.File, []string, error) {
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
	if _, err := tx.Exec(`UPDATE files
		SET superseded_at = ?, update_requested_at = 0, update_request_note = ''
		WHERE user_id = ? AND category = ? AND review_status = 'approved' AND superseded_at = 0`,
		now, userID, category); err != nil {
		return model.File{}, nil, err
	}

	res, err := tx.Exec(`INSERT INTO files
		(user_id, category, stored_name, original_name, mime, size, sha256, source, review_status, uploaded_at, reviewed_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, 'admin', 'approved', ?, ?)`,
		userID, category, storedName, originalName, mime, size, sha, now, now)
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

// ListAllFiles returns every document version for every employee, newest
// first per category. The pending overview derives each employee's current,
// pending and rejected versions from this list.
func (s *Store) ListAllFiles() ([]model.File, error) {
	rows, err := s.db.Query(`SELECT ` + fileColumns + ` FROM files f JOIN users u ON u.id = f.user_id
		ORDER BY f.user_id ASC, f.category ASC, f.uploaded_at DESC, f.id DESC`)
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
