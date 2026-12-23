package service

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/Pacho-Chris/gestion-empleados/internal/backup"
	"github.com/Pacho-Chris/gestion-empleados/internal/model"
	"github.com/Pacho-Chris/gestion-empleados/internal/storage"
	"github.com/Pacho-Chris/gestion-empleados/internal/store"
)

const maxReportedIssueFiles = 200

// BackupService exposes manual zip backups, restore preparation and integrity
// checks to the admin UI.
type BackupService struct {
	store             *store.Store
	storage           *storage.Storage
	dataDir           string
	appVersion        string
	onRestorePrepared func()
}

func NewBackupService(st *store.Store, stg *storage.Storage, dataDir, appVersion string, onRestorePrepared func()) *BackupService {
	return &BackupService{
		store:             st,
		storage:           stg,
		dataDir:           dataDir,
		appVersion:        appVersion,
		onRestorePrepared: onRestorePrepared,
	}
}

// CreateBackup asks for a destination file and writes a zip archive with a
// consistent database snapshot, every uploaded document and a manifest.
func (s *BackupService) CreateBackup() (model.BackupInfo, error) {
	defaultName := "respaldo-gestion-empleados-" + time.Now().Format("2006-01-02_150405") + ".zip"
	dest, err := application.Get().Dialog.SaveFile().
		SetFilename(defaultName).
		AddFilter("Respaldo (*.zip)", "*.zip").
		PromptForSingleSelection()
	if err != nil {
		return model.BackupInfo{}, err
	}
	if dest == "" {
		return model.BackupInfo{}, nil
	}
	if filepath.Ext(dest) == "" {
		dest += ".zip"
	}
	info, err := s.createBackupTo(dest)
	if err != nil {
		return model.BackupInfo{}, err
	}
	_ = s.store.AddAudit("admin", "backup.create", "backup", fmt.Sprintf("%s · %d empleados, %d archivos", filepath.Base(dest), info.Employees, info.UploadFiles))
	return info, nil
}

func (s *BackupService) createBackupTo(dest string) (model.BackupInfo, error) {
	stats, err := s.store.DataStats()
	if err != nil {
		return model.BackupInfo{}, err
	}
	manifest, err := backup.Create(context.Background(), dest, backup.CreateOptions{
		AppVersion:  s.appVersion,
		UploadsRoot: s.storage.Root(),
		Stats:       stats,
		SnapshotTo:  s.store.SnapshotTo,
		Now:         time.Now(),
	})
	if err != nil {
		return model.BackupInfo{}, err
	}
	var size int64
	if stat, err := os.Stat(dest); err == nil {
		size = stat.Size()
	}
	uploadFiles := 0
	for _, file := range manifest.Files {
		if file.Path != backup.DatabaseEntry {
			uploadFiles++
		}
	}
	return model.BackupInfo{
		Path:          dest,
		Size:          size,
		FormatVersion: manifest.FormatVersion,
		AppVersion:    manifest.AppVersion,
		CreatedAt:     manifest.CreatedAt,
		Employees:     manifest.Employees,
		Dependents:    manifest.Dependents,
		Documents:     manifest.Documents,
		Roles:         manifest.Roles,
		UploadFiles:   uploadFiles,
	}, nil
}

// SelectBackupForRestore opens a file picker and validates the chosen archive
// without modifying any data. Path is empty when the user cancels.
func (s *BackupService) SelectBackupForRestore() (model.BackupInfo, error) {
	path, err := application.Get().Dialog.OpenFile().
		SetTitle("Selecciona un respaldo para restaurar").
		CanChooseFiles(true).
		CanChooseDirectories(false).
		AddFilter("Respaldo (*.zip)", "*.zip").
		PromptForSingleSelection()
	if err != nil {
		return model.BackupInfo{}, err
	}
	if strings.TrimSpace(path) == "" {
		return model.BackupInfo{}, nil
	}
	info, err := backup.Inspect(path)
	if err != nil {
		return model.BackupInfo{}, err
	}
	return s.toBackupInfo(path, info), nil
}

func (s *BackupService) toBackupInfo(path string, info backup.Inspection) model.BackupInfo {
	var size int64
	if stat, err := os.Stat(path); err == nil {
		size = stat.Size()
	}
	warnings := make([]string, 0, 2)
	if info.PendingMigrations > 0 {
		warnings = append(warnings, fmt.Sprintf("La base restaurada se actualizará con %d migración(es) pendiente(s) al iniciar la aplicación.", info.PendingMigrations))
	}
	if len(info.MissingFiles) > 0 {
		warnings = append(warnings, fmt.Sprintf("El respaldo no contiene %d archivo(s) referenciado(s) por la base de datos; esos documentos faltarán tras restaurar.", len(info.MissingFiles)))
	}
	manifest := info.Manifest
	return model.BackupInfo{
		Path:              path,
		Size:              size,
		FormatVersion:     manifest.FormatVersion,
		AppVersion:        manifest.AppVersion,
		CreatedAt:         manifest.CreatedAt,
		Employees:         manifest.Employees,
		Dependents:        manifest.Dependents,
		Documents:         manifest.Documents,
		Roles:             manifest.Roles,
		UploadFiles:       info.UploadFiles,
		Migrations:        info.Migrations,
		PendingMigrations: info.PendingMigrations,
		Warnings:          warnings,
	}
}

// RestoreBackup validates and stages the archive, creates a safety backup of
// the current data, marks the restore as pending and asks the application to
// close so the swap happens on the next startup before opening the database.
func (s *BackupService) RestoreBackup(path string) (model.RestoreResult, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return model.RestoreResult{}, fmt.Errorf("selecciona un archivo de respaldo")
	}
	if backup.PendingRestore(s.dataDir) {
		return model.RestoreResult{}, fmt.Errorf("ya hay una restauración pendiente; cierra y vuelve a abrir la aplicación")
	}
	if _, err := backup.StageRestore(path, s.dataDir); err != nil {
		return model.RestoreResult{}, err
	}
	cleanupStaging := true
	defer func() {
		if cleanupStaging {
			_ = os.RemoveAll(filepath.Join(s.dataDir, backup.StagingDirName))
		}
	}()

	backupsDir := filepath.Join(s.dataDir, backup.BackupsDirName)
	if err := os.MkdirAll(backupsDir, 0o700); err != nil {
		return model.RestoreResult{}, err
	}
	safetyPath := uniqueFilePath(backupsDir, "seguridad-pre-restauracion-"+time.Now().Format("20060102-150405")+".zip")
	if _, err := s.createBackupTo(safetyPath); err != nil {
		return model.RestoreResult{}, fmt.Errorf("no se pudo crear el respaldo de seguridad antes de restaurar: %w", err)
	}
	if err := backup.WriteRestoreMarker(s.dataDir, filepath.Base(path), filepath.Base(safetyPath)); err != nil {
		return model.RestoreResult{}, err
	}
	cleanupStaging = false
	if s.onRestorePrepared != nil {
		s.onRestorePrepared()
	}
	return model.RestoreResult{
		SafetyBackupPath: safetyPath,
		Source:           filepath.Base(path),
		Message:          "Restauración preparada. La aplicación se cerrará y aplicará los datos al volver a abrirla.",
	}, nil
}

func uniqueFilePath(dir, name string) string {
	dest := filepath.Join(dir, name)
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	for i := 1; ; i++ {
		if _, err := os.Stat(dest); os.IsNotExist(err) {
			return dest
		}
		dest = filepath.Join(dir, fmt.Sprintf("%s-%d%s", base, i, ext))
	}
}

// CheckIntegrity verifies the live database and compares its referenced
// stored files with the files present under uploads/.
func (s *BackupService) CheckIntegrity() (model.IntegrityReport, error) {
	live, err := s.store.InspectLive()
	if err != nil {
		return model.IntegrityReport{
			DatabaseOK:      false,
			DatabaseMessage: err.Error(),
		}, nil
	}
	refSet := make(map[string]bool, len(live.ReferencedUploads))
	for _, key := range live.ReferencedUploads {
		refSet[key] = true
	}
	diskSet := map[string]bool{}
	root := s.storage.Root()
	walkErr := filepath.WalkDir(root, func(current string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			if os.IsNotExist(walkErr) && current == root {
				return nil
			}
			return walkErr
		}
		if d.IsDir() || !d.Type().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(root, current)
		if err != nil {
			return err
		}
		diskSet[filepath.ToSlash(rel)] = true
		return nil
	})
	if walkErr != nil {
		return model.IntegrityReport{}, fmt.Errorf("no se pudieron revisar los documentos: %w", walkErr)
	}

	missing := make([]string, 0)
	for key := range refSet {
		if !diskSet[key] {
			missing = append(missing, key)
		}
	}
	orphans := make([]string, 0)
	for key := range diskSet {
		if !refSet[key] {
			orphans = append(orphans, key)
		}
	}
	sort.Strings(missing)
	sort.Strings(orphans)
	missingCount, orphanCount := len(missing), len(orphans)
	if len(missing) > maxReportedIssueFiles {
		missing = missing[:maxReportedIssueFiles]
	}
	if len(orphans) > maxReportedIssueFiles {
		orphans = orphans[:maxReportedIssueFiles]
	}
	return model.IntegrityReport{
		DatabaseOK:      true,
		DatabaseMessage: "Base de datos íntegra",
		Employees:       live.Stats.Employees,
		Dependents:      live.Stats.Dependents,
		Documents:       live.Stats.Documents,
		Roles:           live.Stats.Roles,
		ReferencedFiles: len(refSet),
		DiskFiles:       len(diskSet),
		MissingCount:    missingCount,
		OrphanCount:     orphanCount,
		MissingFiles:    missing,
		OrphanFiles:     orphans,
	}, nil
}
