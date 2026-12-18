package backup

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Pacho-Chris/gestion-empleados/internal/model"
	"github.com/Pacho-Chris/gestion-empleados/internal/storage"
	"github.com/Pacho-Chris/gestion-empleados/internal/store"
)

type sourceFixture struct {
	dir     string
	store   *store.Store
	storage *storage.Storage
	user    model.User
}

func newSourceFixture(t *testing.T) sourceFixture {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	stg, err := storage.New(filepath.Join(dir, "uploads"))
	if err != nil {
		t.Fatal(err)
	}
	user, err := st.CreateUser(store.NewUser{Username: "origen", FullName: "Empleado Origen", CedulaNumber: "0101010101"})
	if err != nil {
		t.Fatal(err)
	}
	data := []byte("%PDF-1.4 documento de prueba")
	stored, hash, size, err := stg.Save(user.ID, data)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateFile(user.ID, "cedula_front", stored, "cedula.pdf", "application/pdf", hash, size, "admin", model.ReviewApproved); err != nil {
		t.Fatal(err)
	}
	return sourceFixture{dir: dir, store: st, storage: stg, user: user}
}

func createTestBackup(t *testing.T, fx sourceFixture, dest string) Manifest {
	t.Helper()
	stats, err := fx.store.DataStats()
	if err != nil {
		t.Fatal(err)
	}
	manifest, err := Create(context.Background(), dest, CreateOptions{
		AppVersion:  "test-1.0",
		UploadsRoot: fx.storage.Root(),
		Stats:       stats,
		SnapshotTo:  fx.store.SnapshotTo,
		Now:         time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	return manifest
}

func TestCreateAndInspectBackup(t *testing.T) {
	fx := newSourceFixture(t)
	archive := filepath.Join(fx.dir, "respaldo.zip")

	manifest := createTestBackup(t, fx, archive)
	if manifest.FormatVersion != FormatVersion || manifest.AppVersion != "test-1.0" {
		t.Fatalf("unexpected manifest header: %+v", manifest)
	}
	if manifest.CreatedAt != "2026-12-18T12:00:00Z" || manifest.Employees != 1 || manifest.Documents != 1 {
		t.Fatalf("unexpected manifest counts: %+v", manifest)
	}
	if len(manifest.Files) != 2 {
		t.Fatalf("expected database + one file, got %+v", manifest.Files)
	}

	info, err := Inspect(archive)
	if err != nil {
		t.Fatalf("Inspect: %v", err)
	}
	if info.Migrations != 1 || info.PendingMigrations != 0 || info.UploadFiles != 1 || info.ReferencedFiles != 1 {
		t.Fatalf("unexpected inspection: %+v", info)
	}
	if len(info.MissingFiles) != 0 {
		t.Fatalf("unexpected missing files: %+v", info.MissingFiles)
	}
}

func TestInspectRejectsTamperedArchive(t *testing.T) {
	fx := newSourceFixture(t)
	archive := filepath.Join(fx.dir, "respaldo.zip")
	manifest := createTestBackup(t, fx, archive)
	bad := filepath.Join(fx.dir, "alterado.zip")

	zr, err := zip.OpenReader(archive)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	out, err := os.Create(bad)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(out)
	var uploadName string
	for _, file := range manifest.Files {
		if file.Path != DatabaseEntry {
			uploadName = file.Path
		}
	}
	for _, file := range zr.File {
		rc, err := file.Open()
		if err != nil {
			t.Fatal(err)
		}
		var buf bytes.Buffer
		if _, err := buf.ReadFrom(rc); err != nil {
			rc.Close()
			t.Fatal(err)
		}
		rc.Close()
		if file.Name == uploadName {
			buf.Bytes()[0] ^= 0xFF
		}
		w, err := zw.Create(file.Name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(buf.Bytes()); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}

	if _, err := Inspect(bad); err == nil || !strings.Contains(err.Error(), "no coincide") {
		t.Fatalf("tampered archive should fail hash verification, got %v", err)
	}
}

func TestInspectRejectsPathTraversal(t *testing.T) {
	dir := t.TempDir()
	archive := filepath.Join(dir, "malicioso.zip")
	f, err := os.Create(archive)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, err := zw.Create("uploads/../fuera.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("x")); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := Inspect(archive); err == nil || !strings.Contains(err.Error(), "no permitida") {
		t.Fatalf("path traversal should be rejected, got %v", err)
	}
}

func TestInspectRejectsFutureMigration(t *testing.T) {
	fx := newSourceFixture(t)
	futureDB := filepath.Join(fx.dir, "futura.db")
	if err := fx.store.SnapshotTo(context.Background(), futureDB); err != nil {
		t.Fatal(err)
	}
	raw, err := sql.Open("sqlite", "file:"+futureDB)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec(`INSERT INTO schema_migrations (version, name, applied_at) VALUES (999, 'migracion_futura', 1)`); err != nil {
		t.Fatal(err)
	}
	if err := raw.Close(); err != nil {
		t.Fatal(err)
	}
	dbBytes, err := os.ReadFile(futureDB)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(dbBytes)
	manifest := Manifest{
		FormatVersion: FormatVersion,
		AppVersion:    "test-1.0",
		CreatedAt:     time.Now().UTC().Format(time.RFC3339),
		Employees:     1,
		Files: []ManifestFile{{
			Path:   DatabaseEntry,
			Size:   int64(len(dbBytes)),
			SHA256: hex.EncodeToString(sum[:]),
		}},
	}
	archive := filepath.Join(fx.dir, "futuro.zip")
	f, err := os.Create(archive)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, err := zw.Create(DatabaseEntry)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(dbBytes); err != nil {
		t.Fatal(err)
	}
	mw, err := zw.Create(ManifestEntry)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.NewEncoder(mw).Encode(manifest); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := Inspect(archive); err == nil || !strings.Contains(err.Error(), "más nueva") {
		t.Fatalf("future migrations should be rejected, got %v", err)
	}
}

func TestStageAndApplyRestoreReplacesDataAndCleansStaging(t *testing.T) {
	source := newSourceFixture(t)
	archive := filepath.Join(source.dir, "respaldo.zip")
	createTestBackup(t, source, archive)
	if err := source.store.Close(); err != nil {
		t.Fatal(err)
	}

	targetDir := t.TempDir()
	target, err := store.Open(filepath.Join(targetDir, "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := target.CreateUser(store.NewUser{Username: "viejo", FullName: "Dato Anterior"}); err != nil {
		t.Fatal(err)
	}
	if err := target.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(targetDir, "uploads", "1"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(targetDir, "uploads", "1", "viejo.jpg"), []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}

	info, err := StageRestore(archive, targetDir)
	if err != nil {
		t.Fatalf("StageRestore: %v", err)
	}
	if info.UploadFiles != 1 || len(info.MissingFiles) != 0 {
		t.Fatalf("unexpected staged inspection: %+v", info)
	}
	if err := WriteRestoreMarker(targetDir, filepath.Base(archive), ""); err != nil {
		t.Fatal(err)
	}
	marker, applied, err := ApplyPendingRestore(targetDir)
	if err != nil || !applied {
		t.Fatalf("ApplyPendingRestore applied=%v err=%v", applied, err)
	}
	if marker.Source != filepath.Base(archive) {
		t.Fatalf("marker = %+v", marker)
	}
	if PendingRestore(targetDir) {
		t.Fatal("marker should be removed after restore")
	}
	if _, err := os.Stat(filepath.Join(targetDir, StagingDirName)); !os.IsNotExist(err) {
		t.Fatalf("staging directory should be removed, err=%v", err)
	}

	restored, err := store.Open(filepath.Join(targetDir, "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	users, err := restored.ListUsers()
	if err != nil {
		t.Fatal(err)
	}
	if len(users) != 1 || users[0].Username != "origen" {
		t.Fatalf("restored users = %+v", users)
	}
	if _, err := os.Stat(filepath.Join(targetDir, "uploads", "1", "viejo.jpg")); !os.IsNotExist(err) {
		t.Fatalf("old upload should not remain, err=%v", err)
	}
	entries, err := os.ReadDir(filepath.Join(targetDir, "uploads", "1"))
	if err != nil || len(entries) != 1 {
		t.Fatalf("restored upload entries=%v err=%v", entries, err)
	}
}

func TestApplyPendingRestoreWithoutMarkerIsNoOp(t *testing.T) {
	dir := t.TempDir()
	if _, applied, err := ApplyPendingRestore(dir); err != nil || applied {
		t.Fatalf("expected no-op, applied=%v err=%v", applied, err)
	}
}
