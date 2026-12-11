package main

import (
	"errors"
	"testing"

	"wailsangular/internal/model"
	"wailsangular/internal/store"
)

const importJSON = `{
  "schemaVersion": 1,
  "employees": [
    {
      "identification": "1711111111",
      "passport": "PA111111",
      "fullName": "UNO EMPLEADO",
      "employmentStatus": "ACTIVO",
      "birthDate": "1990-01-02",
      "mobilePhone": "0991111111",
      "workEmail": "uno@example.com",
      "position": "ANALISTA",
      "hireDate": "2020-02-03",
      "dependents": [
        {
          "fullName": "UNO HIJO",
          "relationship": "Hijo/a",
          "birthDate": "2015-04-05",
          "declaredAge": 0
        }
      ]
    },
    {
      "identification": "1722222222",
      "fullName": "DOS EMPLEADO",
      "employmentStatus": "INACTIVO",
      "personalEmail": "dos@example.com"
    }
  ]
}`

func TestImportJSONOnce(t *testing.T) {
	users, importerSvc, st := newImportServices(t)

	preview, err := importerSvc.PreviewFile("fichas.json", []byte(importJSON))
	if err != nil {
		t.Fatal(err)
	}
	if preview.Format != "json" {
		t.Fatalf("format = %q", preview.Format)
	}
	if preview.AlreadyImported {
		t.Fatal("preview should not be marked as imported")
	}
	if preview.Employees != 2 || preview.Dependents != 1 || len(preview.Errors) != 0 {
		t.Fatalf("unexpected preview: %+v", preview)
	}
	if len(preview.Rows) != 2 || preview.Warnings != nil && len(preview.Warnings) != 0 {
		t.Fatalf("rows/warnings = %+v / %+v", preview.Rows, preview.Warnings)
	}
	if preview.Rows[0].Username != "uno" {
		t.Fatalf("username = %q, want uno", preview.Rows[0].Username)
	}

	// Preview must not write to the database.
	if list, _ := users.List(); len(list) != 0 {
		t.Fatalf("preview wrote users: %d", len(list))
	}

	result, err := importerSvc.ImportFile("fichas.json", []byte(importJSON))
	if err != nil {
		t.Fatal(err)
	}
	if result.Employees != 2 || result.Dependents != 1 || result.ImportedAt == "" {
		t.Fatalf("result = %+v", result)
	}

	list, err := users.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("users = %d, want 2", len(list))
	}
	var uno *model.User
	for i := range list {
		if list[i].CedulaNumber == "1711111111" {
			uno = &list[i]
		}
	}
	if uno == nil {
		t.Fatal("employee uno not found")
	}
	if uno.Username != "uno" || uno.PassportNumber != "PA111111" || uno.Status != model.StatusActive {
		t.Fatalf("uno = %+v", uno)
	}

	deps, err := st.ListDependents(uno.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(deps) != 1 || deps[0].FullName != "UNO HIJO" || deps[0].DeclaredAge <= 0 {
		t.Fatalf("dependents = %+v", deps)
	}

	if _, err := importerSvc.ImportFile("fichas.json", []byte(importJSON)); !errors.Is(err, store.ErrAlreadyImported) {
		t.Fatalf("second import error = %v, want ErrAlreadyImported", err)
	}
}

func TestImportJSONRejectsInvalidFile(t *testing.T) {
	_, importerSvc, _ := newImportServices(t)

	if _, err := importerSvc.ImportFile("fichas.json", []byte(`{"schemaVersion":1,"employees":[]}`)); err == nil {
		t.Fatal("expected error for JSON without employees")
	}
	if _, err := importerSvc.ImportFile("fichas.json", []byte(`{`)); err == nil {
		t.Fatal("expected error for malformed JSON")
	}
}
