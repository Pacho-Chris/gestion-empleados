package service

import (
	"testing"

	"github.com/Pacho-Chris/gestion-empleados/internal/model"
)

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
