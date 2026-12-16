// Package importer parses the employee JSON import document without touching
// the database. It also holds the shared normalization helpers used by the
// JSON parser.
package importer

import (
	"bytes"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Pacho-Chris/gestion-empleados/internal/model"
)

// Issue is a problem found while parsing the import document. Row is the
// employee position (1-based) and Employee is the human label shown in the
// preview.
type Issue struct {
	Row      int
	Employee string
	Message  string
}

// Dependent is a family member extracted from the "dependents" array.
type Dependent struct {
	FullName     string
	Relationship string
	BirthDate    string
	DeclaredAge  int
}

// Employee is one parsed employee, ready to become a User + Dependents.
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
	Employees []Employee
	Errors    []Issue
	Warnings  []Issue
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

// clean trims a value and maps spreadsheet placeholders to empty.
func clean(value string) string {
	v := strings.TrimSpace(value)
	switch strings.ToLower(v) {
	case "", "na", "n/a", "n.a.", "-", "--":
		return ""
	}
	return v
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
