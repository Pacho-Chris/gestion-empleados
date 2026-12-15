package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/wailsapp/wails/v3/pkg/application"

	"wailsangular/internal/auth"
	"wailsangular/internal/brand"
	"wailsangular/internal/export"
	"wailsangular/internal/importer"
	"wailsangular/internal/model"
	"wailsangular/internal/notify"
	"wailsangular/internal/portal"
	"wailsangular/internal/storage"
	"wailsangular/internal/store"
	"wailsangular/internal/tunnel"
)

var usernamePattern = regexp.MustCompile(`^[a-z0-9._-]{3,32}$`)

type UserInput struct {
	Username         string
	FullName         string
	CedulaNumber     string
	PassportNumber   string
	Email            string
	Phone            string
	BirthDate        string
	Address          string
	Gender           string
	Nationality      string
	EducationLevel   string
	Profession       string
	MaritalStatus    string
	MarriageDate     string
	HomePhone        string
	PersonalEmail    string
	EmergencyName    string
	EmergencyPhone   string
	ConadisCard      string
	EmploymentStatus string
	FunctionalArea   string
	Position         string
	ManagerName      string
	ManagerPhone     string
	HireDate         string
	WorkPhone        string
	City             string
	OfficeAddress    string
	Notes            string
	Password         string
}

var validRelationships = map[string]bool{
	model.RelationshipChild:  true,
	model.RelationshipSpouse: true,
	model.RelationshipParent: true,
	model.RelationshipOther:  true,
}

type UserService struct {
	store   *store.Store
	storage *storage.Storage
}

func (s *UserService) List() ([]model.User, error) {
	return s.store.ListUsers()
}

func (s *UserService) Get(id int64) (model.User, error) {
	return s.store.GetUser(id)
}

func (s *UserService) Create(in UserInput) (model.CreatedUser, error) {
	in.Username = normalizeUsername(in.Username)
	if err := validateUsername(in.Username); err != nil {
		return model.CreatedUser{}, err
	}
	if strings.TrimSpace(in.FullName) == "" {
		return model.CreatedUser{}, fmt.Errorf("escribe al menos un nombre")
	}
	cedula, passport := strings.TrimSpace(in.CedulaNumber), strings.TrimSpace(in.PassportNumber)
	if cedula == "" {
		return model.CreatedUser{}, fmt.Errorf("el número de cédula es obligatorio")
	}
	if passport == "" {
		return model.CreatedUser{}, fmt.Errorf("el número de pasaporte es obligatorio")
	}
	exists, err := s.store.UsernameExists(in.Username, 0)
	if err != nil {
		return model.CreatedUser{}, err
	}
	if exists {
		return model.CreatedUser{}, fmt.Errorf("el usuario %q ya existe", in.Username)
	}
	cedulaExists, err := s.store.CedulaExists(cedula, 0)
	if err != nil {
		return model.CreatedUser{}, err
	}
	if cedulaExists {
		return model.CreatedUser{}, fmt.Errorf("ya existe un empleado con la cédula %q", cedula)
	}
	passportExists, err := s.store.PassportExists(passport, 0)
	if err != nil {
		return model.CreatedUser{}, err
	}
	if passportExists {
		return model.CreatedUser{}, fmt.Errorf("ya existe un empleado con el pasaporte %q", passport)
	}

	password := in.Password
	if password == "" {
		password, err = auth.GeneratePassword()
		if err != nil {
			return model.CreatedUser{}, err
		}
	}
	if len(password) < auth.MinPasswordLength {
		return model.CreatedUser{}, fmt.Errorf("la contraseña debe tener al menos %d caracteres", auth.MinPasswordLength)
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return model.CreatedUser{}, err
	}
	user, err := s.store.CreateUser(newUserFromInput(in, hash, password))
	if err != nil {
		return model.CreatedUser{}, err
	}
	_ = s.store.AddAudit("admin", "user.create", "user", user.Username)
	return model.CreatedUser{User: user, Password: password}, nil
}

func (s *UserService) Update(id int64, in UserInput) (model.User, error) {
	username := normalizeUsername(in.Username)
	if err := validateUsername(username); err != nil {
		return model.User{}, err
	}
	if strings.TrimSpace(in.FullName) == "" {
		return model.User{}, fmt.Errorf("escribe al menos un nombre")
	}
	cedula, passport := strings.TrimSpace(in.CedulaNumber), strings.TrimSpace(in.PassportNumber)
	if cedula == "" {
		return model.User{}, fmt.Errorf("el número de cédula es obligatorio")
	}
	if passport == "" {
		return model.User{}, fmt.Errorf("el número de pasaporte es obligatorio")
	}
	exists, err := s.store.UsernameExists(username, id)
	if err != nil {
		return model.User{}, err
	}
	if exists {
		return model.User{}, fmt.Errorf("el usuario %q ya existe", username)
	}
	cedulaExists, err := s.store.CedulaExists(cedula, id)
	if err != nil {
		return model.User{}, err
	}
	if cedulaExists {
		return model.User{}, fmt.Errorf("ya existe un empleado con la cédula %q", cedula)
	}
	passportExists, err := s.store.PassportExists(passport, id)
	if err != nil {
		return model.User{}, err
	}
	if passportExists {
		return model.User{}, fmt.Errorf("ya existe un empleado con el pasaporte %q", passport)
	}
	current, err := s.store.GetUser(id)
	if err != nil {
		return model.User{}, err
	}
	current.Username = username
	current.FullName = strings.TrimSpace(in.FullName)
	current.CedulaNumber = cedula
	current.PassportNumber = passport
	current.Email = strings.TrimSpace(in.Email)
	current.Phone = strings.TrimSpace(in.Phone)
	current.BirthDate = strings.TrimSpace(in.BirthDate)
	current.Address = strings.TrimSpace(in.Address)
	current.Gender = strings.TrimSpace(in.Gender)
	current.Nationality = strings.TrimSpace(in.Nationality)
	current.EducationLevel = strings.TrimSpace(in.EducationLevel)
	current.Profession = strings.TrimSpace(in.Profession)
	current.MaritalStatus = strings.TrimSpace(in.MaritalStatus)
	current.MarriageDate = strings.TrimSpace(in.MarriageDate)
	current.HomePhone = strings.TrimSpace(in.HomePhone)
	current.PersonalEmail = strings.TrimSpace(in.PersonalEmail)
	current.EmergencyName = strings.TrimSpace(in.EmergencyName)
	current.EmergencyPhone = strings.TrimSpace(in.EmergencyPhone)
	current.ConadisCard = strings.TrimSpace(in.ConadisCard)
	current.EmploymentStatus = strings.TrimSpace(in.EmploymentStatus)
	current.FunctionalArea = strings.TrimSpace(in.FunctionalArea)
	current.Position = strings.TrimSpace(in.Position)
	current.ManagerName = strings.TrimSpace(in.ManagerName)
	current.ManagerPhone = strings.TrimSpace(in.ManagerPhone)
	current.HireDate = strings.TrimSpace(in.HireDate)
	current.WorkPhone = strings.TrimSpace(in.WorkPhone)
	current.City = strings.TrimSpace(in.City)
	current.OfficeAddress = strings.TrimSpace(in.OfficeAddress)
	current.Notes = strings.TrimSpace(in.Notes)
	if err := s.store.UpdateUser(current); err != nil {
		return model.User{}, err
	}
	_ = s.store.AddAudit("admin", "user.update", "user", current.Username)
	return s.store.GetUser(id)
}

func (s *UserService) ResetPassword(id int64) (model.ResetPasswordResult, error) {
	user, err := s.store.GetUser(id)
	if err != nil {
		return model.ResetPasswordResult{}, err
	}
	password, err := auth.GeneratePassword()
	if err != nil {
		return model.ResetPasswordResult{}, err
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return model.ResetPasswordResult{}, err
	}
	if err := s.store.UpdatePassword(id, hash, password); err != nil {
		return model.ResetPasswordResult{}, err
	}
	_ = s.store.DeleteSessionsForUser(id)
	_ = s.store.AddAudit("admin", "user.password_reset", "user", user.Username)
	return model.ResetPasswordResult{Password: password}, nil
}

// RevealPassword returns the stored portal credentials. The admin can view
// them at any time, so there is no need to reset the password.
func (s *UserService) RevealPassword(id int64) (model.PortalCredentials, error) {
	user, err := s.store.GetUser(id)
	if err != nil {
		return model.PortalCredentials{}, err
	}
	password, err := s.store.GetPasswordPlain(id)
	if err != nil {
		return model.PortalCredentials{}, err
	}
	_ = s.store.AddAudit("admin", "user.credentials_view", "user", user.Username)
	return model.PortalCredentials{Username: user.Username, Password: password}, nil
}

func (s *UserService) SetStatus(id int64, status string) error {
	if status != model.StatusActive && status != model.StatusDisabled {
		return fmt.Errorf("estado no válido")
	}
	user, err := s.store.GetUser(id)
	if err != nil {
		return err
	}
	if err := s.store.SetUserStatus(id, status); err != nil {
		return err
	}
	if status == model.StatusDisabled {
		_ = s.store.DeleteSessionsForUser(id)
	}
	_ = s.store.AddAudit("admin", "user.status", "user", user.Username+" → "+status)
	return nil
}

func (s *UserService) Delete(id int64) error {
	user, err := s.store.GetUser(id)
	if err != nil {
		return err
	}
	if err := s.store.DeleteUser(id); err != nil {
		return err
	}
	_ = s.storage.DeleteUserDir(id)
	_ = s.store.AddAudit("admin", "user.delete", "user", user.Username)
	return nil
}

func (s *UserService) GeneratePassword() (string, error) {
	return auth.GeneratePassword()
}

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

// --- roles mensuales ---

func (s *UserService) ListRoles(userID int64) ([]model.EmployeeRole, error) {
	if _, err := s.store.GetUser(userID); err != nil {
		return nil, err
	}
	return s.store.ListRoles(userID)
}

func (s *UserService) ReviewRole(id int64, status, note string) (model.EmployeeRole, error) {
	if status != model.ReviewApproved && status != model.ReviewRejected {
		return model.EmployeeRole{}, fmt.Errorf("estado de revisión no válido")
	}
	note = strings.TrimSpace(note)
	if status == model.ReviewRejected && note == "" {
		return model.EmployeeRole{}, fmt.Errorf("indica el motivo del rechazo")
	}
	var (
		role model.EmployeeRole
		err  error
	)
	if status == model.ReviewApproved {
		role, err = s.store.ApproveRole(id)
	} else {
		role, err = s.store.RejectRole(id, note)
	}
	if err != nil {
		return model.EmployeeRole{}, err
	}
	_ = s.store.AddAudit("admin", "role."+status, "role", fmt.Sprintf("#%d", id))
	return role, nil
}

func (s *UserService) RoleDocDataURL(id int64) (string, error) {
	rec, err := s.store.GetRoleRecord(id)
	if err != nil {
		return "", err
	}
	if !strings.HasPrefix(rec.Mime, "image/") {
		return "", fmt.Errorf("el rol no es una imagen")
	}
	data, err := s.storage.Read(rec.UserID, rec.StoredName)
	if err != nil {
		return "", err
	}
	return "data:" + rec.Mime + ";base64," + base64.StdEncoding.EncodeToString(data), nil
}

func (s *UserService) OpenRoleDocument(id int64) error {
	rec, err := s.store.GetRoleRecord(id)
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
	ext, ok := model.RoleDocumentExtension(rec.Mime)
	if !ok {
		ext = ".bin"
	}
	path := filepath.Join(dir, fmt.Sprintf("role-%d-%s%s", rec.ID, rec.Period, ext))
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return err
	}
	_ = s.store.AddAudit("admin", "role.open", "role", fmt.Sprintf("#%d", id))
	return application.Get().Browser.OpenFile(path)
}

func (s *UserService) ExportRoleDocument(id int64) (string, error) {
	rec, err := s.store.GetRoleRecord(id)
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
	_ = s.store.AddAudit("admin", "role.download", "role", rec.OriginalName)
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

func newUserFromInput(in UserInput, hash, password string) store.NewUser {
	return store.NewUser{
		Username:         in.Username,
		FullName:         strings.TrimSpace(in.FullName),
		CedulaNumber:     strings.TrimSpace(in.CedulaNumber),
		PassportNumber:   strings.TrimSpace(in.PassportNumber),
		Email:            strings.TrimSpace(in.Email),
		Phone:            strings.TrimSpace(in.Phone),
		BirthDate:        strings.TrimSpace(in.BirthDate),
		Address:          strings.TrimSpace(in.Address),
		Gender:           strings.TrimSpace(in.Gender),
		Nationality:      strings.TrimSpace(in.Nationality),
		EducationLevel:   strings.TrimSpace(in.EducationLevel),
		Profession:       strings.TrimSpace(in.Profession),
		MaritalStatus:    strings.TrimSpace(in.MaritalStatus),
		MarriageDate:     strings.TrimSpace(in.MarriageDate),
		HomePhone:        strings.TrimSpace(in.HomePhone),
		PersonalEmail:    strings.TrimSpace(in.PersonalEmail),
		EmergencyName:    strings.TrimSpace(in.EmergencyName),
		EmergencyPhone:   strings.TrimSpace(in.EmergencyPhone),
		ConadisCard:      strings.TrimSpace(in.ConadisCard),
		EmploymentStatus: strings.TrimSpace(in.EmploymentStatus),
		FunctionalArea:   strings.TrimSpace(in.FunctionalArea),
		Position:         strings.TrimSpace(in.Position),
		ManagerName:      strings.TrimSpace(in.ManagerName),
		ManagerPhone:     strings.TrimSpace(in.ManagerPhone),
		HireDate:         strings.TrimSpace(in.HireDate),
		WorkPhone:        strings.TrimSpace(in.WorkPhone),
		City:             strings.TrimSpace(in.City),
		OfficeAddress:    strings.TrimSpace(in.OfficeAddress),
		Notes:            strings.TrimSpace(in.Notes),
		PasswordHash:     hash,
		PasswordPlain:    password,
	}
}

func normalizeUsername(v string) string {
	return strings.ToLower(strings.TrimSpace(v))
}

func validateUsername(v string) error {
	if !usernamePattern.MatchString(v) {
		return fmt.Errorf("el usuario debe tener 3-32 caracteres: letras minúsculas, números, punto, guion o guion bajo")
	}
	return nil
}

func ageFromISODate(iso string) int {
	birth, err := time.Parse("2006-01-02", iso)
	if err != nil {
		return 0
	}
	now := time.Now()
	age := now.Year() - birth.Year()
	if now.YearDay() < birth.YearDay() {
		age--
	}
	if age < 0 {
		return 0
	}
	return age
}

// portalStatus disables portal access for imported employees whose ESTATUS is
// not ACTIVO, while preserving the original text on the ficha.
func portalStatus(employmentStatus string) string {
	value := strings.ToUpper(strings.TrimSpace(employmentStatus))
	value = strings.Map(foldRune, value)
	if value == "" || value == "ACTIVO" {
		return model.StatusActive
	}
	return model.StatusDisabled
}

// --- one-time import ---

// ImportService performs the one-time initial load of employees from a JSON
// file.
type ImportService struct {
	store *store.Store
}

// Status reports whether the initial load already happened.
func (s *ImportService) Status() (model.ImportStatus, error) {
	imported, importedAt, err := s.store.ImportStatus()
	if err != nil {
		return model.ImportStatus{}, err
	}
	return model.ImportStatus{Imported: imported, ImportedAt: importedAt}, nil
}

// PreviewJSON parses the import document and reports what would be imported
// without writing anything.
func (s *ImportService) PreviewJSON(data []byte) (model.ImportPreview, error) {
	preview := model.ImportPreview{Rows: []model.ImportRowPreview{}, Errors: []model.ImportIssue{}, Warnings: []model.ImportIssue{}}

	imported, importedAt, err := s.store.ImportStatus()
	if err != nil {
		return preview, err
	}
	preview.AlreadyImported = imported
	preview.ImportedAt = importedAt

	parsed := importer.ParseJSON(data)
	for _, issue := range parsed.Errors {
		preview.Errors = append(preview.Errors, model.ImportIssue{Row: issue.Row, Employee: issue.Employee, Message: issue.Message})
	}
	for _, issue := range parsed.Warnings {
		preview.Warnings = append(preview.Warnings, model.ImportIssue{Row: issue.Row, Employee: issue.Employee, Message: issue.Message})
	}

	taken, err := s.store.ListUsernames()
	if err != nil {
		return preview, err
	}
	for _, emp := range parsed.Employees {
		exists, err := s.store.CedulaExists(emp.CedulaNumber, 0)
		if err != nil {
			return preview, err
		}
		if exists {
			preview.Errors = append(preview.Errors, model.ImportIssue{
				Row:      emp.Row,
				Employee: emp.FullName,
				Message:  fmt.Sprintf("La cédula %s ya existe en la base de datos.", emp.CedulaNumber),
			})
			continue
		}
		username := uniqueUsername(emp, taken)
		preview.Rows = append(preview.Rows, model.ImportRowPreview{
			Row:            emp.Row,
			CedulaNumber:   emp.CedulaNumber,
			PassportNumber: emp.PassportNumber,
			FullName:       emp.FullName,
			Dependents:     len(emp.Dependents),
			Username:       username,
		})
		preview.Employees++
		preview.Dependents += len(emp.Dependents)
	}
	return preview, nil
}

// ImportJSON performs the one-time load from the import document.
func (s *ImportService) ImportJSON(data []byte) (model.ImportResult, error) {
	imported, _, err := s.store.ImportStatus()
	if err != nil {
		return model.ImportResult{}, err
	}
	if imported {
		return model.ImportResult{}, store.ErrAlreadyImported
	}

	parsed := importer.ParseJSON(data)
	if len(parsed.Errors) > 0 {
		return model.ImportResult{}, fmt.Errorf("el archivo tiene %d error(es); revisa la vista previa", len(parsed.Errors))
	}
	if len(parsed.Employees) == 0 {
		return model.ImportResult{}, fmt.Errorf("el archivo no tiene empleados para importar")
	}

	taken, err := s.store.ListUsernames()
	if err != nil {
		return model.ImportResult{}, err
	}

	employees := make([]store.ImportEmployee, 0, len(parsed.Employees))
	for _, emp := range parsed.Employees {
		exists, err := s.store.CedulaExists(emp.CedulaNumber, 0)
		if err != nil {
			return model.ImportResult{}, err
		}
		if exists {
			return model.ImportResult{}, fmt.Errorf("la cédula %s ya existe en la base de datos", emp.CedulaNumber)
		}

		password, err := auth.GeneratePassword()
		if err != nil {
			return model.ImportResult{}, err
		}
		hash, err := auth.HashPassword(password)
		if err != nil {
			return model.ImportResult{}, err
		}

		user := store.NewUser{
			Username:         uniqueUsername(emp, taken),
			FullName:         emp.FullName,
			CedulaNumber:     emp.CedulaNumber,
			PassportNumber:   emp.PassportNumber,
			Email:            emp.Email,
			Phone:            emp.Phone,
			BirthDate:        emp.BirthDate,
			Address:          emp.Address,
			Gender:           emp.Gender,
			Nationality:      emp.Nationality,
			EducationLevel:   emp.EducationLevel,
			Profession:       emp.Profession,
			MaritalStatus:    emp.MaritalStatus,
			MarriageDate:     emp.MarriageDate,
			HomePhone:        emp.HomePhone,
			PersonalEmail:    emp.PersonalEmail,
			EmergencyName:    emp.EmergencyName,
			EmergencyPhone:   emp.EmergencyPhone,
			ConadisCard:      emp.ConadisCard,
			EmploymentStatus: emp.EmploymentStatus,
			FunctionalArea:   emp.FunctionalArea,
			Position:         emp.Position,
			ManagerName:      emp.ManagerName,
			ManagerPhone:     emp.ManagerPhone,
			HireDate:         emp.HireDate,
			WorkPhone:        emp.WorkPhone,
			City:             emp.City,
			OfficeAddress:    emp.OfficeAddress,
			PasswordHash:     hash,
			PasswordPlain:    password,
		}
		item := store.ImportEmployee{User: user, Status: portalStatus(emp.EmploymentStatus)}
		for _, dep := range emp.Dependents {
			item.Dependents = append(item.Dependents, store.NewDependent{
				FullName:     dep.FullName,
				Relationship: dep.Relationship,
				BirthDate:    dep.BirthDate,
				DeclaredAge:  dep.DeclaredAge,
			})
		}
		employees = append(employees, item)
	}

	users, dependents, importedAt, err := s.store.ImportEmployees(employees)
	if err != nil {
		return model.ImportResult{}, err
	}
	_ = s.store.AddAudit("admin", "user.import_json", "user",
		fmt.Sprintf("%d empleados, %d cargas", users, dependents))
	return model.ImportResult{Employees: users, Dependents: dependents, ImportedAt: importedAt}, nil
}

// uniqueUsername derives a portal username from the corporate email (falling
// back to the personal email, the full name and finally the ID card), and adds
// a numeric suffix when it is already taken.
func uniqueUsername(emp importer.Employee, taken map[string]bool) string {
	candidate := usernameFromEmail(emp.Email)
	if candidate == "" {
		candidate = usernameFromEmail(emp.PersonalEmail)
	}
	if candidate == "" {
		candidate = usernameFromName(emp.FullName)
	}
	if candidate == "" {
		candidate = usernameFromName(emp.CedulaNumber)
	}
	if candidate == "" {
		candidate = "empleado"
	}
	if len(candidate) < 3 {
		suffix := strings.Map(func(r rune) rune {
			if unicode.IsDigit(r) {
				return r
			}
			return -1
		}, emp.CedulaNumber)
		if suffix == "" {
			suffix = "1"
		}
		candidate = candidate + suffix
	}
	candidate = clipUsername(candidate, 32)
	base := candidate
	for i := 2; taken[candidate]; i++ {
		suffix := fmt.Sprintf("-%d", i)
		candidate = clipUsername(base, 32-len(suffix)) + suffix
	}
	taken[candidate] = true
	return candidate
}

// clipUsername truncates by runes so generated usernames never split a
// character, then trims separators from both ends.
func clipUsername(value string, max int) string {
	runes := []rune(value)
	if len(runes) > max {
		runes = runes[:max]
	}
	return strings.Trim(string(runes), "._-")
}

func usernameFromEmail(email string) string {
	email = strings.TrimSpace(strings.ToLower(email))
	if at := strings.IndexByte(email, '@'); at > 0 {
		email = email[:at]
	}
	var b strings.Builder
	lastDot := false
	for _, r := range email {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			lastDot = false
			continue
		}
		if !lastDot {
			b.WriteByte('.')
			lastDot = true
		}
	}
	return strings.Trim(b.String(), "._-")
}

func usernameFromName(name string) string {
	var b strings.Builder
	lastDot := false
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		r = foldRune(r)
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			lastDot = false
			continue
		}
		if !lastDot && b.Len() > 0 {
			b.WriteByte('.')
			lastDot = true
		}
	}
	return strings.Trim(b.String(), "._-")
}

func foldRune(r rune) rune {
	switch r {
	case 'á', 'à', 'ä', 'â', 'ã':
		return 'a'
	case 'é', 'è', 'ë', 'ê':
		return 'e'
	case 'í', 'ì', 'ï', 'î':
		return 'i'
	case 'ó', 'ò', 'ö', 'ô', 'õ':
		return 'o'
	case 'ú', 'ù', 'ü', 'û':
		return 'u'
	case 'ñ':
		return 'n'
	case 'ç':
		return 'c'
	}
	return r
}

type FileService struct {
	store    *store.Store
	storage  *storage.Storage
	notifier *notify.Service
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
	path := filepath.Join(dir, fmt.Sprintf("%d-%s%s", rec.ID, rec.Category, documentExtension(rec.Mime)))
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return err
	}
	_ = s.store.AddAudit("admin", "file.open.admin", "file", rec.Category)
	return application.Get().Browser.OpenFile(path)
}

func documentExtension(mimeType string) string {
	switch mimeType {
	case "application/pdf":
		return ".pdf"
	case "image/png":
		return ".png"
	case "image/webp":
		return ".webp"
	default:
		return ".jpg"
	}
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
type ExportService struct {
	store   *store.Store
	storage *storage.Storage
}

// ExportEmployeesXLSX writes all employees (sheet "Empleados") and their
// dependents (sheet "Cargas", referenced by EmpleadoID) to an Excel file.
func (s *ExportService) ExportEmployeesXLSX() (string, error) {
	users, err := s.store.ListUsers()
	if err != nil {
		return "", err
	}
	dependents := make(map[int64][]model.Dependent, len(users))
	for _, user := range users {
		list, err := s.store.ListDependents(user.ID)
		if err != nil {
			return "", err
		}
		dependents[user.ID] = list
	}
	data, err := export.BuildEmployeesXLSX(users, dependents)
	if err != nil {
		return "", err
	}
	path, err := application.Get().Dialog.SaveFile().
		SetFilename("empleados-"+time.Now().Format("2006-01-02")+".xlsx").
		AddFilter("Excel (*.xlsx)", "*.xlsx").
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
	_ = s.store.AddAudit("admin", "user.export_xlsx", "user", fmt.Sprintf("%d empleados", len(users)))
	return path, nil
}

// ExportFichaPDF writes the employee's personal and employment data, with
// their approved profile photo, to a PDF file. Dependents, documents and
// portal credentials are not included.
func (s *ExportService) ExportFichaPDF(userID int64) (string, error) {
	user, err := s.store.GetUser(userID)
	if err != nil {
		return "", err
	}
	var photo []byte
	if rec, recErr := s.store.GetDocumentRecord(userID, "profile_photo"); recErr == nil {
		if data, readErr := s.storage.Read(userID, rec.StoredName); readErr == nil {
			photo = data
		}
	}
	data, err := export.BuildFichaPDF(user, photo)
	if err != nil {
		return "", err
	}
	base := user.CedulaNumber
	if strings.TrimSpace(base) == "" {
		base = user.Username
	}
	filename := "ficha-" + exportFilename(base) + ".pdf"
	path, err := application.Get().Dialog.SaveFile().
		SetFilename(filename).
		AddFilter("PDF (*.pdf)", "*.pdf").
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
	_ = s.store.AddAudit("admin", "user.export_ficha_pdf", "user", user.Username)
	return path, nil
}

func exportFilename(value string) string {
	var b strings.Builder
	lastDash := true
	for _, r := range strings.ToLower(strings.TrimSpace(value)) {
		r = foldRune(r)
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			lastDash = false
			continue
		}
		if !lastDash {
			b.WriteByte('-')
			lastDash = true
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "empleado"
	}
	return out
}

// NotificationService exposes the admin inbox through Wails.
type NotificationService struct {
	store *store.Store
}

func (s *NotificationService) List(limit int) ([]model.Notification, error) {
	return s.store.ListNotifications(model.AudienceAdmin, 0, limit)
}

func (s *NotificationService) UnreadCount() (int, error) {
	return s.store.UnreadNotificationCount(model.AudienceAdmin, 0)
}

func (s *NotificationService) MarkRead(id int64) error {
	return s.store.MarkNotificationRead(id, model.AudienceAdmin, 0)
}

func (s *NotificationService) MarkAllRead() error {
	return s.store.MarkAllNotificationsRead(model.AudienceAdmin, 0)
}

// SettingsService exposes the document/field catalogs and the portal policy
// configured before sharing.
type SettingsService struct {
	store *store.Store
}

const portalPolicyKey = "portal_policy"

// Catalog returns the document and editable-field catalogs for the admin UI.
func (s *SettingsService) Catalog() model.Catalog {
	return model.Catalog{Documents: model.DocumentCatalog, Fields: model.EditableFieldCatalog}
}

// GetPortalPolicy loads the saved policy, falling back to catalog defaults.
func (s *SettingsService) GetPortalPolicy() (model.PortalPolicy, error) {
	policy := model.DefaultPortalPolicy()
	raw, ok, err := s.store.GetMeta(portalPolicyKey)
	if err != nil {
		return policy, err
	}
	if ok && raw != "" {
		var saved model.PortalPolicy
		if err := json.Unmarshal([]byte(raw), &saved); err == nil {
			policy = saved
		}
	}
	return model.NormalizePortalPolicy(policy), nil
}

// SavePortalPolicy normalizes and persists the portal policy.
func (s *SettingsService) SavePortalPolicy(policy model.PortalPolicy) (model.PortalPolicy, error) {
	normalized := model.NormalizePortalPolicy(policy)
	normalized.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	raw, err := json.Marshal(normalized)
	if err != nil {
		return normalized, err
	}
	if err := s.store.SetMeta(portalPolicyKey, string(raw)); err != nil {
		return normalized, err
	}
	_ = s.store.AddAudit("admin", "settings.portal_policy", "settings",
		fmt.Sprintf("%d campos, %d documentos", len(normalized.EditableFields), len(normalized.VisibleDocs)))
	return normalized, nil
}

const tunnelConfigKey = "tunnel_config"

// loadTunnelConfig reads the saved tunnel selection, defaulting to a quick
// tunnel.
func loadTunnelConfig(st *store.Store) model.TunnelConfig {
	cfg := model.TunnelConfig{Mode: model.TunnelModeQuick}
	raw, ok, err := st.GetMeta(tunnelConfigKey)
	if err != nil || !ok || raw == "" {
		return cfg
	}
	var saved model.TunnelConfig
	if err := json.Unmarshal([]byte(raw), &saved); err != nil {
		return cfg
	}
	cfg = saved
	cfg.Mode = strings.ToLower(strings.TrimSpace(cfg.Mode))
	if cfg.Mode == "" {
		cfg.Mode = model.TunnelModeQuick
	}
	cfg.NamedToken = strings.TrimSpace(cfg.NamedToken)
	cfg.PublicURL = strings.TrimRight(strings.TrimSpace(cfg.PublicURL), "/")
	return cfg
}

func normalizeTunnelConfig(cfg model.TunnelConfig) (model.TunnelConfig, error) {
	cfg.Mode = strings.ToLower(strings.TrimSpace(cfg.Mode))
	if cfg.Mode == "" {
		cfg.Mode = model.TunnelModeQuick
	}
	cfg.NamedToken = strings.TrimSpace(cfg.NamedToken)
	cfg.PublicURL = strings.TrimRight(strings.TrimSpace(cfg.PublicURL), "/")
	switch cfg.Mode {
	case model.TunnelModeQuick:
		return cfg, nil
	case model.TunnelModeNamed:
		if cfg.NamedToken == "" {
			return cfg, fmt.Errorf("indica el token del túnel nombrado")
		}
		if cfg.PublicURL == "" {
			return cfg, fmt.Errorf("indica la URL pública del túnel (por ejemplo https://portal.midominio.com)")
		}
		u, err := url.Parse(cfg.PublicURL)
		if err != nil || u.Scheme != "https" || u.Host == "" {
			return cfg, fmt.Errorf("la URL pública debe ser una dirección https:// válida")
		}
		return cfg, nil
	default:
		return cfg, fmt.Errorf("modo de túnel desconocido: %s", cfg.Mode)
	}
}

// ShareService ties the public link to the lifetime of the cloudflared
// process. Stopping the tunnel removes public access immediately.
type ShareService struct {
	store  *store.Store
	tunnel *tunnel.Manager
	portal *portal.Server

	notify func(model.ShareState)

	opMu sync.Mutex

	mu         sync.RWMutex
	active     bool
	connecting bool
	mode       string
	link       string
	createdAt  time.Time
	expiresAt  time.Time
	timer      *time.Timer
	lastErr    string
	runID      int
}

func (s *ShareService) emit() {
	if s.notify == nil {
		return
	}
	s.notify(s.State())
}

func (s *ShareService) State() model.ShareState {
	s.mu.RLock()
	defer s.mu.RUnlock()
	mode := s.mode
	if mode == "" {
		mode = model.TunnelModeQuick
	}
	if s.active && s.link != "" {
		shareState := model.ShareState{
			Active:    true,
			Mode:      mode,
			Link:      s.link,
			CreatedAt: s.createdAt.UTC().Format(time.RFC3339),
			ExpiresAt: s.expiresAt.UTC().Format(time.RFC3339),
		}

		return shareState
	}

	shareState := model.ShareState{
		Connecting: s.connecting,
		Mode:       mode,
		Error:      s.lastErr,
	}
	return shareState
}

func (s *ShareService) Create(ttlHours int) (model.ShareState, error) {
	s.opMu.Lock()
	s.mu.RLock()
	busy := s.active || s.connecting
	s.mu.RUnlock()
	if busy {
		s.opMu.Unlock()
		return model.ShareState{}, fmt.Errorf("ya hay un enlace generándose o activo")
	}
	if ttlHours <= 0 {
		ttlHours = model.DefaultShareTTLHours
	}
	if ttlHours > model.MaxShareTTLHours {
		ttlHours = model.MaxShareTTLHours
	}
	cfg, err := normalizeTunnelConfig(loadTunnelConfig(s.store))
	if err != nil {
		s.opMu.Unlock()
		return model.ShareState{}, err
	}

	s.mu.Lock()
	s.connecting = true
	s.mode = cfg.Mode
	s.link = ""
	s.lastErr = ""
	s.runID++
	runID := s.runID
	s.mu.Unlock()
	s.opMu.Unlock()

	s.emit()

	s.portal.SetSharing(false)
	_ = s.store.DeleteAllSessions()
	s.tunnel.Stop()

	if err := s.tunnel.Start(s.portal.URL(), cfg); err != nil {
		s.mu.Lock()
		s.connecting = false
		s.lastErr = err.Error()
		s.mu.Unlock()

		s.emit()
		return model.ShareState{}, err
	}

	go s.finishConnect(runID, ttlHours)
	return s.State(), nil
}

func (s *ShareService) finishConnect(runID, ttlHours int) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	link, err := s.tunnel.WaitForReady(ctx)

	s.opMu.Lock()
	defer s.opMu.Unlock()

	s.mu.Lock()
	if s.runID != runID || !s.connecting {
		s.mu.Unlock()
		return
	}
	if err != nil {
		s.connecting = false
		s.lastErr = err.Error()
		s.mu.Unlock()
		s.tunnel.Stop()
		s.portal.SetSharing(false)
		s.emit()
		return
	}

	now := time.Now()
	expires := now.Add(time.Duration(ttlHours) * time.Hour)
	s.active = true
	s.connecting = false
	s.link = strings.TrimRight(link, "/")
	s.createdAt = now
	s.expiresAt = expires
	s.lastErr = ""
	s.timer = time.AfterFunc(expires.Sub(now), func() {
		_ = s.StopSharing()
		_ = s.store.AddAudit("system", "share.expire", "share", "Caducidad automática")
	})
	s.mu.Unlock()

	s.portal.SetSharing(true)
	s.emit()
	_ = s.store.AddAudit("admin", "share.start", "share", fmt.Sprintf("%d h", ttlHours))
}

func (s *ShareService) StopSharing() error {
	s.opMu.Lock()
	defer s.opMu.Unlock()

	s.mu.Lock()
	wasActive := s.active || s.connecting
	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
	s.runID++
	s.active = false
	s.connecting = false
	s.mode = ""
	s.link = ""
	s.createdAt = time.Time{}
	s.expiresAt = time.Time{}
	s.lastErr = ""
	s.mu.Unlock()

	s.portal.SetSharing(false)
	_ = s.store.DeleteAllSessions()
	s.tunnel.Stop()

	s.emit()
	if wasActive {
		_ = s.store.AddAudit("admin", "share.stop", "share", "Dejar de compartir")
	}
	return nil
}

// TunnelService exposes cloudflared binary management and tunnel selection to
// the admin UI.
type TunnelService struct {
	store  *store.Store
	tunnel *tunnel.Manager
	portal *portal.Server
	share  *ShareService
}

func (s *TunnelService) settings() model.TunnelSettings {
	cfg := loadTunnelConfig(s.store)
	return model.TunnelSettings{
		Mode:      cfg.Mode,
		PublicURL: cfg.PublicURL,
		HasToken:  cfg.NamedToken != "",
		Binary:    s.tunnel.CheckBinary(),
	}
}

// Settings returns the saved tunnel mode plus the cloudflared binary status.
func (s *TunnelService) Settings() (model.TunnelSettings, error) {
	return s.settings(), nil
}

// SaveConfig normalizes and persists the tunnel selection. An empty token
// keeps the token that was already stored.
func (s *TunnelService) SaveConfig(input model.TunnelConfigInput) (model.TunnelSettings, error) {
	current := loadTunnelConfig(s.store)
	token := strings.TrimSpace(input.NamedToken)
	if token == "" {
		token = current.NamedToken
	}
	cfg, err := normalizeTunnelConfig(model.TunnelConfig{
		Mode:       input.Mode,
		NamedToken: token,
		PublicURL:  input.PublicURL,
	})
	if err != nil {
		return s.settings(), err
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		return s.settings(), err
	}
	if err := s.store.SetMeta(tunnelConfigKey, string(raw)); err != nil {
		return s.settings(), err
	}
	detail := "modo rápido"
	if cfg.Mode == model.TunnelModeNamed {
		detail = "túnel nombrado · " + cfg.PublicURL
	}
	_ = s.store.AddAudit("admin", "settings.tunnel", "settings", detail)
	return s.settings(), nil
}

// TestConfig starts the saved tunnel briefly and verifies the public URL
// reaches the portal. It refuses to run while a share is active.
func (s *TunnelService) TestConfig() (string, error) {
	if st := s.share.State(); st.Active || st.Connecting {
		return "", fmt.Errorf("deja de compartir antes de probar la configuración")
	}
	cfg, err := normalizeTunnelConfig(loadTunnelConfig(s.store))
	if err != nil {
		return "", err
	}
	s.tunnel.Stop()
	if err := s.tunnel.Start(s.portal.URL(), cfg); err != nil {
		return "", err
	}
	defer s.tunnel.Stop()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	link, err := s.tunnel.WaitForReady(ctx)
	if err != nil {
		return "", err
	}
	return strings.TrimRight(link, "/"), nil
}
