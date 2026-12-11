package importer

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"wailsangular/internal/model"
)

// jsonSchemaVersion is the only document version this importer understands.
const jsonSchemaVersion = 1

// jsonFile is the documented import document:
//
//	{ "schemaVersion": 1, "employees": [ ... ] }
//
// A bare array of employees is also accepted for convenience.
type jsonFile struct {
	SchemaVersion int            `json:"schemaVersion"`
	Employees     []jsonEmployee `json:"employees"`
}

type jsonEmployee struct {
	Identification        string          `json:"identification"`
	Passport              string          `json:"passport"`
	FullName              string          `json:"fullName"`
	EmploymentStatus      string          `json:"employmentStatus"`
	Gender                string          `json:"gender"`
	BirthDate             string          `json:"birthDate"`
	Nationality           string          `json:"nationality"`
	EducationLevel        string          `json:"educationLevel"`
	Profession            string          `json:"profession"`
	HomePhone             string          `json:"homePhone"`
	MobilePhone           string          `json:"mobilePhone"`
	PersonalEmail         string          `json:"personalEmail"`
	Address               string          `json:"address"`
	MaritalStatus         string          `json:"maritalStatus"`
	MarriageDate          string          `json:"marriageDate"`
	EmergencyContactName  string          `json:"emergencyContactName"`
	EmergencyContactPhone string          `json:"emergencyContactPhone"`
	ConadisCard           string          `json:"conadisCard"`
	FunctionalArea        string          `json:"functionalArea"`
	Position              string          `json:"position"`
	ManagerName           string          `json:"managerName"`
	ManagerPhone          string          `json:"managerPhone"`
	HireDate              string          `json:"hireDate"`
	WorkPhone             string          `json:"workPhone"`
	WorkEmail             string          `json:"workEmail"`
	City                  string          `json:"city"`
	OfficeAddress         string          `json:"officeAddress"`
	Dependents            []jsonDependent `json:"dependents"`
}

type jsonDependent struct {
	FullName     string `json:"fullName"`
	Relationship string `json:"relationship"`
	BirthDate    string `json:"birthDate"`
	DeclaredAge  int    `json:"declaredAge"`
}

// ParseFile picks the parser from the file name or the first meaningful
// character, so the UI can accept .csv and .json through a single entry point.
func ParseFile(name string, data []byte) Preview {
	text := strings.TrimSpace(decodeText(data))
	lowerName := strings.ToLower(strings.TrimSpace(name))
	if strings.HasSuffix(lowerName, ".json") ||
		strings.HasPrefix(text, "{") || strings.HasPrefix(text, "[") {
		return ParseJSON(data)
	}
	return Parse(data)
}

// ParseJSON reads the JSON import document and never fails: structural
// problems are reported in Errors so the preview can show them.
func ParseJSON(data []byte) Preview {
	p := Preview{Format: "json", Employees: []Employee{}, Errors: []Issue{}, Warnings: []Issue{}}

	text := strings.TrimSpace(decodeText(data))
	if text == "" {
		p.Errors = append(p.Errors, Issue{Message: "El archivo está vacío."})
		return p
	}

	dec := json.NewDecoder(strings.NewReader(text))
	dec.DisallowUnknownFields()

	var employees []jsonEmployee
	if strings.HasPrefix(text, "[") {
		if err := dec.Decode(&employees); err != nil {
			p.Errors = append(p.Errors, Issue{Message: jsonErrorMessage(err)})
			return p
		}
	} else {
		var doc jsonFile
		if err := dec.Decode(&doc); err != nil {
			p.Errors = append(p.Errors, Issue{Message: jsonErrorMessage(err)})
			return p
		}
		if doc.SchemaVersion != 0 && doc.SchemaVersion != jsonSchemaVersion {
			p.Errors = append(p.Errors, Issue{Message: fmt.Sprintf(
				"La versión del esquema es %d; este sistema espera schemaVersion %d.",
				doc.SchemaVersion, jsonSchemaVersion)})
			return p
		}
		employees = doc.Employees
	}

	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		p.Errors = append(p.Errors, Issue{Message: "Hay contenido adicional después del JSON."})
		return p
	}

	if len(employees) == 0 {
		p.Errors = append(p.Errors, Issue{Message: "El JSON no contiene empleados."})
		return p
	}

	seenDocs := map[string]int{}
	for i, raw := range employees {
		emp, issues, warnings := parseJSONEmployee(i+1, raw)
		p.Errors = append(p.Errors, issues...)
		p.Warnings = append(p.Warnings, warnings...)
		if len(issues) > 0 {
			continue
		}
		if prev, dup := seenDocs[emp.CedulaNumber]; dup {
			p.Errors = append(p.Errors, Issue{
				Row:      i + 1,
				Employee: employeeLabel(emp, i+1),
				Message:  fmt.Sprintf("La cédula %s ya aparece en el empleado %d.", emp.CedulaNumber, prev),
			})
			continue
		}
		seenDocs[emp.CedulaNumber] = i + 1
		p.Employees = append(p.Employees, emp)
	}

	return p
}

func jsonErrorMessage(err error) string {
	message := strings.TrimSpace(err.Error())
	message = strings.TrimPrefix(message, "json: ")
	if strings.HasPrefix(message, "unknown field ") {
		return "Campo no reconocido en el JSON: " + strings.TrimPrefix(message, "unknown field ")
	}
	return "El JSON no es válido: " + message
}

func parseJSONEmployee(position int, raw jsonEmployee) (Employee, []Issue, []Issue) {
	var issues, warnings []Issue

	emp := Employee{
		Row:              position,
		CedulaNumber:     clean(raw.Identification),
		PassportNumber:   clean(raw.Passport),
		FullName:         clean(raw.FullName),
		EmploymentStatus: clean(raw.EmploymentStatus),
		Gender:           clean(raw.Gender),
		Nationality:      clean(raw.Nationality),
		EducationLevel:   clean(raw.EducationLevel),
		Profession:       clean(raw.Profession),
		HomePhone:        clean(raw.HomePhone),
		Phone:            clean(raw.MobilePhone),
		PersonalEmail:    clean(raw.PersonalEmail),
		Address:          clean(raw.Address),
		MaritalStatus:    clean(raw.MaritalStatus),
		EmergencyName:    clean(raw.EmergencyContactName),
		EmergencyPhone:   clean(raw.EmergencyContactPhone),
		ConadisCard:      clean(raw.ConadisCard),
		FunctionalArea:   clean(raw.FunctionalArea),
		Position:         clean(raw.Position),
		ManagerName:      clean(raw.ManagerName),
		ManagerPhone:     clean(raw.ManagerPhone),
		WorkPhone:        clean(raw.WorkPhone),
		Email:            clean(raw.WorkEmail),
		City:             clean(raw.City),
		OfficeAddress:    clean(raw.OfficeAddress),
	}

	label := employeeLabel(emp, position)
	addIssue := func(message string) {
		issues = append(issues, Issue{Row: position, Employee: label, Message: message})
	}

	if emp.CedulaNumber == "" {
		addIssue("Falta el número de identificación.")
	}
	if emp.FullName == "" {
		addIssue("Faltan los apellidos y nombres.")
	}

	for _, field := range []struct {
		raw   string
		dest  *string
		label string
	}{
		{raw.BirthDate, &emp.BirthDate, "fecha de nacimiento"},
		{raw.MarriageDate, &emp.MarriageDate, "fecha de matrimonio"},
		{raw.HireDate, &emp.HireDate, "fecha de ingreso"},
	} {
		value, ok := parseDate(field.raw)
		if !ok {
			addIssue(fmt.Sprintf("La %s no es válida (%q).", field.label, clean(field.raw)))
			continue
		}
		*field.dest = value
	}

	for i, rawDependent := range raw.Dependents {
		dependent, depIssues, depWarnings := parseJSONDependent(label, i+1, rawDependent)
		issues = append(issues, depIssues...)
		warnings = append(warnings, depWarnings...)
		emp.Dependents = append(emp.Dependents, dependent)
	}

	return emp, issues, warnings
}

func parseJSONDependent(employee string, number int, raw jsonDependent) (Dependent, []Issue, []Issue) {
	var issues, warnings []Issue

	name := clean(raw.FullName)
	if name == "" {
		name = fmt.Sprintf("Hijo %d", number)
		warnings = append(warnings, Issue{
			Employee: employee,
			Message:  fmt.Sprintf("La carga #%d no tiene nombre; se usará %q.", number, name),
		})
	}
	if len([]rune(name)) > model.DependentNameMaxLen {
		name = string([]rune(name)[:model.DependentNameMaxLen])
		issues = append(issues, Issue{
			Employee: employee,
			Message:  fmt.Sprintf("El nombre de la carga #%d supera %d caracteres.", number, model.DependentNameMaxLen),
		})
	}

	relationship, ok := relationshipValue(raw.Relationship)
	if !ok {
		warnings = append(warnings, Issue{
			Employee: employee,
			Message: fmt.Sprintf("La relación de la carga #%d (%q) no se reconoce; se usará %q.",
				number, clean(raw.Relationship), model.RelationshipOther),
		})
	}

	birthDate, ok := parseDate(raw.BirthDate)
	if !ok {
		issues = append(issues, Issue{
			Employee: employee,
			Message:  fmt.Sprintf("La fecha de nacimiento de la carga #%d no es válida (%q).", number, clean(raw.BirthDate)),
		})
	}

	age := raw.DeclaredAge
	if age < 0 || age > model.DependentAgeMax {
		warnings = append(warnings, Issue{
			Employee: employee,
			Message:  fmt.Sprintf("La edad de la carga #%d no es válida (%d).", number, raw.DeclaredAge),
		})
		age = 0
	}
	if age == 0 && birthDate != "" {
		age = ageFromISO(birthDate)
	}

	return Dependent{
		FullName:     name,
		Relationship: relationship,
		BirthDate:    birthDate,
		DeclaredAge:  age,
	}, issues, warnings
}

func relationshipValue(value string) (string, bool) {
	switch normalizeHeader(value) {
	case "hijo a", "hijo", "hija", "hijos", "hijas":
		return model.RelationshipChild, true
	case "conyuge pareja", "conyuge", "pareja", "esposo", "esposa":
		return model.RelationshipSpouse, true
	case "padre madre", "padre", "madre", "papa", "mama":
		return model.RelationshipParent, true
	case "otro", "otra":
		return model.RelationshipOther, true
	}
	return model.RelationshipOther, false
}

func employeeLabel(emp Employee, position int) string {
	if name := strings.TrimSpace(emp.FullName); name != "" {
		return name
	}
	return fmt.Sprintf("#%d", position)
}
