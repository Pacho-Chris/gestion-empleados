package service

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/Pacho-Chris/gestion-empleados/internal/model"
	"github.com/Pacho-Chris/gestion-empleados/internal/store"
)

type SettingsService struct {
	store *store.Store
}

func NewSettingsService(st *store.Store) *SettingsService {
	return &SettingsService{store: st}
}

const portalPolicyKey = model.PortalPolicyMetaKey

// Catalog returns the document and editable-field catalogs for the admin UI.
func (s *SettingsService) Catalog() model.Catalog {
	return model.Catalog{Documents: model.DocumentCatalog, Fields: model.EditableFieldCatalog}
}

// GetPortalPolicy loads the saved policy, falling back to catalog defaults.
func (s *SettingsService) GetPortalPolicy() (model.PortalPolicy, error) {
	policy := model.DefaultPortalPolicy()
	raw, ok, err := s.store.GetMeta(portalPolicyKey)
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

// SavePortalPolicy normalizes and persists the portal policy.
func (s *SettingsService) SavePortalPolicy(policy model.PortalPolicy) (model.PortalPolicy, error) {
	normalized := model.NormalizePortalPolicy(policy)
	normalized.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	raw, err := json.Marshal(normalized)
	if err != nil {
		return normalized, err
	}
	if err := s.store.SetMeta(portalPolicyKey, string(raw)); err != nil {
		return normalized, err
	}
	_ = s.store.AddAudit("admin", "settings.portal_policy", "settings",
		fmt.Sprintf("%d campos editables", len(normalized.EditableFields)))
	return normalized, nil
}
