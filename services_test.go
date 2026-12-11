package main

import (
	"strings"
	"testing"

	"wailsangular/internal/auth"
	"wailsangular/internal/model"
	"wailsangular/internal/storage"
	"wailsangular/internal/store"
)

func newServices(t *testing.T) (*UserService, *FileService, *store.Store, *storage.Storage) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(dir + "/data.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	stg, err := storage.New(dir + "/uploads")
	if err != nil {
		t.Fatal(err)
	}
	return &UserService{store: st, storage: stg}, &FileService{store: st, storage: stg}, st, stg
}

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
	if len(created.Password) != 16 {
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
	if err != nil || len(reset.Password) != 16 {
		t.Fatalf("reset password: %+v %v", reset, err)
	}

	// Documents are captured by the employee and reviewed by the admin.
	stored, hash, size, err := stg.Save(created.User.ID, []byte{0xFF, 0xD8, 0xFF, 0xDB, 0x00, 0x43})
	if err != nil {
		t.Fatal(err)
	}
	doc, _, err := st.ReplaceDocument(created.User.ID, "cedula_front", stored, "cedula_front.jpg", "image/jpeg", hash, size, "portal", model.ReviewPending)
	if err != nil {
		t.Fatal(err)
	}
	list, _ := files.List(created.User.ID)
	if len(list) != 1 || list[0].Category != "cedula_front" || list[0].ReviewStatus != model.ReviewPending {
		t.Fatalf("documents = %+v", list)
	}
	dataURL, err := files.DocDataURL(created.User.ID, "cedula_front")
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

	// Optional PDF documents do not change required-document counts.
	pdfStored, pdfHash, pdfSize, err := stg.Save(created.User.ID, []byte("%PDF-1.4 acta"))
	if err != nil {
		t.Fatal(err)
	}
	pdf, _, err := st.ReplaceDocument(created.User.ID, "marriage_certificate", pdfStored, "marriage_certificate.pdf", "application/pdf", pdfHash, pdfSize, "portal", model.ReviewPending)
	if err != nil {
		t.Fatal(err)
	}
	u, _ = users.Get(created.User.ID)
	if u.DocsUploaded != 1 || u.DocsApproved != 1 {
		t.Fatalf("optional document changed required counts: %d/%d", u.DocsUploaded, u.DocsApproved)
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

func TestPortalPolicyService(t *testing.T) {
	_, _, st, _ := newServices(t)
	settings := &SettingsService{store: st}

	policy, err := settings.GetPortalPolicy()
	if err != nil {
		t.Fatal(err)
	}
	if !policy.AllowsField("Phone") || !policy.ShowsDocument("passport") {
		t.Fatalf("defaults = %+v", policy)
	}
	if !policy.AllowsUpload("cedula_front") {
		t.Fatal("image documents should allow file upload by default")
	}
	if policy.ShowsDocument("marriage_certificate") {
		t.Fatal("optional marriage certificate should start hidden")
	}
	if !policy.AllowsUpload("marriage_certificate") {
		t.Fatal("file-only documents always allow upload")
	}

	// Legacy policies without AllowUploadDocs keep file uploads enabled.
	legacy := model.NormalizePortalPolicy(model.PortalPolicy{
		EditableFields: []string{"Phone"},
		VisibleDocs:    []string{"passport"},
	})
	if !legacy.AllowsUpload("passport") {
		t.Fatal("legacy policy should allow file uploads")
	}
	// An explicitly empty list means live-only.
	liveOnly := model.NormalizePortalPolicy(model.PortalPolicy{
		EditableFields:  []string{"Phone"},
		VisibleDocs:     []string{"passport"},
		AllowUploadDocs: []string{},
	})
	if liveOnly.AllowsUpload("passport") {
		t.Fatal("explicit empty upload list should be live-only")
	}

	saved, err := settings.SavePortalPolicy(model.PortalPolicy{
		EditableFields:  []string{"Phone", "no-existe"},
		VisibleDocs:     []string{"passport", "marriage_certificate"},
		AllowUploadDocs: []string{},
	})
	if err != nil {
		t.Fatal(err)
	}
	if saved.AllowsField("PersonalEmail") || !saved.AllowsField("Phone") {
		t.Fatalf("saved fields = %+v", saved.EditableFields)
	}
	// Required documents stay visible even if they were omitted.
	for _, key := range []string{"cedula_front", "cedula_back", "passport", "profile_photo"} {
		if !saved.ShowsDocument(key) {
			t.Fatalf("required document %q was hidden", key)
		}
	}
	if !saved.ShowsDocument("marriage_certificate") || !saved.AllowsUpload("marriage_certificate") {
		t.Fatalf("optional PDF was not enabled: %+v", saved)
	}
	if saved.AllowsUpload("passport") {
		t.Fatal("passport upload was not enabled but allows upload")
	}
	if saved.UpdatedAt == "" {
		t.Fatal("policy updated_at is empty")
	}

	loaded, err := settings.GetPortalPolicy()
	if err != nil || len(loaded.EditableFields) != 1 || loaded.EditableFields[0] != "Phone" {
		t.Fatalf("loaded policy = %+v, err = %v", loaded, err)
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
