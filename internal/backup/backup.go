// Package backup creates, validates and restores portable backups of the
// SQLite database and the uploads directory, and applies pending restores at
// startup before the database is opened.
package backup

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Pacho-Chris/gestion-empleados/internal/store"
)

const (
	FormatVersion = 1

	ManifestEntry = "manifest.json"
	DatabaseEntry = "data.db"
	UploadsPrefix = "uploads/"

	StagingDirName  = ".restore-staging"
	MarkerFileName  = ".restore-pending"
	BackupsDirName  = "backups"
	maxManifestSize = 16 << 20
)

// ManifestFile describes one stored file inside the archive.
type ManifestFile struct {
	Path   string `json:"path"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

// Manifest is written as manifest.json inside every backup archive.
type Manifest struct {
	FormatVersion int            `json:"formatVersion"`
	AppVersion    string         `json:"appVersion"`
	CreatedAt     string         `json:"createdAt"`
	Employees     int            `json:"employees"`
	Dependents    int            `json:"dependents"`
	Documents     int            `json:"documents"`
	Roles         int            `json:"roles"`
	Files         []ManifestFile `json:"files"`
}

// CreateOptions configures archive creation.
type CreateOptions struct {
	AppVersion  string
	UploadsRoot string
	Stats       store.DatabaseStats
	SnapshotTo  func(context.Context, string) error
	Now         time.Time
}

// Inspection is the validated content summary of a backup archive.
type Inspection struct {
	Manifest          Manifest
	Migrations        int
	PendingMigrations int
	UploadFiles       int
	ReferencedFiles   int
	MissingFiles      []string
}

// Create writes a zip archive with a consistent database snapshot and every
// file under uploadsRoot, plus a manifest with sizes and SHA-256 hashes.
func Create(ctx context.Context, dest string, opts CreateOptions) (Manifest, error) {
	dest = strings.TrimSpace(dest)
	if dest == "" {
		return Manifest{}, fmt.Errorf("ruta de respaldo vacía")
	}
	if opts.SnapshotTo == nil {
		return Manifest{}, fmt.Errorf("no se configuró la instantánea de la base de datos")
	}
	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}

	tmpDir, err := os.MkdirTemp("", "gestion-empleados-backup-*")
	if err != nil {
		return Manifest{}, err
	}
	defer os.RemoveAll(tmpDir)
	if err := os.Chmod(tmpDir, 0o700); err != nil {
		return Manifest{}, err
	}
	dbSnapshot := filepath.Join(tmpDir, DatabaseEntry)
	if err := opts.SnapshotTo(ctx, dbSnapshot); err != nil {
		return Manifest{}, fmt.Errorf("no se pudo copiar la base de datos: %w", err)
	}

	parent := filepath.Dir(dest)
	tmpFile, err := os.CreateTemp(parent, ".respaldo-*.tmp")
	if err != nil {
		return Manifest{}, fmt.Errorf("no se pudo crear el respaldo en %s: %w", parent, err)
	}
	tmpPath := tmpFile.Name()
	success := false
	defer func() {
		_ = tmpFile.Close()
		if !success {
			_ = os.Remove(tmpPath)
		}
	}()

	zw := zip.NewWriter(tmpFile)
	files := make([]ManifestFile, 0)
	dbEntry, err := addFileToZip(zw, DatabaseEntry, dbSnapshot)
	if err != nil {
		return Manifest{}, err
	}
	files = append(files, dbEntry)

	if strings.TrimSpace(opts.UploadsRoot) != "" {
		walkErr := filepath.WalkDir(opts.UploadsRoot, func(current string, d os.DirEntry, walkErr error) error {
			if walkErr != nil {
				if os.IsNotExist(walkErr) && current == opts.UploadsRoot {
					return nil
				}
				return walkErr
			}
			if d.IsDir() {
				return nil
			}
			if !d.Type().IsRegular() {
				return nil
			}
			rel, err := filepath.Rel(opts.UploadsRoot, current)
			if err != nil {
				return err
			}
			entryName := UploadsPrefix + filepath.ToSlash(rel)
			if !validEntryName(entryName) {
				return fmt.Errorf("ruta de archivo no permitida: %s", rel)
			}
			item, err := addFileToZip(zw, entryName, current)
			if err != nil {
				return err
			}
			files = append(files, item)
			return nil
		})
		if walkErr != nil {
			return Manifest{}, fmt.Errorf("no se pudieron incluir los documentos: %w", walkErr)
		}
	}
	sort.Slice(files, func(i, j int) bool {
		if files[i].Path == DatabaseEntry {
			return true
		}
		if files[j].Path == DatabaseEntry {
			return false
		}
		return files[i].Path < files[j].Path
	})

	manifest := Manifest{
		FormatVersion: FormatVersion,
		AppVersion:    opts.AppVersion,
		CreatedAt:     now.UTC().Format(time.RFC3339),
		Employees:     opts.Stats.Employees,
		Dependents:    opts.Stats.Dependents,
		Documents:     opts.Stats.Documents,
		Roles:         opts.Stats.Roles,
		Files:         files,
	}
	manifestWriter, err := zw.Create(ManifestEntry)
	if err != nil {
		return Manifest{}, err
	}
	encoder := json.NewEncoder(manifestWriter)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(manifest); err != nil {
		return Manifest{}, err
	}
	if err := zw.Close(); err != nil {
		return Manifest{}, err
	}
	if err := tmpFile.Close(); err != nil {
		return Manifest{}, err
	}
	if err := os.Chmod(tmpPath, 0o600); err != nil {
		return Manifest{}, err
	}
	if err := os.Rename(tmpPath, dest); err != nil {
		return Manifest{}, fmt.Errorf("no se pudo guardar el respaldo: %w", err)
	}
	success = true
	return manifest, nil
}

func addFileToZip(zw *zip.Writer, entryName, fullPath string) (ManifestFile, error) {
	info, err := os.Stat(fullPath)
	if err != nil {
		return ManifestFile{}, err
	}
	header := &zip.FileHeader{Name: entryName, Method: zip.Deflate}
	header.Modified = info.ModTime()
	writer, err := zw.CreateHeader(header)
	if err != nil {
		return ManifestFile{}, err
	}
	src, err := os.Open(fullPath)
	if err != nil {
		return ManifestFile{}, err
	}
	defer src.Close()
	hash := sha256.New()
	size, err := io.Copy(io.MultiWriter(writer, hash), src)
	if err != nil {
		return ManifestFile{}, err
	}
	return ManifestFile{
		Path:   entryName,
		Size:   size,
		SHA256: hex.EncodeToString(hash.Sum(nil)),
	}, nil
}

// Inspect validates the archive completely (names, manifest, hashes, SQLite
// integrity and migration compatibility) without extracting it permanently.
func Inspect(archivePath string) (Inspection, error) {
	return processArchive(archivePath, "")
}

// Extract validates the archive and writes data.db and uploads/ into destDir.
func Extract(archivePath, destDir string) (Inspection, error) {
	if strings.TrimSpace(destDir) == "" {
		return Inspection{}, fmt.Errorf("carpeta de restauración vacía")
	}
	if err := os.MkdirAll(destDir, 0o700); err != nil {
		return Inspection{}, err
	}
	return processArchive(archivePath, destDir)
}

func processArchive(archivePath, extractDir string) (Inspection, error) {
	zr, err := zip.OpenReader(archivePath)
	if err != nil {
		return Inspection{}, fmt.Errorf("no se pudo abrir el respaldo: %w", err)
	}
	defer zr.Close()

	entries := make(map[string]*zip.File, len(zr.File))
	for _, file := range zr.File {
		name := file.Name
		if strings.HasSuffix(name, "/") || file.FileInfo().IsDir() {
			return Inspection{}, fmt.Errorf("el respaldo contiene una entrada de carpeta inesperada: %s", name)
		}
		if !validEntryName(name) {
			return Inspection{}, fmt.Errorf("el respaldo contiene una ruta no permitida: %s", name)
		}
		if _, exists := entries[name]; exists {
			return Inspection{}, fmt.Errorf("el respaldo contiene una entrada duplicada: %s", name)
		}
		entries[name] = file
	}
	if _, ok := entries[ManifestEntry]; !ok {
		return Inspection{}, fmt.Errorf("el archivo no es un respaldo válido: falta %s", ManifestEntry)
	}
	if _, ok := entries[DatabaseEntry]; !ok {
		return Inspection{}, fmt.Errorf("el archivo no es un respaldo válido: falta %s", DatabaseEntry)
	}

	manifest, err := readManifest(entries[ManifestEntry])
	if err != nil {
		return Inspection{}, err
	}
	expected := make(map[string]ManifestFile, len(manifest.Files))
	for _, file := range manifest.Files {
		if !validEntryName(file.Path) || file.Path == ManifestEntry {
			return Inspection{}, fmt.Errorf("el manifiesto contiene una ruta no permitida: %s", file.Path)
		}
		if _, exists := expected[file.Path]; exists {
			return Inspection{}, fmt.Errorf("el manifiesto contiene una entrada duplicada: %s", file.Path)
		}
		if file.Size < 0 || len(file.SHA256) != 64 {
			return Inspection{}, fmt.Errorf("el manifiesto tiene datos inválidos para %s", file.Path)
		}
		if _, err := hex.DecodeString(file.SHA256); err != nil {
			return Inspection{}, fmt.Errorf("el manifiesto tiene un hash inválido para %s", file.Path)
		}
		expected[file.Path] = file
	}
	if _, ok := expected[DatabaseEntry]; !ok {
		return Inspection{}, fmt.Errorf("el manifiesto no incluye %s", DatabaseEntry)
	}
	for name := range entries {
		if name == ManifestEntry {
			continue
		}
		if _, ok := expected[name]; !ok {
			return Inspection{}, fmt.Errorf("el respaldo contiene un archivo no listado en el manifiesto: %s", name)
		}
	}
	for name := range expected {
		if _, ok := entries[name]; !ok {
			return Inspection{}, fmt.Errorf("falta en el respaldo un archivo listado en el manifiesto: %s", name)
		}
	}

	workDir := extractDir
	cleanupDir := false
	if workDir == "" {
		workDir, err = os.MkdirTemp("", "gestion-empleados-inspect-*")
		if err != nil {
			return Inspection{}, err
		}
		if err := os.Chmod(workDir, 0o700); err != nil {
			_ = os.RemoveAll(workDir)
			return Inspection{}, err
		}
		cleanupDir = true
	}
	defer func() {
		if cleanupDir {
			_ = os.RemoveAll(workDir)
		}
	}()

	dbTarget := filepath.Join(workDir, DatabaseEntry)
	if err := extractVerifiedFile(entries[DatabaseEntry], expected[DatabaseEntry], dbTarget); err != nil {
		return Inspection{}, err
	}
	if extractDir != "" {
		if err := os.MkdirAll(filepath.Join(extractDir, strings.TrimSuffix(UploadsPrefix, "/")), 0o700); err != nil {
			return Inspection{}, err
		}
	}
	dbInfo, err := store.InspectDatabaseFile(dbTarget)
	if err != nil {
		return Inspection{}, fmt.Errorf("la base de datos del respaldo no es válida: %w", err)
	}

	uploadPaths := make(map[string]bool)
	uploadCount := 0
	for _, file := range manifest.Files {
		if file.Path == DatabaseEntry {
			continue
		}
		var target string
		if extractDir != "" {
			target = filepath.Join(extractDir, filepath.FromSlash(file.Path))
			base := filepath.Clean(extractDir) + string(os.PathSeparator)
			if !strings.HasPrefix(filepath.Clean(target)+string(os.PathSeparator), base) {
				return Inspection{}, fmt.Errorf("ruta de archivo fuera de la carpeta de restauración: %s", file.Path)
			}
		}
		if err := extractVerifiedFile(entries[file.Path], file, target); err != nil {
			return Inspection{}, err
		}
		uploadPaths[file.Path] = true
		uploadCount++
	}

	missing := make([]string, 0)
	for _, ref := range dbInfo.ReferencedUploads {
		expectedPath := UploadsPrefix + ref
		if !uploadPaths[expectedPath] {
			missing = append(missing, expectedPath)
		}
	}
	sort.Strings(missing)
	return Inspection{
		Manifest:          manifest,
		Migrations:        dbInfo.MigrationCount,
		PendingMigrations: dbInfo.PendingMigrations,
		UploadFiles:       uploadCount,
		ReferencedFiles:   len(dbInfo.ReferencedUploads),
		MissingFiles:      missing,
	}, nil
}

func readManifest(file *zip.File) (Manifest, error) {
	reader, err := file.Open()
	if err != nil {
		return Manifest{}, fmt.Errorf("no se pudo leer el manifiesto: %w", err)
	}
	defer reader.Close()
	data, err := io.ReadAll(io.LimitReader(reader, maxManifestSize+1))
	if err != nil {
		return Manifest{}, fmt.Errorf("no se pudo leer el manifiesto: %w", err)
	}
	if len(data) > maxManifestSize {
		return Manifest{}, fmt.Errorf("el manifiesto es demasiado grande")
	}
	var manifest Manifest
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&manifest); err != nil {
		return Manifest{}, fmt.Errorf("el manifiesto del respaldo no es válido: %w", err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		return Manifest{}, fmt.Errorf("el manifiesto del respaldo contiene datos adicionales")
	}
	if manifest.FormatVersion != FormatVersion {
		if manifest.FormatVersion > FormatVersion {
			return Manifest{}, fmt.Errorf("el respaldo fue creado por una versión más nueva de la aplicación (formato %d)", manifest.FormatVersion)
		}
		return Manifest{}, fmt.Errorf("formato de respaldo no soportado: %d", manifest.FormatVersion)
	}
	if _, err := time.Parse(time.RFC3339, manifest.CreatedAt); err != nil {
		return Manifest{}, fmt.Errorf("el manifiesto tiene una fecha inválida")
	}
	if manifest.Files == nil {
		return Manifest{}, fmt.Errorf("el manifiesto no incluye la lista de archivos")
	}
	return manifest, nil
}

// extractVerifiedFile streams one zip entry to target (when non-empty) while
// checking its size and SHA-256 against the manifest.
func extractVerifiedFile(file *zip.File, expected ManifestFile, target string) error {
	reader, err := file.Open()
	if err != nil {
		return fmt.Errorf("no se pudo leer %s: %w", expected.Path, err)
	}
	defer reader.Close()

	var writer io.Writer = io.Discard
	var out *os.File
	if target != "" {
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return err
		}
		out, err = os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
		if err != nil {
			return err
		}
		writer = out
	}
	hash := sha256.New()
	// Stop after one byte beyond the declared size so a malformed archive
	// cannot expand a small manifest entry into an arbitrarily large file.
	limited := io.LimitReader(reader, expected.Size+1)
	size, copyErr := io.Copy(io.MultiWriter(writer, hash), limited)
	if out != nil {
		closeErr := out.Close()
		if closeErr != nil && copyErr == nil {
			copyErr = closeErr
		}
	}
	if copyErr != nil {
		return fmt.Errorf("no se pudo leer %s: %w", expected.Path, copyErr)
	}
	if size != expected.Size {
		return fmt.Errorf("el tamaño de %s no coincide con el manifiesto", expected.Path)
	}
	if !strings.EqualFold(hex.EncodeToString(hash.Sum(nil)), expected.SHA256) {
		return fmt.Errorf("el hash de %s no coincide con el manifiesto", expected.Path)
	}
	return nil
}

func validEntryName(name string) bool {
	if name == ManifestEntry || name == DatabaseEntry {
		return true
	}
	if !strings.HasPrefix(name, UploadsPrefix) || len(name) == len(UploadsPrefix) {
		return false
	}
	rel := strings.TrimPrefix(name, UploadsPrefix)
	if rel == "" || strings.ContainsAny(rel, "\\\x00") || strings.HasPrefix(rel, "/") {
		return false
	}
	if path.Clean(rel) != rel {
		return false
	}
	if rel == "." || rel == ".." || strings.HasPrefix(rel, "../") {
		return false
	}
	return true
}

// RestoreMarker is written next to the database once a restore has been
// validated, extracted and safety-backed up.
type RestoreMarker struct {
	Source       string `json:"source"`
	SafetyBackup string `json:"safetyBackup"`
	StagedAt     string `json:"stagedAt"`
}

// StageRestore validates archivePath and extracts it into the staging folder
// inside dataDir, replacing any previous incomplete staging folder.
func StageRestore(archivePath, dataDir string) (Inspection, error) {
	staging := filepath.Join(dataDir, StagingDirName)
	if err := os.RemoveAll(staging); err != nil {
		return Inspection{}, err
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return Inspection{}, err
	}
	info, err := Extract(archivePath, staging)
	if err != nil {
		_ = os.RemoveAll(staging)
		return Inspection{}, err
	}
	return info, nil
}

// WriteRestoreMarker marks the staged restore so it is applied on the next
// startup, before the database is opened.
func WriteRestoreMarker(dataDir, source, safetyBackup string) error {
	marker := RestoreMarker{
		Source:       source,
		SafetyBackup: safetyBackup,
		StagedAt:     time.Now().UTC().Format(time.RFC3339),
	}
	data, err := json.MarshalIndent(marker, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dataDir, MarkerFileName), data, 0o600)
}

// PendingRestore reports whether a staged restore is waiting to be applied.
func PendingRestore(dataDir string) bool {
	_, err := os.Stat(filepath.Join(dataDir, MarkerFileName))
	return err == nil
}

// ApplyPendingRestore swaps the staged database and uploads into place when a
// restore marker exists. It must be called at startup before opening the
// database. Old files are moved aside temporarily and restored if the swap
// fails; the safety backup created before staging remains available.
func ApplyPendingRestore(dataDir string) (RestoreMarker, bool, error) {
	markerPath := filepath.Join(dataDir, MarkerFileName)
	raw, err := os.ReadFile(markerPath)
	if errors.Is(err, os.ErrNotExist) {
		return RestoreMarker{}, false, nil
	}
	if err != nil {
		return RestoreMarker{}, false, err
	}
	var marker RestoreMarker
	if err := json.Unmarshal(raw, &marker); err != nil {
		return marker, false, fmt.Errorf("marcador de restauración inválido: %w", err)
	}

	staging := filepath.Join(dataDir, StagingDirName)
	stagedDB := filepath.Join(staging, DatabaseEntry)
	stagedUploads := filepath.Join(staging, strings.TrimSuffix(UploadsPrefix, "/"))
	if info, err := os.Stat(stagedDB); err != nil || !info.Mode().IsRegular() {
		return marker, false, fmt.Errorf("restauración pendiente incompleta: falta %s", DatabaseEntry)
	}
	if info, err := os.Stat(stagedUploads); err != nil || !info.IsDir() {
		return marker, false, fmt.Errorf("restauración pendiente incompleta: falta %s", strings.TrimSuffix(UploadsPrefix, "/"))
	}
	if _, err := store.InspectDatabaseFile(stagedDB); err != nil {
		return marker, false, fmt.Errorf("la base de datos restaurada no es válida: %w", err)
	}

	rollback, err := os.MkdirTemp(dataDir, ".restore-old-*")
	if err != nil {
		return marker, false, err
	}
	managed := []string{DatabaseEntry, DatabaseEntry + "-wal", DatabaseEntry + "-shm", strings.TrimSuffix(UploadsPrefix, "/")}
	movedOld := make([]string, 0, len(managed))
	for _, name := range managed {
		src := filepath.Join(dataDir, name)
		if _, err := os.Lstat(src); err != nil {
			if os.IsNotExist(err) {
				continue
			}
			restoreOldFiles(dataDir, rollback, movedOld)
			return marker, false, err
		}
		dst := filepath.Join(rollback, name)
		if err := os.Rename(src, dst); err != nil {
			restoreOldFiles(dataDir, rollback, movedOld)
			return marker, false, fmt.Errorf("no se pudo preparar la restauración: %w", err)
		}
		movedOld = append(movedOld, name)
	}

	if err := os.Rename(stagedDB, filepath.Join(dataDir, DatabaseEntry)); err != nil {
		restoreOldFiles(dataDir, rollback, movedOld)
		return marker, false, fmt.Errorf("no se pudo colocar la base restaurada: %w", err)
	}
	if err := os.Rename(stagedUploads, filepath.Join(dataDir, strings.TrimSuffix(UploadsPrefix, "/"))); err != nil {
		_ = os.Rename(filepath.Join(dataDir, DatabaseEntry), stagedDB)
		restoreOldFiles(dataDir, rollback, movedOld)
		return marker, false, fmt.Errorf("no se pudieron colocar los documentos restaurados: %w", err)
	}

	if err := os.Remove(markerPath); err != nil {
		return marker, false, fmt.Errorf("no se pudo finalizar la restauración: %w", err)
	}
	_ = os.RemoveAll(staging)
	_ = os.RemoveAll(rollback)
	return marker, true, nil
}

func restoreOldFiles(dataDir, rollback string, names []string) {
	for _, name := range names {
		src := filepath.Join(rollback, name)
		if _, err := os.Lstat(src); err != nil {
			continue
		}
		dst := filepath.Join(dataDir, name)
		_ = os.RemoveAll(dst)
		_ = os.Rename(src, dst)
	}
	_ = os.RemoveAll(rollback)
}
