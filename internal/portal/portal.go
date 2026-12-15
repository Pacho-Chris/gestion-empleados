package portal

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"log"
	"mime"
	"net"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"wailsangular/internal/auth"
	"wailsangular/internal/brand"
	"wailsangular/internal/model"
	"wailsangular/internal/notify"
	"wailsangular/internal/storage"
	"wailsangular/internal/store"
)

//go:embed templates/*.html
var templateFS embed.FS

//go:embed static/*
var staticFS embed.FS

const (
	cookieSession = "hip_session"
	cookieCSRF    = "hip_csrf"
	portalPolicy  = "portal_policy"
)

type Server struct {
	store     *store.Store
	storage   *storage.Storage
	notifier  *notify.Service
	addr      string
	limiter   *auth.Limiter
	templates *template.Template

	sharing atomic.Bool

	mu      sync.RWMutex
	http    *http.Server
	running bool
	lastErr string
}

// DocSlot is one document tile in the employee portal.
type DocSlot struct {
	Key               string
	Label             string
	Hint              string
	Capture           string
	CaptureAttr       string
	FileOnly          bool
	CameraOnly        bool
	AllowUpload       bool
	Accept            string
	MaxSizeMB         int
	Present           bool
	Status            string
	StatusLabel       string
	ReviewNote        string
	UploadedAt        string
	Pending           bool
	PendingUploadedAt string
	UpdateRequested   bool
	UpdateRequestNote string
	LastRejectedNote  string
}

// Field is one editable portal input.
type Field struct {
	Key     string
	Label   string
	Kind    string
	Value   string
	Options []string
	MaxLen  int
	Error   string
}

// FieldSection groups editable fields in the portal form.
type FieldSection struct {
	Title  string
	Fields []Field
}

type pageData struct {
	Title               string
	CSRF                string
	Error               string
	Notice              string
	DocsError           string
	User                *store.SessionInfo
	Profile             *model.User
	Docs                []DocSlot
	DocsPresent         int
	DocsTotal           int
	DocsApproved        int
	DocsPending         int
	Dependents          []model.Dependent
	Roles               []model.EmployeeRole
	CurrentPeriod       string
	CurrentRole         *model.EmployeeRole
	Sections            []FieldSection
	ReadOnly            []Field
	ActivePage          string
	UnreadNotifications int
	Notifications       []model.Notification
	Sharing             bool
}

func staticAssetVersion() string {
	h := sha256.New()
	for _, name := range []string{"static/portal.css", "static/docs.js", "static/htmx.min.js"} {
		if data, err := fs.ReadFile(staticFS, name); err == nil {
			_, _ = h.Write(data)
		}
	}
	return fmt.Sprintf("%x", h.Sum(nil))[:10]
}

func New(st *store.Store, stg *storage.Storage, addr string) (*Server, error) {
	assetVersion := staticAssetVersion()
	funcs := template.FuncMap{
		"bytes":           formatBytes,
		"date":            formatDate,
		"day":             formatDay,
		"short":           shortName,
		"brandName":       func() string { return brand.Name },
		"brandLogo":       func() string { return brand.Logo },
		"docTypeLabel":    model.DependentDocumentLabel,
		"rolePeriodLabel": formatRolePeriod,
		"roleStatusLabel": roleStatusLabel,
		"assetVersion":    func() string { return assetVersion },
	}
	tpl, err := template.New("").Funcs(funcs).ParseFS(templateFS, "templates/*.html")
	if err != nil {
		return nil, err
	}
	return &Server{
		store:     st,
		storage:   stg,
		addr:      addr,
		limiter:   auth.NewLimiter(),
		templates: tpl,
	}, nil
}

// SetSharing enables or disables the public login/upload surface. It is
// enabled only while cloudflared is alive and sharing.
func (s *Server) SetSharing(active bool) {
	s.sharing.Store(active)
}

// SetNotifier wires the notification service used by portal actions.
func (s *Server) SetNotifier(service *notify.Service) {
	s.notifier = service
}

func (s *Server) Sharing() bool { return s.sharing.Load() }

func (s *Server) URL() string { return "http://" + s.addr }

func (s *Server) Start() error {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return nil
	}
	ln, err := net.Listen("tcp", s.addr)
	if err != nil {
		s.lastErr = err.Error()
		s.mu.Unlock()
		return err
	}
	srv := &http.Server{
		Handler:           s.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	s.http = srv
	s.running = true
	s.lastErr = ""
	s.mu.Unlock()

	go func() {
		err := srv.Serve(ln)
		if err != nil && err != http.ErrServerClosed {
			s.mu.Lock()
			s.running = false
			s.lastErr = err.Error()
			s.mu.Unlock()
			log.Printf("portal: %v", err)
		}
	}()
	return nil
}

func (s *Server) Stop() {
	s.mu.Lock()
	srv := s.http
	s.running = false
	s.mu.Unlock()
	if srv == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}

// Handler returns the portal HTTP handler. It is used by tests and by Start.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	s.routes(mux)
	return securityHeaders(mux)
}

func (s *Server) routes(mux *http.ServeMux) {
	sub, err := fs.Sub(staticFS, "static")
	if err != nil {
		panic(err)
	}
	mux.Handle("GET /static/", http.StripPrefix("/static/", cacheStatic(http.FileServer(http.FS(sub)))))

	mux.HandleFunc("GET /__health", s.handleHealth)
	mux.HandleFunc("GET /", s.handleRoot)
	mux.HandleFunc("POST /login", s.handleLogin)
	mux.HandleFunc("GET /portal", s.handleProfilePage)
	mux.HandleFunc("GET /portal/archivos", s.handleDocumentsPage)
	mux.HandleFunc("GET /portal/cargas", s.handleDependentsPage)
	mux.HandleFunc("GET /portal/roles", s.handleRolesPage)
	mux.HandleFunc("GET /portal/notificaciones", s.handleNotificationsPage)
	mux.HandleFunc("GET /portal/notificaciones/contador", s.handleNotificationCount)
	mux.HandleFunc("POST /portal/notificaciones/{id}/leer", s.handleNotificationRead)
	mux.HandleFunc("POST /portal/notificaciones/leer-todas", s.handleNotificationsReadAll)
	mux.HandleFunc("POST /portal/profile", s.handleProfile)
	mux.HandleFunc("POST /portal/docs/{category}", s.handleDocumentUpload)
	mux.HandleFunc("POST /portal/cargas/{id}/documento", s.handleDependentDocumentUpload)
	mux.HandleFunc("POST /portal/roles", s.handleRoleUpload)
	mux.HandleFunc("GET /portal/roles/{id}/archivo", s.handleRoleFile)
	mux.HandleFunc("POST /portal/logout", s.handleLogout)
}

// handleHealth is used to verify that a public tunnel really reaches this
// portal instead of a Cloudflare error page.
func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = io.WriteString(w, "ok")
}

func (s *Server) handleRoot(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	if !s.sharing.Load() {
		s.render(w, "closed.html", pageData{Title: "Acceso no habilitado"}, http.StatusOK)
		return
	}
	if _, ok := s.currentSession(r); ok {
		http.Redirect(w, r, "/portal", http.StatusSeeOther)
		return
	}
	s.render(w, "login.html", pageData{
		Title:   "Acceso",
		CSRF:    s.ensureLoginCSRF(w, r),
		Sharing: true,
	}, http.StatusOK)
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if !s.sharing.Load() {
		s.render(w, "closed.html", pageData{Title: "Acceso no habilitado"}, http.StatusForbidden)
		return
	}
	if err := r.ParseForm(); err != nil {
		s.renderLogin(w, r, "No se pudo procesar el formulario.", http.StatusBadRequest)
		return
	}
	if !s.validLoginCSRF(r) {
		s.renderLogin(w, r, "La sesión del formulario ha caducado. Vuelve a intentarlo.", http.StatusBadRequest)
		return
	}

	username := strings.ToLower(strings.TrimSpace(r.FormValue("username")))
	password := r.FormValue("password")
	key := clientIP(r) + "|" + username
	if !s.limiter.Allowed(key) {
		s.renderLogin(w, r, "Demasiados intentos. Espera unos minutos antes de volver a probar.", http.StatusTooManyRequests)
		return
	}

	creds, err := s.store.GetCredentials(username)
	ok := err == nil && creds.Status == model.StatusActive && auth.VerifyPassword(password, creds.PasswordHash)
	if !ok {
		s.limiter.Fail(key)
		_ = s.store.AddAudit("portal", "portal.login_failed", "user", username+" · "+clientIP(r))
		s.renderLogin(w, r, "Usuario o contraseña incorrectos.", http.StatusUnauthorized)
		return
	}

	raw, err := auth.NewToken()
	if err != nil {
		s.renderLogin(w, r, "Error interno. Inténtalo de nuevo.", http.StatusInternalServerError)
		return
	}
	csrf, err := auth.NewToken()
	if err != nil {
		s.renderLogin(w, r, "Error interno. Inténtalo de nuevo.", http.StatusInternalServerError)
		return
	}
	expires := time.Now().Add(model.SessionTTL)
	if err := s.store.CreateSession(creds.ID, auth.HashToken(raw), csrf, expires.Unix(), clientIP(r), r.UserAgent()); err != nil {
		s.renderLogin(w, r, "Error interno. Inténtalo de nuevo.", http.StatusInternalServerError)
		return
	}
	s.limiter.Reset(key)
	_ = s.store.AddAudit("user", "portal.login", "user", username+" · "+clientIP(r))
	s.setSessionCookie(w, r, raw, expires)
	http.Redirect(w, r, "/portal", http.StatusSeeOther)
}

func (s *Server) renderLogin(w http.ResponseWriter, r *http.Request, msg string, status int) {
	s.render(w, "login.html", pageData{
		Title:   "Acceso",
		CSRF:    s.ensureLoginCSRF(w, r),
		Error:   msg,
		Sharing: true,
	}, status)
}

func (s *Server) handleProfilePage(w http.ResponseWriter, r *http.Request) {
	info, ok := s.currentSession(r)
	if !ok {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	data, err := s.pageFor(info, "Mis datos")
	if err != nil {
		s.render(w, "closed.html", pageData{Title: "Error", Error: err.Error()}, http.StatusInternalServerError)
		return
	}
	data.ActivePage = "datos"
	s.render(w, "portal.html", data, http.StatusOK)
}

func (s *Server) handleDocumentsPage(w http.ResponseWriter, r *http.Request) {
	info, ok := s.currentSession(r)
	if !ok {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	data, err := s.pageFor(info, "Mis documentos")
	if err != nil {
		s.render(w, "closed.html", pageData{Title: "Error", Error: err.Error()}, http.StatusInternalServerError)
		return
	}
	data.ActivePage = "archivos"
	s.render(w, "portal.html", data, http.StatusOK)
}

func (s *Server) handleDependentsPage(w http.ResponseWriter, r *http.Request) {
	info, ok := s.currentSession(r)
	if !ok {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	s.renderDependents(w, info, "", "", http.StatusOK)
}

func (s *Server) renderDependents(w http.ResponseWriter, info store.SessionInfo, errMsg, notice string, status int) {
	data, err := s.pageFor(info, "Cargas familiares")
	if err != nil {
		s.render(w, "closed.html", pageData{Title: "Error", Error: err.Error()}, http.StatusInternalServerError)
		return
	}
	data.ActivePage = "cargas"
	data.Error = errMsg
	data.Notice = notice
	s.render(w, "portal.html", data, status)
}

func (s *Server) handleRolesPage(w http.ResponseWriter, r *http.Request) {
	info, ok := s.currentSession(r)
	if !ok {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	s.renderRoles(w, info, "", "", http.StatusOK)
}

func (s *Server) renderRoles(w http.ResponseWriter, info store.SessionInfo, errMsg, notice string, status int) {
	data, err := s.pageFor(info, "Roles")
	if err != nil {
		s.render(w, "closed.html", pageData{Title: "Error", Error: err.Error()}, http.StatusInternalServerError)
		return
	}
	data.ActivePage = "roles"
	data.Error = errMsg
	data.Notice = notice
	s.render(w, "portal.html", data, status)
}

func (s *Server) handleNotificationsPage(w http.ResponseWriter, r *http.Request) {
	info, ok := s.currentSession(r)
	if !ok {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	data, err := s.pageFor(info, "Notificaciones")
	if err != nil {
		s.render(w, "closed.html", pageData{Title: "Error", Error: err.Error()}, http.StatusInternalServerError)
		return
	}
	items, err := s.store.ListNotifications(model.AudienceUser, info.UserID, 100)
	if err != nil {
		data.Error = "No se pudieron cargar las notificaciones."
	}
	data.Notifications = items
	data.ActivePage = "notificaciones"
	s.render(w, "portal.html", data, http.StatusOK)
}

func (s *Server) handleNotificationCount(w http.ResponseWriter, r *http.Request) {
	info, ok := s.currentSession(r)
	if !ok {
		http.Error(w, "No autorizado", http.StatusUnauthorized)
		return
	}
	data, err := s.pageFor(info, "Notificaciones")
	if err != nil {
		http.Error(w, "Error", http.StatusInternalServerError)
		return
	}
	s.render(w, "notif-bell", data, http.StatusOK)
}

func (s *Server) handleNotificationRead(w http.ResponseWriter, r *http.Request) {
	info, ok := s.currentSession(r)
	if !ok {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	if err := r.ParseForm(); err != nil || !validCSRF(r, info.CSRF) {
		http.Error(w, "Solicitud no válida", http.StatusBadRequest)
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Redirect(w, r, "/portal/notificaciones", http.StatusSeeOther)
		return
	}
	_ = s.store.MarkNotificationRead(id, model.AudienceUser, info.UserID)
	http.Redirect(w, r, safeNotificationNext(r.FormValue("next")), http.StatusSeeOther)
}

func (s *Server) handleNotificationsReadAll(w http.ResponseWriter, r *http.Request) {
	info, ok := s.currentSession(r)
	if !ok {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	if err := r.ParseForm(); err != nil || !validCSRF(r, info.CSRF) {
		http.Error(w, "Solicitud no válida", http.StatusBadRequest)
		return
	}
	_ = s.store.MarkAllNotificationsRead(model.AudienceUser, info.UserID)
	http.Redirect(w, r, "/portal/notificaciones", http.StatusSeeOther)
}

func safeNotificationNext(next string) string {
	switch next {
	case "/portal", "/portal/archivos", "/portal/cargas", "/portal/roles", "/portal/notificaciones":
		return next
	default:
		return "/portal/notificaciones"
	}
}

// --- profile ---

func (s *Server) handleProfile(w http.ResponseWriter, r *http.Request) {
	info, ok := s.currentSession(r)
	if !ok {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	if err := r.ParseForm(); err != nil {
		s.renderDocsOrProfile(w, "profile", info, "No se pudo procesar el formulario.", "")
		return
	}
	if !validCSRF(r, info.CSRF) {
		s.renderDocsOrProfile(w, "profile", info, "La sesión del formulario ha caducado. Recarga la página.", "")
		return
	}

	policy, err := s.portalPolicy()
	if err != nil {
		s.renderDocsOrProfile(w, "profile", info, "No se pudo cargar la configuración del portal.", "")
		return
	}
	submitted := map[string]string{}
	errorsByKey := map[string]string{}
	update := store.PortalProfileUpdate{}
	for _, def := range model.EditableFieldCatalog {
		if !policy.AllowsField(def.Key) {
			continue
		}
		values, present := r.Form[def.Key]
		if !present {
			continue
		}
		value := ""
		if len(values) > 0 {
			value = strings.TrimSpace(values[0])
		}
		submitted[def.Key] = value
		if msg := validateField(def, value); msg != "" {
			errorsByKey[def.Key] = msg
			continue
		}
		assignProfileField(&update, def.Key, value)
	}

	if len(errorsByKey) > 0 {
		data, ctxErr := s.pageFor(info, "Mis datos")
		if ctxErr != nil {
			s.renderDocsOrProfile(w, "profile", info, ctxErr.Error(), "")
			return
		}
		data.Error = "Revisa los campos marcados."
		data.Sections = buildFieldSections(policy, *data.Profile, submitted)
		for i := range data.Sections {
			for j := range data.Sections[i].Fields {
				field := &data.Sections[i].Fields[j]
				field.Error = errorsByKey[field.Key]
			}
		}
		s.render(w, "profile", data, http.StatusOK)
		return
	}

	previous, previousErr := s.store.GetUser(info.UserID)
	if err := s.store.UpdatePortalProfile(info.UserID, update); err != nil {
		s.renderDocsOrProfile(w, "profile", info, "No se pudieron guardar los datos.", "")
		return
	}
	keys := make([]string, 0, len(submitted))
	for key := range submitted {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	changedKeys := keys
	if previousErr == nil {
		changed := make([]string, 0, len(submitted))
		for key, value := range submitted {
			if userFieldValue(previous, key) != value {
				changed = append(changed, key)
			}
		}
		sort.Strings(changed)
		changedKeys = changed
	}
	_ = s.store.AddAudit("user", "portal.profile_update", "user", strings.Join(changedKeys, ","))
	if s.notifier != nil && len(changedKeys) > 0 {
		if user, userErr := s.store.GetUser(info.UserID); userErr == nil {
			_ = s.notifier.ProfileUpdated(user, changedKeys)
		}
	}

	data, err := s.pageFor(info, "Mis datos")
	if err != nil {
		s.renderDocsOrProfile(w, "profile", info, err.Error(), "")
		return
	}
	data.Notice = "Tus datos se actualizaron correctamente."
	s.render(w, "profile", data, http.StatusOK)
}

func (s *Server) renderDocsOrProfile(w http.ResponseWriter, templateName string, info store.SessionInfo, errMsg, notice string) {
	data, err := s.pageFor(info, "Portal")
	if err != nil {
		s.render(w, templateName, pageData{Title: "Error", User: &info, CSRF: info.CSRF, Error: err.Error(), Sharing: true}, http.StatusInternalServerError)
		return
	}
	data.Error = errMsg
	data.Notice = notice
	s.render(w, templateName, data, http.StatusOK)
}

// --- documents ---

func (s *Server) savePortalDependentFile(r *http.Request, userID int64, field string) (store.DependentFileInput, error) {
	file, header, err := r.FormFile(field)
	if err != nil {
		return store.DependentFileInput{}, fmt.Errorf("Selecciona el archivo solicitado.")
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, model.MaxDependentDocumentSize+1))
	if err != nil || len(data) == 0 {
		return store.DependentFileInput{}, fmt.Errorf("No se pudo leer el archivo.")
	}
	if int64(len(data)) > model.MaxDependentDocumentSize {
		return store.DependentFileInput{}, fmt.Errorf("El archivo supera el máximo permitido (15 MB).")
	}
	mimeType := http.DetectContentType(data)
	ext, allowed := model.DependentDocumentExtension(mimeType)
	if !allowed {
		return store.DependentFileInput{}, fmt.Errorf("Formato no admitido: usa PDF, JPG, PNG o WebP.")
	}
	originalName := storage.SanitizeName(header.Filename)
	if strings.TrimSpace(originalName) == "" || originalName == "archivo" {
		originalName = "documento" + ext
	}
	stored, hash, size, err := s.storage.Save(userID, data)
	if err != nil {
		return store.DependentFileInput{}, fmt.Errorf("No se pudo guardar el archivo.")
	}
	return store.DependentFileInput{
		StoredName: stored, OriginalName: originalName, Mime: mimeType, SHA256: hash, Size: size,
	}, nil
}

func (s *Server) handleDependentDocumentUpload(w http.ResponseWriter, r *http.Request) {
	info, ok := s.currentSession(r)
	if !ok {
		http.Error(w, "No autorizado", http.StatusUnauthorized)
		return
	}
	dependentID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		s.renderDependents(w, info, "Carga familiar no válida.", "", http.StatusNotFound)
		return
	}
	dep, err := s.store.GetDependent(dependentID)
	if err != nil || dep.UserID != info.UserID {
		s.renderDependents(w, info, "Carga familiar no encontrada.", "", http.StatusNotFound)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, model.MaxDependentDocumentSize+(1<<20))
	if err := r.ParseMultipartForm(model.MaxDependentDocumentSize); err != nil {
		s.renderDependents(w, info, "El archivo es demasiado grande o no es válido.", "", http.StatusBadRequest)
		return
	}
	if !validCSRF(r, info.CSRF) {
		s.renderDependents(w, info, "La sesión del formulario ha caducado. Recarga la página.", "", http.StatusBadRequest)
		return
	}
	if dep.PendingDocument != nil {
		s.renderDependents(w, info, "Ya hay un documento en revisión para esta carga.", "", http.StatusConflict)
		return
	}
	docType := strings.TrimSpace(r.FormValue("doc_type"))
	if !model.IsValidDependentDocumentType(docType) {
		s.renderDependents(w, info, "Selecciona Cédula o Acta de nacimiento.", "", http.StatusBadRequest)
		return
	}
	var front, back store.DependentFileInput
	var saved []string
	if docType == model.DependentDocCedula {
		front, err = s.savePortalDependentFile(r, info.UserID, "document_front")
		if err != nil {
			s.renderDependents(w, info, "Anverso: "+err.Error(), "", http.StatusBadRequest)
			return
		}
		saved = append(saved, front.StoredName)
		back, err = s.savePortalDependentFile(r, info.UserID, "document_back")
		if err != nil {
			for _, name := range saved {
				_ = s.storage.Delete(info.UserID, name)
			}
			s.renderDependents(w, info, "Reverso: "+err.Error(), "", http.StatusBadRequest)
			return
		}
		saved = append(saved, back.StoredName)
	} else {
		front, err = s.savePortalDependentFile(r, info.UserID, "document")
		if err != nil {
			s.renderDependents(w, info, strings.ToUpper(err.Error()[:1])+err.Error()[1:], "", http.StatusBadRequest)
			return
		}
		saved = append(saved, front.StoredName)
	}
	docInput := store.DependentDocumentInput{
		Type: docType, Front: front, Back: back, Source: "portal", Status: model.ReviewPending,
	}
	if _, oldFiles, err := s.store.StageDependentDocument(info.UserID, dependentID, docInput); err != nil {
		for _, name := range saved {
			_ = s.storage.Delete(info.UserID, name)
		}
		s.renderDependents(w, info, err.Error(), "", http.StatusBadRequest)
		return
	} else {
		for _, name := range oldFiles {
			_ = s.storage.Delete(info.UserID, name)
		}
	}
	_ = s.store.AddAudit("user", "dependent_document.upload", "dependent_document", fmt.Sprintf("#%d · %s", dependentID, docType))
	s.renderDependents(w, info, "", model.DependentDocumentLabel(docType)+" enviada. Queda pendiente de revisión.", http.StatusOK)
}

func (s *Server) handleRoleUpload(w http.ResponseWriter, r *http.Request) {
	info, ok := s.currentSession(r)
	if !ok {
		http.Error(w, "No autorizado", http.StatusUnauthorized)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, model.MaxRoleDocumentSize+(1<<20))
	if err := r.ParseMultipartForm(model.MaxRoleDocumentSize); err != nil {
		s.renderRoles(w, info, "El archivo es demasiado grande o no es válido.", "", http.StatusBadRequest)
		return
	}
	if !validCSRF(r, info.CSRF) {
		s.renderRoles(w, info, "La sesión del formulario ha caducado. Recarga la página.", "", http.StatusBadRequest)
		return
	}
	period := time.Now().Format("2006-01")
	existing, err := s.store.GetRoleForPeriod(info.UserID, period)
	if err == nil && existing.ReviewStatus == model.ReviewApproved {
		s.renderRoles(w, info, store.ErrRoleLocked.Error(), "", http.StatusConflict)
		return
	}
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		s.renderRoles(w, info, "No se pudo consultar el rol del mes.", "", http.StatusInternalServerError)
		return
	}
	replacing := err == nil && existing.ID != 0
	file, header, err := r.FormFile("document")
	if err != nil {
		s.renderRoles(w, info, "Selecciona un archivo.", "", http.StatusBadRequest)
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, model.MaxRoleDocumentSize+1))
	if err != nil || len(data) == 0 {
		s.renderRoles(w, info, "No se pudo leer el archivo.", "", http.StatusBadRequest)
		return
	}
	if int64(len(data)) > model.MaxRoleDocumentSize {
		s.renderRoles(w, info, "El archivo supera el máximo permitido (15 MB).", "", http.StatusBadRequest)
		return
	}
	mimeType := http.DetectContentType(data)
	ext, allowed := model.RoleDocumentExtension(mimeType)
	if !allowed {
		s.renderRoles(w, info, "Formato no admitido: usa PDF, JPG, PNG o WebP.", "", http.StatusBadRequest)
		return
	}
	originalName := storage.SanitizeName(header.Filename)
	if strings.TrimSpace(originalName) == "" || originalName == "archivo" {
		originalName = "rol-" + period + ext
	}
	stored, hash, size, err := s.storage.Save(info.UserID, data)
	if err != nil {
		s.renderRoles(w, info, "No se pudo guardar el archivo.", "", http.StatusInternalServerError)
		return
	}
	_, oldStored, err := s.store.SaveRoleUpload(info.UserID, period, stored, originalName, mimeType, hash, size)
	if err != nil {
		_ = s.storage.Delete(info.UserID, stored)
		if errors.Is(err, store.ErrRoleLocked) {
			s.renderRoles(w, info, err.Error(), "", http.StatusConflict)
			return
		}
		s.renderRoles(w, info, "No se pudo guardar el rol.", "", http.StatusInternalServerError)
		return
	}
	if oldStored != "" {
		_ = s.storage.Delete(info.UserID, oldStored)
	}
	_ = s.store.AddAudit("user", "role.upload", "role", fmt.Sprintf("%s · %s", period, mimeType))
	notice := "Rol de " + formatRolePeriod(period) + " enviado. Queda pendiente de revisión."
	if replacing {
		notice = "Rol de " + formatRolePeriod(period) + " actualizado. Queda pendiente de revisión."
	}
	s.renderRoles(w, info, "", notice, http.StatusOK)
}

func (s *Server) handleRoleFile(w http.ResponseWriter, r *http.Request) {
	info, ok := s.currentSession(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	rec, err := s.store.GetRoleRecord(id)
	if err != nil || rec.UserID != info.UserID || rec.ReviewStatus != model.ReviewApproved {
		http.NotFound(w, r)
		return
	}
	data, err := s.storage.Read(rec.UserID, rec.StoredName)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	disposition := "inline"
	if r.URL.Query().Get("descargar") == "1" {
		disposition = "attachment"
	}
	w.Header().Set("Content-Type", rec.Mime)
	if cd := mime.FormatMediaType(disposition, map[string]string{"filename": rec.OriginalName}); cd != "" {
		w.Header().Set("Content-Disposition", cd)
	}
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(data)
}

func (s *Server) handleDocumentUpload(w http.ResponseWriter, r *http.Request) {
	info, ok := s.currentSession(r)
	if !ok {
		http.Error(w, "No autorizado", http.StatusUnauthorized)
		return
	}
	category := r.PathValue("category")
	def, known := model.DocumentByKey(category)
	policy, err := s.portalPolicy()
	user, userErr := s.store.GetUser(info.UserID)
	if err != nil || userErr != nil || !known || !policy.ShowsDocument(category) || !def.AppliesTo(user) {
		s.renderDocError(w, info, "Documento no válido.")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, def.MaxSize+(1<<20))
	if err := r.ParseMultipartForm(def.MaxSize); err != nil {
		s.renderDocError(w, info, "El archivo es demasiado grande o no es válido.")
		return
	}
	if !validCSRF(r, info.CSRF) {
		s.renderDocError(w, info, "La sesión del formulario ha caducado. Recarga la página.")
		return
	}
	file, _, err := r.FormFile("image")
	if err != nil {
		s.renderDocError(w, info, "Selecciona una imagen.")
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, def.MaxSize+1))
	if err != nil || len(data) == 0 {
		s.renderDocError(w, info, "No se pudo leer el archivo.")
		return
	}
	if int64(len(data)) > def.MaxSize {
		s.renderDocError(w, info, "El archivo supera el máximo permitido.")
		return
	}
	mimeType := http.DetectContentType(data)
	ext, allowed := documentExtension(mimeType)
	if !allowed || !mimeAllowed(def.MimeTypes, mimeType) {
		s.renderDocError(w, info, "Formato no admitido. Revisa el tipo de archivo indicado.")
		return
	}

	originalName := category + ext
	stored, hash, size, err := s.storage.Save(info.UserID, data)
	if err != nil {
		s.renderDocError(w, info, "No se pudo guardar la imagen.")
		return
	}

	_, currentErr := s.store.CurrentDocument(info.UserID, category)
	hadCurrent := currentErr == nil

	savedFile, oldStored, err := s.store.StageDocument(info.UserID, category, stored, originalName, mimeType, hash, size, "portal", model.ReviewPending)
	if err != nil {
		_ = s.storage.Delete(info.UserID, stored)
		s.renderDocError(w, info, "No se pudo registrar el documento.")
		return
	}
	for _, name := range oldStored {
		_ = s.storage.Delete(info.UserID, name)
	}
	_ = s.store.AddAudit("user", "document.capture", "file", category)
	if s.notifier != nil {
		if user, userErr := s.store.GetUser(info.UserID); userErr == nil {
			_ = s.notifier.DocumentUploaded(user, savedFile, hadCurrent)
		}
	}

	dataPage, err := s.pageFor(info, "Mis documentos")
	if err != nil {
		s.renderDocError(w, info, err.Error())
		return
	}
	if hadCurrent {
		dataPage.Notice = def.Label + " enviada. Queda en revisión; tu versión aprobada sigue vigente."
	} else {
		dataPage.Notice = def.Label + " cargada. Queda pendiente de revisión."
	}
	s.render(w, "docs", dataPage, http.StatusOK)
}

func (s *Server) renderDocError(w http.ResponseWriter, info store.SessionInfo, msg string) {
	data, err := s.pageFor(info, "Mis documentos")
	if err != nil {
		data = pageData{Title: "Error", User: &info, CSRF: info.CSRF, Sharing: true}
	}
	data.DocsError = msg
	s.render(w, "docs", data, http.StatusOK)
}

// --- logout ---

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	info, ok := s.currentSession(r)
	if !ok {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	if err := r.ParseForm(); err != nil || !validCSRF(r, info.CSRF) {
		http.Error(w, "Solicitud no válida", http.StatusBadRequest)
		return
	}
	if c, err := r.Cookie(cookieSession); err == nil {
		_ = s.store.DeleteSession(auth.HashToken(c.Value))
	}
	_ = s.store.AddAudit("user", "portal.logout", "user", info.Username)
	s.clearSessionCookie(w, r)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Server) currentSession(r *http.Request) (store.SessionInfo, bool) {
	if !s.sharing.Load() {
		return store.SessionInfo{}, false
	}
	c, err := r.Cookie(cookieSession)
	if err != nil || c.Value == "" {
		return store.SessionInfo{}, false
	}
	info, err := s.store.GetSession(auth.HashToken(c.Value))
	if err != nil {
		return store.SessionInfo{}, false
	}
	return info, true
}

// --- context builders ---

func (s *Server) pageFor(info store.SessionInfo, title string) (pageData, error) {
	user, err := s.store.GetUser(info.UserID)
	if err != nil {
		return pageData{}, err
	}
	policy, err := s.portalPolicy()
	if err != nil {
		return pageData{}, err
	}
	files, err := s.store.ListFilesByUser(info.UserID)
	if err != nil {
		return pageData{}, err
	}
	data := pageData{
		Title:   title,
		CSRF:    info.CSRF,
		User:    &info,
		Profile: &user,
		Sharing: true,
	}
	data.Docs, data.DocsPresent, data.DocsTotal, data.DocsApproved, data.DocsPending = buildDocSlots(policy, files, user)
	dependents, err := s.store.ListDependents(info.UserID)
	if err != nil {
		return pageData{}, err
	}
	data.Dependents = dependents
	roles, err := s.store.ListRoles(info.UserID)
	if err != nil {
		return pageData{}, err
	}
	data.Roles = roles
	data.CurrentPeriod = time.Now().Format("2006-01")
	for i := range roles {
		if roles[i].Period == data.CurrentPeriod {
			role := roles[i]
			data.CurrentRole = &role
			break
		}
	}
	data.Sections = buildFieldSections(policy, user, nil)
	data.ReadOnly = buildReadOnlyFields(policy, user)
	if unread, countErr := s.store.UnreadNotificationCount(model.AudienceUser, info.UserID); countErr == nil {
		data.UnreadNotifications = unread
	}
	return data, nil
}

func (s *Server) portalPolicy() (model.PortalPolicy, error) {
	policy := model.DefaultPortalPolicy()
	raw, ok, err := s.store.GetMeta(portalPolicy)
	if err != nil {
		return policy, err
	}
	if ok && raw != "" {
		var saved model.PortalPolicy
		if err := json.Unmarshal([]byte(raw), &saved); err == nil {
			policy = saved
		}
	}
	return model.NormalizePortalPolicy(policy), nil
}

func buildReadOnlyFields(policy model.PortalPolicy, user model.User) []Field {
	fields := make([]Field, 0, len(model.EditableFieldCatalog))
	for _, def := range model.EditableFieldCatalog {
		if policy.AllowsField(def.Key) {
			continue
		}
		fields = append(fields, Field{
			Key:   def.Key,
			Label: def.Label,
			Kind:  string(def.Kind),
			Value: userFieldValue(user, def.Key),
		})
	}
	return fields
}

func buildDocSlots(policy model.PortalPolicy, files []model.File, user model.User) ([]DocSlot, int, int, int, int) {
	type documentSet struct {
		current  *model.File
		pending  *model.File
		rejected *model.File
	}
	byCategory := make(map[string]*documentSet, len(files))
	for i := range files {
		file := &files[i]
		set := byCategory[file.Category]
		if set == nil {
			set = &documentSet{}
			byCategory[file.Category] = set
		}
		switch {
		case file.ReviewStatus == model.ReviewApproved && file.SupersededAt == "":
			if set.current == nil || file.ReviewedAt > set.current.ReviewedAt {
				set.current = file
			}
		case file.ReviewStatus == model.ReviewPending:
			if set.pending == nil || file.UploadedAt > set.pending.UploadedAt {
				set.pending = file
			}
		case file.ReviewStatus == model.ReviewRejected:
			if set.rejected == nil || file.UploadedAt > set.rejected.UploadedAt {
				set.rejected = file
			}
		}
	}

	slots := make([]DocSlot, 0, len(model.DocumentCatalog))
	present, approved, pending := 0, 0, 0
	for _, def := range model.DocumentCatalog {
		if !policy.ShowsDocument(def.Key) || !def.AppliesTo(user) {
			continue
		}
		captureAttr := ""
		if !policy.AllowsUpload(def.Key) && def.Capture != model.CaptureFile {
			if def.Capture == model.CaptureFace {
				captureAttr = "user"
			} else {
				captureAttr = "environment"
			}
		}
		slot := DocSlot{
			Key:         def.Key,
			Label:       def.Label,
			Hint:        def.Hint,
			Capture:     string(def.Capture),
			CaptureAttr: captureAttr,
			FileOnly:    def.Capture == model.CaptureFile,
			CameraOnly:  def.Capture == model.CaptureFace,
			AllowUpload: policy.AllowsUpload(def.Key),
			Accept:      def.Accept,
			MaxSizeMB:   int(def.MaxSize / (1 << 20)),
		}
		set := byCategory[def.Key]
		if set != nil && set.current != nil {
			slot.Present = true
			slot.Status = set.current.ReviewStatus
			slot.StatusLabel = reviewLabel(set.current.ReviewStatus)
			slot.ReviewNote = set.current.ReviewNote
			slot.UploadedAt = set.current.UploadedAt
			slot.UpdateRequested = set.current.UpdateRequestedAt != ""
			slot.UpdateRequestNote = set.current.UpdateRequestNote
			present++
			approved++
		} else if set != nil && set.pending != nil {
			slot.Status = model.ReviewPending
			slot.StatusLabel = reviewLabel(model.ReviewPending)
			slot.UploadedAt = set.pending.UploadedAt
		} else if set != nil && set.rejected != nil {
			slot.Status = model.ReviewRejected
			slot.StatusLabel = reviewLabel(model.ReviewRejected)
			slot.ReviewNote = set.rejected.ReviewNote
			slot.UploadedAt = set.rejected.UploadedAt
		} else {
			slot.Status = "missing"
			slot.StatusLabel = "Pendiente"
		}
		if set != nil && set.pending != nil {
			slot.Pending = true
			slot.PendingUploadedAt = set.pending.UploadedAt
			pending++
		}
		if set != nil && set.rejected != nil && set.current != nil {
			slot.LastRejectedNote = set.rejected.ReviewNote
		}
		slots = append(slots, slot)
	}
	return slots, present, len(slots), approved, pending
}

func reviewLabel(status string) string {
	switch status {
	case model.ReviewApproved:
		return "Aprobado"
	case model.ReviewRejected:
		return "Rechazado"
	default:
		return "En revisión"
	}
}

func buildFieldSections(policy model.PortalPolicy, user model.User, submitted map[string]string) []FieldSection {
	titles := map[model.FieldGroup]string{
		model.GroupContact:   "Datos de contacto",
		model.GroupPersonal:  "Vida personal",
		model.GroupEmergency: "En caso de emergencia",
	}
	order := []model.FieldGroup{model.GroupContact, model.GroupPersonal, model.GroupEmergency}
	sections := make([]FieldSection, 0, len(order))
	for _, group := range order {
		fields := make([]Field, 0, 4)
		for _, def := range model.EditableFieldCatalog {
			if def.Group != group || !policy.AllowsField(def.Key) {
				continue
			}
			value := userFieldValue(user, def.Key)
			if submitted != nil {
				if submittedValue, ok := submitted[def.Key]; ok {
					value = submittedValue
				}
			}
			fields = append(fields, Field{
				Key:     def.Key,
				Label:   def.Label,
				Kind:    string(def.Kind),
				Value:   value,
				Options: def.Options,
				MaxLen:  def.MaxLen,
			})
		}
		if len(fields) > 0 {
			sections = append(sections, FieldSection{Title: titles[group], Fields: fields})
		}
	}
	return sections
}

func userFieldValue(user model.User, key string) string {
	switch key {
	case "PersonalEmail":
		return user.PersonalEmail
	case "Phone":
		return user.Phone
	case "HomePhone":
		return user.HomePhone
	case "Address":
		return user.Address
	case "City":
		return user.City
	case "MaritalStatus":
		return user.MaritalStatus
	case "Profession":
		return user.Profession
	case "EducationLevel":
		return user.EducationLevel
	case "EmergencyName":
		return user.EmergencyName
	case "EmergencyPhone":
		return user.EmergencyPhone
	}
	return ""
}

func assignProfileField(update *store.PortalProfileUpdate, key, value string) {
	switch key {
	case "PersonalEmail":
		update.PersonalEmail = &value
	case "Phone":
		update.Phone = &value
	case "HomePhone":
		update.HomePhone = &value
	case "Address":
		update.Address = &value
	case "City":
		update.City = &value
	case "MaritalStatus":
		update.MaritalStatus = &value
	case "Profession":
		update.Profession = &value
	case "EducationLevel":
		update.EducationLevel = &value
	case "EmergencyName":
		update.EmergencyName = &value
	case "EmergencyPhone":
		update.EmergencyPhone = &value
	}
}

var (
	emailPattern = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)
	phonePattern = regexp.MustCompile(`^[0-9+()\s.\-]*$`)
)

func validateField(def model.FieldDef, value string) string {
	if def.MaxLen > 0 && utf8.RuneCountInString(value) > def.MaxLen {
		return fmt.Sprintf("Máximo %d caracteres.", def.MaxLen)
	}
	switch def.Kind {
	case model.FieldEmail:
		if value != "" && !emailPattern.MatchString(value) {
			return "Email no válido."
		}
	case model.FieldTel:
		if value != "" && !phonePattern.MatchString(value) {
			return "Teléfono no válido."
		}
	case model.FieldSelect:
		if value != "" && !containsString(def.Options, value) {
			return "Opción no válida."
		}
	}
	return ""
}

func containsString(values []string, value string) bool {
	for _, candidate := range values {
		if candidate == value {
			return true
		}
	}
	return false
}

// documentExtension maps accepted MIME types to the stored extension.
var documentExtensions = map[string]string{
	"image/jpeg":      ".jpg",
	"image/png":       ".png",
	"image/webp":      ".webp",
	"application/pdf": ".pdf",
}

func documentExtension(mimeType string) (string, bool) {
	ext, ok := documentExtensions[mimeType]
	return ext, ok
}

func mimeAllowed(allowed []string, mimeType string) bool {
	for _, candidate := range allowed {
		if candidate == mimeType {
			return true
		}
	}
	return false
}

func (s *Server) ensureLoginCSRF(w http.ResponseWriter, r *http.Request) string {
	if c, err := r.Cookie(cookieCSRF); err == nil && len(c.Value) >= 32 {
		return c.Value
	}
	token, err := auth.NewToken()
	if err != nil {
		return ""
	}
	http.SetCookie(w, &http.Cookie{
		Name:     cookieCSRF,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   isHTTPS(r),
		MaxAge:   3600,
	})
	return token
}

func (s *Server) validLoginCSRF(r *http.Request) bool {
	c, err := r.Cookie(cookieCSRF)
	if err != nil {
		return false
	}
	form := r.FormValue("_csrf")
	return subtle.ConstantTimeCompare([]byte(c.Value), []byte(form)) == 1
}

func (s *Server) setSessionCookie(w http.ResponseWriter, r *http.Request, token string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     cookieSession,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   isHTTPS(r),
		Expires:  expires,
		MaxAge:   int(time.Until(expires).Seconds()),
	})
}

func (s *Server) clearSessionCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     cookieSession,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   isHTTPS(r),
		MaxAge:   -1,
	})
}

func (s *Server) render(w http.ResponseWriter, name string, data pageData, status int) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := s.templates.ExecuteTemplate(w, name, data); err != nil {
		log.Printf("portal: render %s: %v", name, err)
	}
}

func validCSRF(r *http.Request, expected string) bool {
	got := r.FormValue("_csrf")
	if got == "" {
		got = r.Header.Get("X-CSRF-Token")
	}
	return subtle.ConstantTimeCompare([]byte(expected), []byte(got)) == 1
}

func isHTTPS(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	return strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

func clientIP(r *http.Request) string {
	if ip := r.Header.Get("CF-Connecting-IP"); ip != "" {
		return ip
	}
	if ip := r.Header.Get("X-Forwarded-For"); ip != "" {
		return strings.TrimSpace(strings.Split(ip, ",")[0])
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data: blob:; style-src 'self' 'unsafe-inline'; script-src 'self'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'")
		next.ServeHTTP(w, r)
	})
}

func cacheStatic(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=3600")
		next.ServeHTTP(w, r)
	})
}

var roleMonthNames = []string{
	"Enero", "Febrero", "Marzo", "Abril", "Mayo", "Junio",
	"Julio", "Agosto", "Septiembre", "Octubre", "Noviembre", "Diciembre",
}

func formatRolePeriod(period string) string {
	t, err := time.Parse("2006-01", period)
	if err != nil {
		return period
	}
	return roleMonthNames[t.Month()-1] + " " + strconv.Itoa(t.Year())
}

func roleStatusLabel(status string) string {
	switch status {
	case model.ReviewApproved:
		return "Aprobado"
	case model.ReviewRejected:
		return "Rechazado"
	default:
		return "En revisión"
	}
}

func formatBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for v := n / unit; v >= unit && exp < 3; v /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGT"[exp])
}

func formatDate(value string) string {
	if value == "" {
		return ""
	}
	t, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return value
	}
	return t.Local().Format("02/01/2006 15:04")
}

func formatDay(value string) string {
	if value == "" {
		return ""
	}
	t, err := time.Parse("2006-01-02", value)
	if err != nil {
		return value
	}
	return t.Format("02/01/2006")
}

// shortName returns the first word of a full name, for greetings.
func shortName(value string) string {
	if fields := strings.Fields(value); len(fields) > 0 {
		return fields[0]
	}
	return value
}
