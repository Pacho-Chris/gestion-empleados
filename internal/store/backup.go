package store

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
)

// DatabaseStats holds record counts stored in the current schema.
type DatabaseStats struct {
	Employees  int
	Dependents int
	Documents  int
	Roles      int
}

// DatabaseInspection summarizes a validated database file. ReferencedUploads
// lists the stored files ("<userID>/<storedName>") that the database expects
// to find under uploads/.
type DatabaseInspection struct {
	Stats             DatabaseStats
	MigrationCount    int
	PendingMigrations int
	ReferencedUploads []string
}

// SnapshotTo writes a consistent copy of the live SQLite database to dest
// using VACUUM INTO. The destination file must not exist.
func (s *Store) SnapshotTo(ctx context.Context, dest string) error {
	if strings.TrimSpace(dest) == "" {
		return fmt.Errorf("ruta de destino vacía")
	}
	if _, err := os.Stat(dest); err == nil {
		return fmt.Errorf("el archivo de destino ya existe")
	} else if !os.IsNotExist(err) {
		return err
	}
	quoted := strings.ReplaceAll(dest, "'", "''")
	_, err := s.db.ExecContext(ctx, `VACUUM INTO '`+quoted+`'`)
	return err
}

// DataStats returns the cardinalities of the main tables.
func (s *Store) DataStats() (DatabaseStats, error) {
	return queryDataStats(context.Background(), s.db)
}

// InspectLive verifies the integrity of the open database and returns its
// stats and referenced upload names.
func (s *Store) InspectLive() (DatabaseInspection, error) {
	ctx := context.Background()
	if err := integrityCheck(ctx, s.db); err != nil {
		return DatabaseInspection{}, err
	}
	stats, err := queryDataStats(ctx, s.db)
	if err != nil {
		return DatabaseInspection{}, err
	}
	refs, err := queryReferencedUploads(ctx, s.db)
	if err != nil {
		return DatabaseInspection{}, err
	}
	var migrations int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations`).Scan(&migrations); err != nil {
		return DatabaseInspection{}, err
	}
	return DatabaseInspection{
		Stats:             stats,
		MigrationCount:    migrations,
		ReferencedUploads: refs,
	}, nil
}

// InspectDatabaseFile opens a standalone database file read-only, checks
// SQLite integrity and migration compatibility, and returns its stats.
func InspectDatabaseFile(path string) (DatabaseInspection, error) {
	ctx := context.Background()
	if _, err := os.Stat(path); err != nil {
		return DatabaseInspection{}, fmt.Errorf("no se pudo abrir la base de datos: %w", err)
	}
	dsn := fmt.Sprintf("file:%s?mode=ro&_pragma=busy_timeout(5000)", path)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return DatabaseInspection{}, err
	}
	defer db.Close()
	if err := db.PingContext(ctx); err != nil {
		return DatabaseInspection{}, fmt.Errorf("la base de datos no es válida: %w", err)
	}
	if err := integrityCheck(ctx, db); err != nil {
		return DatabaseInspection{}, err
	}

	tables, err := queryTableNames(ctx, db)
	if err != nil {
		return DatabaseInspection{}, err
	}
	if !tables["schema_migrations"] {
		return DatabaseInspection{}, fmt.Errorf("la base de datos no tiene la tabla schema_migrations")
	}
	applied, err := queryAppliedMigrations(ctx, db)
	if err != nil {
		return DatabaseInspection{}, err
	}
	pending, err := pendingMigrations(applied)
	if err != nil {
		return DatabaseInspection{}, err
	}
	stats, err := queryDataStats(ctx, db)
	if err != nil {
		return DatabaseInspection{}, err
	}
	refs, err := queryReferencedUploads(ctx, db)
	if err != nil {
		return DatabaseInspection{}, err
	}
	return DatabaseInspection{
		Stats:             stats,
		MigrationCount:    len(applied),
		PendingMigrations: len(pending),
		ReferencedUploads: refs,
	}, nil
}

func integrityCheck(ctx context.Context, db *sql.DB) error {
	rows, err := db.QueryContext(ctx, `PRAGMA integrity_check`)
	if err != nil {
		return fmt.Errorf("no se pudo comprobar la integridad de la base de datos: %w", err)
	}
	defer rows.Close()
	messages := make([]string, 0, 1)
	for rows.Next() {
		var message string
		if err := rows.Scan(&message); err != nil {
			return err
		}
		messages = append(messages, message)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(messages) == 0 {
		return fmt.Errorf("la comprobación de integridad no devolvió resultado")
	}
	for _, message := range messages {
		if !strings.EqualFold(strings.TrimSpace(message), "ok") {
			return fmt.Errorf("la base de datos está dañada: %s", strings.Join(messages, "; "))
		}
	}
	return nil
}

func queryTableNames(ctx context.Context, db *sql.DB) (map[string]bool, error) {
	rows, err := db.QueryContext(ctx, `SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	tables := map[string]bool{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		tables[name] = true
	}
	return tables, rows.Err()
}

func queryAppliedMigrations(ctx context.Context, db *sql.DB) ([]appliedMigration, error) {
	rows, err := db.QueryContext(ctx, `SELECT version, name FROM schema_migrations ORDER BY version ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	applied := make([]appliedMigration, 0)
	for rows.Next() {
		var item appliedMigration
		if err := rows.Scan(&item.version, &item.name); err != nil {
			return nil, err
		}
		applied = append(applied, item)
	}
	return applied, rows.Err()
}

func queryDataStats(ctx context.Context, db *sql.DB) (DatabaseStats, error) {
	var stats DatabaseStats
	err := db.QueryRowContext(ctx, `SELECT
		(SELECT COUNT(*) FROM users),
		(SELECT COUNT(*) FROM dependents),
		(SELECT COUNT(*) FROM files),
		(SELECT COUNT(*) FROM employee_roles)`).
		Scan(&stats.Employees, &stats.Dependents, &stats.Documents, &stats.Roles)
	if err != nil {
		return stats, err
	}
	return stats, nil
}

func queryReferencedUploads(ctx context.Context, db *sql.DB) ([]string, error) {
	rows, err := db.QueryContext(ctx, `SELECT user_id, stored_name FROM files WHERE stored_name <> ''
		UNION
		SELECT user_id, stored_name FROM dependent_documents WHERE stored_name <> ''
		UNION
		SELECT user_id, back_stored_name FROM dependent_documents WHERE back_stored_name <> ''
		UNION
		SELECT user_id, stored_name FROM employee_roles WHERE stored_name <> ''`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	seen := map[string]bool{}
	out := make([]string, 0)
	for rows.Next() {
		var userID int64
		var storedName string
		if err := rows.Scan(&userID, &storedName); err != nil {
			return nil, err
		}
		if storedName == "" {
			continue
		}
		key := strconv.FormatInt(userID, 10) + "/" + storedName
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, key)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.Strings(out)
	return out, nil
}
