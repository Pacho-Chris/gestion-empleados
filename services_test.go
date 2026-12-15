package main

import (
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"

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

func TestDependentDocumentReviewFlow(t *testing.T) {
	users, _, st, stg := newServices(t)
	created, err := users.Create(UserInput{
		Username:       "cargas",
		FullName:       "Ana Cargas",
		CedulaNumber:   "0302030405",
		PassportNumber: "AD123456",
	})
	if err != nil {
		t.Fatal(err)
	}
	pdf := base64.StdEncoding.EncodeToString([]byte("%PDF-1.4 acta de nacimiento"))
	dep, err := users.CreateDependent(created.User.ID, model.DependentInput{
		FullName:           "Hijo Uno",
		Relationship:       model.RelationshipChild,
		DocumentType:       model.DependentDocBirthCertificate,
		DocumentName:       "acta.pdf",
		DocumentDataBase64: pdf,
	})
	if err != nil {
		t.Fatal(err)
	}
	if dep.Document == nil || dep.Document.Type != model.DependentDocBirthCertificate {
		t.Fatalf("admin document = %+v", dep.Document)
	}

	// Portal uploads become pending until the admin approves them.
	stored, hash, size, err := stg.Save(created.User.ID, []byte("%PDF-1.4 cedula anverso"))
	if err != nil {
		t.Fatal(err)
	}
	storedBack, hashBack, sizeBack, err := stg.Save(created.User.ID, []byte("%PDF-1.4 cedula reverso"))
	if err != nil {
		t.Fatal(err)
	}
	docInput := store.DependentDocumentInput{
		Type:   model.DependentDocCedula,
		Front:  store.DependentFileInput{StoredName: stored, OriginalName: "cedula-front.pdf", Mime: "application/pdf", SHA256: hash, Size: size},
		Back:   store.DependentFileInput{StoredName: storedBack, OriginalName: "cedula-back.pdf", Mime: "application/pdf", SHA256: hashBack, Size: sizeBack},
		Source: "portal", Status: model.ReviewPending,
	}
	pending, _, err := st.StageDependentDocument(created.User.ID, dep.ID, docInput)
	if err != nil {
		t.Fatal(err)
	}
	list, _ := users.ListDependents(created.User.ID)
	if len(list) != 1 || list[0].Document == nil || list[0].PendingDocument == nil || !list[0].PendingDocument.HasBack {
		t.Fatalf("dependent with pending replacement = %+v", list)
	}
	if _, err := users.ReviewDependentDocument(pending.ID, model.ReviewRejected, ""); err == nil {
		t.Fatal("reject without note should fail")
	}
	if _, err := users.ReviewDependentDocument(pending.ID, model.ReviewRejected, "La cédula no es legible"); err != nil {
		t.Fatal(err)
	}
	list, _ = users.ListDependents(created.User.ID)
	if list[0].Document == nil || list[0].PendingDocument != nil || list[0].RejectedDocument == nil {
		t.Fatalf("dependent after rejection = %+v", list[0])
	}

	stored2, hash2, size2, err := stg.Save(created.User.ID, []byte("%PDF-1.4 cedula nueva anverso"))
	if err != nil {
		t.Fatal(err)
	}
	storedBack2, hashBack2, sizeBack2, err := stg.Save(created.User.ID, []byte("%PDF-1.4 cedula nueva reverso"))
	if err != nil {
		t.Fatal(err)
	}
	docInput2 := store.DependentDocumentInput{
		Type:   model.DependentDocCedula,
		Front:  store.DependentFileInput{StoredName: stored2, OriginalName: "cedula2-front.pdf", Mime: "application/pdf", SHA256: hash2, Size: size2},
		Back:   store.DependentFileInput{StoredName: storedBack2, OriginalName: "cedula2-back.pdf", Mime: "application/pdf", SHA256: hashBack2, Size: sizeBack2},
		Source: "portal", Status: model.ReviewPending,
	}
	pending2, _, err := st.StageDependentDocument(created.User.ID, list[0].ID, docInput2)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := users.ReviewDependentDocument(pending2.ID, model.ReviewApproved, ""); err != nil {
		t.Fatal(err)
	}
	list, _ = users.ListDependents(created.User.ID)
	if list[0].Document == nil || list[0].Document.ID != pending2.ID || list[0].Document.Type != model.DependentDocCedula || !list[0].Document.HasBack || list[0].PendingDocument != nil {
		t.Fatalf("dependent after approval = %+v", list[0])
	}

	if err := users.DeleteDependent(created.User.ID, list[0].ID); err != nil {
		t.Fatal(err)
	}
	if _, err := users.DependentDocDataURL(pending2.ID, "front"); err == nil {
		t.Fatal("deleted dependent document should not be available")
	}
}

func TestRoleReviewFlow(t *testing.T) {
	users, _, st, stg := newServices(t)
	created, err := users.Create(UserInput{
		Username:       "roles",
		FullName:       "Ana Roles",
		CedulaNumber:   "0402030405",
		PassportNumber: "AE123456",
	})
	if err != nil {
		t.Fatal(err)
	}
	period := time.Now().Format("2006-01")
	stored, hash, size, err := stg.Save(created.User.ID, []byte("%PDF-1.4 rol"))
	if err != nil {
		t.Fatal(err)
	}
	role, old, err := st.SaveRoleUpload(created.User.ID, period, stored, "rol.pdf", "application/pdf", hash, size)
	if err != nil {
		t.Fatal(err)
	}
	if old != "" || role.ReviewStatus != model.ReviewPending || role.Period != period {
		t.Fatalf("role = %+v, old = %q", role, old)
	}

	stored2, hash2, size2, err := stg.Save(created.User.ID, []byte("%PDF-1.4 rol corregido"))
	if err != nil {
		t.Fatal(err)
	}
	role2, old, err := st.SaveRoleUpload(created.User.ID, period, stored2, "rol2.pdf", "application/pdf", hash2, size2)
	if err != nil {
		t.Fatal(err)
	}
	if old != stored || role2.ID != role.ID || role2.OriginalName != "rol2.pdf" {
		t.Fatalf("replacement = %+v, old = %q", role2, old)
	}
	if _, err := users.ReviewRole(role.ID, model.ReviewRejected, ""); err == nil {
		t.Fatal("reject without note should fail")
	}
	if _, err := users.ReviewRole(role.ID, model.ReviewRejected, "Falta firma"); err != nil {
		t.Fatal(err)
	}
	roles, err := users.ListRoles(created.User.ID)
	if err != nil || len(roles) != 1 || roles[0].ReviewStatus != model.ReviewRejected {
		t.Fatalf("roles after reject = %+v, err = %v", roles, err)
	}

	stored3, hash3, size3, err := stg.Save(created.User.ID, []byte("%PDF-1.4 rol corregido tras rechazo"))
	if err != nil {
		t.Fatal(err)
	}
	role3, old, err := st.SaveRoleUpload(created.User.ID, period, stored3, "rol3.pdf", "application/pdf", hash3, size3)
	if err != nil || old != stored2 || role3.ReviewStatus != model.ReviewPending {
		t.Fatalf("role after rejected reupload = %+v, old = %q, err = %v", role3, old, err)
	}
	approved, err := users.ReviewRole(role3.ID, model.ReviewApproved, "")
	if err != nil || approved.ReviewStatus != model.ReviewApproved {
		t.Fatalf("approve = %+v, err = %v", approved, err)
	}

	stored4, hash4, size4, err := stg.Save(created.User.ID, []byte("%PDF-1.4 rol bloqueado"))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.SaveRoleUpload(created.User.ID, period, stored4, "rol4.pdf", "application/pdf", hash4, size4); !errors.Is(err, store.ErrRoleLocked) {
		t.Fatalf("approved role should be locked, err = %v", err)
	}
	if _, err := users.ReviewRole(role3.ID, model.ReviewRejected, "No permitido"); err == nil {
		t.Fatal("approved role must not be rejected")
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
	if policy.AllowsUpload("profile_photo") {
		t.Fatal("profile photo must be camera-only")
	}
	if !policy.ShowsDocument("marriage_certificate") {
		t.Fatal("conditional required marriage certificate should be visible")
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
	for _, key := range []string{"cedula_front", "cedula_back", "passport", "profile_photo", "marriage_certificate", "cv", "utility_bill"} {
		if !saved.ShowsDocument(key) {
			t.Fatalf("required document %q was hidden", key)
		}
	}
	for _, key := range []string{"marriage_certificate", "cv", "utility_bill"} {
		if !saved.AllowsUpload(key) {
			t.Fatalf("file-only document %q upload was not enabled: %+v", key, saved)
		}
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

func TestDocumentVersioningKeepsCurrentUntilApproval(t *testing.T) {
	users, files, st, stg := newServices(t)
	created, err := users.Create(UserInput{
		Username:       "versionado",
		FullName:       "Empleado Versionado",
		CedulaNumber:   "9999999999",
		PassportNumber: "ZZ999999",
	})
	if err != nil {
		t.Fatal(err)
	}
	userID := created.User.ID

	storeBytes := func(data []byte) (string, string, int64) {
		t.Helper()
		stored, hash, size, err := stg.Save(userID, data)
		if err != nil {
			t.Fatal(err)
		}
		return stored, hash, size
	}

	firstStored, firstHash, firstSize := storeBytes([]byte{0xFF, 0xD8, 0xFF, 0xDB, 0x00, 0x01})
	first, _, err := st.StageDocument(userID, "cedula_front", firstStored, "cedula_front.jpg", "image/jpeg", firstHash, firstSize, "portal", model.ReviewPending)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := files.Review(first.ID, model.ReviewApproved, ""); err != nil {
		t.Fatal(err)
	}

	current, err := st.CurrentDocument(userID, "cedula_front")
	if err != nil || current.ID != first.ID {
		t.Fatalf("current after first approval = %+v, err = %v", current, err)
	}
	u, _ := st.GetUser(userID)
	if u.DocsApproved != 1 || u.DocsPending != 0 || u.DocsUploaded != 1 {
		t.Fatalf("counts after first approval = uploaded=%d approved=%d pending=%d", u.DocsUploaded, u.DocsApproved, u.DocsPending)
	}

	secondStored, secondHash, secondSize := storeBytes([]byte{0xFF, 0xD8, 0xFF, 0xDB, 0x00, 0x02})
	second, _, err := st.StageDocument(userID, "cedula_front", secondStored, "cedula_front.jpg", "image/jpeg", secondHash, secondSize, "portal", model.ReviewPending)
	if err != nil {
		t.Fatal(err)
	}
	current, err = st.CurrentDocument(userID, "cedula_front")
	if err != nil || current.ID != first.ID {
		t.Fatalf("a pending upload must not replace the current version: %+v, err = %v", current, err)
	}
	u, _ = st.GetUser(userID)
	if u.DocsApproved != 1 || u.DocsPending != 1 || u.DocsUploaded != 1 {
		t.Fatalf("counts with pending replacement = uploaded=%d approved=%d pending=%d", u.DocsUploaded, u.DocsApproved, u.DocsPending)
	}
	all, _ := st.ListFilesByUser(userID)
	if len(all) != 2 {
		t.Fatalf("expected current + pending, got %+v", all)
	}

	if _, err := files.Review(second.ID, model.ReviewApproved, ""); err != nil {
		t.Fatal(err)
	}
	versions, err := st.ListFilesByUser(userID)
	if err != nil || len(versions) != 2 {
		t.Fatalf("versions after approval = %+v, err = %v", versions, err)
	}
	current, err = st.CurrentDocument(userID, "cedula_front")
	if err != nil || current.ID != second.ID {
		t.Fatalf("current after second approval = %+v, err = %v", current, err)
	}
	var superseded int
	for _, file := range versions {
		if file.ID == first.ID {
			if file.SupersededAt == "" {
				t.Fatal("previous approved version was not sent to history")
			}
			superseded++
		}
	}
	if superseded != 1 {
		t.Fatalf("history = %+v", versions)
	}
	u, _ = st.GetUser(userID)
	if u.DocsApproved != 1 || u.DocsPending != 0 || u.DocsUploaded != 1 {
		t.Fatalf("counts after replacement approval = uploaded=%d approved=%d pending=%d", u.DocsUploaded, u.DocsApproved, u.DocsPending)
	}

	requested, err := files.RequestUpdate(userID, "cedula_front", "La cédula está vencida")
	if err != nil || requested.UpdateRequestedAt == "" {
		t.Fatalf("update request = %+v, err = %v", requested, err)
	}
	cancelled, err := files.CancelUpdate(userID, "cedula_front")
	if err != nil || cancelled.UpdateRequestedAt != "" {
		t.Fatalf("cancel update = %+v, err = %v", cancelled, err)
	}

	thirdStored, thirdHash, thirdSize := storeBytes([]byte{0xFF, 0xD8, 0xFF, 0xDB, 0x00, 0x03})
	third, _, err := st.StageDocument(userID, "cedula_front", thirdStored, "cedula_front.jpg", "image/jpeg", thirdHash, thirdSize, "portal", model.ReviewPending)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := files.Review(third.ID, model.ReviewRejected, "No se lee la cédula"); err != nil {
		t.Fatal(err)
	}
	current, err = st.CurrentDocument(userID, "cedula_front")
	if err != nil || current.ID != second.ID {
		t.Fatalf("rejection must keep the current version: %+v, err = %v", current, err)
	}
	u, _ = st.GetUser(userID)
	if u.DocsApproved != 1 || u.DocsPending != 0 {
		t.Fatalf("counts after rejection = approved=%d pending=%d", u.DocsApproved, u.DocsPending)
	}

	fourthStored, fourthHash, fourthSize := storeBytes([]byte{0xFF, 0xD8, 0xFF, 0xDB, 0x00, 0x04})
	_, oldStored, err := st.StageDocument(userID, "cedula_front", fourthStored, "cedula_front.jpg", "image/jpeg", fourthHash, fourthSize, "portal", model.ReviewPending)
	if err != nil {
		t.Fatal(err)
	}
	if len(oldStored) != 1 {
		t.Fatalf("rejected attempt should be discarded when staging again: %+v", oldStored)
	}
	versions, _ = st.ListFilesByUser(userID)
	if len(versions) != 3 { // current approved + history + new pending
		t.Fatalf("versions after retry = %+v", versions)
	}
	current, err = st.CurrentDocument(userID, "cedula_front")
	if err != nil || current.ID != second.ID {
		t.Fatalf("retry must keep the current version: %+v, err = %v", current, err)
	}
}

func TestExportFilename(t *testing.T) {
	if got := exportFilename(" 0102030405 "); got != "0102030405" {
		t.Fatalf("unexpected filename: %q", got)
	}
	if got := exportFilename("Ana Pérez"); got != "ana-perez" {
		t.Fatalf("unexpected filename: %q", got)
	}
	if got := exportFilename("///"); got != "empleado" {
		t.Fatalf("unexpected fallback filename: %q", got)
	}
}
