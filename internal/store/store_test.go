package store

import (
	"database/sql"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

func TestOpenPreservesVersion3Schema(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "data.db")

	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	user, err := st.CreateUser(NewUser{
		Username:     "existente",
		FullName:     "Empleado Existente",
		CedulaNumber: "0101010101",
		PasswordHash: "x",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateDependent(user.ID, NewDependent{FullName: "Carga Existente", Relationship: "Hijo/a"}); err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	legacy, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := legacy.Exec(`DROP TABLE employee_roles; DROP TABLE dependent_documents; PRAGMA user_version = 3;`); err != nil {
		t.Fatal(err)
	}
	_ = legacy.Close()

	reopened, err := Open(path)
	if err != nil {
		t.Fatalf("Open should migrate v3 in place: %v", err)
	}
	defer reopened.Close()
	if _, err := reopened.GetUser(user.ID); err != nil {
		t.Fatalf("existing user was lost: %v", err)
	}
	list, err := reopened.ListDependents(user.ID)
	if err != nil || len(list) != 1 || list[0].FullName != "Carga Existente" {
		t.Fatalf("existing dependents = %+v, err = %v", list, err)
	}
	var version int
	if err := reopened.db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil || version != schemaVersion {
		t.Fatalf("schema version = %d, err = %v", version, err)
	}
}

func TestOpenMigratesVersion5DependentDocumentColumns(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "data.db")
	legacy, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := legacy.Exec(`
		CREATE TABLE dependent_documents (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			dependent_id INTEGER NOT NULL,
			user_id INTEGER NOT NULL,
			doc_type TEXT NOT NULL DEFAULT '',
			stored_name TEXT NOT NULL,
			original_name TEXT NOT NULL,
			mime TEXT NOT NULL DEFAULT 'application/octet-stream',
			size INTEGER NOT NULL,
			sha256 TEXT NOT NULL,
			source TEXT NOT NULL DEFAULT 'portal',
			review_status TEXT NOT NULL DEFAULT 'pending',
			review_note TEXT NOT NULL DEFAULT '',
			reviewed_at INTEGER NOT NULL DEFAULT 0,
			uploaded_at INTEGER NOT NULL,
			superseded_at INTEGER NOT NULL DEFAULT 0
		);
		PRAGMA user_version = 5;
	`); err != nil {
		t.Fatal(err)
	}
	_ = legacy.Close()

	st, err := Open(path)
	if err != nil {
		t.Fatalf("Open should migrate v5 in place: %v", err)
	}
	defer st.Close()
	var version int
	if err := st.db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil || version != schemaVersion {
		t.Fatalf("schema version = %d, err = %v", version, err)
	}
	rows, err := st.db.Query(`PRAGMA table_info(dependent_documents)`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	cols := map[string]bool{}
	for rows.Next() {
		var cid, notNull, pk int
		var name, colType string
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &colType, &notNull, &dflt, &pk); err != nil {
			t.Fatal(err)
		}
		cols[name] = true
	}
	for _, col := range []string{"back_stored_name", "back_original_name", "back_mime", "back_size", "back_sha256"} {
		if !cols[col] {
			t.Fatalf("missing migrated column %q", col)
		}
	}
}

func TestOpenRecreatesLegacySchema(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "data.db")

	legacy, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := legacy.Exec(`
		CREATE TABLE users (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			username TEXT NOT NULL UNIQUE,
			first_name TEXT NOT NULL DEFAULT '',
			last_name TEXT NOT NULL DEFAULT '',
			password_hash TEXT NOT NULL
		);
		INSERT INTO users (username, first_name, last_name, password_hash) VALUES ('viejo', 'Viejo', 'Dato', 'x');
		PRAGMA user_version = 1;
	`); err != nil {
		t.Fatal(err)
	}
	_ = legacy.Close()

	st, err := Open(path)
	if err != nil {
		t.Fatalf("Open should recreate the legacy schema: %v", err)
	}
	defer st.Close()

	if users, err := st.ListUsers(); err != nil || len(users) != 0 {
		t.Fatalf("legacy rows should be gone: %+v, err = %v", users, err)
	}
	user, err := st.CreateUser(NewUser{Username: "nuevo", FullName: "Nuevo Empleado", PasswordHash: "x"})
	if err != nil {
		t.Fatal(err)
	}
	if user.FullName != "Nuevo Empleado" {
		t.Fatalf("created user = %+v", user)
	}
}
