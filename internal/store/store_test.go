package store

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/Pacho-Chris/gestion-empleados/internal/auth"
	"github.com/Pacho-Chris/gestion-empleados/internal/model"
)

func TestOpenFreshRecordsBaselineAndPersists(t *testing.T) {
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
	applied, err := st.ListAppliedMigrations()
	if err != nil || len(applied) != 1 || applied[0].Version != 1 || applied[0].Name != "esquema_inicial" {
		t.Fatalf("applied migrations = %+v, err = %v", applied, err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	if matches, _ := filepath.Glob(path + ".bak-*"); len(matches) != 0 {
		t.Fatalf("fresh database should not create backups: %v", matches)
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
	applied, err = reopened.ListAppliedMigrations()
	if err != nil || len(applied) != 1 {
		t.Fatalf("reopen changed migrations: %+v, err = %v", applied, err)
	}
}

func TestOpenRejectsOlderSchemaWithoutModifying(t *testing.T) {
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
	if err == nil {
		_ = st.Close()
		t.Fatal("Open should reject older schemas instead of recreating them")
	}
	if !strings.Contains(err.Error(), "esquema antiguo") {
		t.Fatalf("unexpected error: %v", err)
	}

	raw, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	var count int
	if err := raw.QueryRow(`SELECT COUNT(*) FROM users WHERE username = 'viejo'`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("legacy data was modified: count=%d err=%v", count, err)
	}
	var version int
	if err := raw.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil || version != 6 {
		t.Fatalf("user_version was modified: %d err=%v", version, err)
	}
	var migrationTables int
	if err := raw.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'schema_migrations'`).Scan(&migrationTables); err != nil || migrationTables != 0 {
		t.Fatalf("legacy database should not get a migrations table: count=%d err=%v", migrationTables, err)
	}
}

func TestOpenAdoptsCurrentLegacySchema(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "data.db")

	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	user, err := st.CreateUser(NewUser{Username: "adoptado", FullName: "Usuario Adoptado"})
	if err != nil {
		t.Fatal(err)
	}
	links, err := st.ListPortalLinks()
	if err != nil || len(links) != 1 {
		t.Fatalf("links = %+v, err = %v", links, err)
	}
	token := links[0].Token
	if _, err := st.db.Exec(`DROP TABLE schema_migrations`); err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.Exec(`PRAGMA user_version = 7`); err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	adopted, err := Open(path)
	if err != nil {
		t.Fatalf("Open should adopt the current pre-migrations schema: %v", err)
	}
	defer adopted.Close()
	if _, err := adopted.GetUser(user.ID); err != nil {
		t.Fatalf("existing user was lost: %v", err)
	}
	after, err := adopted.ListPortalLinks()
	if err != nil || len(after) != 1 || after[0].Token != token {
		t.Fatalf("existing token changed: before=%q after=%+v err=%v", token, after, err)
	}
	applied, err := adopted.ListAppliedMigrations()
	if err != nil || len(applied) != 1 || applied[0].Version != 1 {
		t.Fatalf("adopted migrations = %+v, err = %v", applied, err)
	}
	var legacyVersion int
	if err := adopted.db.QueryRow(`PRAGMA user_version`).Scan(&legacyVersion); err != nil || legacyVersion != 0 {
		t.Fatalf("legacy user_version should be reset to 0, got %d err=%v", legacyVersion, err)
	}
}

func TestPendingMigrationAppliesRegistersAndBacksUpData(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "data.db")

	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	user, err := st.CreateUser(NewUser{Username: "migrado", FullName: "Usuario Migrado"})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	original := append([]migration(nil), migrations...)
	defer func() { migrations = original }()
	migrations = append(migrations, migration{
		version: 2,
		name:    "prueba_columna_nueva",
		apply:   sqlMigration(`ALTER TABLE users ADD COLUMN prueba TEXT NOT NULL DEFAULT ''; UPDATE users SET prueba = 'ok';`),
	})

	migrated, err := Open(path)
	if err != nil {
		t.Fatalf("Open should apply pending migrations: %v", err)
	}
	applied, err := migrated.ListAppliedMigrations()
	if err != nil || len(applied) != 2 || applied[1].Version != 2 || applied[1].Name != "prueba_columna_nueva" {
		t.Fatalf("applied migrations = %+v, err = %v", applied, err)
	}
	var value string
	if err := migrated.db.QueryRow(`SELECT prueba FROM users WHERE id = ?`, user.ID).Scan(&value); err != nil || value != "ok" {
		t.Fatalf("migration did not preserve/update user: value=%q err=%v", value, err)
	}

	backups, _ := filepath.Glob(path + ".bak-*")
	if len(backups) != 1 {
		t.Fatalf("expected one backup before pending migration, got %v", backups)
	}
	raw, err := sql.Open("sqlite", "file:"+backups[0])
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	var backupUsers int
	if err := raw.QueryRow(`SELECT COUNT(*) FROM users WHERE id = ?`, user.ID).Scan(&backupUsers); err != nil || backupUsers != 1 {
		t.Fatalf("backup should contain pre-migration data: count=%d err=%v", backupUsers, err)
	}
	var backupHasColumn int
	if err := raw.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('users') WHERE name = 'prueba'`).Scan(&backupHasColumn); err != nil || backupHasColumn != 0 {
		t.Fatalf("backup should be from before the migration: count=%d err=%v", backupHasColumn, err)
	}
	if err := migrated.Close(); err != nil {
		t.Fatal(err)
	}

	// Reopening does not reapply or create another backup.
	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	applied, _ = reopened.ListAppliedMigrations()
	if len(applied) != 2 {
		t.Fatalf("pending migration was reapplied: %+v", applied)
	}
	backups, _ = filepath.Glob(path + ".bak-*")
	if len(backups) != 1 {
		t.Fatalf("unexpected extra backups: %v", backups)
	}
}

func TestMigrationBackupRetention(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "data.db")
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	for _, suffix := range []string{"20260101-000000", "20260102-000000", "20260103-000000", "20260104-000000"} {
		if err := os.WriteFile(path+".bak-"+suffix, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	st.pruneBackups()
	backups, _ := filepath.Glob(path + ".bak-*")
	if len(backups) != maxBackups {
		t.Fatalf("backups after prune = %v, want %d", backups, maxBackups)
	}
}

func TestFutureMigrationRejectedWithoutModifying(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "data.db")

	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	user, err := st.CreateUser(NewUser{Username: "futuro", FullName: "Usuario Futuro"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.Exec(`INSERT INTO schema_migrations (version, name, applied_at) VALUES (999, 'migracion_futura', 1)`); err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	if future, err := Open(path); err == nil {
		_ = future.Close()
		t.Fatal("Open should reject databases with newer migrations")
	} else if !strings.Contains(err.Error(), "más nueva") {
		t.Fatalf("unexpected error: %v", err)
	}

	raw, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	var count int
	if err := raw.QueryRow(`SELECT COUNT(*) FROM users WHERE id = ?`, user.ID).Scan(&count); err != nil || count != 1 {
		t.Fatalf("database was modified on newer migration: count=%d err=%v", count, err)
	}
	if matches, _ := filepath.Glob(path + ".bak-*"); len(matches) != 0 {
		t.Fatalf("newer migration should be rejected before backup: %v", matches)
	}
}

func TestMigrationNameMismatchRejected(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "data.db")
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.Exec(`UPDATE schema_migrations SET name = 'otro_nombre' WHERE version = 1`); err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(path); err == nil || !strings.Contains(err.Error(), "registrada como") {
		t.Fatalf("expected name mismatch error, got %v", err)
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
