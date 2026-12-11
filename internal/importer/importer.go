// Package importer parses the employee CSV ("DETALLE PARA FICHAS") without
// touching the database. It maps columns by normalized header name, so column
// order and extra columns do not matter.
package importer

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"wailsangular/internal/model"
)

// Issue is a problem found while parsing an import file. Row is the physical
// row for CSV imports and the employee position for JSON imports; Employee is
// a human label ("APELLIDOS Y NOMBRES") when the format allows one.
type Issue struct {
	Row      int
	Employee string
	Message  string
}

// Dependent is a family member extracted from the "HIJOS" / "edad N" /
// "fecha de nacimiento N" column groups.
type Dependent struct {
	FullName     string
	Relationship string
	BirthDate    string
	DeclaredAge  int
}

// Employee is one parsed CSV row, ready to become a User + Dependents.
type Employee struct {
	Row              int
	CedulaNumber     string
	PassportNumber   string
	FullName         string
	EmploymentStatus string
	Gender           string
	BirthDate        string
	Nationality      string
	EducationLevel   string
	Profession       string
	HomePhone        string
	Phone            string
	PersonalEmail    string
	Address          string
	MaritalStatus    string
	MarriageDate     string
	EmergencyName    string
	EmergencyPhone   string
	ConadisCard      string
	FunctionalArea   string
	Position         string
	ManagerName      string
	ManagerPhone     string
	HireDate         string
	WorkPhone        string
	Email            string
	City             string
	OfficeAddress    string
	Dependents       []Dependent
}

// Preview is the non-destructive result of parsing an import file.
type Preview struct {
	Format    string // "csv" or "json"
	Employees []Employee
	Errors    []Issue
	Warnings  []Issue
}

// Parse reads a CSV file and returns every valid employee plus row-level
// issues. It never fails: structural problems are reported in Errors.
func Parse(data []byte) Preview {
	p := Preview{Format: "csv"}
	text := decodeText(data)
	if strings.TrimSpace(text) == "" {
		p.Errors = append(p.Errors, Issue{Message: "El archivo está vacío."})
		return p
	}

	reader := csv.NewReader(strings.NewReader(text))
	reader.Comma = detectDelimiter(text)
	reader.LazyQuotes = true
	reader.TrimLeadingSpace = true
	reader.FieldsPerRecord = -1

	header, err := reader.Read()
	if err != nil {
		p.Errors = append(p.Errors, Issue{Message: "No se pudo leer el encabezado del CSV: " + err.Error()})
		return p
	}
	cols := mapHeaders(header)

	required := []struct {
		label string
		key   string
	}{
		{"# DE IDENTIFICACION", "identificacion"},
		{"APELLIDOS Y NOMBRES", "nombre"},
	}
	for _, req := range required {
		if _, ok := cols[req.key]; !ok {
			p.Errors = append(p.Errors, Issue{Message: fmt.Sprintf("Falta la columna obligatoria %q.", req.label)})
		}
	}
	if len(p.Errors) > 0 {
		return p
	}

	seenDocs := map[string]int{}
	row := 1
	for {
		record, err := reader.Read()
		if err == io.EOF {
			break
		}
		row++
		if err != nil {
			p.Errors = append(p.Errors, Issue{Row: row, Message: "Fila ilegible: " + err.Error()})
			continue
		}
		if isBlank(record) {
			continue
		}

		emp, issues, warnings := parseRow(row, record, cols)
		p.Errors = append(p.Errors, issues...)
		p.Warnings = append(p.Warnings, warnings...)
		if len(issues) > 0 {
			continue
		}
		if prev, dup := seenDocs[emp.CedulaNumber]; dup {
			p.Errors = append(p.Errors, Issue{
				Row:     row,
				Message: fmt.Sprintf("La cédula %s ya aparece en la fila %d.", emp.CedulaNumber, prev),
			})
			continue
		}
		seenDocs[emp.CedulaNumber] = row
		p.Employees = append(p.Employees, emp)
	}

	if len(p.Employees) > 0 {
		if _, ok := cols["passport"]; !ok {
			p.Warnings = append(p.Warnings, Issue{
				Message: "El CSV no incluye pasaporte: las fichas quedarán con el pasaporte pendiente.",
			})
		}
	}

	if len(p.Employees) == 0 && len(p.Errors) == 0 {
		p.Errors = append(p.Errors, Issue{Message: "El archivo no tiene filas de empleados."})
	}
	return p
}

func parseRow(row int, record []string, cols map[string]int) (Employee, []Issue, []Issue) {
	var issues []Issue
	var warnings []Issue
	get := func(key string) string {
		idx, ok := cols[key]
		if !ok || idx >= len(record) {
			return ""
		}
		return clean(record[idx])
	}

	emp := Employee{
		Row:              row,
		CedulaNumber:     get("identificacion"),
		PassportNumber:   get("passport"),
		FullName:         get("nombre"),
		EmploymentStatus: get("estatus"),
		Gender:           get("genero"),
		Nationality:      get("nacionalidad"),
		EducationLevel:   get("educacion"),
		Profession:       get("profesion"),
		HomePhone:        get("telefono_casa"),
		Phone:            get("celular"),
		PersonalEmail:    get("mail_personal"),
		Address:          get("direccion_casa"),
		MaritalStatus:    get("estado_civil"),
		EmergencyName:    get("emergencia_nombre"),
		EmergencyPhone:   get("emergencia_numero"),
		ConadisCard:      get("conadis"),
		FunctionalArea:   get("area"),
		Position:         get("cargo"),
		ManagerName:      get("jefe"),
		ManagerPhone:     get("jefe_contacto"),
		WorkPhone:        get("numero_empresarial"),
		Email:            get("mail_empresarial"),
		City:             get("ciudad"),
		OfficeAddress:    get("direccion_oficina"),
	}

	if emp.CedulaNumber == "" {
		issues = append(issues, Issue{Row: row, Message: "Falta el número de identificación."})
	}
	if strings.TrimSpace(emp.FullName) == "" {
		issues = append(issues, Issue{Row: row, Message: "Faltan los apellidos y nombres."})
	}

	emp.BirthDate = parseDateField(row, get("nacimiento"), "fecha de nacimiento", &issues)
	emp.MarriageDate = parseDateField(row, get("matrimonio"), "fecha de matrimonio", &issues)
	emp.HireDate = parseDateField(row, get("ingreso"), "fecha de ingreso", &issues)

	expectedChildren := 0
	if raw := get("hijos"); raw != "" {
		if n, ok := leadingInt(raw); ok {
			expectedChildren = n
		} else {
			warnings = append(warnings, Issue{Row: row, Message: fmt.Sprintf("La columna HIJOS no es un número (%q).", raw)})
		}
	}

	children := 0
	for i := 1; i <= 4; i++ {
		dateKey := "nacimiento_hijo"
		ageKey := "edad_hijo"
		if i > 1 {
			dateKey = fmt.Sprintf("nacimiento_hijo_%d", i)
			ageKey = fmt.Sprintf("edad_hijo_%d", i)
		}
		rawDate := get(dateKey)
		rawAge := get(ageKey)
		if rawDate == "" && rawAge == "" {
			continue
		}
		birth := parseDateField(row, rawDate, fmt.Sprintf("fecha de nacimiento del hijo %d", i), &issues)
		age := 0
		if rawAge != "" {
			if n, ok := leadingInt(rawAge); ok && n >= 0 && n <= model.DependentAgeMax {
				age = n
			} else {
				warnings = append(warnings, Issue{Row: row, Message: fmt.Sprintf("La edad del hijo %d no es válida (%q).", i, rawAge)})
			}
		}
		children++
		emp.Dependents = append(emp.Dependents, Dependent{
			FullName:     fmt.Sprintf("Hijo %d", i),
			Relationship: model.RelationshipChild,
			BirthDate:    birth,
			DeclaredAge:  age,
		})
	}

	if expectedChildren != children {
		warnings = append(warnings, Issue{
			Row: row,
			Message: fmt.Sprintf("HIJOS indica %d pero se encontraron %d registro(s) de hijos.",
				expectedChildren, children),
		})
	}
	return emp, issues, warnings
}

func mapHeaders(header []string) map[string]int {
	cols := make(map[string]int, len(header))
	for i, h := range header {
		cols[normalizeHeader(h)] = i
	}

	// Normalize the keys used by parseRow to the flattened header text.
	out := make(map[string]int, len(cols))
	type mapping struct {
		key      string
		prefixes []string
	}
	mappings := []mapping{
		{"identificacion", []string{"de identificacion", "identificacion", "cedula"}},
		{"passport", []string{"pasaporte", "numero de pasaporte", "numero pasaporte"}},
		{"nombre", []string{"apellidos y nombres", "apellidos nombres"}},
		{"estatus", []string{"estatus"}},
		{"genero", []string{"genero"}},
		{"nacimiento", []string{"fecha de nacimiento"}},
		{"nacionalidad", []string{"nacionalidad"}},
		{"educacion", []string{"nivel de educacion"}},
		{"profesion", []string{"profesion"}},
		{"telefono_casa", []string{"telefono casa"}},
		{"celular", []string{"telefono celular personal", "celular personal"}},
		{"mail_personal", []string{"mail personal"}},
		{"direccion_casa", []string{"direccion casa"}},
		{"estado_civil", []string{"estado civil"}},
		{"matrimonio", []string{"fecha matrimonio o union de hecho", "fecha matrimonio"}},
		{"hijos", []string{"hijos"}},
		{"edad_hijo", []string{"edad"}},
		{"nacimiento_hijo", []string{"fecha de nacimiento 1"}},
		{"edad_hijo_2", []string{"edad 2"}},
		{"nacimiento_hijo_2", []string{"fecha de nacimiento 2"}},
		{"edad_hijo_3", []string{"edad 3"}},
		{"nacimiento_hijo_3", []string{"fecha de nacimiento 3"}},
		{"edad_hijo_4", []string{"edad 4"}},
		{"nacimiento_hijo_4", []string{"fecha de nacimiento 4"}},
		{"emergencia_numero", []string{"numero en caso de emergencia"}},
		{"emergencia_nombre", []string{"nombres contacto en caso de emergencia"}},
		{"conadis", []string{"carnet conadis"}},
		{"area", []string{"area funcional"}},
		{"cargo", []string{"cargo"}},
		{"jefe", []string{"jefe directo"}},
		{"jefe_contacto", []string{"contacto jefe directo"}},
		{"ingreso", []string{"fecha de ingreso"}},
		{"numero_empresarial", []string{"numero empresarial"}},
		{"mail_empresarial", []string{"mail empresarial"}},
		{"ciudad", []string{"ciudad"}},
		{"direccion_oficina", []string{"direccion oficina"}},
	}
	for _, m := range mappings {
		for _, prefix := range m.prefixes {
			if idx, ok := cols[prefix]; ok {
				out[m.key] = idx
				break
			}
		}
	}
	return out
}

var diacritics = map[rune]rune{
	'á': 'a', 'à': 'a', 'ä': 'a', 'â': 'a', 'ã': 'a',
	'é': 'e', 'è': 'e', 'ë': 'e', 'ê': 'e',
	'í': 'i', 'ì': 'i', 'ï': 'i', 'î': 'i',
	'ó': 'o', 'ò': 'o', 'ö': 'o', 'ô': 'o', 'õ': 'o',
	'ú': 'u', 'ù': 'u', 'ü': 'u', 'û': 'u',
	'ñ': 'n', 'ç': 'c',
}

// normalizeHeader lowercases, removes accents and collapses everything that is
// not a letter or digit into single spaces.
func normalizeHeader(value string) string {
	var b strings.Builder
	space := true
	for _, r := range strings.ToLower(strings.TrimSpace(value)) {
		if folded, ok := diacritics[r]; ok {
			r = folded
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			space = false
			continue
		}
		if !space {
			b.WriteByte(' ')
			space = true
		}
	}
	return strings.TrimSpace(b.String())
}

func detectDelimiter(text string) rune {
	line := text
	if idx := strings.IndexByte(text, '\n'); idx >= 0 {
		line = text[:idx]
	}
	semicolons := strings.Count(line, ";")
	commas := strings.Count(line, ",")
	if semicolons >= commas {
		return ';'
	}
	return ','
}

func decodeText(data []byte) string {
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	if isValidUTF8(data) {
		return string(data)
	}
	// Fall back to a byte-per-rune decode (Latin-1 / Windows-1252 accents).
	runes := make([]rune, len(data))
	for i, b := range data {
		runes[i] = rune(b)
	}
	return string(runes)
}

func isValidUTF8(data []byte) bool {
	return utf8.Valid(data)
}

func isBlank(record []string) bool {
	for _, v := range record {
		if strings.TrimSpace(v) != "" {
			return false
		}
	}
	return true
}

// clean trims a cell and maps the spreadsheet's "NA" placeholders to empty.
func clean(value string) string {
	v := strings.TrimSpace(value)
	switch strings.ToLower(v) {
	case "", "na", "n/a", "n.a.", "-", "--":
		return ""
	}
	return v
}

var leadingDigits = regexp.MustCompile(`^\s*(\d{1,3})`)

func leadingInt(value string) (int, bool) {
	match := leadingDigits.FindStringSubmatch(value)
	if len(match) != 2 {
		return 0, false
	}
	n, err := strconv.Atoi(match[1])
	return n, err == nil
}

var dateLayouts = []string{
	"2006-01-02",
	"2/1/2006", "02/01/2006",
	"2-1-2006", "02-01-2006",
	"2/1/06",
	"2006-01-02T15:04:05Z07:00",
	"2006-01-02T15:04:05",
}

// parseDate normalizes a date to ISO (YYYY-MM-DD). The second result is false
// when the value is present but invalid; empty values are valid and return "".
func parseDate(raw string) (string, bool) {
	raw = clean(raw)
	if raw == "" {
		return "", true
	}
	for _, layout := range dateLayouts {
		if t, err := time.Parse(layout, raw); err == nil {
			if t.Year() < 1900 || t.Year() > 2100 {
				return "", false
			}
			return t.Format("2006-01-02"), true
		}
	}
	return "", false
}

func parseDateField(row int, raw, label string, issues *[]Issue) string {
	value, ok := parseDate(raw)
	if !ok {
		*issues = append(*issues, Issue{Row: row, Message: fmt.Sprintf("La %s no es válida (%q).", label, clean(raw))})
	}
	return value
}

// ageFromISO returns whole years elapsed from an ISO date, or 0 when unknown.
func ageFromISO(value string) int {
	birth, err := time.Parse("2006-01-02", value)
	if err != nil {
		return 0
	}
	now := time.Now()
	age := now.Year() - birth.Year()
	if now.Month() < birth.Month() || (now.Month() == birth.Month() && now.Day() < birth.Day()) {
		age--
	}
	if age < 0 || age > model.DependentAgeMax {
		return 0
	}
	return age
}
