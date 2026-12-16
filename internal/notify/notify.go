// Package notify centralizes the notification texts and delivery rules so the
// admin app and the employee portal stay consistent.
package notify

import (
	"fmt"
	"strings"

	"github.com/Pacho-Chris/gestion-empleados/internal/model"
	"github.com/Pacho-Chris/gestion-empleados/internal/store"
)

type Service struct {
	store   *store.Store
	onAdmin func(model.Notification)
}

func New(st *store.Store) *Service {
	return &Service{store: st}
}

// SetAdminHook is called after an admin notification is created or updated.
// main.go uses it to emit the Wails event for live badges.
func (s *Service) SetAdminHook(hook func(model.Notification)) {
	s.onAdmin = hook
}

func (s *Service) admin(n model.NewNotification) (model.Notification, error) {
	n.Audience = model.AudienceAdmin
	saved, err := s.store.UpsertNotification(n)
	if err != nil {
		return saved, err
	}
	if s.onAdmin != nil {
		s.onAdmin(saved)
	}
	return saved, nil
}

func (s *Service) user(userID int64, n model.NewNotification) (model.Notification, error) {
	n.Audience = model.AudienceUser
	n.UserID = userID
	return s.store.UpsertNotification(n)
}

func (s *Service) DocumentUploaded(user model.User, file model.File, replaced bool) error {
	label := documentLabel(file.Category)
	action := "subió"
	title := "Documento cargado"
	if replaced {
		action = "envió una nueva versión de"
		title = "Nueva versión de documento"
	}
	_, err := s.admin(model.NewNotification{
		Kind:       model.NotificationDocumentUploaded,
		Title:      title,
		Body:       fmt.Sprintf("%s %s %s.", displayName(user), action, label),
		Link:       fmt.Sprintf("/usuarios/%d", user.ID),
		EntityType: "user",
		EntityID:   user.ID,
		DedupeKey:  fmt.Sprintf("doc_upload:%d:%s", user.ID, file.Category),
	})
	return err
}

func (s *Service) DocumentReviewed(user model.User, file model.File, status, note string) error {
	label := documentLabel(file.Category)
	var kind, title, body string
	if status == model.ReviewApproved {
		kind = model.NotificationDocumentApproved
		title = "Documento aprobado"
		body = fmt.Sprintf("Tu documento “%s” fue aprobado.", label)
	} else {
		kind = model.NotificationDocumentRejected
		title = "Documento rechazado"
		body = fmt.Sprintf("Tu documento “%s” fue rechazado: %s", label, strings.TrimSpace(note))
	}
	_, err := s.user(user.ID, model.NewNotification{
		Kind:       kind,
		Title:      title,
		Body:       body,
		Link:       "/portal/archivos",
		EntityType: "file",
		EntityID:   file.ID,
		DedupeKey:  fmt.Sprintf("doc_review:%d", file.ID),
	})
	return err
}

func (s *Service) DocumentUpdateRequested(user model.User, file model.File) error {
	label := documentLabel(file.Category)
	body := fmt.Sprintf("El administrador solicita actualizar “%s”.", label)
	if note := strings.TrimSpace(file.UpdateRequestNote); note != "" {
		body += " " + note
	}
	_, err := s.user(user.ID, model.NewNotification{
		Kind:       model.NotificationDocumentUpdateNeeded,
		Title:      "Actualiza tu documento",
		Body:       body,
		Link:       "/portal/archivos",
		EntityType: "file",
		EntityID:   file.ID,
		DedupeKey:  fmt.Sprintf("doc_update:%d:%s", file.ID, file.UpdateRequestedAt),
	})
	return err
}

func (s *Service) ProfileUpdated(user model.User, fields []string) error {
	labels := fieldLabels(fields)
	if len(labels) == 0 {
		return nil
	}
	_, err := s.admin(model.NewNotification{
		Kind:       model.NotificationProfileUpdated,
		Title:      "Datos actualizados",
		Body:       fmt.Sprintf("%s actualizó: %s.", displayName(user), strings.Join(labels, ", ")),
		Link:       fmt.Sprintf("/usuarios/%d", user.ID),
		EntityType: "user",
		EntityID:   user.ID,
		DedupeKey:  fmt.Sprintf("profile:%d", user.ID),
	})
	return err
}

func documentLabel(key string) string {
	if doc, ok := model.DocumentByKey(key); ok {
		return doc.Label
	}
	return "un documento"
}

func fieldLabels(keys []string) []string {
	labels := make([]string, 0, len(keys))
	for _, key := range keys {
		if field, ok := model.FieldByKey(key); ok {
			labels = append(labels, strings.ToLower(field.Label))
		}
	}
	return labels
}

func displayName(user model.User) string {
	if strings.TrimSpace(user.FullName) != "" {
		return user.FullName
	}
	return user.Username
}
