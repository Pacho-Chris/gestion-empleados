package portal

import (
	"crypto/subtle"
	"log"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/Pacho-Chris/gestion-empleados/internal/auth"
	"github.com/Pacho-Chris/gestion-empleados/internal/model"
	"github.com/Pacho-Chris/gestion-empleados/internal/store"
)

// handlePortalLink exchanges an employee's fixed personal token for a normal
// portal session. The token URL is personal and only resolves while the admin
// is sharing the portal.
func (s *Server) handlePortalLink(w http.ResponseWriter, r *http.Request) {
	if !s.sharing.Load() {
		s.render(w, "closed.html", pageData{Title: "Acceso no habilitado"}, http.StatusOK)
		return
	}

	token := r.PathValue("token")
	if !auth.ValidPortalToken(token) {
		s.render(w, "invalid.html", pageData{Title: "Enlace no válido"}, http.StatusNotFound)
		return
	}
	access, err := s.store.GetPortalAccess(auth.HashToken(token))
	if err != nil || access.Status != model.StatusActive {
		s.render(w, "invalid.html", pageData{Title: "Enlace no válido"}, http.StatusNotFound)
		return
	}

	// A different employee may have used this browser before. Close that
	// session so the personal link always identifies its own owner.
	if c, err := r.Cookie(cookieSession); err == nil && c.Value != "" {
		_ = s.store.DeleteSession(auth.HashToken(c.Value))
	}

	raw, err := auth.NewToken()
	if err != nil {
		s.render(w, "invalid.html", pageData{Title: "Error", Error: "Error interno. Inténtalo de nuevo."}, http.StatusInternalServerError)
		return
	}
	csrf, err := auth.NewToken()
	if err != nil {
		s.render(w, "invalid.html", pageData{Title: "Error", Error: "Error interno. Inténtalo de nuevo."}, http.StatusInternalServerError)
		return
	}
	expires := time.Now().Add(model.SessionTTL)
	if err := s.store.CreateSession(access.UserID, auth.HashToken(raw), csrf, expires.Unix(), clientIP(r), r.UserAgent()); err != nil {
		s.render(w, "invalid.html", pageData{Title: "Error", Error: "Error interno. Inténtalo de nuevo."}, http.StatusInternalServerError)
		return
	}
	_ = s.store.AddAudit("user", "portal.access", "user", access.Username+" · "+clientIP(r))
	s.setSessionCookie(w, r, raw, expires)
	http.Redirect(w, r, "/portal", http.StatusSeeOther)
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
