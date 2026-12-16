package portal

import (
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Pacho-Chris/gestion-empleados/internal/model"
	"github.com/Pacho-Chris/gestion-empleados/internal/storage"
	"github.com/Pacho-Chris/gestion-empleados/internal/store"
)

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
