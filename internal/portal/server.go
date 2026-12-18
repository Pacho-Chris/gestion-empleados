package portal

import (
	"context"
	"crypto/sha256"
	"embed"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Pacho-Chris/gestion-empleados/internal/brand"
	"github.com/Pacho-Chris/gestion-empleados/internal/model"
	"github.com/Pacho-Chris/gestion-empleados/internal/notify"
	"github.com/Pacho-Chris/gestion-empleados/internal/storage"
	"github.com/Pacho-Chris/gestion-empleados/internal/store"
)

//go:embed templates/*.html
var templateFS embed.FS

//go:embed static/*
var staticFS embed.FS

const (
	cookieSession = "gestion_session"
	cookieCSRF    = "gestion_csrf"
)

type Server struct {
	store     *store.Store
	storage   *storage.Storage
	notifier  *notify.Service
	addr      string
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
	FileOnly          bool
	CameraOnly        bool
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
	for _, name := range []string{
		"static/portal.css",
		"static/docs.js",
		"static/htmx.min.js",
		"static/brand-icon.svg",
		"static/favicon.svg",
		"static/favicon.ico",
	} {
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
		templates: tpl,
	}, nil
}

// SetSharing enables or disables the public portal surface. It is enabled
// only while cloudflared is alive and sharing.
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
	mux.HandleFunc("GET /favicon.ico", s.handleFavicon)

	mux.HandleFunc("GET /__health", s.handleHealth)
	mux.HandleFunc("GET /", s.handleRoot)
	mux.HandleFunc("GET /portal", s.handleProfilePage)
	mux.HandleFunc("GET /portal/{token}", s.handlePortalLink)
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

// handleFavicon serves the portal icon at the browser's default path.
func (s *Server) handleFavicon(w http.ResponseWriter, r *http.Request) {
	data, err := fs.ReadFile(staticFS, "static/favicon.ico")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/x-icon")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	_, _ = w.Write(data)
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
	s.render(w, "access.html", pageData{Title: "Acceso"}, http.StatusOK)
}
