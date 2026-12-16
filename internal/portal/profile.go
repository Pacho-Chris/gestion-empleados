package portal

import (
	"net/http"
	"sort"
	"strings"

	"github.com/Pacho-Chris/gestion-empleados/internal/model"
	"github.com/Pacho-Chris/gestion-empleados/internal/store"
)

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
