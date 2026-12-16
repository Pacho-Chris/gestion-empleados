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
