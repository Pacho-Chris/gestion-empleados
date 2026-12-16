package service

import (
	"github.com/Pacho-Chris/gestion-empleados/internal/model"
	"github.com/Pacho-Chris/gestion-empleados/internal/store"
)

type NotificationService struct {
	store *store.Store
}

func NewNotificationService(st *store.Store) *NotificationService {
	return &NotificationService{store: st}
}

func (s *NotificationService) List(limit int) ([]model.Notification, error) {
	return s.store.ListNotifications(model.AudienceAdmin, 0, limit)
}

func (s *NotificationService) UnreadCount() (int, error) {
	return s.store.UnreadNotificationCount(model.AudienceAdmin, 0)
}

func (s *NotificationService) MarkRead(id int64) error {
	return s.store.MarkNotificationRead(id, model.AudienceAdmin, 0)
}

func (s *NotificationService) MarkAllRead() error {
	return s.store.MarkAllNotificationsRead(model.AudienceAdmin, 0)
}

// SettingsService exposes the document/field catalogs and the portal policy
// configured before sharing.
