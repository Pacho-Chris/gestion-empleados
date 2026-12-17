package service

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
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

// ExportAll asks for a destination folder and writes a complete export
// bundle inside a timestamped folder: datos.xlsx plus one folder per employee
// with their current and historical approved documents, dependent documents
// and approved monthly roles.
func (s *ExportService) ExportAll() (string, error) {
	baseDir, err := application.Get().Dialog.OpenFile().
		SetTitle("Selecciona la carpeta donde guardar la exportación").
		CanChooseFiles(false).
		CanChooseDirectories(true).
		CanCreateDirectories(true).
		PromptForSingleSelection()
	if err != nil {
		return "", err
	}
	if baseDir == "" {
		return "", nil
	}
	return s.writeExportTo(baseDir)
}

func (s *ExportService) writeExportTo(baseDir string) (string, error) {
	users, err := s.store.ListUsers()
	if err != nil {
		return "", err
	}
	baseFolder := "gestion-empleados-" + time.Now().Format("2006-01-02_150405")
	root := filepath.Join(baseDir, baseFolder)
	for suffix := 1; ; suffix++ {
		if _, err := os.Stat(root); os.IsNotExist(err) {
			break
		}
		root = filepath.Join(baseDir, fmt.Sprintf("%s-%d", baseFolder, suffix))
	}
	if err := os.Mkdir(root, 0o700); err != nil {
		return "", err
	}
	success := false
	defer func() {
		if !success {
			_ = os.RemoveAll(root)
		}
	}()

	workbook := export.ExportWorkbook{
		Users:      users,
		Dependents: make(map[int64][]model.Dependent, len(users)),
	}
	fileCount := 0

	for _, user := range users {
		dependents, err := s.store.ListDependents(user.ID)
		if err != nil {
			return "", err
		}
		workbook.Dependents[user.ID] = dependents
		employeeFolder := fmt.Sprintf("%04d - %s", user.ID, exportSafeSegment(user.FullName, user.Username))
		documentsPath := path.Join("empleados", employeeFolder, "documentos")
		dependentDocumentsPath := path.Join("empleados", employeeFolder, "cargas")
		rolesPath := path.Join("empleados", employeeFolder, "roles")
		hasEmployeeDocs, hasDependentDocs, hasRoles := false, false, false

		files, err := s.store.ListFilesByUser(user.ID)
		if err != nil {
			return "", err
		}
		approvedFiles := make([]model.File, 0, len(files))
		for _, file := range files {
			if file.ReviewStatus == model.ReviewApproved {
				approvedFiles = append(approvedFiles, file)
			}
		}
		sort.Slice(approvedFiles, func(i, j int) bool {
			if approvedFiles[i].Category != approvedFiles[j].Category {
				return approvedFiles[i].Category < approvedFiles[j].Category
			}
			return approvedFiles[i].ID < approvedFiles[j].ID
		})
		historyDocs := map[string]int{}
		for _, file := range approvedFiles {
			rec, err := s.store.GetFileRecord(file.ID)
			if err != nil {
				return "", err
			}
			ext := exportFileExtension(file.Mime, file.OriginalName)
			name := file.Category + "_vigente" + ext
			if file.SupersededAt != "" {
				historyDocs[file.Category]++
				name = fmt.Sprintf("%s_historial_%d%s", file.Category, historyDocs[file.Category], ext)
			}
			rel := path.Join(documentsPath, file.Category, name)
			if err := s.copyStoredFile(user.ID, rec.StoredName, root, rel); err != nil {
				return "", err
			}
			hasEmployeeDocs = true
			fileCount++
		}

		for _, dependent := range dependents {
			dependentFolder := fmt.Sprintf("%04d - %s", dependent.ID, exportSafeSegment(dependent.FullName, "carga"))
			records, err := s.store.ListDependentDocumentRecords(dependent.ID)
			if err != nil {
				return "", err
			}
			historyDependentDocs := map[string]int{}
			docName := func(base, ext string, superseded bool) string {
				if !superseded {
					return base + "_vigente" + ext
				}
				historyDependentDocs[base]++
				return fmt.Sprintf("%s_historial_%d%s", base, historyDependentDocs[base], ext)
			}
			for _, rec := range records {
				if rec.ReviewStatus != model.ReviewApproved {
					continue
				}
				superseded := rec.SupersededAt != ""
				frontExt := exportFileExtension(rec.Mime, rec.OriginalName)
				frontRel := path.Join(dependentDocumentsPath, dependentFolder, rec.Type,
					docName(model.DependentDocumentBaseName(rec.Type, "front"), frontExt, superseded))
				if err := s.copyStoredFile(user.ID, rec.StoredName, root, frontRel); err != nil {
					return "", err
				}
				hasDependentDocs = true
				fileCount++
				if rec.BackStoredName == "" {
					continue
				}
				backExt := exportFileExtension(rec.BackMime, rec.BackOriginalName)
				backRel := path.Join(dependentDocumentsPath, dependentFolder, rec.Type,
					docName(model.DependentDocumentBaseName(rec.Type, "back"), backExt, superseded))
				if err := s.copyStoredFile(user.ID, rec.BackStoredName, root, backRel); err != nil {
					return "", err
				}
				hasDependentDocs = true
				fileCount++
			}
		}

		roles, err := s.store.ListRoles(user.ID)
		if err != nil {
			return "", err
		}
		for _, role := range roles {
			if role.ReviewStatus != model.ReviewApproved {
				continue
			}
			rec, err := s.store.GetRoleRecord(role.ID)
			if err != nil {
				return "", err
			}
			ext := exportFileExtension(role.Mime, role.OriginalName)
			rel := path.Join(rolesPath, model.RoleDocumentFileName(role.Period, ext))
			if err := s.copyStoredFile(user.ID, rec.StoredName, root, rel); err != nil {
				return "", err
			}
			hasRoles = true
			fileCount++
		}

		linkRow := export.ExportDocumentLinksRow{
			EmployeeID: user.ID,
			Employee:   user.FullName,
		}
		if hasEmployeeDocs {
			linkRow.DocumentsPath = documentsPath
		}
		if hasDependentDocs {
			linkRow.DependentDocumentsPath = dependentDocumentsPath
		}
		if hasRoles {
			linkRow.RolesPath = rolesPath
		}
		workbook.DocumentLinks = append(workbook.DocumentLinks, linkRow)
	}

	data, err := export.BuildExportXLSX(workbook)
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(root, "datos.xlsx"), data, 0o600); err != nil {
		return "", err
	}
	_ = s.store.AddAudit("admin", "user.export_all", "user", fmt.Sprintf("%d empleados, %d archivos", len(users), fileCount))
	success = true
	return root, nil
}

func (s *ExportService) copyStoredFile(userID int64, storedName, root, rel string) error {
	data, err := s.storage.Read(userID, storedName)
	if err != nil {
		return err
	}
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
		return err
	}
	return os.WriteFile(full, data, 0o600)
}

func exportFileExtension(mime, originalName string) string {
	if ext, ok := model.DocumentExtension(mime); ok {
		return ext
	}
	if ext := strings.ToLower(filepath.Ext(originalName)); ext != "" {
		return ext
	}
	return ""
}

func exportSafeSegment(value, fallback string) string {
	value = strings.TrimSpace(value)
	var b strings.Builder
	for _, r := range value {
		if r < 32 || strings.ContainsRune(`<>:"/\|?*`, r) {
			b.WriteRune(' ')
			continue
		}
		b.WriteRune(r)
	}
	out := strings.Trim(strings.Join(strings.Fields(b.String()), " "), ". ")
	if runes := []rune(out); len(runes) > 80 {
		out = strings.TrimSpace(string(runes[:80]))
	}
	if out == "" {
		out = exportSafeSegment(fallback, "archivo")
		if out == "archivo" && fallback == "archivo" {
			return "archivo"
		}
	}
	return out
}

// ExportFichaPDF writes the employee's personal and employment data, with
// their approved profile photo, to a PDF file. Dependents, documents and
// portal access links are not included.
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
