package service

import (
	"encoding/base64"
	"testing"

	"github.com/Pacho-Chris/gestion-empleados/internal/model"
	"github.com/Pacho-Chris/gestion-empleados/internal/store"
)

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
	if dep.Document.OriginalName != "cedula_anverso.pdf" || dep.Document.BackOriginalName != "cedula_reverso.pdf" {
		t.Fatalf("unexpected canonical dependent names: %+v", dep.Document)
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
	if birth.Document.OriginalName != "acta_nacimiento.pdf" {
		t.Fatalf("unexpected canonical birth certificate name: %+v", birth.Document)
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
