package service

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/Pacho-Chris/gestion-empleados/internal/brand"
	"github.com/Pacho-Chris/gestion-empleados/internal/model"
	"github.com/Pacho-Chris/gestion-empleados/internal/storage"
	"github.com/Pacho-Chris/gestion-empleados/internal/store"
)

// --- cargas familiares ---

func (s *UserService) ListDependents(userID int64) ([]model.Dependent, error) {
	if _, err := s.store.GetUser(userID); err != nil {
		return nil, err
	}
	return s.store.ListDependents(userID)
}

type dependentDocumentFileUpload struct {
	Name string
	Mime string
	Ext  string
	Data []byte
}

type dependentDocumentUpload struct {
	Type  string
	Front dependentDocumentFileUpload
	Back  *dependentDocumentFileUpload
}

func decodeDependentDocumentFile(name, raw string) (dependentDocumentFileUpload, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return dependentDocumentFileUpload{}, fmt.Errorf("adjunta el archivo solicitado")
	}
	if strings.HasPrefix(raw, "data:") {
		if idx := strings.Index(raw, ","); idx >= 0 {
			raw = raw[idx+1:]
		}
	}
	data, err := base64.StdEncoding.DecodeString(raw)
	if err != nil || len(data) == 0 {
		return dependentDocumentFileUpload{}, fmt.Errorf("el archivo no es válido")
	}
	if int64(len(data)) > model.MaxDependentDocumentSize {
		return dependentDocumentFileUpload{}, fmt.Errorf("el archivo supera el máximo permitido (15 MB)")
	}
	mime := http.DetectContentType(data)
	ext, ok := model.DependentDocumentExtension(mime)
	if !ok {
		return dependentDocumentFileUpload{}, fmt.Errorf("formato no admitido: usa PDF, JPG, PNG o WebP")
	}
	cleanName := storage.SanitizeName(name)
	if strings.TrimSpace(cleanName) == "" || cleanName == "archivo" {
		cleanName = "documento" + ext
	}
	return dependentDocumentFileUpload{Name: cleanName, Mime: mime, Ext: ext, Data: data}, nil
}

func decodeDependentDocument(in model.DependentInput) (dependentDocumentUpload, error) {
	docType := strings.TrimSpace(in.DocumentType)
	if !model.IsValidDependentDocumentType(docType) {
		return dependentDocumentUpload{}, fmt.Errorf("selecciona el tipo de documento de la carga")
	}
	if strings.TrimSpace(in.DocumentDataBase64) == "" {
		if docType == model.DependentDocCedula {
			return dependentDocumentUpload{}, fmt.Errorf("adjunta el anverso de la cédula de la carga")
		}
		return dependentDocumentUpload{}, fmt.Errorf("adjunta el acta de nacimiento de la carga")
	}
	front, err := decodeDependentDocumentFile(in.DocumentName, in.DocumentDataBase64)
	if err != nil {
		return dependentDocumentUpload{}, err
	}
	upload := dependentDocumentUpload{Type: docType, Front: front}
	if docType == model.DependentDocCedula {
		if strings.TrimSpace(in.DocumentBackDataBase64) == "" {
			return dependentDocumentUpload{}, fmt.Errorf("adjunta el reverso de la cédula de la carga")
		}
		back, err := decodeDependentDocumentFile(in.DocumentBackName, in.DocumentBackDataBase64)
		if err != nil {
			return dependentDocumentUpload{}, err
		}
		upload.Back = &back
	}
	return upload, nil
}

func hasDependentDocumentInput(in model.DependentInput) bool {
	return strings.TrimSpace(in.DocumentDataBase64) != "" ||
		strings.TrimSpace(in.DocumentName) != "" ||
		strings.TrimSpace(in.DocumentBackDataBase64) != "" ||
		strings.TrimSpace(in.DocumentBackName) != ""
}

func (s *UserService) saveDependentDocumentInput(userID int64, upload dependentDocumentUpload, source, status string) (store.DependentDocumentInput, []string, error) {
	var saved []string
	saveFile := func(file dependentDocumentFileUpload) (store.DependentFileInput, error) {
		stored, hash, size, err := s.storage.Save(userID, file.Data)
		if err != nil {
			return store.DependentFileInput{}, err
		}
		saved = append(saved, stored)
		return store.DependentFileInput{
			StoredName: stored, OriginalName: file.Name, Mime: file.Mime, SHA256: hash, Size: size,
		}, nil
	}
	front, err := saveFile(upload.Front)
	if err != nil {
		return store.DependentDocumentInput{}, saved, err
	}
	var back store.DependentFileInput
	if upload.Back != nil {
		back, err = saveFile(*upload.Back)
		if err != nil {
			return store.DependentDocumentInput{}, saved, err
		}
	}
	return store.DependentDocumentInput{
		Type: upload.Type, Front: front, Back: back, Source: source, Status: status,
	}, saved, nil
}

func (s *UserService) cleanupStoredFiles(userID int64, names []string) {
	for _, name := range names {
		if name != "" {
			_ = s.storage.Delete(userID, name)
		}
	}
}

func (s *UserService) CreateDependent(userID int64, in model.DependentInput) (model.Dependent, error) {
	if _, err := s.store.GetUser(userID); err != nil {
		return model.Dependent{}, err
	}
	dep, err := validateDependentInput(in)
	if err != nil {
		return model.Dependent{}, err
	}
	upload, err := decodeDependentDocument(in)
	if err != nil {
		return model.Dependent{}, err
	}
	docInput, saved, err := s.saveDependentDocumentInput(userID, upload, "admin", model.ReviewApproved)
	if err != nil {
		s.cleanupStoredFiles(userID, saved)
		return model.Dependent{}, err
	}
	created, err := s.store.CreateDependent(userID, dep)
	if err != nil {
		s.cleanupStoredFiles(userID, saved)
		return model.Dependent{}, err
	}
	if _, oldFiles, err := s.store.StageDependentDocument(userID, created.ID, docInput); err != nil {
		s.cleanupStoredFiles(userID, saved)
		_ = s.store.DeleteDependent(userID, created.ID)
		return model.Dependent{}, err
	} else {
		s.cleanupStoredFiles(userID, oldFiles)
	}
	_ = s.store.AddAudit("admin", "dependent.create", "dependent", created.FullName)
	return s.store.GetDependent(created.ID)
}

func (s *UserService) UpdateDependent(userID, dependentID int64, in model.DependentInput) (model.Dependent, error) {
	current, err := s.store.GetDependent(dependentID)
	if err != nil {
		return model.Dependent{}, err
	}
	if current.UserID != userID {
		return model.Dependent{}, store.ErrNotFound
	}
	dep, err := validateDependentInput(in)
	if err != nil {
		return model.Dependent{}, err
	}
	updated := model.Dependent{
		ID:           dependentID,
		UserID:       userID,
		FullName:     dep.FullName,
		Relationship: dep.Relationship,
		BirthDate:    dep.BirthDate,
		DeclaredAge:  dep.DeclaredAge,
		Notes:        dep.Notes,
	}
	var (
		docInput store.DependentDocumentInput
		saved    []string
		hasDoc   = hasDependentDocumentInput(in)
	)
	if hasDoc {
		upload, err := decodeDependentDocument(in)
		if err != nil {
			return model.Dependent{}, err
		}
		docInput, saved, err = s.saveDependentDocumentInput(userID, upload, "admin", model.ReviewApproved)
		if err != nil {
			s.cleanupStoredFiles(userID, saved)
			return model.Dependent{}, err
		}
	}
	if err := s.store.UpdateDependent(userID, updated); err != nil {
		s.cleanupStoredFiles(userID, saved)
		return model.Dependent{}, err
	}
	if hasDoc {
		if _, oldFiles, err := s.store.StageDependentDocument(userID, dependentID, docInput); err != nil {
			s.cleanupStoredFiles(userID, saved)
			return model.Dependent{}, err
		} else {
			s.cleanupStoredFiles(userID, oldFiles)
		}
	}
	_ = s.store.AddAudit("admin", "dependent.update", "dependent", updated.FullName)
	return s.store.GetDependent(dependentID)
}

func (s *UserService) DeleteDependent(userID, dependentID int64) error {
	docs, err := s.store.ListDependentDocumentRecords(dependentID)
	if err != nil {
		return err
	}
	if err := s.store.DeleteDependent(userID, dependentID); err != nil {
		return err
	}
	for _, doc := range docs {
		if doc.UserID == userID {
			if doc.StoredName != "" {
				_ = s.storage.Delete(userID, doc.StoredName)
			}
			if doc.BackStoredName != "" {
				_ = s.storage.Delete(userID, doc.BackStoredName)
			}
		}
	}
	_ = s.store.AddAudit("admin", "dependent.delete", "dependent", fmt.Sprintf("#%d", dependentID))
	return nil
}

func (s *UserService) ReviewDependentDocument(id int64, status, note string) (model.DependentDocument, error) {
	if status != model.ReviewApproved && status != model.ReviewRejected {
		return model.DependentDocument{}, fmt.Errorf("estado de revisión no válido")
	}
	note = strings.TrimSpace(note)
	if status == model.ReviewRejected && note == "" {
		return model.DependentDocument{}, fmt.Errorf("indica el motivo del rechazo")
	}
	var (
		doc      model.DependentDocument
		oldFiles []string
		err      error
	)
	if status == model.ReviewApproved {
		doc, oldFiles, err = s.store.ApproveDependentDocument(id)
	} else {
		doc, err = s.store.RejectDependentDocument(id, note)
	}
	if err != nil {
		return model.DependentDocument{}, err
	}
	s.cleanupStoredFiles(doc.UserID, oldFiles)
	_ = s.store.AddAudit("admin", "dependent_document."+status, "dependent_document", fmt.Sprintf("#%d", id))
	return doc, nil
}

func (s *UserService) dependentDocumentFile(id int64, side string) (store.DependentDocumentRecord, string, string, string, error) {
	rec, err := s.store.GetDependentDocumentRecord(id)
	if err != nil {
		return rec, "", "", "", err
	}
	if side == "back" {
		if rec.BackStoredName == "" {
			return rec, "", "", "", fmt.Errorf("el reverso no está disponible")
		}
		return rec, rec.BackStoredName, rec.BackOriginalName, rec.BackMime, nil
	}
	return rec, rec.StoredName, rec.OriginalName, rec.Mime, nil
}

func (s *UserService) DependentDocDataURL(id int64, side string) (string, error) {
	rec, stored, _, mimeType, err := s.dependentDocumentFile(id, side)
	if err != nil {
		return "", err
	}
	if !strings.HasPrefix(mimeType, "image/") {
		return "", fmt.Errorf("el documento no es una imagen")
	}
	data, err := s.storage.Read(rec.UserID, stored)
	if err != nil {
		return "", err
	}
	return "data:" + mimeType + ";base64," + base64.StdEncoding.EncodeToString(data), nil
}

func (s *UserService) OpenDependentDocument(id int64, side string) error {
	rec, stored, _, mimeType, err := s.dependentDocumentFile(id, side)
	if err != nil {
		return err
	}
	data, err := s.storage.Read(rec.UserID, stored)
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
	ext, ok := model.DependentDocumentExtension(mimeType)
	if !ok {
		ext = ".bin"
	}
	path := filepath.Join(dir, fmt.Sprintf("dependent-%d-%s-%s%s", rec.ID, rec.Type, side, ext))
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return err
	}
	_ = s.store.AddAudit("admin", "dependent_document.open", "dependent_document", fmt.Sprintf("#%d", id))
	return application.Get().Browser.OpenFile(path)
}

func (s *UserService) ExportDependentDocument(id int64, side string) (string, error) {
	rec, stored, originalName, _, err := s.dependentDocumentFile(id, side)
	if err != nil {
		return "", err
	}
	data, err := s.storage.Read(rec.UserID, stored)
	if err != nil {
		return "", err
	}
	path, err := application.Get().Dialog.SaveFile().
		SetFilename(originalName).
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
	_ = s.store.AddAudit("admin", "dependent_document.download", "dependent_document", originalName)
	return path, nil
}

func validateDependentInput(in model.DependentInput) (store.NewDependent, error) {
	fullName := strings.TrimSpace(in.FullName)
	if fullName == "" {
		return store.NewDependent{}, fmt.Errorf("escribe el nombre de la carga")
	}
	if len([]rune(fullName)) > model.DependentNameMaxLen {
		return store.NewDependent{}, fmt.Errorf("el nombre no puede superar %d caracteres", model.DependentNameMaxLen)
	}
	relationship := strings.TrimSpace(in.Relationship)
	if !validRelationships[relationship] {
		return store.NewDependent{}, fmt.Errorf("selecciona una relación válida")
	}
	birthDate := strings.TrimSpace(in.BirthDate)
	if birthDate != "" {
		if _, err := time.Parse("2006-01-02", birthDate); err != nil {
			return store.NewDependent{}, fmt.Errorf("la fecha de nacimiento no es válida")
		}
	}
	age := in.DeclaredAge
	if birthDate != "" {
		age = ageFromISODate(birthDate)
	}
	if age < 0 || age > model.DependentAgeMax {
		return store.NewDependent{}, fmt.Errorf("la edad debe estar entre 0 y %d", model.DependentAgeMax)
	}
	return store.NewDependent{
		FullName:     fullName,
		Relationship: relationship,
		BirthDate:    birthDate,
		DeclaredAge:  age,
		Notes:        strings.TrimSpace(in.Notes),
	}, nil
}
