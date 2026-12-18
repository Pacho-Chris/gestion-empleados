package service

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/Pacho-Chris/gestion-empleados/internal/backup"
	"github.com/Pacho-Chris/gestion-empleados/internal/model"
	"github.com/Pacho-Chris/gestion-empleados/internal/storage"
	"github.com/Pacho-Chris/gestion-empleados/internal/store"
)

func TestBackupRestoreSafetyBackupAndIntegrityReport(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	stg, err := storage.New(filepath.Join(dir, "uploads"))
	if err != nil {
		t.Fatal(err)
	}
	svc := &BackupService{store: st, storage: stg, dataDir: dir, appVersion: "test"}

	first, err := st.CreateUser(store.NewUser{Username: "primero", FullName: "Primero Original"})
	if err != nil {
		t.Fatal(err)
	}
	content := []byte("%PDF-1.4 contenido")
	stored, hash, size, err := stg.Save(first.ID, content)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateFile(first.ID, "passport", stored, "pasaporte.pdf", "application/pdf", hash, size, "admin", model.ReviewApproved); err != nil {
		t.Fatal(err)
	}

	archive := filepath.Join(dir, "respaldo.zip")
	info, err := svc.createBackupTo(archive)
	if err != nil {
		t.Fatalf("createBackupTo: %v", err)
	}
	if info.Employees != 1 || info.UploadFiles != 1 || info.Size <= 0 {
		t.Fatalf("unexpected backup info: %+v", info)
	}

	if _, err := st.CreateUser(store.NewUser{Username: "segundo", FullName: "Segundo Posterior"}); err != nil {
		t.Fatal(err)
	}
	result, err := svc.RestoreBackup(archive)
	if err != nil {
		t.Fatalf("RestoreBackup: %v", err)
	}
	if result.Source != "respaldo.zip" || result.SafetyBackupPath == "" {
		t.Fatalf("unexpected restore result: %+v", result)
	}
	if _, err := os.Stat(result.SafetyBackupPath); err != nil {
		t.Fatalf("safety backup missing: %v", err)
	}
	if filepath.Dir(result.SafetyBackupPath) != filepath.Join(dir, backup.BackupsDirName) {
		t.Fatalf("safety backup path = %s", result.SafetyBackupPath)
	}
	if !backup.PendingRestore(dir) {
		t.Fatal("restore marker should be pending")
	}
	safety, err := backup.Inspect(result.SafetyBackupPath)
	if err != nil {
		t.Fatalf("inspect safety backup: %v", err)
	}
	if safety.Manifest.Employees != 2 {
		t.Fatalf("safety backup should contain both users, got %d", safety.Manifest.Employees)
	}

	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	marker, applied, err := backup.ApplyPendingRestore(dir)
	if err != nil || !applied {
		t.Fatalf("ApplyPendingRestore applied=%v err=%v", applied, err)
	}
	if marker.Source != "respaldo.zip" || marker.SafetyBackup != filepath.Base(result.SafetyBackupPath) {
		t.Fatalf("unexpected marker: %+v", marker)
	}

	reopened, err := store.Open(filepath.Join(dir, "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	users, err := reopened.ListUsers()
	if err != nil {
		t.Fatal(err)
	}
	if len(users) != 1 || users[0].Username != "primero" {
		t.Fatalf("restored users = %+v", users)
	}

	checked := &BackupService{store: reopened, storage: stg, dataDir: dir, appVersion: "test"}
	report, err := checked.CheckIntegrity()
	if err != nil {
		t.Fatal(err)
	}
	if !report.DatabaseOK || report.MissingCount != 0 || report.OrphanCount != 0 || report.ReferencedFiles != 1 || report.DiskFiles != 1 {
		t.Fatalf("unexpected clean integrity report: %+v", report)
	}

	key := fmt.Sprintf("%d/%s", first.ID, stored)
	if err := os.Remove(filepath.Join(stg.Root(), fmt.Sprintf("%d", first.ID), stored)); err != nil {
		t.Fatal(err)
	}
	report, err = checked.CheckIntegrity()
	if err != nil {
		t.Fatal(err)
	}
	if report.MissingCount != 1 || len(report.MissingFiles) != 1 || report.MissingFiles[0] != key {
		t.Fatalf("expected missing file %s, got %+v", key, report)
	}

	orphanDir := filepath.Join(stg.Root(), "999")
	if err := os.MkdirAll(orphanDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(orphanDir, "huerfano.pdf"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	report, err = checked.CheckIntegrity()
	if err != nil {
		t.Fatal(err)
	}
	if report.OrphanCount != 1 || len(report.OrphanFiles) != 1 || report.OrphanFiles[0] != "999/huerfano.pdf" {
		t.Fatalf("expected orphan file, got %+v", report)
	}
}
