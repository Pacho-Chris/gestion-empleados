package service

import (
	"bytes"
	"encoding/base64"
	"testing"

	"github.com/Pacho-Chris/gestion-empleados/internal/model"
)

func TestAdminUploadDocumentIsApprovedDirectly(t *testing.T) {
	users, files, st, stg := newServices(t)
	created, err := users.Create(UserInput{
		Username:       "adminupload",
		FullName:       "Empleado Carga Admin",
		CedulaNumber:   "8888888888",
		PassportNumber: "AA888888",
	})
	if err != nil {
		t.Fatal(err)
	}
	userID := created.User.ID
	jpeg := []byte{0xFF, 0xD8, 0xFF, 0xDB, 0x00, 0x01}
	first, err := files.UploadDocument(userID, "cedula_front", "  cedula.jpg  ", base64.StdEncoding.EncodeToString(jpeg))
	if err != nil {
		t.Fatal(err)
	}
	if first.ReviewStatus != model.ReviewApproved || first.Source != "admin" || first.OriginalName != "cedula_front.jpg" || first.ReviewedAt == "" {
		t.Fatalf("admin upload = %+v", first)
	}
	u, _ := st.GetUser(userID)
	if u.DocsApproved != 1 || u.DocsPending != 0 {
		t.Fatalf("counts after admin upload = approved=%d pending=%d", u.DocsApproved, u.DocsPending)
	}

	// A pending employee upload is discarded when the admin uploads directly.
	pendingStored, pendingHash, pendingSize, err := stg.Save(userID, []byte{0xFF, 0xD8, 0xFF, 0xDB, 0x00, 0x02})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.StageDocument(userID, "cedula_front", pendingStored, "cedula_front.jpg", "image/jpeg", pendingHash, pendingSize, "portal", model.ReviewPending); err != nil {
		t.Fatal(err)
	}
	second, err := files.UploadDocument(userID, "cedula_front", "cedula-2.jpg", base64.StdEncoding.EncodeToString([]byte{0xFF, 0xD8, 0xFF, 0xDB, 0x00, 0x03}))
	if err != nil {
		t.Fatal(err)
	}
	if second.ID == first.ID {
		t.Fatal("replacement did not create a new version")
	}
	if _, err := stg.Read(userID, pendingStored); err == nil {
		t.Fatal("discarded pending bytes were not removed from disk")
	}
	versions, err := st.ListFilesByUser(userID)
	if err != nil {
		t.Fatal(err)
	}
	if len(versions) != 2 {
		t.Fatalf("expected current + history only, got %+v", versions)
	}
	current, err := st.CurrentDocument(userID, "cedula_front")
	if err != nil || current.ID != second.ID {
		t.Fatalf("current after admin replacement = %+v, err = %v", current, err)
	}
	for _, file := range versions {
		if file.ID == first.ID && file.SupersededAt == "" {
			t.Fatal("previous approved version was not archived in history")
		}
		if file.ReviewStatus == model.ReviewPending {
			t.Fatalf("pending version should have been discarded: %+v", file)
		}
	}

	if _, err := files.UploadDocument(userID, "unknown", "x.jpg", base64.StdEncoding.EncodeToString(jpeg)); err == nil {
		t.Fatal("expected an error for an unknown category")
	}
	if _, err := files.UploadDocument(userID, "profile_photo", "x.pdf", base64.StdEncoding.EncodeToString([]byte("%PDF-1.4 fake"))); err == nil {
		t.Fatal("expected an error for a MIME type not accepted by the document")
	}
	if _, err := files.UploadDocument(userID, "cedula_front", "x.txt", base64.StdEncoding.EncodeToString([]byte("not a document"))); err == nil {
		t.Fatal("expected an error for an unsupported format")
	}
	if _, err := files.UploadDocument(userID, "cedula_front", "empty.jpg", ""); err == nil {
		t.Fatal("expected an error for empty data")
	}
	oversize := append([]byte{0xFF, 0xD8, 0xFF, 0xDB}, bytes.Repeat([]byte{0x00}, model.MaxImageDocumentSize)...)
	if _, err := files.UploadDocument(userID, "profile_photo", "big.jpg", base64.StdEncoding.EncodeToString(oversize)); err == nil {
		t.Fatal("expected an error for an oversize file")
	}

	single, err := users.Create(UserInput{
		Username:       "singleadminupload",
		FullName:       "Empleada Soltera",
		CedulaNumber:   "7777777777",
		PassportNumber: "BB777777",
		MaritalStatus:  "SOLTERO/A",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := files.UploadDocument(single.User.ID, "marriage_certificate", "acta.pdf", base64.StdEncoding.EncodeToString([]byte("%PDF-1.4 fake"))); err == nil {
		t.Fatal("expected an error for a document that does not apply to the employee")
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
