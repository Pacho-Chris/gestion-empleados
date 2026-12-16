package portal

import (
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/Pacho-Chris/gestion-empleados/internal/model"
	"github.com/Pacho-Chris/gestion-empleados/internal/storage"
	"github.com/Pacho-Chris/gestion-empleados/internal/store"
)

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
