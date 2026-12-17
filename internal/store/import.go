package store

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/Pacho-Chris/gestion-empleados/internal/model"
)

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
		token, tokenHash, err := newPortalToken()
		if err != nil {
			return 0, 0, "", err
		}
		res, err := tx.Exec(`INSERT INTO users (`+insertUserColumns+`) VALUES (`+insertUserPlaceholders+`)`,
			userInsertArgs(item.User, tokenHash, token, status, now)...)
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
