package portal

import (
	"net/http"
	"strconv"

	"github.com/Pacho-Chris/gestion-empleados/internal/model"
	"github.com/Pacho-Chris/gestion-empleados/internal/store"
)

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
