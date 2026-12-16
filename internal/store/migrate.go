package store

import (
	"database/sql"
	"log"
)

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
