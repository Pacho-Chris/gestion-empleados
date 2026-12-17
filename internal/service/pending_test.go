package service

import (
	"encoding/base64"
	"strconv"
	"strings"
	"testing"

	"github.com/Pacho-Chris/gestion-empleados/internal/model"
	"github.com/Pacho-Chris/gestion-empleados/internal/store"
)

func findPendingEmployee(t *testing.T, overview model.PendingOverview, userID int64) model.PendingEmployee {
	t.Helper()
	for _, emp := range overview.Employees {
		if emp.UserID == userID {
			return emp
		}
	}
	t.Fatalf("employee %d missing from overview", userID)
	return model.PendingEmployee{}
}

func findPendingItem(emp model.PendingEmployee, kind, key string) (model.PendingItem, bool) {
	for _, item := range emp.Items {
		if item.Kind == kind && item.Key == key {
			return item, true
		}
	}
	return model.PendingItem{}, false
}

func uploadAllRequiredDocs(t *testing.T, files *FileService, user model.User) {
	t.Helper()
	jpeg := base64.StdEncoding.EncodeToString([]byte{0xFF, 0xD8, 0xFF, 0xDB, 0x00, 0x01})
	pdf := base64.StdEncoding.EncodeToString([]byte("%PDF-1.4 fake"))
	for _, def := range model.DocumentCatalog {
		if !def.IsRequiredFor(user) {
			continue
		}
		data := jpeg
		if def.Capture == model.CaptureFile || len(def.MimeTypes) == 1 && def.MimeTypes[0] == "application/pdf" {
			data = pdf
		}
		if _, err := files.UploadDocument(user.ID, def.Key, "archivo", data); err != nil {
			t.Fatalf("upload %s: %v", def.Key, err)
		}
	}
}

func TestPendingOverviewDocumentsTemplatesAndRoles(t *testing.T) {
	users, files, _, _ := newServices(t)

	single, err := users.Create(UserInput{
		Username:       "soltera",
		FullName:       "Ana Soltera",
		CedulaNumber:   "1000000001",
		PassportNumber: "P1000001",
		MaritalStatus:  "SOLTERO/A",
	})
	if err != nil {
		t.Fatal(err)
	}
	married, err := users.Create(UserInput{
		Username:       "casado",
		FullName:       "Luis Casado",
		CedulaNumber:   "1000000002",
		PassportNumber: "P1000002",
		MaritalStatus:  "CASADO/A",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := users.SetStatus(married.User.ID, model.StatusDisabled); err != nil {
		t.Fatal(err)
	}

	overview, err := users.PendingOverview()
	if err != nil {
		t.Fatal(err)
	}
	if overview.Period == "" {
		t.Fatal("overview period is empty")
	}

	ana := findPendingEmployee(t, overview, single.User.ID)
	if !ana.PortalAccess {
		t.Fatal("active employee should have portal access")
	}
	for _, def := range model.DocumentCatalog {
		item, ok := findPendingItem(ana, model.PendingKindDocument, def.Key)
		want := def.IsRequiredFor(single.User)
		if want && (!ok || item.Status != model.PendingStatusMissing) {
			t.Fatalf("single employee document %s = %+v (found=%v), want missing", def.Key, item, ok)
		}
		if !want && ok {
			t.Fatalf("single employee should not owe %s: %+v", def.Key, item)
		}
	}
	if _, ok := findPendingItem(ana, model.PendingKindDocument, "marriage_certificate"); ok {
		t.Fatal("single employee should be exempt from marriage certificate")
	}
	roleItem, ok := findPendingItem(ana, model.PendingKindRole, overview.Period)
	if !ok || roleItem.Status != model.PendingStatusMissing || !strings.HasPrefix(roleItem.Label, "Rol de ") {
		t.Fatalf("missing role item = %+v (found=%v)", roleItem, ok)
	}

	luis := findPendingEmployee(t, overview, married.User.ID)
	if luis.PortalAccess {
		t.Fatal("disabled employee should not have portal access")
	}
	if item, ok := findPendingItem(luis, model.PendingKindDocument, "marriage_certificate"); !ok || item.Status != model.PendingStatusMissing {
		t.Fatalf("married employee should owe marriage certificate: %+v (found=%v)", item, ok)
	}

	// Approved required documents and an approved role leave the employee with
	// no obligations.
	uploadAllRequiredDocs(t, files, single.User)
	pdf := base64.StdEncoding.EncodeToString([]byte("%PDF-1.4 fake"))
	if _, err := users.UploadRole(single.User.ID, overview.Period, "rol.pdf", pdf); err != nil {
		t.Fatal(err)
	}
	overview, err = users.PendingOverview()
	if err != nil {
		t.Fatal(err)
	}
	ana = findPendingEmployee(t, overview, single.User.ID)
	if len(ana.Items) != 0 {
		t.Fatalf("complete employee still has items: %+v", ana.Items)
	}
}

func TestPendingOverviewPendingAndRejectedDocuments(t *testing.T) {
	users, files, st, stg := newServices(t)
	created, err := users.Create(UserInput{
		Username:       "pedro",
		FullName:       "Pedro Pendiente",
		CedulaNumber:   "1000000003",
		PassportNumber: "P1000003",
		MaritalStatus:  "SOLTERO/A",
	})
	if err != nil {
		t.Fatal(err)
	}
	userID := created.User.ID

	// Admin uploads a current passport, then the employee stages a replacement.
	jpeg := []byte{0xFF, 0xD8, 0xFF, 0xDB, 0x00, 0x01}
	if _, err := files.UploadDocument(userID, "passport", "passport.jpg", base64.StdEncoding.EncodeToString(jpeg)); err != nil {
		t.Fatal(err)
	}
	stored, hash, size, err := stg.Save(userID, append(append([]byte{}, jpeg...), 0x02))
	if err != nil {
		t.Fatal(err)
	}
	pending, _, err := st.StageDocument(userID, "passport", stored, "passport.jpg", "image/jpeg", hash, size, "portal", model.ReviewPending)
	if err != nil {
		t.Fatal(err)
	}
	overview, err := users.PendingOverview()
	if err != nil {
		t.Fatal(err)
	}
	pedro := findPendingEmployee(t, overview, userID)
	item, ok := findPendingItem(pedro, model.PendingKindDocument, "passport")
	if !ok || item.Status != model.PendingStatusPending {
		t.Fatalf("pending replacement item = %+v (found=%v)", item, ok)
	}
	// Rejecting the replacement keeps the approved current version valid.
	if _, err := files.Review(pending.ID, model.ReviewRejected, "foto borrosa"); err != nil {
		t.Fatal(err)
	}
	overview, err = users.PendingOverview()
	if err != nil {
		t.Fatal(err)
	}
	pedro = findPendingEmployee(t, overview, userID)
	if _, ok := findPendingItem(pedro, model.PendingKindDocument, "passport"); ok {
		t.Fatal("rejected replacement should not create an obligation while a current version exists")
	}

	// A document with only a rejected attempt is owed again, with the reason.
	rejectedStored, rejectedHash, rejectedSize, err := stg.Save(userID, append(append([]byte{}, jpeg...), 0x03))
	if err != nil {
		t.Fatal(err)
	}
	attempt, _, err := st.StageDocument(userID, "cv", rejectedStored, "cv.pdf", "image/jpeg", rejectedHash, rejectedSize, "portal", model.ReviewPending)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := files.Review(attempt.ID, model.ReviewRejected, "no se lee"); err != nil {
		t.Fatal(err)
	}
	overview, err = users.PendingOverview()
	if err != nil {
		t.Fatal(err)
	}
	pedro = findPendingEmployee(t, overview, userID)
	item, ok = findPendingItem(pedro, model.PendingKindDocument, "cv")
	if !ok || item.Status != model.PendingStatusRejected || item.Note != "no se lee" {
		t.Fatalf("rejected cv item = %+v (found=%v)", item, ok)
	}
}

func TestPendingOverviewDependents(t *testing.T) {
	users, _, st, _ := newServices(t)
	created, err := users.Create(UserInput{
		Username:       "cargas",
		FullName:       "Carla Cargas",
		CedulaNumber:   "1000000004",
		PassportNumber: "P1000004",
		MaritalStatus:  "SOLTERO/A",
	})
	if err != nil {
		t.Fatal(err)
	}
	userID := created.User.ID
	dep, err := st.CreateDependent(userID, store.NewDependent{
		FullName:     "Hijo Uno",
		Relationship: model.RelationshipChild,
	})
	if err != nil {
		t.Fatal(err)
	}

	overview, err := users.PendingOverview()
	if err != nil {
		t.Fatal(err)
	}
	carla := findPendingEmployee(t, overview, userID)
	item, ok := findPendingItem(carla, model.PendingKindDependent, childKey(dep.ID))
	if !ok || item.Status != model.PendingStatusMissing || item.Label != "Carga: Hijo Uno" {
		t.Fatalf("missing dependent item = %+v (found=%v)", item, ok)
	}

	front := store.DependentFileInput{
		StoredName: "front.pdf", OriginalName: "acta.pdf", Mime: "application/pdf", SHA256: "h", Size: 10,
	}
	doc, _, err := st.StageDependentDocument(userID, dep.ID, store.DependentDocumentInput{
		Type: model.DependentDocBirthCertificate, Front: front, Source: "portal", Status: model.ReviewPending,
	})
	if err != nil {
		t.Fatal(err)
	}
	overview, _ = users.PendingOverview()
	carla = findPendingEmployee(t, overview, userID)
	item, ok = findPendingItem(carla, model.PendingKindDependent, childKey(dep.ID))
	if !ok || item.Status != model.PendingStatusPending {
		t.Fatalf("pending dependent item = %+v (found=%v)", item, ok)
	}
	if _, err := users.ReviewDependentDocument(doc.ID, model.ReviewRejected, "ilegible"); err != nil {
		t.Fatal(err)
	}
	overview, _ = users.PendingOverview()
	carla = findPendingEmployee(t, overview, userID)
	item, ok = findPendingItem(carla, model.PendingKindDependent, childKey(dep.ID))
	if !ok || item.Status != model.PendingStatusRejected || item.Note != "ilegible" {
		t.Fatalf("rejected dependent item = %+v (found=%v)", item, ok)
	}
}

func childKey(id int64) string {
	return strconv.FormatInt(id, 10)
}
