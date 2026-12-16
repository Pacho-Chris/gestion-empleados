package service

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/Pacho-Chris/gestion-empleados/internal/brand"
	"github.com/Pacho-Chris/gestion-empleados/internal/model"
	"github.com/Pacho-Chris/gestion-empleados/internal/notify"
	"github.com/Pacho-Chris/gestion-empleados/internal/storage"
	"github.com/Pacho-Chris/gestion-empleados/internal/store"
)

type FileService struct {
	store    *store.Store
	storage  *storage.Storage
	notifier *notify.Service
}

func NewFileService(st *store.Store, stg *storage.Storage, notifier *notify.Service) *FileService {
	return &FileService{store: st, storage: stg, notifier: notifier}
}

func (s *FileService) List(userID int64) ([]model.File, error) {
	return s.store.ListFilesByUser(userID)
}

// DocDataURL returns a data URL for an admin thumbnail of a document category.
func (s *FileService) DocDataURL(userID int64, category string) (string, error) {
	if _, ok := model.DocumentByKey(category); !ok {
		return "", fmt.Errorf("categoría de documento no válida")
	}
	rec, err := s.store.GetDocumentRecord(userID, category)
	if err != nil {
		return "", err
	}
	return s.docDataURL(rec)
}

// DocDataURLByID returns a data URL for a specific document version. The admin
// ficha uses it for current, pending and historical thumbnails.
func (s *FileService) DocDataURLByID(id int64) (string, error) {
	rec, err := s.store.GetFileRecord(id)
	if err != nil {
		return "", err
	}
	return s.docDataURL(rec)
}

func (s *FileService) docDataURL(rec store.FileRecord) (string, error) {
	if !strings.HasPrefix(rec.Mime, "image/") {
		return "", fmt.Errorf("el documento no es una imagen")
	}
	data, err := s.storage.Read(rec.UserID, rec.StoredName)
	if err != nil {
		return "", err
	}
	return "data:" + rec.Mime + ";base64," + base64.StdEncoding.EncodeToString(data), nil
}

// OpenDocument writes the document to an app cache path with its real
// extension and asks the operating system to open it. Used for PDFs, which
// cannot be rendered as an <img> in the admin ficha.
func (s *FileService) OpenDocument(id int64) error {
	rec, err := s.store.GetFileRecord(id)
	if err != nil {
		return err
	}
	data, err := s.storage.Read(rec.UserID, rec.StoredName)
	if err != nil {
		return err
	}
	dir, err := os.UserCacheDir()
	if err != nil || dir == "" {
		dir = os.TempDir()
	}
	dir = filepath.Join(dir, brand.DataDir, "previews")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	ext, ok := model.DocumentExtension(rec.Mime)
	if !ok {
		ext = ".jpg"
	}
	path := filepath.Join(dir, fmt.Sprintf("%d-%s%s", rec.ID, rec.Category, ext))
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return err
	}
	_ = s.store.AddAudit("admin", "file.open.admin", "file", rec.Category)
	return application.Get().Browser.OpenFile(path)
}

// Review approves or rejects a pending document version. Approving promotes it
// and keeps the previous approved version in history. A rejection requires a
// reason so the employee knows what to fix.
func (s *FileService) Review(id int64, status, note string) (model.File, error) {
	if status != model.ReviewApproved && status != model.ReviewRejected {
		return model.File{}, fmt.Errorf("estado de revisión no válido")
	}
	file, err := s.store.GetFile(id)
	if err != nil {
		return model.File{}, err
	}
	if _, ok := model.DocumentByKey(file.Category); !ok {
		return model.File{}, fmt.Errorf("el archivo no es un documento revisable")
	}
	note = strings.TrimSpace(note)
	if status == model.ReviewRejected && note == "" {
		return model.File{}, fmt.Errorf("indica el motivo del rechazo")
	}

	var reviewed model.File
	if status == model.ReviewApproved {
		reviewed, err = s.store.ApproveDocument(id)
	} else {
		reviewed, err = s.store.RejectDocument(id, note)
	}
	if err != nil {
		return model.File{}, err
	}
	_ = s.store.AddAudit("admin", "document."+status, "file", file.Category)
	if s.notifier != nil {
		if user, userErr := s.store.GetUser(file.UserID); userErr == nil {
			_ = s.notifier.DocumentReviewed(user, reviewed, status, note)
		}
	}
	return reviewed, nil
}

// UploadDocument lets the admin upload an employee document directly from the
// ficha. The file is validated against the catalog and saved as the current
// approved version; the previous one goes to history and any pending or
// rejected attempt for the same category is discarded.
func (s *FileService) UploadDocument(userID int64, category, name, dataBase64 string) (model.File, error) {
	def, ok := model.DocumentByKey(category)
	if !ok {
		return model.File{}, fmt.Errorf("categoría de documento no válida")
	}
	user, err := s.store.GetUser(userID)
	if err != nil {
		return model.File{}, err
	}
	if !def.AppliesTo(user) {
		return model.File{}, fmt.Errorf("el documento no aplica a este empleado")
	}
	raw := strings.TrimSpace(dataBase64)
	if raw == "" {
		return model.File{}, fmt.Errorf("selecciona un archivo")
	}
	if strings.HasPrefix(raw, "data:") {
		if idx := strings.Index(raw, ","); idx >= 0 {
			raw = raw[idx+1:]
		}
	}
	data, err := base64.StdEncoding.DecodeString(raw)
	if err != nil || len(data) == 0 {
		return model.File{}, fmt.Errorf("el archivo no es válido")
	}
	if int64(len(data)) > def.MaxSize {
		return model.File{}, fmt.Errorf("el archivo supera el máximo permitido (%d MB)", def.MaxSize>>20)
	}
	mimeType := http.DetectContentType(data)
	ext, allowed := model.DocumentExtension(mimeType)
	if !allowed || !mimeAllowed(def.MimeTypes, mimeType) {
		return model.File{}, fmt.Errorf("formato no admitido: revisa el tipo de archivo indicado")
	}
	cleanName := storage.SanitizeName(name)
	if strings.TrimSpace(cleanName) == "" || cleanName == "archivo" {
		cleanName = category + ext
	}
	stored, hash, size, err := s.storage.Save(userID, data)
	if err != nil {
		return model.File{}, err
	}
	file, oldStored, err := s.store.SaveAdminDocument(userID, category, stored, cleanName, mimeType, hash, size)
	if err != nil {
		_ = s.storage.Delete(userID, stored)
		return model.File{}, err
	}
	for _, oldName := range oldStored {
		_ = s.storage.Delete(userID, oldName)
	}
	_ = s.store.AddAudit("admin", "document.upload.admin", "file", category)
	return file, nil
}

func mimeAllowed(allowed []string, mimeType string) bool {
	for _, candidate := range allowed {
		if candidate == mimeType {
			return true
		}
	}
	return false
}

// RequestUpdate asks the employee for a new version without invalidating the
// current approved document.
func (s *FileService) RequestUpdate(userID int64, category, note string) (model.File, error) {
	if _, ok := model.DocumentByKey(category); !ok {
		return model.File{}, fmt.Errorf("categoría de documento no válida")
	}
	file, err := s.store.RequestDocumentUpdate(userID, category, strings.TrimSpace(note))
	if err != nil {
		return model.File{}, err
	}
	_ = s.store.AddAudit("admin", "document.update_requested", "file", category)
	if s.notifier != nil {
		if user, userErr := s.store.GetUser(userID); userErr == nil {
			_ = s.notifier.DocumentUpdateRequested(user, file)
		}
	}
	return file, nil
}

// CancelUpdate removes a pending update request from the current document.
func (s *FileService) CancelUpdate(userID int64, category string) (model.File, error) {
	if _, ok := model.DocumentByKey(category); !ok {
		return model.File{}, fmt.Errorf("categoría de documento no válida")
	}
	file, err := s.store.CancelDocumentUpdate(userID, category)
	if err != nil {
		return model.File{}, err
	}
	_ = s.store.AddAudit("admin", "document.update_cancelled", "file", category)
	return file, nil
}

func (s *FileService) Export(id int64) (string, error) {
	rec, err := s.store.GetFileRecord(id)
	if err != nil {
		return "", err
	}
	data, err := s.storage.Read(rec.UserID, rec.StoredName)
	if err != nil {
		return "", err
	}
	path, err := application.Get().Dialog.SaveFile().
		SetFilename(rec.OriginalName).
		AddFilter("Todos los archivos", "*").
		PromptForSingleSelection()
	if err != nil {
		return "", err
	}
	if path == "" {
		return "", nil
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return "", err
	}
	_ = s.store.AddAudit("admin", "file.download.admin", "file", rec.OriginalName)
	return path, nil
}

// ExportService builds downloadable Excel workbooks and employee PDF fichas
// and saves them through the native save dialog.
