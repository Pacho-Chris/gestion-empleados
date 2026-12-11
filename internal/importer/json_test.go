package importer

import (
	"os"
	"strings"
	"testing"
)

const sampleJSON = `{
  "schemaVersion": 1,
  "employees": [
    {
      "identification": "102605946",
      "passport": "AB123456",
      "fullName": "ABRIL BUSTOS ALBA ANDREA",
      "employmentStatus": "ACTIVO",
      "gender": "FEMENINO",
      "birthDate": "24/1/1979",
      "nationality": "ECUATORIANA",
      "educationLevel": "SUPERIOR",
      "profession": "LICENCIADA",
      "homePhone": "NA",
      "mobilePhone": "992222223",
      "personalEmail": "aabril@hotmail.com",
      "address": "PRADO ALTO 2",
      "maritalStatus": "CASADA",
      "marriageDate": null,
      "emergencyContactName": "HENRY AGUILAR",
      "emergencyContactPhone": "999115543",
      "conadisCard": null,
      "functionalArea": "ADMINISTRATIVO",
      "position": "ADMINISTRADOR GENERAL",
      "managerName": "HENRY AGUILAR",
      "managerPhone": "999115543",
      "hireDate": "2023-06-01",
      "workPhone": null,
      "workEmail": "aabril@hipertronics.us",
      "city": "CUENCA",
      "officeAddress": "Circunvalacion Sur y Subida a Turi",
      "dependents": [
        {
          "fullName": "HIJO UNO",
          "relationship": "Hijo/a",
          "birthDate": "2000-03-22",
          "declaredAge": 26
        },
        {
          "fullName": "HIJO DOS",
          "relationship": "hija",
          "birthDate": "2020-01-01",
          "declaredAge": 0
        }`

// sampleJSONDocument adds the closing braces that sampleJSON omits so the raw
// string above stays readable.
func sampleJSONDocument() string {
	return sampleJSON + "\n      ]\n    }\n  ]\n}\n"
}

func TestParseJSONSample(t *testing.T) {
	preview := ParseJSON([]byte(sampleJSONDocument()))
	if preview.Format != "json" {
		t.Fatalf("format = %q", preview.Format)
	}
	if len(preview.Errors) != 0 {
		t.Fatalf("errors = %+v", preview.Errors)
	}
	if len(preview.Employees) != 1 {
		t.Fatalf("employees = %d, want 1", len(preview.Employees))
	}

	emp := preview.Employees[0]
	if emp.CedulaNumber != "102605946" || emp.PassportNumber != "AB123456" {
		t.Errorf("documents = %q/%q", emp.CedulaNumber, emp.PassportNumber)
	}
	if emp.FullName != "ABRIL BUSTOS ALBA ANDREA" || emp.Email != "aabril@hipertronics.us" {
		t.Errorf("identity = %q/%q", emp.FullName, emp.Email)
	}
	if emp.BirthDate != "1979-01-24" {
		t.Errorf("birth date = %q, want 1979-01-24", emp.BirthDate)
	}
	if emp.MarriageDate != "" || emp.HomePhone != "" {
		t.Errorf("NA values should be empty: marriage=%q home=%q", emp.MarriageDate, emp.HomePhone)
	}
	if emp.HireDate != "2023-06-01" || emp.Position != "ADMINISTRADOR GENERAL" {
		t.Errorf("work data = %q/%q", emp.HireDate, emp.Position)
	}
	if len(emp.Dependents) != 2 {
		t.Fatalf("dependents = %d, want 2", len(emp.Dependents))
	}
	first := emp.Dependents[0]
	if first.FullName != "HIJO UNO" || first.Relationship != "Hijo/a" || first.DeclaredAge != 26 {
		t.Errorf("first dependent = %+v", first)
	}
	second := emp.Dependents[1]
	if second.Relationship != "Hijo/a" {
		t.Errorf("relationship should be canonical, got %q", second.Relationship)
	}
	if second.DeclaredAge <= 0 {
		t.Errorf("age should be computed from birth date, got %d", second.DeclaredAge)
	}
}

func TestParseJSONBareArray(t *testing.T) {
	doc := `[{"identification":"1","fullName":"UNO"}]`
	preview := ParseJSON([]byte(doc))
	if len(preview.Errors) != 0 || len(preview.Employees) != 1 {
		t.Fatalf("preview = %+v", preview)
	}
}

func TestParseJSONMissingRequiredFields(t *testing.T) {
	doc := `{"schemaVersion":1,"employees":[{"identification":"","fullName":""}]}`
	preview := ParseJSON([]byte(doc))
	if len(preview.Employees) != 0 {
		t.Fatalf("employees = %d, want 0", len(preview.Employees))
	}
	if len(preview.Errors) != 2 {
		t.Fatalf("errors = %+v", preview.Errors)
	}
}

func TestParseJSONInvalidDate(t *testing.T) {
	doc := `{"schemaVersion":1,"employees":[{"identification":"1","fullName":"UNO","birthDate":"32/13/1990"}]}`
	preview := ParseJSON([]byte(doc))
	if len(preview.Errors) != 1 {
		t.Fatalf("errors = %+v", preview.Errors)
	}
	if preview.Errors[0].Employee != "UNO" || !strings.Contains(preview.Errors[0].Message, "fecha de nacimiento") {
		t.Fatalf("error = %+v", preview.Errors[0])
	}
}

func TestParseJSONDuplicateDocument(t *testing.T) {
	doc := `{"schemaVersion":1,"employees":[
		{"identification":"1","fullName":"UNO"},
		{"identification":"1","fullName":"DOS"}
	]}`
	preview := ParseJSON([]byte(doc))
	if len(preview.Employees) != 1 {
		t.Fatalf("employees = %d, want 1", len(preview.Employees))
	}
	if len(preview.Errors) != 1 || !strings.Contains(preview.Errors[0].Message, "ya aparece") {
		t.Fatalf("errors = %+v", preview.Errors)
	}
}

func TestParseJSONUnknownField(t *testing.T) {
	doc := `{"schemaVersion":1,"employees":[{"identification":"1","fullName":"UNO","cedula":"1"}]}`
	preview := ParseJSON([]byte(doc))
	if len(preview.Errors) != 1 || !strings.Contains(preview.Errors[0].Message, "Campo no reconocido") {
		t.Fatalf("errors = %+v", preview.Errors)
	}
}

func TestParseJSONWrongSchemaVersion(t *testing.T) {
	doc := `{"schemaVersion":2,"employees":[{"identification":"1","fullName":"UNO"}]}`
	preview := ParseJSON([]byte(doc))
	if len(preview.Errors) != 1 || !strings.Contains(preview.Errors[0].Message, "schemaVersion") {
		t.Fatalf("errors = %+v", preview.Errors)
	}
}

func TestParseJSONDependentDefaults(t *testing.T) {
	doc := `{"schemaVersion":1,"employees":[{"identification":"1","fullName":"UNO","dependents":[
		{"relationship":"Primo lejano","declaredAge":200}
	]}]}`
	preview := ParseJSON([]byte(doc))
	if len(preview.Errors) != 0 {
		t.Fatalf("errors = %+v", preview.Errors)
	}
	if len(preview.Employees) != 1 || len(preview.Employees[0].Dependents) != 1 {
		t.Fatalf("employees = %+v", preview.Employees)
	}
	dep := preview.Employees[0].Dependents[0]
	if dep.FullName != "Hijo 1" || dep.Relationship != "Otro" || dep.DeclaredAge != 0 {
		t.Fatalf("dependent = %+v", dep)
	}
	if len(preview.Warnings) < 2 {
		t.Fatalf("warnings = %+v", preview.Warnings)
	}
}

func TestParseJSONNumberIdentificationFails(t *testing.T) {
	doc := `{"schemaVersion":1,"employees":[{"identification":102605946,"fullName":"UNO"}]}`
	preview := ParseJSON([]byte(doc))
	if len(preview.Errors) != 1 || !strings.Contains(preview.Errors[0].Message, "identification") {
		t.Fatalf("errors = %+v", preview.Errors)
	}
}

func TestParseShippedTemplate(t *testing.T) {
	data, err := os.ReadFile("../../frontend/public/plantilla-empleados.json")
	if err != nil {
		t.Skip("plantilla no disponible")
	}
	preview := ParseJSON(data)
	if len(preview.Errors) != 0 || len(preview.Employees) == 0 {
		t.Fatalf("template preview = %+v", preview)
	}
}

func TestParseJSONEmpty(t *testing.T) {
	preview := ParseJSON(nil)
	if len(preview.Errors) == 0 {
		t.Fatal("expected empty file error")
	}
}

func TestParseFileDetectsFormat(t *testing.T) {
	jsonPreview := ParseFile("fichas.json", []byte(`{"schemaVersion":1,"employees":[{"identification":"1","fullName":"UNO"}]}`))
	if jsonPreview.Format != "json" || len(jsonPreview.Employees) != 1 {
		t.Fatalf("json preview = %+v", jsonPreview)
	}

	csvPreview := ParseFile("fichas.csv", []byte("IDENTIFICACION;APELLIDOS Y NOMBRES\n1;UNO\n"))
	if csvPreview.Format != "csv" || len(csvPreview.Employees) != 1 {
		t.Fatalf("csv preview = %+v", csvPreview)
	}

	byContent := ParseFile("sin-extension", []byte(`{"schemaVersion":1,"employees":[{"identification":"1","fullName":"UNO"}]}`))
	if byContent.Format != "json" {
		t.Fatalf("content detection format = %q", byContent.Format)
	}
}
