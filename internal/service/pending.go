package service

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/Pacho-Chris/gestion-empleados/internal/model"
)

// PendingOverview builds the "quién debe qué" overview for the current month.
// It derives every obligation from the document catalog and the stored
// versions so adding a document to the catalog needs no extra code here.
func (s *UserService) PendingOverview() (model.PendingOverview, error) {
	period := time.Now().Format("2006-01")
	users, err := s.store.ListUsers()
	if err != nil {
		return model.PendingOverview{}, err
	}
	files, err := s.store.ListAllFiles()
	if err != nil {
		return model.PendingOverview{}, err
	}
	dependents, err := s.store.ListAllDependents()
	if err != nil {
		return model.PendingOverview{}, err
	}
	roles, err := s.store.ListRolesForPeriod(period)
	if err != nil {
		return model.PendingOverview{}, err
	}
	return buildPendingOverview(users, files, dependents, roles, period), nil
}

// buildPendingOverview derives the obligation overview from already-loaded
// data. It is shared by the Pendientes page and the dashboard so both use the
// same rules for complete, missing, rejected and pending items.
func buildPendingOverview(users []model.User, files []model.File, dependents []model.Dependent, roles []model.EmployeeRole, period string) model.PendingOverview {
	filesByUser := make(map[int64][]model.File, len(users))
	for _, file := range files {
		filesByUser[file.UserID] = append(filesByUser[file.UserID], file)
	}
	dependentsByUser := make(map[int64][]model.Dependent, len(users))
	for _, dep := range dependents {
		dependentsByUser[dep.UserID] = append(dependentsByUser[dep.UserID], dep)
	}
	rolesByUser := make(map[int64]model.EmployeeRole, len(roles))
	for _, role := range roles {
		rolesByUser[role.UserID] = role
	}

	overview := model.PendingOverview{
		Period:    period,
		Employees: make([]model.PendingEmployee, 0, len(users)),
	}
	for _, user := range users {
		items := make([]model.PendingItem, 0)
		items = append(items, documentPendingItems(user, filesByUser[user.ID])...)
		items = append(items, dependentPendingItems(dependentsByUser[user.ID])...)
		role, hasRole := rolesByUser[user.ID]
		if item, ok := rolePendingItem(role, hasRole, period); ok {
			items = append(items, item)
		}
		overview.Employees = append(overview.Employees, model.PendingEmployee{
			UserID:         user.ID,
			Username:       user.Username,
			FullName:       user.FullName,
			CedulaNumber:   user.CedulaNumber,
			Position:       user.Position,
			FunctionalArea: user.FunctionalArea,
			Status:         user.Status,
			PortalAccess:   user.Status == model.StatusActive,
			Items:          items,
		})
	}
	return overview
}

// documentPendingItems mirrors the portal slot logic: an approved current
// version satisfies the requirement; a pending replacement is still something
// the admin must review; an employee only owes documents that are missing or
// whose last attempt was rejected without a valid current version.
func documentPendingItems(user model.User, files []model.File) []model.PendingItem {
	type fileSet struct {
		current  *model.File
		pending  *model.File
		rejected *model.File
	}
	byCategory := make(map[string]*fileSet, len(files))
	for i := range files {
		file := &files[i]
		set := byCategory[file.Category]
		if set == nil {
			set = &fileSet{}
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

	items := make([]model.PendingItem, 0, len(model.DocumentCatalog))
	for _, def := range model.DocumentCatalog {
		if !def.AppliesTo(user) {
			continue
		}
		set := byCategory[def.Key]
		if set != nil && set.pending != nil {
			items = append(items, model.PendingItem{
				Kind:      model.PendingKindDocument,
				Key:       def.Key,
				Label:     def.Label,
				Status:    model.PendingStatusPending,
				UpdatedAt: set.pending.UploadedAt,
			})
			continue
		}
		if set != nil && set.current != nil {
			continue
		}
		if set != nil && set.rejected != nil {
			items = append(items, model.PendingItem{
				Kind:      model.PendingKindDocument,
				Key:       def.Key,
				Label:     def.Label,
				Status:    model.PendingStatusRejected,
				Note:      set.rejected.ReviewNote,
				UpdatedAt: set.rejected.UploadedAt,
			})
			continue
		}
		if def.IsRequiredFor(user) {
			items = append(items, model.PendingItem{
				Kind:   model.PendingKindDocument,
				Key:    def.Key,
				Label:  def.Label,
				Status: model.PendingStatusMissing,
			})
		}
	}
	return items
}

func dependentPendingItems(dependents []model.Dependent) []model.PendingItem {
	items := make([]model.PendingItem, 0, len(dependents))
	for _, dep := range dependents {
		label := fmt.Sprintf("Carga: %s", dep.FullName)
		key := strconv.FormatInt(dep.ID, 10)
		if pending := dep.PendingDocument; pending != nil {
			items = append(items, model.PendingItem{
				Kind:      model.PendingKindDependent,
				Key:       key,
				Label:     label,
				Status:    model.PendingStatusPending,
				UpdatedAt: pending.UploadedAt,
			})
			continue
		}
		if dep.Document != nil {
			continue
		}
		if rejected := dep.RejectedDocument; rejected != nil {
			items = append(items, model.PendingItem{
				Kind:      model.PendingKindDependent,
				Key:       key,
				Label:     label,
				Status:    model.PendingStatusRejected,
				Note:      rejected.ReviewNote,
				UpdatedAt: rejected.UploadedAt,
			})
			continue
		}
		items = append(items, model.PendingItem{
			Kind:   model.PendingKindDependent,
			Key:    key,
			Label:  label,
			Status: model.PendingStatusMissing,
		})
	}
	return items
}

func rolePendingItem(role model.EmployeeRole, hasRole bool, period string) (model.PendingItem, bool) {
	item := model.PendingItem{
		Kind:  model.PendingKindRole,
		Key:   period,
		Label: "Rol de " + rolePeriodLabel(period),
	}
	if !hasRole {
		item.Status = model.PendingStatusMissing
		return item, true
	}
	switch role.ReviewStatus {
	case model.ReviewApproved:
		return model.PendingItem{}, false
	case model.ReviewPending:
		item.Status = model.PendingStatusPending
		item.UpdatedAt = role.UploadedAt
		return item, true
	case model.ReviewRejected:
		item.Status = model.PendingStatusRejected
		item.Note = role.ReviewNote
		item.UpdatedAt = role.UploadedAt
		return item, true
	default:
		item.Status = model.PendingStatusMissing
		return item, true
	}
}

var monthLabels = []string{
	"enero", "febrero", "marzo", "abril", "mayo", "junio",
	"julio", "agosto", "septiembre", "octubre", "noviembre", "diciembre",
}

func rolePeriodLabel(period string) string {
	parsed, err := time.Parse("2006-01", strings.TrimSpace(period))
	if err != nil {
		return period
	}
	return fmt.Sprintf("%s de %d", monthLabels[int(parsed.Month())-1], parsed.Year())
}
