package service

import (
	"strings"
	"testing"

	"github.com/Pacho-Chris/gestion-empleados/internal/auth"
	"github.com/Pacho-Chris/gestion-empleados/internal/importer"
	"github.com/Pacho-Chris/gestion-empleados/internal/model"
)

func TestUserLifecycle(t *testing.T) {
	users, files, st, stg := newServices(t)

	created, err := users.Create(UserInput{
		Username:       "Ana.Perez",
		FullName:       "Ana Pérez",
		CedulaNumber:   "0102030405",
		PassportNumber: "AB123456",
	})
	if err != nil {
		t.Fatal(err)
	}
	if created.User.Username != "ana.perez" {
		t.Fatalf("username = %q", created.User.Username)
	}
	if created.User.CedulaNumber != "0102030405" || created.User.PassportNumber != "AB123456" {
		t.Fatalf("numbers = %q / %q", created.User.CedulaNumber, created.User.PassportNumber)
	}
	if len(created.Password) != 6 {
		t.Fatalf("generated password length = %d", len(created.Password))
	}
	creds, err := st.GetCredentials("ana.perez")
	if err != nil || !auth.VerifyPassword(created.Password, creds.PasswordHash) {
		t.Fatal("stored password does not match")
	}
	revealed, err := users.RevealPassword(created.User.ID)
	if err != nil || revealed.Password != created.Password {
		t.Fatalf("revealed password = %+v, err = %v", revealed, err)
	}

	if _, err := users.Create(UserInput{Username: "ana.perez", FullName: "Otra", CedulaNumber: "1", PassportNumber: "P1"}); err == nil {
		t.Fatal("duplicate username should fail")
	}
	if _, err := users.Create(UserInput{Username: "otro", FullName: "Otro", PassportNumber: "P2"}); err == nil {
		t.Fatal("missing cedula should fail")
	}
	if _, err := users.Create(UserInput{Username: "otro", FullName: "Otro", CedulaNumber: "2"}); err == nil {
		t.Fatal("missing passport should fail")
	}
	if _, err := users.Create(UserInput{Username: "otro", FullName: "Otro", CedulaNumber: "0102030405", PassportNumber: "P3"}); err == nil {
		t.Fatal("duplicate cedula should fail")
	}
	if _, err := users.Create(UserInput{Username: "otro", FullName: "Otro", CedulaNumber: "3", PassportNumber: "AB123456"}); err == nil {
		t.Fatal("duplicate passport should fail")
	}
	if _, err := users.Create(UserInput{Username: "corta", FullName: "Clave Corta", CedulaNumber: "4", PassportNumber: "P4", Password: "12345"}); err == nil {
		t.Fatal("password shorter than 6 characters should fail")
	}

	updated, err := users.Update(created.User.ID, UserInput{
		Username:       "ana.perez",
		FullName:       "Ana María Pérez",
		CedulaNumber:   "0102030405",
		PassportNumber: "AB123456",
		Email:          "ana@example.com",
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.FullName != "Ana María Pérez" || updated.Email != "ana@example.com" {
		t.Fatalf("update not applied: %+v", updated)
	}

	if err := users.SetStatus(created.User.ID, "disabled"); err != nil {
		t.Fatal(err)
	}
	u, _ := users.Get(created.User.ID)
	if u.Status != "disabled" {
		t.Fatal("status not updated")
	}

	reset, err := users.ResetPassword(created.User.ID)
	if err != nil || len(reset.Password) != 6 {
		t.Fatalf("reset password: %+v %v", reset, err)
	}

	// Documents are captured by the employee and reviewed by the admin.
	stored, hash, size, err := stg.Save(created.User.ID, []byte{0xFF, 0xD8, 0xFF, 0xDB, 0x00, 0x43})
	if err != nil {
		t.Fatal(err)
	}
	doc, _, err := st.StageDocument(created.User.ID, "cedula_front", stored, "cedula_front.jpg", "image/jpeg", hash, size, "portal", model.ReviewPending)
	if err != nil {
		t.Fatal(err)
	}
	list, _ := files.List(created.User.ID)
	if len(list) != 1 || list[0].Category != "cedula_front" || list[0].ReviewStatus != model.ReviewPending {
		t.Fatalf("documents = %+v", list)
	}
	dataURL, err := files.DocDataURLByID(doc.ID)
	if err != nil || !strings.HasPrefix(dataURL, "data:image/jpeg;base64,") {
		t.Fatalf("data URL = %q, err = %v", dataURL, err)
	}
	if _, err := files.DocDataURL(created.User.ID, "other"); err == nil {
		t.Fatal("unknown category should fail")
	}

	reviewed, err := files.Review(doc.ID, model.ReviewApproved, "")
	if err != nil || reviewed.ReviewStatus != model.ReviewApproved {
		t.Fatalf("review = %+v, err = %v", reviewed, err)
	}
	u, _ = users.Get(created.User.ID)
	if u.DocsUploaded != 1 || u.DocsApproved != 1 {
		t.Fatalf("document counts = %d/%d", u.DocsUploaded, u.DocsApproved)
	}
	if _, err := files.Review(doc.ID, model.ReviewRejected, ""); err == nil {
		t.Fatal("rejection without a reason should fail")
	}
	if _, err := files.Review(doc.ID, "pending", ""); err == nil {
		t.Fatal("invalid review status should fail")
	}

	// Non-single employees require the marriage certificate to be approved.
	pdfStored, pdfHash, pdfSize, err := stg.Save(created.User.ID, []byte("%PDF-1.4 acta"))
	if err != nil {
		t.Fatal(err)
	}
	pdf, _, err := st.StageDocument(created.User.ID, "marriage_certificate", pdfStored, "marriage_certificate.pdf", "application/pdf", pdfHash, pdfSize, "portal", model.ReviewPending)
	if err != nil {
		t.Fatal(err)
	}
	u, _ = users.Get(created.User.ID)
	if u.DocsUploaded != 2 || u.DocsApproved != 1 || u.DocsPending != 1 {
		t.Fatalf("required document counts: uploaded=%d approved=%d pending=%d", u.DocsUploaded, u.DocsApproved, u.DocsPending)
	}
	if _, err := files.DocDataURL(created.User.ID, "marriage_certificate"); err == nil {
		t.Fatal("PDF documents should not produce image data URLs")
	}
	if pdf.Mime != "application/pdf" {
		t.Fatalf("pdf mime = %q", pdf.Mime)
	}

	if err := users.Delete(created.User.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := users.Get(created.User.ID); err == nil {
		t.Fatal("user should be gone")
	}
}

func TestSingleEmployeeExemptFromMarriageCertificate(t *testing.T) {
	users, _, st, stg := newServices(t)
	created, err := users.Create(UserInput{
		Username:       "soltera",
		FullName:       "Ana Soltera",
		CedulaNumber:   "0202030405",
		PassportNumber: "AC123456",
		MaritalStatus:  "SOLTERO/A",
	})
	if err != nil {
		t.Fatal(err)
	}
	stored, hash, size, err := stg.Save(created.User.ID, []byte("%PDF-1.4 acta"))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.StageDocument(created.User.ID, "marriage_certificate", stored, "marriage_certificate.pdf", "application/pdf", hash, size, "portal", model.ReviewPending); err != nil {
		t.Fatal(err)
	}
	u, err := users.Get(created.User.ID)
	if err != nil {
		t.Fatal(err)
	}
	if u.DocsUploaded != 0 || u.DocsApproved != 0 || u.DocsPending != 0 {
		t.Fatalf("single employee marriage certificate should not count: uploaded=%d approved=%d pending=%d", u.DocsUploaded, u.DocsApproved, u.DocsPending)
	}
}

func TestValidateUsername(t *testing.T) {
	valid := []string{"ana", "ana.perez", "ana_perez-1"}
	for _, v := range valid {
		if err := validateUsername(v); err != nil {
			t.Errorf("%q should be valid: %v", v, err)
		}
	}
	invalid := []string{"ab", strings.Repeat("a", 33), "Ana", "ana perez", "ana@perez"}
	for _, v := range invalid {
		if err := validateUsername(v); err == nil {
			t.Errorf("%q should be invalid", v)
		}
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
