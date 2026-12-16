package service

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/Pacho-Chris/gestion-empleados/internal/auth"
	"github.com/Pacho-Chris/gestion-empleados/internal/importer"
	"github.com/Pacho-Chris/gestion-empleados/internal/model"
	"github.com/Pacho-Chris/gestion-empleados/internal/store"
)

// --- one-time import ---

// ImportService performs the one-time initial load of employees from a JSON
// file.
type ImportService struct {
	store *store.Store
}

func NewImportService(st *store.Store) *ImportService {
	return &ImportService{store: st}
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
