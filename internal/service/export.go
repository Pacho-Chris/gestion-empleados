package service

import (
	"fmt"
	"os"
	"strings"
	"time"
	"unicode"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/Pacho-Chris/gestion-empleados/internal/export"
	"github.com/Pacho-Chris/gestion-empleados/internal/model"
	"github.com/Pacho-Chris/gestion-empleados/internal/storage"
	"github.com/Pacho-Chris/gestion-empleados/internal/store"
)

type ExportService struct {
	store   *store.Store
	storage *storage.Storage
}

func NewExportService(st *store.Store, stg *storage.Storage) *ExportService {
	return &ExportService{store: st, storage: stg}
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
