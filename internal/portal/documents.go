package portal

import (
	"io"
	"net/http"

	"github.com/Pacho-Chris/gestion-empleados/internal/model"
	"github.com/Pacho-Chris/gestion-empleados/internal/store"
)

func (s *Server) handleDocumentUpload(w http.ResponseWriter, r *http.Request) {
	info, ok := s.currentSession(r)
	if !ok {
		http.Error(w, "No autorizado", http.StatusUnauthorized)
		return
	}
	category := r.PathValue("category")
	def, known := model.DocumentByKey(category)
	user, userErr := s.store.GetUser(info.UserID)
	if userErr != nil || !known || !def.AppliesTo(user) {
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
	ext, allowed := model.DocumentExtension(mimeType)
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
