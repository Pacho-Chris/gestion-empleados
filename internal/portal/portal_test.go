package portal_test

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Pacho-Chris/gestion-empleados/internal/model"
	"github.com/Pacho-Chris/gestion-empleados/internal/notify"
	"github.com/Pacho-Chris/gestion-empleados/internal/portal"
	"github.com/Pacho-Chris/gestion-empleados/internal/storage"
	"github.com/Pacho-Chris/gestion-empleados/internal/store"
)

var csrfPattern = regexp.MustCompile(`name="_csrf" value="([^"]+)"`)

// minimal PNG magic bytes are enough for http.DetectContentType.
var pngBytes = []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A, 0x00, 0x00, 0x00, 0x0D}

var testTokens sync.Map

func setup(t *testing.T) (*portal.Server, *httptest.Server, *store.Store, int64) {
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

	user, err := st.CreateUser(store.NewUser{
		Username:       "juan.perez",
		FullName:       "Juan Pérez",
		CedulaNumber:   "0102030405",
		PassportNumber: "AB123456",
	})
	if err != nil {
		t.Fatal(err)
	}
	links, err := st.ListPortalLinks()
	if err != nil || len(links) != 1 {
		t.Fatalf("portal links = %+v, err = %v", links, err)
	}

	p, err := portal.New(st, stg, "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p.SetNotifier(notify.New(st))
	p.SetSharing(true)
	srv := httptest.NewServer(p.Handler())
	t.Cleanup(func() {
		testTokens.Delete(srv.URL)
		srv.Close()
	})
	testTokens.Store(srv.URL, links[0].Token)
	return p, srv, st, user.ID
}

func newClient(t *testing.T) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return &http.Client{
		Jar: jar,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func getBody(t *testing.T, client *http.Client, target string) (int, string) {
	t.Helper()
	resp, err := client.Get(target)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, string(data)
}

func login(t *testing.T, client *http.Client, base string) string {
	t.Helper()
	value, ok := testTokens.Load(base)
	if !ok {
		t.Fatal("test portal token not registered")
	}
	resp, err := client.Get(base + "/portal/" + value.(string))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/portal" {
		t.Fatalf("portal link status = %d location = %q, want 303 /portal", resp.StatusCode, resp.Header.Get("Location"))
	}
	return portalCSRF(t, client, base)
}

func portalCSRF(t *testing.T, client *http.Client, base string) string {
	t.Helper()
	code, body := getBody(t, client, base+"/portal")
	if code != http.StatusOK {
		t.Fatalf("portal page: code=%d", code)
	}
	match := csrfPattern.FindStringSubmatch(body)
	if len(match) != 2 {
		t.Fatal("csrf token not found in portal page")
	}
	return match[1]
}

func postDoc(t *testing.T, client *http.Client, base, category, csrf string, data []byte) (int, string) {
	t.Helper()
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	if csrf != "" {
		if err := writer.WriteField("_csrf", csrf); err != nil {
			t.Fatal(err)
		}
	}
	part, err := writer.CreateFormFile("image", "captura.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(data); err != nil {
		t.Fatal(err)
	}
	writer.Close()

	req, err := http.NewRequest(http.MethodPost, base+"/portal/docs/"+category, &buf)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("HX-Request", "true")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	return resp.StatusCode, string(body)
}

func TestPortalBrandAssets(t *testing.T) {
	_, srv, _, _ := setup(t)
	client := newClient(t)
	base := srv.URL

	resp, err := client.Get(base + "/favicon.ico")
	if err != nil {
		t.Fatal(err)
	}
	favicon, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "image/x-icon" {
		t.Fatalf("favicon: status=%d content-type=%q", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	if len(favicon) < 4 || !bytes.Equal(favicon[:4], []byte{0, 0, 1, 0}) {
		t.Fatal("favicon response is not an ICO file")
	}

	code, body := getBody(t, client, base+"/")
	if code != http.StatusOK {
		t.Fatalf("access page: code=%d", code)
	}
	for _, fragment := range []string{
		`rel="icon" href="/static/favicon.ico?v=`,
		`type="image/svg+xml" href="/static/favicon.svg?v=`,
		`src="/static/brand-icon.svg?v=`,
	} {
		if !strings.Contains(body, fragment) {
			t.Fatalf("portal page is missing brand asset %q", fragment)
		}
	}
}

func TestPortalLoginProfileAndDocuments(t *testing.T) {
	p, srv, st, userID := setup(t)
	client := newClient(t)
	base := srv.URL

	login(t, client, base)
	code, body := getBody(t, client, base+"/portal")
	if code != http.StatusOK || !strings.Contains(body, "Mis datos") || !strings.Contains(body, "Portal del empleado") {
		t.Fatalf("profile page: code=%d body=%s", code, body)
	}
	if !strings.Contains(body, ">Datos</a>") || !strings.Contains(body, ">Archivos</a>") {
		t.Fatal("portal navigation not rendered")
	}
	if strings.Contains(body, "Mis documentos") {
		t.Fatal("documents should live on their own page")
	}
	code, docsPage := getBody(t, client, base+"/portal/archivos")
	if code != http.StatusOK || !strings.Contains(docsPage, "Mis documentos") {
		t.Fatalf("documents page: code=%d body=%s", code, docsPage)
	}
	if !strings.Contains(docsPage, "Cédula — anverso") || !strings.Contains(docsPage, "Cédula — reverso") || !strings.Contains(docsPage, "Foto de perfil") {
		t.Fatal("document catalog not rendered")
	}
	if !strings.Contains(docsPage, "Curriculum vitae (CV)") || !strings.Contains(docsPage, "Planilla de luz (servicio básico)") {
		t.Fatal("required PDF documents not rendered")
	}
	if !strings.Contains(docsPage, `accept=".pdf,application/pdf"`) {
		t.Fatal("PDF documents should only accept PDF files")
	}
	if !strings.Contains(docsPage, `data-upload="cedula_front"`) {
		t.Fatal("default policy should allow choosing a file")
	}
	if !strings.Contains(docsPage, `data-upload-confirm="cedula_front"`) || !strings.Contains(docsPage, "Enviar") {
		t.Fatal("documents should show an explicit upload confirmation button")
	}
	if !strings.Contains(docsPage, `data-selection="cedula_front" hidden`) {
		t.Fatal("document selection block should start hidden")
	}
	if !strings.Contains(docsPage, "/static/docs.js?v=") {
		t.Fatal("portal assets should be versioned to avoid stale cached scripts")
	}
	if strings.Contains(docsPage, `capture="environment"`) {
		t.Fatal("file picker must not force the camera")
	}
	if !strings.Contains(docsPage, `data-upload="profile_photo" capture="user"`) {
		t.Fatal("profile photo should open the phone camera directly")
	}
	if strings.Contains(docsPage, "data-camera") || strings.Contains(docsPage, "cam-modal") {
		t.Fatal("custom camera modal should be removed")
	}
	csrf := portalCSRF(t, client, base)

	resp, err := client.PostForm(base+"/portal/profile", url.Values{
		"_csrf":         {csrf},
		"PersonalEmail": {"nuevo@example.com"},
		"Phone":         {"0999999999"},
	})
	if err != nil {
		t.Fatal(err)
	}
	profileBody, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(profileBody), "Tus datos se actualizaron") {
		t.Fatalf("profile update: code=%d body=%s", resp.StatusCode, string(profileBody))
	}
	updated, err := st.GetUser(userID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.PersonalEmail != "nuevo@example.com" || updated.Phone != "0999999999" {
		t.Fatalf("profile not updated: %+v", updated)
	}
	if updated.FullName != "Juan Pérez" || updated.CedulaNumber != "0102030405" {
		t.Fatal("read-only fields were modified")
	}

	// Invalid email is rejected and does not overwrite the stored value.
	resp, err = client.PostForm(base+"/portal/profile", url.Values{
		"_csrf":         {csrf},
		"PersonalEmail": {"no-es-email"},
	})
	if err != nil {
		t.Fatal(err)
	}
	invalidBody, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(string(invalidBody), "Email no válido") {
		t.Fatalf("expected email validation, body=%s", string(invalidBody))
	}
	unchanged, _ := st.GetUser(userID)
	if unchanged.PersonalEmail != "nuevo@example.com" {
		t.Fatalf("invalid email overwrote the value: %q", unchanged.PersonalEmail)
	}

	status, docBody := postDoc(t, client, base, "cedula_front", csrf, pngBytes)
	if status != http.StatusOK || !strings.Contains(docBody, "Queda pendiente de revisión") {
		t.Fatalf("doc upload: code=%d body=%s", status, docBody)
	}
	files, err := st.ListFilesByUser(userID)
	if err != nil || len(files) != 1 {
		t.Fatalf("files = %+v, err = %v", files, err)
	}
	if files[0].Category != "cedula_front" || files[0].ReviewStatus != model.ReviewPending {
		t.Fatalf("stored document = %+v", files[0])
	}

	// The employee cannot download identity documents.
	code, _ = getBody(t, client, base+"/portal/files/"+strconv.FormatInt(files[0].ID, 10))
	if code != http.StatusNotFound {
		t.Fatalf("document download should be 404, got %d", code)
	}

	// Stopping sharing invalidates the session and closes the portal.
	p.SetSharing(false)
	_ = st.DeleteAllSessions()
	code, _ = getBody(t, client, base+"/portal")
	if code != http.StatusSeeOther {
		t.Fatalf("after stop sharing code = %d, want 303", code)
	}
	code, body = getBody(t, client, base+"/")
	if code != http.StatusOK || !strings.Contains(body, "Acceso no habilitado") {
		t.Fatalf("closed page: code=%d body=%s", code, body)
	}
}

func TestPortalPolicyIsEnforced(t *testing.T) {
	_, srv, st, userID := setup(t)
	_ = st.SetMeta("portal_policy", `{"EditableFields":["Phone"],"VisibleDocs":[],"AllowUploadDocs":[]}`)

	client := newClient(t)
	base := srv.URL
	login(t, client, base)
	csrf := portalCSRF(t, client, base)

	resp, err := client.PostForm(base+"/portal/profile", url.Values{
		"_csrf":         {csrf},
		"Phone":         {"0888888888"},
		"PersonalEmail": {"no-permitido@example.com"},
	})
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	updated, _ := st.GetUser(userID)
	if updated.Phone != "0888888888" {
		t.Fatalf("allowed field not updated: %q", updated.Phone)
	}
	if updated.PersonalEmail != "" {
		t.Fatalf("non-allowed field was updated: %q", updated.PersonalEmail)
	}

	_, body := getBody(t, client, base+"/portal")
	if strings.Contains(body, `name="PersonalEmail"`) {
		t.Fatal("disabled editable field should not be rendered as an input")
	}
	if !strings.Contains(body, "Mail personal") {
		t.Fatal("disabled field should remain visible in read-only mode")
	}
	_, docsPage := getBody(t, client, base+"/portal/archivos")
	if !strings.Contains(docsPage, "Cédula — anverso") {
		t.Fatal("required documents must stay visible")
	}
	if !strings.Contains(docsPage, `data-upload="cedula_front"`) {
		t.Fatal("documents must keep their code-defined file input")
	}
	if strings.Contains(docsPage, `capture="environment"`) {
		t.Fatal("document upload method must be defined in code, not by policy")
	}
	if !strings.Contains(docsPage, `data-upload="profile_photo" capture="user"`) {
		t.Fatal("profile photo must always use direct camera capture")
	}
}

func TestPortalDocumentValidation(t *testing.T) {
	_, srv, st, userID := setup(t)
	client := newClient(t)
	base := srv.URL
	login(t, client, base)
	csrf := portalCSRF(t, client, base)

	status, body := postDoc(t, client, base, "no-existe", csrf, pngBytes)
	if status != http.StatusOK || !strings.Contains(body, "Documento no válido") {
		t.Fatalf("unknown category: code=%d body=%s", status, body)
	}

	status, body = postDoc(t, client, base, "profile_photo", csrf, []byte("esto no es una imagen"))
	if status != http.StatusOK || !strings.Contains(body, "Formato no admitido") {
		t.Fatalf("non image: code=%d body=%s", status, body)
	}

	status, body = postDoc(t, client, base, "cedula_back", "", pngBytes)
	if status != http.StatusOK || !strings.Contains(body, "ha caducado") {
		t.Fatalf("missing csrf: code=%d body=%s", status, body)
	}

	files, _ := st.ListFilesByUser(userID)
	if len(files) != 0 {
		t.Fatalf("invalid uploads were stored: %+v", files)
	}
}

func TestPortalPdfDocument(t *testing.T) {
	_, srv, st, userID := setup(t)
	client := newClient(t)
	base := srv.URL
	login(t, client, base)

	// Single employees are exempt from the marriage certificate.
	user, err := st.GetUser(userID)
	if err != nil {
		t.Fatal(err)
	}
	user.MaritalStatus = "SOLTERO/A"
	if err := st.UpdateUser(user); err != nil {
		t.Fatal(err)
	}
	csrf := portalCSRF(t, client, base)
	_, portalBody := getBody(t, client, base+"/portal/archivos")
	if strings.Contains(portalBody, "Acta de matrimonio") {
		t.Fatal("single employee should not see the marriage certificate")
	}
	status, body := postDoc(t, client, base, "marriage_certificate", csrf, []byte("%PDF-1.4 acta"))
	if status != http.StatusOK || !strings.Contains(body, "Documento no válido") {
		t.Fatalf("exempt PDF upload: code=%d body=%s", status, body)
	}
	if files, err := st.ListFilesByUser(userID); err != nil || len(files) != 0 {
		t.Fatalf("exempt upload should not be stored: files=%+v err=%v", files, err)
	}

	// Non-single employees must see and upload the marriage certificate.
	user, err = st.GetUser(userID)
	if err != nil {
		t.Fatal(err)
	}
	user.MaritalStatus = "CASADO/A"
	if err := st.UpdateUser(user); err != nil {
		t.Fatal(err)
	}
	page := portalCSRF(t, client, base)
	_, portalBody = getBody(t, client, base+"/portal/archivos")
	if !strings.Contains(portalBody, "Acta de matrimonio") || !strings.Contains(portalBody, `accept=".pdf,application/pdf"`) {
		t.Fatalf("PDF document not rendered: %s", portalBody)
	}
	if strings.Contains(portalBody, `data-doc="marriage_certificate"`) {
		t.Fatal("PDF-only document must not offer camera capture")
	}

	status, body = postDoc(t, client, base, "marriage_certificate", page, []byte("%PDF-1.4 acta de matrimonio"))
	if status != http.StatusOK || !strings.Contains(body, "Queda pendiente de revisión") {
		t.Fatalf("PDF upload: code=%d body=%s", status, body)
	}
	files, err := st.ListFilesByUser(userID)
	if err != nil || len(files) != 1 {
		t.Fatalf("files = %+v, err = %v", files, err)
	}
	if files[0].Category != "marriage_certificate" || files[0].Mime != "application/pdf" || files[0].ReviewStatus != model.ReviewPending {
		t.Fatalf("stored PDF = %+v", files[0])
	}
	user, _ = st.GetUser(userID)
	if user.DocsUploaded != 1 || user.DocsApproved != 0 || user.DocsPending != 1 {
		t.Fatalf("required PDF counts: uploaded=%d approved=%d pending=%d", user.DocsUploaded, user.DocsApproved, user.DocsPending)
	}

	status, body = postDoc(t, client, base, "marriage_certificate", page, pngBytes)
	if status != http.StatusOK || !strings.Contains(body, "Formato no admitido") {
		t.Fatalf("image in PDF slot: code=%d body=%s", status, body)
	}
}

func postDependentDoc(t *testing.T, client *http.Client, base string, dependentID int64, csrf, docType, filename string, data []byte) (int, string) {
	t.Helper()
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	if csrf != "" {
		if err := writer.WriteField("_csrf", csrf); err != nil {
			t.Fatal(err)
		}
	}
	if docType != "" {
		if err := writer.WriteField("doc_type", docType); err != nil {
			t.Fatal(err)
		}
	}
	fields := []string{"document"}
	if docType == model.DependentDocCedula {
		fields = []string{"document_front", "document_back"}
	}
	for _, field := range fields {
		part, err := writer.CreateFormFile(field, filename)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	writer.Close()

	req, err := http.NewRequest(http.MethodPost, base+"/portal/cargas/"+strconv.FormatInt(dependentID, 10)+"/documento", &buf)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	return resp.StatusCode, string(body)
}

func TestPortalDependentDocumentUpload(t *testing.T) {
	_, srv, st, userID := setup(t)
	dep, err := st.CreateDependent(userID, store.NewDependent{
		FullName:     "Lucía Pérez",
		Relationship: model.RelationshipChild,
		BirthDate:    "2015-05-10",
	})
	if err != nil {
		t.Fatal(err)
	}
	client := newClient(t)
	base := srv.URL
	login(t, client, base)

	code, page := getBody(t, client, base+"/portal/cargas")
	if code != http.StatusOK || !strings.Contains(page, "Cargas familiares") || !strings.Contains(page, "Lucía Pérez") {
		t.Fatalf("dependents page: code=%d body=%s", code, page)
	}
	if !strings.Contains(page, ">Cargas</a>") {
		t.Fatal("portal navigation missing Cargas tab")
	}
	if !strings.Contains(page, `data-dep-selection="front" hidden`) || !strings.Contains(page, "Enviar") || !strings.Contains(page, "Quitar") {
		t.Fatal("dependent upload selection block should start hidden")
	}
	if !strings.Contains(page, "Documento pendiente") && !strings.Contains(page, "Pendiente") {
		t.Fatal("missing dependent document should show pending state")
	}
	csrf := portalCSRF(t, client, base)

	status, body := postDependentDoc(t, client, base, dep.ID, csrf, "cedula", "cedula.pdf", []byte("%PDF-1.4 acta"))
	if status != http.StatusOK || !strings.Contains(body, "Queda pendiente de revisión") {
		t.Fatalf("dependent upload: code=%d body=%s", status, body)
	}
	updated, err := st.GetDependent(dep.ID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.PendingDocument == nil || updated.PendingDocument.Type != model.DependentDocCedula || !updated.PendingDocument.HasBack {
		t.Fatalf("pending document = %+v", updated.PendingDocument)
	}
	if updated.Document != nil {
		t.Fatal("portal upload must not be auto-approved")
	}

	status, body = postDependentDoc(t, client, base, dep.ID, csrf, "cedula", "cedula.pdf", []byte("%PDF-1.4 otra"))
	if status != http.StatusConflict || !strings.Contains(body, "Ya hay un documento en revisión") {
		t.Fatalf("duplicate pending upload: code=%d body=%s", status, body)
	}

	// Another employee cannot upload to this dependent.
	other, err := st.CreateUser(store.NewUser{
		Username:       "otro.usuario",
		FullName:       "Otro Usuario",
		CedulaNumber:   "9999999999",
		PassportNumber: "ZZ999999",
	})
	if err != nil {
		t.Fatal(err)
	}
	otherDep, err := st.CreateDependent(other.ID, store.NewDependent{FullName: "Hija", Relationship: model.RelationshipChild})
	if err != nil {
		t.Fatal(err)
	}
	status, body = postDependentDoc(t, client, base, otherDep.ID, csrf, model.DependentDocBirthCertificate, "acta.pdf", []byte("%PDF-1.4 acta"))
	if status != http.StatusNotFound || !strings.Contains(body, "no encontrada") {
		t.Fatalf("cross-user upload: code=%d body=%s", status, body)
	}

	// After approval the portal shows the approved state.
	if _, _, err := st.ApproveDependentDocument(updated.PendingDocument.ID); err != nil {
		t.Fatal(err)
	}
	_, page = getBody(t, client, base+"/portal/cargas")
	if !strings.Contains(page, "Aprobado") || !strings.Contains(page, "Cédula") {
		t.Fatalf("approved document not rendered: %s", page)
	}
}

func TestPortalDependentDocumentValidation(t *testing.T) {
	_, srv, st, userID := setup(t)
	dep, err := st.CreateDependent(userID, store.NewDependent{FullName: "Mateo", Relationship: model.RelationshipChild})
	if err != nil {
		t.Fatal(err)
	}
	client := newClient(t)
	base := srv.URL
	login(t, client, base)
	csrf := portalCSRF(t, client, base)

	status, body := postDependentDoc(t, client, base, dep.ID, "", model.DependentDocCedula, "cedula.pdf", []byte("%PDF-1.4 x"))
	if status != http.StatusBadRequest || !strings.Contains(body, "ha caducado") {
		t.Fatalf("missing csrf: code=%d body=%s", status, body)
	}
	status, body = postDependentDoc(t, client, base, dep.ID, csrf, "pasaporte", "cedula.pdf", []byte("%PDF-1.4 x"))
	if status != http.StatusBadRequest || !strings.Contains(body, "Selecciona Cédula o Acta de nacimiento") {
		t.Fatalf("invalid type: code=%d body=%s", status, body)
	}
	status, body = postDependentDoc(t, client, base, dep.ID, csrf, model.DependentDocCedula, "nota.txt", []byte("esto no es un documento"))
	if status != http.StatusBadRequest || !strings.Contains(body, "Formato no admitido") {
		t.Fatalf("invalid mime: code=%d body=%s", status, body)
	}

	// Cedula requires both sides.
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	_ = writer.WriteField("_csrf", csrf)
	_ = writer.WriteField("doc_type", model.DependentDocCedula)
	part, _ := writer.CreateFormFile("document_front", "cedula-front.png")
	_, _ = part.Write(pngBytes)
	writer.Close()
	req, err := http.NewRequest(http.MethodPost, base+"/portal/cargas/"+strconv.FormatInt(dep.ID, 10)+"/documento", &buf)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	missingBack, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(string(missingBack), "Reverso:") {
		t.Fatalf("missing back side: code=%d body=%s", resp.StatusCode, string(missingBack))
	}

	user, err := st.GetDependent(dep.ID)
	if err != nil {
		t.Fatal(err)
	}
	if user.PendingDocument != nil || user.Document != nil {
		t.Fatal("invalid uploads must not be stored")
	}
}

func postRole(t *testing.T, client *http.Client, base, csrf, filename string, data []byte) (int, string) {
	t.Helper()
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	if csrf != "" {
		if err := writer.WriteField("_csrf", csrf); err != nil {
			t.Fatal(err)
		}
	}
	part, err := writer.CreateFormFile("document", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(data); err != nil {
		t.Fatal(err)
	}
	writer.Close()
	req, err := http.NewRequest(http.MethodPost, base+"/portal/roles", &buf)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	return resp.StatusCode, string(body)
}

func TestPortalRolesFlow(t *testing.T) {
	_, srv, st, userID := setup(t)
	client := newClient(t)
	base := srv.URL
	login(t, client, base)
	csrf := portalCSRF(t, client, base)

	code, page := getBody(t, client, base+"/portal/roles")
	if code != http.StatusOK || !strings.Contains(page, "Roles mensuales") {
		t.Fatalf("roles page: code=%d body=%s", code, page)
	}
	if !strings.Contains(page, ">Roles</a>") {
		t.Fatal("portal navigation missing Roles tab")
	}
	if !strings.Contains(page, "Aún no has subido el rol de") {
		t.Fatal("missing current month upload prompt")
	}
	if !strings.Contains(page, `data-dep-selection hidden`) || !strings.Contains(page, "Enviar") || !strings.Contains(page, "Quitar") {
		t.Fatal("role upload selection block should start hidden")
	}

	pdf := []byte("%PDF-1.4 rol de pagos firmado")
	status, body := postRole(t, client, base, csrf, "rol.pdf", pdf)
	if status != http.StatusOK || !strings.Contains(body, "Queda pendiente de revisión") {
		t.Fatalf("role upload: code=%d body=%s", status, body)
	}
	period := time.Now().Format("2006-01")
	roles, err := st.ListRoles(userID)
	if err != nil || len(roles) != 1 || roles[0].Period != period || roles[0].ReviewStatus != model.ReviewPending {
		t.Fatalf("roles = %+v, err = %v", roles, err)
	}
	roleID := roles[0].ID

	// Pending roles cannot be downloaded by the employee.
	code, _ = getBody(t, client, base+"/portal/roles/"+strconv.FormatInt(roleID, 10)+"/archivo")
	if code != http.StatusNotFound {
		t.Fatalf("pending role file code = %d, want 404", code)
	}

	// Replacing a pending role is allowed and keeps one row for the month.
	status, body = postRole(t, client, base, csrf, "rol2.pdf", []byte("%PDF-1.4 rol corregido"))
	if status != http.StatusOK || !strings.Contains(body, "actualizado") {
		t.Fatalf("role replacement: code=%d body=%s", status, body)
	}
	roles, _ = st.ListRoles(userID)
	if len(roles) != 1 || roles[0].ID != roleID || roles[0].OriginalName != model.RoleDocumentFileName(period, ".pdf") {
		t.Fatalf("roles after replacement = %+v", roles)
	}

	if _, err := st.ApproveRole(roleID); err != nil {
		t.Fatal(err)
	}
	_, page = getBody(t, client, base+"/portal/roles")
	if !strings.Contains(page, "aprobado y cerrado") || strings.Contains(page, `action="/portal/roles"`) {
		t.Fatalf("approved role should be locked in portal: %s", page)
	}
	status, body = postRole(t, client, base, csrf, "rol3.pdf", []byte("%PDF-1.4 no permitido"))
	if status != http.StatusConflict || !strings.Contains(body, "ya está aprobado") {
		t.Fatalf("approved role upload: code=%d body=%s", status, body)
	}

	resp, err := client.Get(base + "/portal/roles/" + strconv.FormatInt(roleID, 10) + "/archivo")
	if err != nil {
		t.Fatal(err)
	}
	fileBody, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || string(fileBody) != string([]byte("%PDF-1.4 rol corregido")) {
		t.Fatalf("approved role file: code=%d body=%q", resp.StatusCode, string(fileBody))
	}
	if !strings.HasPrefix(resp.Header.Get("Content-Disposition"), "inline") {
		t.Fatalf("content disposition = %q", resp.Header.Get("Content-Disposition"))
	}
	resp, err = client.Get(base + "/portal/roles/" + strconv.FormatInt(roleID, 10) + "/archivo?descargar=1")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if !strings.HasPrefix(resp.Header.Get("Content-Disposition"), "attachment") {
		t.Fatalf("download disposition = %q", resp.Header.Get("Content-Disposition"))
	}

}

func TestPortalScannedIdentityPDF(t *testing.T) {
	_, srv, st, userID := setup(t)
	client := newClient(t)
	base := srv.URL
	login(t, client, base)
	csrf := portalCSRF(t, client, base)

	status, body := postDoc(t, client, base, "cedula_front", csrf, []byte("%PDF-1.4 cedula escaneada"))
	if status != http.StatusOK || !strings.Contains(body, "Queda pendiente de revisión") {
		t.Fatalf("scanned id upload: code=%d body=%s", status, body)
	}
	files, err := st.ListFilesByUser(userID)
	if err != nil || len(files) != 1 {
		t.Fatalf("files = %+v, err = %v", files, err)
	}
	if files[0].Category != "cedula_front" || files[0].Mime != "application/pdf" || files[0].ReviewStatus != model.ReviewPending {
		t.Fatalf("stored scanned PDF = %+v", files[0])
	}
}

func TestPortalRoleValidation(t *testing.T) {
	_, srv, st, userID := setup(t)
	client := newClient(t)
	base := srv.URL
	login(t, client, base)
	csrf := portalCSRF(t, client, base)

	status, body := postRole(t, client, base, "", "rol.pdf", []byte("%PDF-1.4 x"))
	if status != http.StatusBadRequest || !strings.Contains(body, "ha caducado") {
		t.Fatalf("missing csrf: code=%d body=%s", status, body)
	}
	status, body = postRole(t, client, base, csrf, "nota.txt", []byte("esto no es un rol"))
	if status != http.StatusBadRequest || !strings.Contains(body, "Formato no admitido") {
		t.Fatalf("invalid mime: code=%d body=%s", status, body)
	}
	if roles, err := st.ListRoles(userID); err != nil || len(roles) != 0 {
		t.Fatalf("invalid uploads should not be stored: roles=%+v err=%v", roles, err)
	}
}

func TestPortalCreatesAdminNotifications(t *testing.T) {
	_, srv, st, _ := setup(t)
	client := newClient(t)
	base := srv.URL
	login(t, client, base)
	csrf := portalCSRF(t, client, base)

	resp, err := client.PostForm(base+"/portal/profile", url.Values{
		"_csrf": {csrf},
		"Phone": {"0999999999"},
	})
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()

	status, body := postDoc(t, client, base, "cedula_front", csrf, pngBytes)
	if status != http.StatusOK {
		t.Fatalf("document upload: code=%d body=%s", status, body)
	}

	items, err := st.ListNotifications(model.AudienceAdmin, 0, 10)
	if err != nil || len(items) < 2 {
		t.Fatalf("admin notifications = %+v, err = %v", items, err)
	}
	kinds := map[string]bool{}
	for _, item := range items {
		kinds[item.Kind] = true
	}
	if !kinds[model.NotificationProfileUpdated] || !kinds[model.NotificationDocumentUploaded] {
		t.Fatalf("missing admin notification kinds: %+v", kinds)
	}
}

func TestPortalNotificationsPageAndOwnership(t *testing.T) {
	_, srv, st, userID := setup(t)
	client := newClient(t)
	base := srv.URL
	login(t, client, base)
	csrf := portalCSRF(t, client, base)

	own, err := st.UpsertNotification(model.NewNotification{
		Audience: model.AudienceUser,
		UserID:   userID,
		Kind:     model.NotificationDocumentApproved,
		Title:    "Documento aprobado",
		Body:     "Tu Cédula — anverso fue aprobada.",
		Link:     "/portal/archivos",
	})
	if err != nil {
		t.Fatal(err)
	}
	otherUser, err := st.CreateUser(store.NewUser{Username: "otro", FullName: "Otro Empleado"})
	if err != nil {
		t.Fatal(err)
	}
	otherNote, err := st.UpsertNotification(model.NewNotification{
		Audience: model.AudienceUser,
		UserID:   otherUser.ID,
		Kind:     model.NotificationDocumentRejected,
		Title:    "Documento rechazado",
		Body:     "Notificación de otro empleado",
		Link:     "/portal/archivos",
	})
	if err != nil {
		t.Fatal(err)
	}

	code, body := getBody(t, client, base+"/portal/notificaciones")
	if code != http.StatusOK || !strings.Contains(body, "Documento aprobado") || !strings.Contains(body, "Marcar todas") {
		t.Fatalf("notifications page: code=%d body=%s", code, body)
	}
	if strings.Contains(body, "Notificación de otro empleado") {
		t.Fatal("notifications page leaked another employee's notification")
	}
	code, countBody := getBody(t, client, base+"/portal/notificaciones/contador")
	if code != http.StatusOK || !strings.Contains(countBody, "notif-badge") {
		t.Fatalf("count partial: code=%d body=%s", code, countBody)
	}

	// Another employee's notification cannot be marked by this session.
	resp, err := client.PostForm(base+"/portal/notificaciones/"+strconv.FormatInt(otherNote.ID, 10)+"/leer", url.Values{
		"_csrf": {csrf},
		"next":  {"/portal/archivos"},
	})
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	otherItems, _ := st.ListNotifications(model.AudienceUser, otherUser.ID, 10)
	if len(otherItems) != 1 || otherItems[0].Read {
		t.Fatalf("another employee's notification was marked: %+v", otherItems)
	}

	resp, err = client.PostForm(base+"/portal/notificaciones/"+strconv.FormatInt(own.ID, 10)+"/leer", url.Values{
		"_csrf": {csrf},
		"next":  {"/portal/archivos"},
	})
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	ownItems, _ := st.ListNotifications(model.AudienceUser, userID, 10)
	if len(ownItems) != 1 || !ownItems[0].Read {
		t.Fatalf("own notification was not marked: %+v", ownItems)
	}

	unread, _ := st.UnreadNotificationCount(model.AudienceUser, userID)
	if unread != 0 {
		t.Fatalf("unread after reading = %d", unread)
	}

	// Mark-all flow.
	if _, err := st.UpsertNotification(model.NewNotification{
		Audience: model.AudienceUser,
		UserID:   userID,
		Kind:     model.NotificationProfileUpdated,
		Title:    "Dato actualizado",
		Body:     "Prueba",
	}); err != nil {
		t.Fatal(err)
	}
	resp, err = client.PostForm(base+"/portal/notificaciones/leer-todas", url.Values{"_csrf": {csrf}})
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	unread, _ = st.UnreadNotificationCount(model.AudienceUser, userID)
	if unread != 0 {
		t.Fatalf("unread after mark all = %d", unread)
	}
}

func TestPortalLinkAccessRules(t *testing.T) {
	p, srv, st, userID := setup(t)
	client := newClient(t)
	base := srv.URL

	// The root page never offers a password login anymore.
	code, body := getBody(t, client, base+"/")
	if code != http.StatusOK || !strings.Contains(body, "enlace personal") || strings.Contains(body, "Iniciar sesión") || strings.Contains(body, `type="password"`) {
		t.Fatalf("root page: code=%d body=%s", code, body)
	}

	// Unknown or malformed tokens show a generic invalid-link page.
	for _, token := range []string{"00000000000000000000000000000000", "no-es-un-token", strings.Repeat("z", 32)} {
		code, body = getBody(t, client, base+"/portal/"+token)
		if code != http.StatusNotFound || !strings.Contains(body, "Enlace no válido") {
			t.Fatalf("token %q: code=%d body=%s", token, code, body)
		}
	}
	if code, _ := getBody(t, client, base+"/portal"); code != http.StatusSeeOther {
		t.Fatalf("portal without session code = %d, want 303", code)
	}

	// A valid link does not work while the admin is not sharing.
	value, _ := testTokens.Load(base)
	p.SetSharing(false)
	code, body = getBody(t, client, base+"/portal/"+value.(string))
	if code != http.StatusOK || !strings.Contains(body, "Acceso no habilitado") {
		t.Fatalf("not sharing: code=%d body=%s", code, body)
	}
	p.SetSharing(true)

	// A disabled employee's valid link stops working.
	if err := st.SetUserStatus(userID, model.StatusDisabled); err != nil {
		t.Fatal(err)
	}
	code, body = getBody(t, client, base+"/portal/"+value.(string))
	if code != http.StatusNotFound || !strings.Contains(body, "Enlace no válido") {
		t.Fatalf("disabled user link: code=%d body=%s", code, body)
	}
	if err := st.SetUserStatus(userID, model.StatusActive); err != nil {
		t.Fatal(err)
	}

	// A regenerated token invalidates the previous link.
	if err := st.SetPortalToken(userID, "0123456789abcdef0123456789abcdef", "hash"); err != nil {
		t.Fatal(err)
	}
	code, _ = getBody(t, client, base+"/portal/"+value.(string))
	if code != http.StatusNotFound {
		t.Fatalf("old token after regeneration code = %d, want 404", code)
	}
}

func TestClosedPortalDoesNotShowLogin(t *testing.T) {
	p, srv, _, _ := setup(t)
	p.SetSharing(false)
	client := newClient(t)
	code, body := getBody(t, client, srv.URL+"/")
	if code != http.StatusOK || !strings.Contains(body, "Acceso no habilitado") || strings.Contains(body, "Iniciar sesión") {
		t.Fatalf("closed portal: code=%d body=%s", code, body)
	}
}

func TestPortalReplacementWaitsForApproval(t *testing.T) {
	_, srv, st, userID := setup(t)
	client := newClient(t)
	base := srv.URL
	login(t, client, base)
	csrf := portalCSRF(t, client, base)

	status, body := postDoc(t, client, base, "cedula_front", csrf, pngBytes)
	if status != http.StatusOK || !strings.Contains(body, "Queda pendiente de revisión") {
		t.Fatalf("first upload: code=%d body=%s", status, body)
	}
	files, _ := st.ListFilesByUser(userID)
	if len(files) != 1 {
		t.Fatalf("first upload files = %+v", files)
	}
	first := files[0]
	if _, err := st.ApproveDocument(first.ID); err != nil {
		t.Fatal(err)
	}

	status, body = postDoc(t, client, base, "cedula_front", csrf, pngBytes)
	if status != http.StatusOK || !strings.Contains(body, "sigue vigente") {
		t.Fatalf("replacement upload: code=%d body=%s", status, body)
	}
	current, err := st.CurrentDocument(userID, "cedula_front")
	if err != nil || current.ID != first.ID {
		t.Fatalf("replacement must keep the current version: %+v, err = %v", current, err)
	}
	files, _ = st.ListFilesByUser(userID)
	if len(files) != 2 {
		t.Fatalf("replacement files = %+v", files)
	}
	var pending model.File
	for _, file := range files {
		if file.ReviewStatus == model.ReviewPending {
			pending = file
		}
	}
	if pending.ID == 0 {
		t.Fatal("pending replacement not found")
	}
	if _, err := st.ApproveDocument(pending.ID); err != nil {
		t.Fatal(err)
	}
	current, err = st.CurrentDocument(userID, "cedula_front")
	if err != nil || current.ID != pending.ID {
		t.Fatalf("approved replacement is not current: %+v, err = %v", current, err)
	}

	status, body = postDoc(t, client, base, "cedula_front", csrf, pngBytes)
	if status != http.StatusOK {
		t.Fatalf("third upload: code=%d body=%s", status, body)
	}
	files, _ = st.ListFilesByUser(userID)
	var rejected model.File
	for _, file := range files {
		if file.ReviewStatus == model.ReviewPending {
			rejected = file
		}
	}
	if rejected.ID == 0 {
		t.Fatalf("third upload is not pending: %+v", files)
	}
	if _, err := st.RejectDocument(rejected.ID, "La imagen está borrosa"); err != nil {
		t.Fatal(err)
	}
	current, err = st.CurrentDocument(userID, "cedula_front")
	if err != nil || current.ID != pending.ID {
		t.Fatalf("rejection changed the current version: %+v, err = %v", current, err)
	}
	code, page := getBody(t, client, base+"/portal/archivos")
	if code != http.StatusOK || !strings.Contains(page, "La imagen está borrosa") || !strings.Contains(page, "Último intento rechazado") {
		t.Fatalf("rejected note missing from portal: code=%d body=%s", code, page)
	}

	status, body = postDoc(t, client, base, "cedula_front", csrf, pngBytes)
	if status != http.StatusOK {
		t.Fatalf("fourth upload: code=%d body=%s", status, body)
	}
	files, _ = st.ListFilesByUser(userID)
	if len(files) != 3 { // current + history + new pending
		t.Fatalf("retry should discard the rejected attempt: %+v", files)
	}
	current, err = st.CurrentDocument(userID, "cedula_front")
	if err != nil || current.ID != pending.ID {
		t.Fatalf("retry changed the current version: %+v, err = %v", current, err)
	}
}
