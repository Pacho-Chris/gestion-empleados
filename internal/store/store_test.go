package store

import (
	"database/sql"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/Pacho-Chris/gestion-empleados/internal/auth"
	"github.com/Pacho-Chris/gestion-empleados/internal/model"
)

func TestOpenRecreatesOlderSchema(t *testing.T) {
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
			full_name TEXT NOT NULL DEFAULT '',
			password_hash TEXT NOT NULL
		);
		INSERT INTO users (username, full_name, password_hash) VALUES ('viejo', 'Viejo', 'x');
		PRAGMA user_version = 6;
	`); err != nil {
		t.Fatal(err)
	}
	_ = legacy.Close()

	st, err := Open(path)
	if err != nil {
		t.Fatalf("Open should recreate older schemas: %v", err)
	}
	defer st.Close()

	if users, err := st.ListUsers(); err != nil || len(users) != 0 {
		t.Fatalf("legacy rows should be gone: %+v, err = %v", users, err)
	}
	var version int
	if err := st.db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil || version != schemaVersion {
		t.Fatalf("schema version = %d, err = %v", version, err)
	}
	user, err := st.CreateUser(NewUser{Username: "nuevo", FullName: "Nuevo Empleado", CedulaNumber: "0102030405"})
	if err != nil {
		t.Fatal(err)
	}
	if user.FullName != "Nuevo Empleado" {
		t.Fatalf("created user = %+v", user)
	}
}

func TestOpenKeepsCurrentSchemaAndTokens(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "data.db")

	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	user, err := st.CreateUser(NewUser{Username: "existente", FullName: "Empleado Existente", CedulaNumber: "0101010101"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateDependent(user.ID, NewDependent{FullName: "Carga Existente", Relationship: model.RelationshipChild}); err != nil {
		t.Fatal(err)
	}
	before, err := st.ListPortalLinks()
	if err != nil || len(before) != 1 {
		t.Fatalf("links before reopen = %+v, err = %v", before, err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := Open(path)
	if err != nil {
		t.Fatalf("Open should keep current schema: %v", err)
	}
	defer reopened.Close()
	if _, err := reopened.GetUser(user.ID); err != nil {
		t.Fatalf("existing user was lost: %v", err)
	}
	list, err := reopened.ListDependents(user.ID)
	if err != nil || len(list) != 1 || list[0].FullName != "Carga Existente" {
		t.Fatalf("existing dependents = %+v, err = %v", list, err)
	}
	after, err := reopened.ListPortalLinks()
	if err != nil || len(after) != 1 || after[0].Token != before[0].Token {
		t.Fatalf("portal token changed after reopen: before=%+v after=%+v err=%v", before, after, err)
	}
}

func TestPortalTokenLookupAndRegeneration(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	user, err := st.CreateUser(NewUser{Username: "ana", FullName: "Ana Pérez", Phone: "0999999999"})
	if err != nil {
		t.Fatal(err)
	}
	links, err := st.ListPortalLinks()
	if err != nil || len(links) != 1 {
		t.Fatalf("links = %+v, err = %v", links, err)
	}
	first := links[0]
	if first.UserID != user.ID || !auth.ValidPortalToken(first.Token) {
		t.Fatalf("unexpected link: %+v", first)
	}
	access, err := st.GetPortalAccess(auth.HashToken(first.Token))
	if err != nil || access.UserID != user.ID || access.Username != "ana" {
		t.Fatalf("access = %+v, err = %v", access, err)
	}
	if _, err := st.GetPortalAccess(""); err == nil {
		t.Fatal("empty hash should not resolve a user")
	}
	if _, err := st.GetPortalAccess(auth.HashToken("00000000000000000000000000000000")); err == nil {
		t.Fatal("unknown token should not resolve a user")
	}

	next := "0123456789abcdef0123456789abcdef"
	if err := st.SetPortalToken(user.ID, next, auth.HashToken(next)); err != nil {
		t.Fatal(err)
	}
	if _, err := st.GetPortalAccess(auth.HashToken(first.Token)); err == nil {
		t.Fatal("old token should stop working after regeneration")
	}
	access, err = st.GetPortalAccess(auth.HashToken(next))
	if err != nil || access.UserID != user.ID {
		t.Fatalf("new token access = %+v, err = %v", access, err)
	}
	if err := st.SetPortalToken(99999, next, auth.HashToken(next)); err != ErrNotFound {
		t.Fatalf("unknown user error = %v, want ErrNotFound", err)
	}
}
