package portal

import (
	"encoding/json"
	"fmt"
	"regexp"
	"time"
	"unicode/utf8"

	"github.com/Pacho-Chris/gestion-empleados/internal/model"
	"github.com/Pacho-Chris/gestion-empleados/internal/store"
)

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
	data.Docs, data.DocsPresent, data.DocsTotal, data.DocsApproved, data.DocsPending = buildDocSlots(files, user)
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
	raw, ok, err := s.store.GetMeta(model.PortalPolicyMetaKey)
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

func buildDocSlots(files []model.File, user model.User) ([]DocSlot, int, int, int, int) {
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
		if !def.AppliesTo(user) {
			continue
		}
		slot := DocSlot{
			Key:        def.Key,
			Label:      def.Label,
			Hint:       def.Hint,
			Capture:    string(def.Capture),
			FileOnly:   def.Capture == model.CaptureFile,
			CameraOnly: def.Capture == model.CaptureFace,
			Accept:     def.Accept,
			MaxSizeMB:  int(def.MaxSize / (1 << 20)),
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

func mimeAllowed(allowed []string, mimeType string) bool {
	for _, candidate := range allowed {
		if candidate == mimeType {
			return true
		}
	}
	return false
}
