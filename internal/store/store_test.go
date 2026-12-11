package store

import (
	"database/sql"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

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
