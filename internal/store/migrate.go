package store

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// migration is one ordered schema change. Migrations are append-only: never
// edit or reorder an applied migration; add a new one instead.
type migration struct {
	version int
	name    string
	apply   func(context.Context, *sql.Tx) error
}

func sqlMigration(query string) func(context.Context, *sql.Tx) error {
	return func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, query)
		return err
	}
}

const migrationTableSQL = `CREATE TABLE IF NOT EXISTS schema_migrations (
	version    INTEGER PRIMARY KEY,
	name       TEXT NOT NULL,
	applied_at INTEGER NOT NULL
)`

// baselineSchemaSQL is the initial schema. Future schema changes must be
// appended to migrations as new versions, never applied by rebuilding.
const baselineSchemaSQL = `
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
	portal_token_hash TEXT NOT NULL DEFAULT '',
	portal_token      TEXT NOT NULL DEFAULT '',
	status            TEXT NOT NULL DEFAULT 'active',
	created_at        INTEGER NOT NULL,
	updated_at        INTEGER NOT NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_users_cedula ON users(cedula_number) WHERE cedula_number <> '';
CREATE UNIQUE INDEX IF NOT EXISTS idx_users_passport ON users(passport_number) WHERE passport_number <> '';
CREATE INDEX IF NOT EXISTS idx_users_name ON users(full_name COLLATE NOCASE);
CREATE UNIQUE INDEX IF NOT EXISTS idx_users_portal_token ON users(portal_token_hash) WHERE portal_token_hash <> '';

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
`

// migrations is the source of truth for schema changes. Append new versions;
// never edit or remove an entry that has been released.
var migrations = []migration{
	{version: 1, name: "esquema_inicial", apply: sqlMigration(baselineSchemaSQL)},
}

const maxBackups = 3

type appliedMigration struct {
	version int
	name    string
}

func (s *Store) migrate() error {
	ctx := context.Background()

	tables, err := s.tableNames(ctx)
	if err != nil {
		return err
	}
	migrationTableExists := tables["schema_migrations"]
	delete(tables, "schema_migrations")
	existingSchema := len(tables) > 0

	if !migrationTableExists {
		if existingSchema {
			ok, err := s.hasCurrentSchema(ctx)
			if err != nil {
				return err
			}
			if !ok {
				var version int
				_ = s.db.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&version)
				return fmt.Errorf("store: la base de datos usa un esquema antiguo (user_version=%d) no soportado; no se modificó. Si es una base de pruebas, elimina data.db", version)
			}
			if err := s.adoptBaseline(ctx); err != nil {
				return err
			}
			return nil
		}
		if _, err := s.db.ExecContext(ctx, migrationTableSQL); err != nil {
			return err
		}
	}

	applied, err := s.readAppliedMigrations(ctx)
	if err != nil {
		return err
	}
	pending, err := pendingMigrations(applied)
	if err != nil {
		return err
	}
	if len(pending) == 0 {
		return nil
	}

	if existingSchema {
		backup, err := s.backupDatabase()
		if err != nil {
			return fmt.Errorf("store: no se pudo crear la copia de seguridad antes de migrar: %w", err)
		}
		if backup != "" {
			log.Printf("store: copia de seguridad creada en %s", backup)
		}
	}

	for _, m := range pending {
		if err := s.applyMigration(ctx, m); err != nil {
			return err
		}
		log.Printf("store: migración %d (%s) aplicada", m.version, m.name)
	}
	return nil
}

func (s *Store) tableNames(ctx context.Context) (map[string]bool, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%'`)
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

// hasCurrentSchema identifies databases created before schema_migrations
// existed (0.2.0) so they can be adopted as migration 1 without touching
// their rows.
func (s *Store) hasCurrentSchema(ctx context.Context) (bool, error) {
	rows, err := s.db.QueryContext(ctx, `PRAGMA table_info(users)`)
	if err != nil {
		return false, err
	}
	defer rows.Close()

	columns := map[string]bool{}
	for rows.Next() {
		var cid, notNull, pk int
		var name, colType string
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &colType, &notNull, &dflt, &pk); err != nil {
			return false, err
		}
		columns[name] = true
	}
	if err := rows.Err(); err != nil {
		return false, err
	}
	return columns["portal_token_hash"] && columns["portal_token"], nil
}

func (s *Store) adoptBaseline(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, migrationTableSQL); err != nil {
		return err
	}
	first := migrations[0]
	if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations (version, name, applied_at) VALUES (?, ?, ?)`,
		first.version, first.name, time.Now().Unix()); err != nil {
		return err
	}
	// Leave the legacy PRAGMA at 0 so old binaries treat the database as
	// "version 0" instead of an unknown schema they would destroy.
	if _, err := tx.ExecContext(ctx, `PRAGMA user_version = 0`); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	log.Printf("store: base existente adoptada como migración %d (%s)", first.version, first.name)
	return nil
}

// AppliedMigration is one row of schema_migrations shown in history and
// used by tests to verify incremental upgrades.
type AppliedMigration struct {
	Version   int
	Name      string
	AppliedAt int64
}

// ListAppliedMigrations returns the schema migration history in order.
func (s *Store) ListAppliedMigrations() ([]AppliedMigration, error) {
	rows, err := s.db.Query(`SELECT version, name, applied_at FROM schema_migrations ORDER BY version ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]AppliedMigration, 0)
	for rows.Next() {
		var item AppliedMigration
		if err := rows.Scan(&item.Version, &item.Name, &item.AppliedAt); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Store) readAppliedMigrations(ctx context.Context) ([]appliedMigration, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT version, name FROM schema_migrations ORDER BY version ASC`)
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

func pendingMigrations(applied []appliedMigration) ([]migration, error) {
	known := make(map[int]migration, len(migrations))
	for _, m := range migrations {
		known[m.version] = m
	}
	for _, item := range applied {
		m, ok := known[item.version]
		if !ok {
			return nil, fmt.Errorf("store: la base de datos tiene la migración %d (%s), más nueva que esta versión de la aplicación; actualiza la app", item.version, item.name)
		}
		if m.name != item.name {
			return nil, fmt.Errorf("store: la migración %d está registrada como %q pero la aplicación espera %q", item.version, item.name, m.name)
		}
	}
	if len(applied) > len(migrations) {
		return nil, fmt.Errorf("store: la base de datos tiene más migraciones de las conocidas por esta versión de la aplicación")
	}
	for i, item := range applied {
		expected := migrations[i]
		if item.version != expected.version || item.name != expected.name {
			return nil, fmt.Errorf("store: migraciones aplicadas inconsistentes: se esperaba %d (%s) y se encontró %d (%s)",
				expected.version, expected.name, item.version, item.name)
		}
	}
	return migrations[len(applied):], nil
}

func (s *Store) applyMigration(ctx context.Context, m migration) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if err := m.apply(ctx, tx); err != nil {
		return fmt.Errorf("store: migración %d (%s) falló: %w", m.version, m.name, err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations (version, name, applied_at) VALUES (?, ?, ?)`,
		m.version, m.name, time.Now().Unix()); err != nil {
		return fmt.Errorf("store: no se pudo registrar la migración %d: %w", m.version, err)
	}
	return tx.Commit()
}

// backupDatabase writes a consistent SQLite snapshot next to the database
// using VACUUM INTO and keeps the newest maxBackups snapshots.
func (s *Store) backupDatabase() (string, error) {
	if s.path == "" {
		return "", nil
	}
	stamp := time.Now().Format("20060102-150405")
	dest := s.path + ".bak-" + stamp
	for i := 2; ; i++ {
		if _, err := os.Stat(dest); os.IsNotExist(err) {
			break
		}
		dest = fmt.Sprintf("%s.bak-%s-%d", s.path, stamp, i)
	}
	quoted := strings.ReplaceAll(dest, "'", "''")
	if _, err := s.db.Exec(`VACUUM INTO '` + quoted + `'`); err != nil {
		return "", err
	}
	s.pruneBackups()
	return dest, nil
}

func (s *Store) pruneBackups() {
	if s.path == "" {
		return
	}
	matches, err := filepath.Glob(s.path + ".bak-*")
	if err != nil || len(matches) <= maxBackups {
		return
	}
	sort.Sort(sort.Reverse(sort.StringSlice(matches)))
	for _, old := range matches[maxBackups:] {
		_ = os.Remove(old)
	}
}
