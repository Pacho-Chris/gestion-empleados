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
	"testing"

	"wailsangular/internal/auth"
	"wailsangular/internal/model"
	"wailsangular/internal/portal"
	"wailsangular/internal/storage"
	"wailsangular/internal/store"
)

var csrfPattern = regexp.MustCompile(`name="_csrf" value="([^"]+)"`)

// minimal PNG magic bytes are enough for http.DetectContentType.
var pngBytes = []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A, 0x00, 0x00, 0x00, 0x0D}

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

	hash, err := auth.HashPassword("secret123")
	if err != nil {
		t.Fatal(err)
	}
	user, err := st.CreateUser(store.NewUser{
		Username:       "juan.perez",
		FullName:       "Juan Pérez",
		CedulaNumber:   "0102030405",
		PassportNumber: "AB123456",
		PasswordHash:   hash,
	})
	if err != nil {
		t.Fatal(err)
	}

	p, err := portal.New(st, stg, "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p.SetSharing(true)
	srv := httptest.NewServer(p.Handler())
	t.Cleanup(srv.Close)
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
	code, body := getBody(t, client, base+"/")
	if code != http.StatusOK || !strings.Contains(body, "Iniciar sesión") {
		t.Fatalf("login page: code=%d body=%s", code, body)
	}
	match := csrfPattern.FindStringSubmatch(body)
	if len(match) != 2 {
		t.Fatal("csrf token not found in login page")
	}
	resp, err := client.PostForm(base+"/login", url.Values{
		"_csrf":    {match[1]},
		"username": {"juan.perez"},
		"password": {"secret123"},
	})
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("login status = %d, want 303", resp.StatusCode)
	}
	return match[1]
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
	if !strings.Contains(docsPage, "Cédula — frontal") || !strings.Contains(docsPage, "Foto de perfil") {
		t.Fatal("document catalog not rendered")
	}
	if !strings.Contains(docsPage, `data-upload="cedula_front"`) {
		t.Fatal("default policy should allow choosing a file")
	}
	if strings.Contains(docsPage, `capture="environment"`) {
		t.Fatal("file picker must not force the camera")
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
	if !strings.Contains(docsPage, "Cédula — frontal") {
		t.Fatal("required documents must stay visible")
	}
	if strings.Contains(docsPage, `data-upload=`) {
		t.Fatal("live-only policy should hide file inputs")
	}
	if !strings.Contains(docsPage, "Solo se puede capturar en vivo") {
		t.Fatal("live-only hint not rendered")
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
	csrf := portalCSRF(t, client, base)

	// Hidden by default.
	status, body := postDoc(t, client, base, "marriage_certificate", csrf, []byte("%PDF-1.4 acta"))
	if status != http.StatusOK || !strings.Contains(body, "Documento no válido") {
		t.Fatalf("hidden PDF: code=%d body=%s", status, body)
	}

	_ = st.SetMeta("portal_policy", `{"EditableFields":["Phone"],"VisibleDocs":["marriage_certificate"]}`)
	page := portalCSRF(t, client, base)
	_, portalBody := getBody(t, client, base+"/portal/archivos")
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
	user, _ := st.GetUser(userID)
	if user.DocsUploaded != 0 || user.DocsApproved != 0 {
		t.Fatal("optional PDF changed required document counts")
	}

	status, body = postDoc(t, client, base, "marriage_certificate", page, pngBytes)
	if status != http.StatusOK || !strings.Contains(body, "Formato no admitido") {
		t.Fatalf("image in PDF slot: code=%d body=%s", status, body)
	}
}

func TestPortalRejectsBadPassword(t *testing.T) {
	_, srv, _, _ := setup(t)
	client := newClient(t)

	code, body := getBody(t, client, srv.URL+"/")
	if code != http.StatusOK {
		t.Fatal(code)
	}
	match := csrfPattern.FindStringSubmatch(body)
	if len(match) != 2 {
		t.Fatal("csrf not found")
	}
	resp, err := client.PostForm(srv.URL+"/login", url.Values{
		"_csrf":    {match[1]},
		"username": {"juan.perez"},
		"password": {"incorrecta"},
	})
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("bad password status = %d, want 401", resp.StatusCode)
	}
}

func TestClosedPortalDoesNotShowLogin(t *testing.T) {
	p, srv, _, _ := setup(t)
	p.SetSharing(false)
	client := newClient(t)
	code, body := getBody(t, client, srv.URL+"/")
	if code != http.StatusOK || strings.Contains(body, "Iniciar sesión") {
		t.Fatalf("closed portal: code=%d body=%s", code, body)
	}
}
