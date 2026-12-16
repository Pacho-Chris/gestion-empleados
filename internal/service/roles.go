package service

import (
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/Pacho-Chris/gestion-empleados/internal/brand"
	"github.com/Pacho-Chris/gestion-empleados/internal/model"
)

// --- roles mensuales ---

func (s *UserService) ListRoles(userID int64) ([]model.EmployeeRole, error) {
	if _, err := s.store.GetUser(userID); err != nil {
		return nil, err
	}
	return s.store.ListRoles(userID)
}

func (s *UserService) ReviewRole(id int64, status, note string) (model.EmployeeRole, error) {
	if status != model.ReviewApproved && status != model.ReviewRejected {
		return model.EmployeeRole{}, fmt.Errorf("estado de revisión no válido")
	}
	note = strings.TrimSpace(note)
	if status == model.ReviewRejected && note == "" {
		return model.EmployeeRole{}, fmt.Errorf("indica el motivo del rechazo")
	}
	var (
		role model.EmployeeRole
		err  error
	)
	if status == model.ReviewApproved {
		role, err = s.store.ApproveRole(id)
	} else {
		role, err = s.store.RejectRole(id, note)
	}
	if err != nil {
		return model.EmployeeRole{}, err
	}
	_ = s.store.AddAudit("admin", "role."+status, "role", fmt.Sprintf("#%d", id))
	return role, nil
}

func (s *UserService) RoleDocDataURL(id int64) (string, error) {
	rec, err := s.store.GetRoleRecord(id)
	if err != nil {
		return "", err
	}
	if !strings.HasPrefix(rec.Mime, "image/") {
		return "", fmt.Errorf("el rol no es una imagen")
	}
	data, err := s.storage.Read(rec.UserID, rec.StoredName)
	if err != nil {
		return "", err
	}
	return "data:" + rec.Mime + ";base64," + base64.StdEncoding.EncodeToString(data), nil
}

func (s *UserService) OpenRoleDocument(id int64) error {
	rec, err := s.store.GetRoleRecord(id)
	if err != nil {
		return err
	}
	data, err := s.storage.Read(rec.UserID, rec.StoredName)
	if err != nil {
		return err
	}
	dir, err := os.UserCacheDir()
	if err != nil || dir == "" {
		dir = os.TempDir()
	}
	dir = filepath.Join(dir, brand.DataDir, "previews")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	ext, ok := model.RoleDocumentExtension(rec.Mime)
	if !ok {
		ext = ".bin"
	}
	path := filepath.Join(dir, fmt.Sprintf("role-%d-%s%s", rec.ID, rec.Period, ext))
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return err
	}
	_ = s.store.AddAudit("admin", "role.open", "role", fmt.Sprintf("#%d", id))
	return application.Get().Browser.OpenFile(path)
}

func (s *UserService) ExportRoleDocument(id int64) (string, error) {
	rec, err := s.store.GetRoleRecord(id)
	if err != nil {
		return "", err
	}
	data, err := s.storage.Read(rec.UserID, rec.StoredName)
	if err != nil {
		return "", err
	}
	path, err := application.Get().Dialog.SaveFile().
		SetFilename(rec.OriginalName).
		AddFilter("Todos los archivos", "*").
		PromptForSingleSelection()
	if err != nil {
		return "", err
	}
	if path == "" {
		return "", nil
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return "", err
	}
	_ = s.store.AddAudit("admin", "role.download", "role", rec.OriginalName)
	return path, nil
}
