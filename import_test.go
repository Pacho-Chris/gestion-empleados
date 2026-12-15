package main

import (
	"encoding/base64"
	"errors"
	"testing"

	"wailsangular/internal/auth"
	"wailsangular/internal/importer"
	"wailsangular/internal/model"
	"wailsangular/internal/store"
)

const importJSON = `{
  "schemaVersion": 1,
  "employees": [
    {
      "identification": "102605946",
      "fullName": "ABRIL BUSTOS ALBA ANDREA",
      "employmentStatus": "ACTIVO",
      "gender": "FEMENINO",
      "birthDate": "1979-01-24",
      "nationality": "ECUATORIANA",
      "educationLevel": "SUPERIOR",
      "profession": "LICENCIADA",
      "mobilePhone": "992222223",
      "personalEmail": "aabril@hotmail.com",
      "address": "PRADO ALTO 2",
      "maritalStatus": "CASADA",
      "emergencyContactName": "HENRY AGUILAR",
      "emergencyContactPhone": "999115543",
      "functionalArea": "ADMINISTRATIVO",
      "position": "ADMINISTRADOR GENERAL",
      "managerName": "HENRY AGUILAR",
      "managerPhone": "999115543",
      "hireDate": "2023-06-01",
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
          "relationship": "Hijo/a",
          "birthDate": "2005-01-19",
          "declaredAge": 21
        }
      ]
    },
    {
      "identification": "105852818",
      "fullName": "AGUILAR ABRIL ANDREA ESTEFANIA",
      "employmentStatus": "ACTIVO",
      "gender": "FEMENINO",
      "birthDate": "2000-03-22",
      "nationality": "ECUATORIANA",
      "educationLevel": "SUPERIOR",
      "profession": "ABOGADA",
      "mobilePhone": "998121416",
      "personalEmail": "eaguilar@hipertronics.us",
      "address": "QUITO",
      "maritalStatus": "SOLTERA",
      "emergencyContactName": "Mateo Delgado",
      "emergencyContactPhone": "987878393",
      "functionalArea": "ADMINISTRATIVO",
      "position": "JEFE DE ADMINISTRACION",
      "managerName": "HENRY AGUILAR",
      "managerPhone": "999115543",
      "hireDate": "2024-04-01",
      "workPhone": "998121416",
      "workEmail": "eaguilar@hipertronics.us",
      "city": "QUITO",
      "officeAddress": "Av Naciones Unidas y Nunez de Vela"
    }
  ]
}`

func newImportServices(t *testing.T) (*UserService, *ImportService, *store.Store) {
	t.Helper()
	users, _, st, _ := newServices(t)
	return users, &ImportService{store: st}, st
}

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

	// Credentials are stored hashed but also recoverable by the admin.
	creds, err := users.RevealPassword(first.ID)
	if err != nil {
		t.Fatal(err)
	}
	if creds.Username != "aabril" || len(creds.Password) != 6 {
		t.Fatalf("credentials = %+v", creds)
	}
	stored, err := st.GetCredentials("aabril")
	if err != nil || !auth.VerifyPassword(creds.Password, stored.PasswordHash) {
		t.Fatal("stored hash does not match the revealed password")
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

func TestDependentCRUD(t *testing.T) {
	users, _, _ := newImportServices(t)
	created, err := users.Create(UserInput{
		Username:       "ana",
		FullName:       "Ana Pérez",
		CedulaNumber:   "0102030405",
		PassportNumber: "AB123456",
	})
	if err != nil {
		t.Fatal(err)
	}

	pdf := base64.StdEncoding.EncodeToString([]byte("%PDF-1.4 acta de nacimiento"))

	if _, err := users.CreateDependent(created.User.ID, model.DependentInput{
		FullName:     "Sin documento",
		Relationship: model.RelationshipChild,
	}); err == nil {
		t.Fatal("dependent without document should fail")
	}

	if _, err := users.CreateDependent(created.User.ID, model.DependentInput{
		FullName:           "Sin reverso",
		Relationship:       model.RelationshipChild,
		DocumentType:       model.DependentDocCedula,
		DocumentName:       "cedula.pdf",
		DocumentDataBase64: pdf,
	}); err == nil {
		t.Fatal("cedula without reverse side should fail")
	}

	dep, err := users.CreateDependent(created.User.ID, model.DependentInput{
		FullName:               "Lucía Pérez",
		Relationship:           model.RelationshipChild,
		BirthDate:              "2015-05-10",
		DocumentType:           model.DependentDocCedula,
		DocumentName:           "cedula-front.pdf",
		DocumentDataBase64:     pdf,
		DocumentBackName:       "cedula-back.pdf",
		DocumentBackDataBase64: pdf,
	})
	if err != nil {
		t.Fatal(err)
	}
	if dep.DeclaredAge == 0 {
		t.Fatal("declared age should be derived from the birth date")
	}
	if dep.Document == nil || dep.Document.Type != model.DependentDocCedula || dep.Document.ReviewStatus != model.ReviewApproved || !dep.Document.HasBack {
		t.Fatalf("admin document should be approved with both sides: %+v", dep.Document)
	}
	birth, err := users.CreateDependent(created.User.ID, model.DependentInput{
		FullName:           "Hijo con acta",
		Relationship:       model.RelationshipChild,
		DocumentType:       model.DependentDocBirthCertificate,
		DocumentName:       "acta.pdf",
		DocumentDataBase64: pdf,
	})
	if err != nil || birth.Document == nil || birth.Document.HasBack {
		t.Fatalf("birth certificate should use one file: dependent=%+v err=%v", birth.Document, err)
	}

	if _, err := users.CreateDependent(created.User.ID, model.DependentInput{
		FullName:               "Sin relación",
		Relationship:           "Primo lejano",
		DocumentType:           model.DependentDocCedula,
		DocumentName:           "cedula-front.pdf",
		DocumentDataBase64:     pdf,
		DocumentBackName:       "cedula-back.pdf",
		DocumentBackDataBase64: pdf,
	}); err == nil {
		t.Fatal("invalid relationship should fail")
	}

	updated, err := users.UpdateDependent(created.User.ID, dep.ID, model.DependentInput{
		FullName:     "Lucía Pérez Mora",
		Relationship: model.RelationshipChild,
		BirthDate:    "2015-05-10",
		Notes:        "Estudia en Cuenca",
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.FullName != "Lucía Pérez Mora" || updated.Notes == "" {
		t.Fatalf("updated = %+v", updated)
	}
	if updated.Document == nil {
		t.Fatal("updating metadata should preserve the existing document")
	}

	if err := users.DeleteDependent(created.User.ID, dep.ID); err != nil {
		t.Fatal(err)
	}
	if err := users.DeleteDependent(created.User.ID, birth.ID); err != nil {
		t.Fatal(err)
	}
	list, err := users.ListDependents(created.User.ID)
	if err != nil || len(list) != 0 {
		t.Fatalf("dependents after delete = %+v, err = %v", list, err)
	}
	if docs, err := users.store.ListDependentDocumentRecords(dep.ID); err != nil || len(docs) != 0 {
		t.Fatalf("dependent documents after delete = %+v, err = %v", docs, err)
	}
}

func TestUniqueUsernameCollision(t *testing.T) {
	emp := importer.Employee{Email: "ana@example.com"}
	taken := map[string]bool{"ana": true}
	if got := uniqueUsername(emp, taken); got != "ana-2" {
		t.Fatalf("collision username = %q, want ana-2", got)
	}
	if got := uniqueUsername(importer.Employee{Email: "ANA@example.com"}, taken); got != "ana-3" {
		t.Fatalf("second collision username = %q, want ana-3", got)
	}
}

func TestPortalStatusFromEmploymentStatus(t *testing.T) {
	cases := map[string]string{
		"":         model.StatusActive,
		"ACTIVO":   model.StatusActive,
		"Activo":   model.StatusActive,
		"INACTIVO": model.StatusDisabled,
		"BAJA":     model.StatusDisabled,
	}
	for input, want := range cases {
		if got := portalStatus(input); got != want {
			t.Errorf("portalStatus(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestDeleteUserCascadesDependents(t *testing.T) {
	users, importerSvc, st := newImportServices(t)
	if _, err := importerSvc.ImportJSON([]byte(importJSON)); err != nil {
		t.Fatal(err)
	}
	list, _ := users.List()
	if len(list) != 2 {
		t.Fatal("setup failed")
	}
	byName := map[string]model.User{}
	for _, u := range list {
		byName[u.Username] = u
	}
	first := byName["aabril"]
	if err := users.Delete(first.ID); err != nil {
		t.Fatal(err)
	}
	if deps, err := st.ListDependents(first.ID); err != nil || len(deps) != 0 {
		t.Fatalf("dependents survived user deletion: %+v, err = %v", deps, err)
	}
}
