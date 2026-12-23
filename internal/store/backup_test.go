package store

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSnapshotToAndInspectDatabaseFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "data.db")
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateUser(NewUser{Username: "snapshot", FullName: "Usuario Snapshot"}); err != nil {
		t.Fatal(err)
	}
	snapshot := filepath.Join(dir, "copia.db")
	if err := st.SnapshotTo(context.Background(), snapshot); err != nil {
		t.Fatalf("SnapshotTo: %v", err)
	}
	if err := st.SnapshotTo(context.Background(), snapshot); err == nil {
		t.Fatal("SnapshotTo should refuse to overwrite an existing destination")
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	info, err := InspectDatabaseFile(snapshot)
	if err != nil {
		t.Fatalf("InspectDatabaseFile: %v", err)
	}
	if info.Stats.Employees != 1 || info.MigrationCount != 1 || info.PendingMigrations != 0 {
		t.Fatalf("unexpected inspection: %+v", info)
	}
}

func TestInspectDatabaseFileRejectsFutureMigration(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "data.db")
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	raw, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec(`INSERT INTO schema_migrations (version, name, applied_at) VALUES (999, 'futura', 1)`); err != nil {
		t.Fatal(err)
	}
	_ = raw.Close()

	if _, err := InspectDatabaseFile(path); err == nil || !strings.Contains(err.Error(), "más nueva") {
		t.Fatalf("expected future migration rejection, got %v", err)
	}
}

func TestInspectDatabaseFileRejectsLegacyWithoutMigrations(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "legacy.db")
	raw, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec(`CREATE TABLE users (id INTEGER PRIMARY KEY)`); err != nil {
		t.Fatal(err)
	}
	_ = raw.Close()
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	if _, err := InspectDatabaseFile(path); err == nil || !strings.Contains(err.Error(), "schema_migrations") {
		t.Fatalf("expected missing migrations table error, got %v", err)
	}
}
