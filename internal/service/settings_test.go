package service

import (
	"testing"

	"github.com/Pacho-Chris/gestion-empleados/internal/model"
)

func TestPortalPolicyService(t *testing.T) {
	_, _, st, _ := newServices(t)
	settings := &SettingsService{store: st}

	policy, err := settings.GetPortalPolicy()
	if err != nil {
		t.Fatal(err)
	}
	if !policy.AllowsField("Phone") || !policy.AllowsField("MaritalStatus") {
		t.Fatalf("defaults = %+v", policy)
	}

	normalized := model.NormalizePortalPolicy(model.PortalPolicy{
		EditableFields: []string{"Phone", "Phone", "no-existe", "PersonalEmail"},
	})
	if len(normalized.EditableFields) != 2 || !normalized.AllowsField("Phone") || !normalized.AllowsField("PersonalEmail") {
		t.Fatalf("normalized fields = %+v", normalized.EditableFields)
	}

	saved, err := settings.SavePortalPolicy(model.PortalPolicy{
		EditableFields: []string{"Phone", "no-existe"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if saved.AllowsField("PersonalEmail") || !saved.AllowsField("Phone") {
		t.Fatalf("saved fields = %+v", saved.EditableFields)
	}
	if saved.UpdatedAt == "" {
		t.Fatal("policy updated_at is empty")
	}

	// Old saved policies may contain VisibleDocs/AllowUploadDocs; they are
	// ignored because documents are defined in code.
	_ = st.SetMeta("portal_policy", `{"EditableFields":["Phone"],"VisibleDocs":["passport"],"AllowUploadDocs":[]}`)
	loaded, err := settings.GetPortalPolicy()
	if err != nil || len(loaded.EditableFields) != 1 || loaded.EditableFields[0] != "Phone" {
		t.Fatalf("loaded policy = %+v, err = %v", loaded, err)
	}
}
