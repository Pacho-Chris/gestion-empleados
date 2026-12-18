package service

import (
	"sort"
	"strings"
	"time"

	"github.com/Pacho-Chris/gestion-empleados/internal/model"
	"github.com/Pacho-Chris/gestion-empleados/internal/store"
)

const (
	noAreaLabel             = "Sin área"
	dashboardAttentionLimit = 8
)

// DashboardService builds the admin home overview and its actionable
// attention list.
type DashboardService struct {
	store *store.Store
}

func NewDashboardService(st *store.Store) *DashboardService {
	return &DashboardService{store: st}
}

// Overview returns the current compliance metrics, the grouping by functional
// area and the employees that require attention.
func (s *DashboardService) Overview() (model.DashboardOverview, error) {
	return s.buildOverview()
}

func (s *DashboardService) buildOverview() (model.DashboardOverview, error) {
	period := time.Now().Format("2006-01")
	users, err := s.store.ListUsers()
	if err != nil {
		return model.DashboardOverview{}, err
	}
	files, err := s.store.ListAllFiles()
	if err != nil {
		return model.DashboardOverview{}, err
	}
	dependents, err := s.store.ListAllDependents()
	if err != nil {
		return model.DashboardOverview{}, err
	}
	roles, err := s.store.ListRolesForPeriod(period)
	if err != nil {
		return model.DashboardOverview{}, err
	}
	pendingOverview := buildPendingOverview(users, files, dependents, roles, period)

	itemsByUser := make(map[int64][]model.PendingItem, len(pendingOverview.Employees))
	for _, emp := range pendingOverview.Employees {
		itemsByUser[emp.UserID] = emp.Items
	}
	rolesByUser := make(map[int64]model.EmployeeRole, len(roles))
	for _, role := range roles {
		rolesByUser[role.UserID] = role
	}

	overview := model.DashboardOverview{
		Period:      period,
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
	}
	for _, file := range files {
		switch {
		case file.ReviewStatus == model.ReviewApproved && file.SupersededAt == "":
			overview.DocumentsApproved++
		case file.ReviewStatus == model.ReviewPending:
			overview.DocumentsPending++
		case file.ReviewStatus == model.ReviewRejected:
			overview.DocumentsRejected++
		}
	}
	overview.DependentsTotal = len(dependents)
	for _, dependent := range dependents {
		if dependent.Document != nil {
			overview.DependentsWithDocument++
		}
	}

	areas := make(map[string]*model.DashboardArea)
	attention := make([]model.DashboardAttentionEmployee, 0)
	for _, user := range users {
		required := requiredDocumentCount(user)
		complete := strings.TrimSpace(user.CedulaNumber) != "" &&
			strings.TrimSpace(user.PassportNumber) != "" &&
			required > 0 && user.DocsApproved >= required

		items := itemsByUser[user.ID]
		debt, pendingItems := 0, 0
		for _, item := range items {
			if item.Status == model.PendingStatusPending {
				pendingItems++
			} else {
				debt++
			}
		}
		upToDate := len(items) == 0

		overview.TotalEmployees++
		active := user.Status == model.StatusActive
		if active {
			overview.ActiveEmployees++
		} else {
			overview.DisabledEmployees++
		}
		if complete {
			overview.CompleteFichas++
		}
		if upToDate {
			overview.EmployeesUpToDate++
		}
		if debt > 0 {
			overview.EmployeesWithDebt++
		}
		if pendingItems > 0 {
			overview.EmployeesPendingReview++
		}
		overview.PendingReviewItems += pendingItems

		roleCode, _ := roleStatusFor(rolesByUser, user.ID)
		switch roleCode {
		case model.ReviewApproved:
			overview.RolesApproved++
		case model.ReviewPending:
			overview.RolesPending++
		case model.ReviewRejected:
			overview.RolesRejected++
		default:
			overview.RolesMissing++
		}

		areaName := strings.TrimSpace(user.FunctionalArea)
		if areaName == "" {
			areaName = noAreaLabel
		}
		area := areas[areaName]
		if area == nil {
			area = &model.DashboardArea{Area: areaName}
			areas[areaName] = area
		}
		area.TotalEmployees++
		if active {
			area.ActiveEmployees++
		}
		if complete {
			area.CompleteFichas++
		}
		if upToDate {
			area.UpToDate++
		}
		if debt > 0 {
			area.WithDebt++
		}
		if pendingItems > 0 {
			area.PendingReview++
		}
		area.PendingReviewItems += pendingItems
		switch roleCode {
		case model.ReviewApproved:
			area.RolesApproved++
		case model.ReviewPending:
			area.RolesPending++
		case model.ReviewRejected:
			area.RolesRejected++
		default:
			area.RolesMissing++
		}

		if len(items) > 0 {
			attention = append(attention, model.DashboardAttentionEmployee{
				UserID:             user.ID,
				Username:           user.Username,
				FullName:           user.FullName,
				FunctionalArea:     user.FunctionalArea,
				Position:           user.Position,
				PortalAccess:       active,
				DebtItems:          debt,
				PendingReviewItems: pendingItems,
				TotalItems:         len(items),
			})
		}
	}

	areaList := make([]model.DashboardArea, 0, len(areas))
	for _, area := range areas {
		areaList = append(areaList, *area)
	}
	sort.Slice(areaList, func(i, j int) bool {
		if areaList[i].Area == noAreaLabel {
			return false
		}
		if areaList[j].Area == noAreaLabel {
			return true
		}
		ai, aj := strings.ToLower(areaList[i].Area), strings.ToLower(areaList[j].Area)
		if ai != aj {
			return ai < aj
		}
		return areaList[i].Area < areaList[j].Area
	})
	overview.Areas = areaList

	sort.SliceStable(attention, func(i, j int) bool {
		if attention[i].TotalItems != attention[j].TotalItems {
			return attention[i].TotalItems > attention[j].TotalItems
		}
		ni := strings.ToLower(strings.TrimSpace(attention[i].FullName))
		nj := strings.ToLower(strings.TrimSpace(attention[j].FullName))
		if ni != nj {
			return ni < nj
		}
		return attention[i].UserID < attention[j].UserID
	})
	if len(attention) > dashboardAttentionLimit {
		attention = attention[:dashboardAttentionLimit]
	}
	overview.AttentionEmployees = attention
	return overview, nil
}

func requiredDocumentCount(user model.User) int {
	count := 0
	for _, def := range model.DocumentCatalog {
		if def.IsRequiredFor(user) {
			count++
		}
	}
	return count
}

func roleStatusFor(roles map[int64]model.EmployeeRole, userID int64) (code, label string) {
	role, ok := roles[userID]
	if !ok {
		return model.PendingStatusMissing, "Falta"
	}
	switch role.ReviewStatus {
	case model.ReviewApproved:
		return model.ReviewApproved, "Aprobado"
	case model.ReviewPending:
		return model.ReviewPending, "Pendiente"
	case model.ReviewRejected:
		return model.ReviewRejected, "Rechazado"
	default:
		return model.PendingStatusMissing, "Falta"
	}
}
