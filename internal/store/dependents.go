package store

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/Pacho-Chris/gestion-empleados/internal/model"
)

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

// ListAllDependents returns every dependent with their attached documents,
// ordered by employee and birth date. The pending overview uses it to avoid
// one query per employee.
func (s *Store) ListAllDependents() ([]model.Dependent, error) {
	rows, err := s.db.Query(`SELECT id, user_id, full_name, relationship, birth_date, declared_age,
		notes, created_at, updated_at FROM dependents ORDER BY user_id ASC, birth_date ASC, id ASC`)
	if err != nil {
		return nil, err
	}
	items := make([]model.Dependent, 0)
	for rows.Next() {
		d, err := scanDependent(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		items = append(items, d)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return items, nil
	}

	index := make(map[int64]*model.Dependent, len(items))
	for i := range items {
		index[items[i].ID] = &items[i]
	}
	docRows, err := s.db.Query(`SELECT ` + dependentDocumentColumns + `
		FROM dependent_documents ORDER BY dependent_id ASC, uploaded_at DESC, id DESC`)
	if err != nil {
		return nil, err
	}
	defer docRows.Close()
	for docRows.Next() {
		rec, err := scanDependentDocumentRecord(docRows)
		if err != nil {
			return nil, err
		}
		if d := index[rec.DependentID]; d != nil {
			attachDependentDocument(d, rec.DependentDocument)
		}
	}
	if err := docRows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

func attachDependentDocument(d *model.Dependent, doc model.DependentDocument) {
	switch {
	case doc.ReviewStatus == model.ReviewApproved && doc.SupersededAt == "" && d.Document == nil:
		d.Document = &doc
	case doc.ReviewStatus == model.ReviewPending && d.PendingDocument == nil:
		d.PendingDocument = &doc
	case doc.ReviewStatus == model.ReviewRejected && d.RejectedDocument == nil:
		d.RejectedDocument = &doc
	}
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
		attachDependentDocument(d, rec.DependentDocument)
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
