package service

import (
	"errors"
	"testing"

	"github.com/Pacho-Chris/gestion-empleados/internal/auth"
	"github.com/Pacho-Chris/gestion-empleados/internal/model"
	"github.com/Pacho-Chris/gestion-empleados/internal/store"
)

func TestImportJSONOnce(t *testing.T) {
	users, importerSvc, st := newImportServices(t)

	preview, err := importerSvc.PreviewJSON([]byte(importJSON))
	if err != nil {
		t.Fatal(err)
	}
	if preview.AlreadyImported {
		t.Fatal("preview should not be marked as imported")
	}
	if preview.Employees != 2 || preview.Dependents != 2 || len(preview.Errors) != 0 {
		t.Fatalf("unexpected preview: %+v", preview)
	}
	if len(preview.Warnings) != 0 {
		t.Fatalf("warnings = %+v", preview.Warnings)
	}
	if len(preview.Rows) != 2 || preview.Rows[0].Username != "aabril" || preview.Rows[1].Username != "eaguilar" {
		t.Fatalf("usernames = %+v", preview.Rows)
	}
	if preview.Rows[0].CedulaNumber != "102605946" || preview.Rows[0].PassportNumber != "" {
		t.Fatalf("row numbers = %+v", preview.Rows[0])
	}

	// Preview must not write to the database.
	if list, _ := users.List(); len(list) != 0 {
		t.Fatalf("preview wrote users: %d", len(list))
	}

	result, err := importerSvc.ImportJSON([]byte(importJSON))
	if err != nil {
		t.Fatal(err)
	}
	if result.Employees != 2 || result.Dependents != 2 || result.ImportedAt == "" {
		t.Fatalf("result = %+v", result)
	}

	list, err := users.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("users = %d, want 2", len(list))
	}
	byName := map[string]model.User{}
	for _, u := range list {
		byName[u.Username] = u
	}
	first, ok := byName["aabril"]
	if !ok {
		t.Fatalf("missing aabril: %+v", byName)
	}
	if first.FullName != "ABRIL BUSTOS ALBA ANDREA" || first.CedulaNumber != "102605946" {
		t.Fatalf("imported user = %+v", first)
	}
	if first.PassportNumber != "" {
		t.Fatalf("imported passport should be empty: %q", first.PassportNumber)
	}
	if first.DependentCount != 2 || first.City != "CUENCA" {
		t.Fatalf("imported user computed fields = %+v", first)
	}
	if first.BirthDate != "1979-01-24" || first.HireDate != "2023-06-01" {
		t.Fatalf("imported dates = %q / %q", first.BirthDate, first.HireDate)
	}

	// Every imported employee gets a fixed personal portal token.
	links, err := st.ListPortalLinks()
	if err != nil || len(links) != 2 {
		t.Fatalf("portal links = %+v, err = %v", links, err)
	}
	seen := map[string]bool{}
	for _, link := range links {
		if !auth.ValidPortalToken(link.Token) {
			t.Fatalf("invalid portal token: %+v", link)
		}
		if seen[link.Token] {
			t.Fatalf("duplicate portal token: %+v", link)
		}
		seen[link.Token] = true
	}

	deps, err := users.ListDependents(first.ID)
	if err != nil || len(deps) != 2 {
		t.Fatalf("dependents = %+v, err = %v", deps, err)
	}
	if deps[0].Relationship != model.RelationshipChild || deps[0].BirthDate == "" {
		t.Fatalf("dependent = %+v", deps[0])
	}

	// A second load is rejected and leaves the data untouched.
	if _, err := importerSvc.ImportJSON([]byte(importJSON)); !errors.Is(err, store.ErrAlreadyImported) {
		t.Fatalf("second import error = %v, want ErrAlreadyImported", err)
	}
	preview, err = importerSvc.PreviewJSON([]byte(importJSON))
	if err != nil {
		t.Fatal(err)
	}
	if !preview.AlreadyImported || preview.ImportedAt == "" {
		t.Fatalf("preview after import = %+v", preview)
	}
	if list, _ := users.List(); len(list) != 2 {
		t.Fatalf("second import changed the user count: %d", len(list))
	}
}

func TestImportRejectsExistingCedula(t *testing.T) {
	users, importerSvc, _ := newImportServices(t)
	if _, err := users.Create(UserInput{
		Username:       "manual",
		FullName:       "Carga Manual",
		CedulaNumber:   "102605946",
		PassportNumber: "PP-1",
	}); err != nil {
		t.Fatal(err)
	}

	preview, err := importerSvc.PreviewJSON([]byte(importJSON))
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.Errors) != 1 || preview.Employees != 1 {
		t.Fatalf("preview = %+v", preview)
	}
	if _, err := importerSvc.ImportJSON([]byte(importJSON)); err == nil {
		t.Fatal("import should fail when a cédula already exists")
	}
}

func TestImportJSONRejectsInvalidFile(t *testing.T) {
	_, importerSvc, _ := newImportServices(t)

	if _, err := importerSvc.ImportJSON([]byte(`{"schemaVersion":1,"employees":[]}`)); err == nil {
		t.Fatal("expected error for JSON without employees")
	}
	if _, err := importerSvc.ImportJSON([]byte(`{`)); err == nil {
		t.Fatal("expected error for malformed JSON")
	}
}
