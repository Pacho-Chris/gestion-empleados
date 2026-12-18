package service

import (
	"encoding/base64"
	"testing"
	"time"

	"github.com/Pacho-Chris/gestion-empleados/internal/model"
	"github.com/Pacho-Chris/gestion-empleados/internal/store"
)

func findArea(t *testing.T, areas []model.DashboardArea, name string) model.DashboardArea {
	t.Helper()
	for _, area := range areas {
		if area.Area == name {
			return area
		}
	}
	t.Fatalf("area %q missing from dashboard: %+v", name, areas)
	return model.DashboardArea{}
}

func TestDashboardOverviewMetricsAndAreas(t *testing.T) {
	users, files, st, stg := newServices(t)
	period := time.Now().Format("2006-01")
	pdf := base64.StdEncoding.EncodeToString([]byte("%PDF-1.4 rol"))

	ana, err := users.Create(UserInput{
		Username: "ana", FullName: "Ana Completa", CedulaNumber: "2000000001", PassportNumber: "PA1",
		MaritalStatus: "SOLTERO/A", FunctionalArea: "ADMINISTRATIVO",
	})
	if err != nil {
		t.Fatal(err)
	}
	uploadAllRequiredDocs(t, files, ana)
	if _, err := users.UploadRole(ana.ID, period, "rol.pdf", pdf); err != nil {
		t.Fatal(err)
	}

	beto, err := users.Create(UserInput{
		Username: "beto", FullName: "Beto Deudor", CedulaNumber: "2000000002", PassportNumber: "PB2",
		MaritalStatus: "CASADO/A", FunctionalArea: "ADMINISTRATIVO",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateDependent(beto.ID, store.NewDependent{
		FullName: "Hijo Beto", Relationship: model.RelationshipChild,
	}); err != nil {
		t.Fatal(err)
	}

	carla, err := users.Create(UserInput{
		Username: "carla", FullName: "Carla Por Revisar", CedulaNumber: "2000000003", PassportNumber: "PC3",
		MaritalStatus: "SOLTERO/A", FunctionalArea: "",
	})
	if err != nil {
		t.Fatal(err)
	}
	uploadAllRequiredDocs(t, files, carla)
	if _, err := users.UploadRole(carla.ID, period, "rol.pdf", pdf); err != nil {
		t.Fatal(err)
	}
	jpeg := []byte{0xFF, 0xD8, 0xFF, 0xDB, 0x00, 0x09}
	stored, hash, size, err := stg.Save(carla.ID, jpeg)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.StageDocument(carla.ID, "passport", stored, "pasaporte.jpg", "image/jpeg", hash, size, "portal", model.ReviewPending); err != nil {
		t.Fatal(err)
	}

	diego, err := users.Create(UserInput{
		Username: "diego", FullName: "Diego Inactivo", CedulaNumber: "2000000004", PassportNumber: "PD4",
		MaritalStatus: "SOLTERO/A", FunctionalArea: "VENTAS",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := users.SetStatus(diego.ID, model.StatusDisabled); err != nil {
		t.Fatal(err)
	}

	dashboard := &DashboardService{store: st}
	ov, err := dashboard.Overview()
	if err != nil {
		t.Fatalf("Overview: %v", err)
	}
	if ov.Period != period || ov.GeneratedAt == "" {
		t.Fatalf("unexpected period/generated: %+v", ov)
	}
	if ov.TotalEmployees != 4 || ov.ActiveEmployees != 3 || ov.DisabledEmployees != 1 {
		t.Fatalf("employee counts = %+v", ov)
	}
	if ov.CompleteFichas != 2 || ov.EmployeesUpToDate != 1 || ov.EmployeesWithDebt != 2 || ov.EmployeesPendingReview != 1 || ov.PendingReviewItems != 1 {
		t.Fatalf("compliance counts = %+v", ov)
	}
	if ov.RolesApproved != 2 || ov.RolesPending != 0 || ov.RolesRejected != 0 || ov.RolesMissing != 2 {
		t.Fatalf("role counts = %+v", ov)
	}
	if ov.DependentsTotal != 1 || ov.DependentsWithDocument != 0 {
		t.Fatalf("dependent counts = %+v", ov)
	}
	if ov.DocumentsApproved != 12 || ov.DocumentsPending != 1 || ov.DocumentsRejected != 0 {
		t.Fatalf("document counts = %+v", ov)
	}
	if len(ov.Areas) != 3 {
		t.Fatalf("areas = %+v", ov.Areas)
	}
	if ov.Areas[0].Area != "ADMINISTRATIVO" || ov.Areas[1].Area != "VENTAS" || ov.Areas[2].Area != noAreaLabel {
		t.Fatalf("area order = %+v", ov.Areas)
	}
	admin := findArea(t, ov.Areas, "ADMINISTRATIVO")
	if admin.TotalEmployees != 2 || admin.ActiveEmployees != 2 || admin.CompleteFichas != 1 ||
		admin.UpToDate != 1 || admin.WithDebt != 1 || admin.PendingReview != 0 || admin.PendingReviewItems != 0 ||
		admin.RolesApproved != 1 || admin.RolesMissing != 1 {
		t.Fatalf("admin area = %+v", admin)
	}
	sales := findArea(t, ov.Areas, "VENTAS")
	if sales.TotalEmployees != 1 || sales.ActiveEmployees != 0 || sales.CompleteFichas != 0 ||
		sales.WithDebt != 1 || sales.RolesMissing != 1 {
		t.Fatalf("sales area = %+v", sales)
	}
	noArea := findArea(t, ov.Areas, noAreaLabel)
	if noArea.TotalEmployees != 1 || noArea.CompleteFichas != 1 || noArea.PendingReview != 1 ||
		noArea.PendingReviewItems != 1 || noArea.RolesApproved != 1 || noArea.RolesMissing != 0 {
		t.Fatalf("no-area group = %+v", noArea)
	}
	if len(ov.AttentionEmployees) != 3 {
		t.Fatalf("attention employees = %+v", ov.AttentionEmployees)
	}
	if ov.AttentionEmployees[0].Username != "beto" || ov.AttentionEmployees[1].Username != "diego" || ov.AttentionEmployees[2].Username != "carla" {
		t.Fatalf("unexpected attention order: %+v", ov.AttentionEmployees)
	}
	betoAttention := ov.AttentionEmployees[0]
	if betoAttention.DebtItems == 0 || betoAttention.PendingReviewItems != 0 || betoAttention.TotalItems == 0 {
		t.Fatalf("unexpected beto attention: %+v", betoAttention)
	}
	carlaAttention := ov.AttentionEmployees[2]
	if carlaAttention.DebtItems != 0 || carlaAttention.PendingReviewItems != 1 || carlaAttention.TotalItems != 1 {
		t.Fatalf("unexpected carla attention: %+v", carlaAttention)
	}
}

func TestDashboardAttentionIsLimitedAndSorted(t *testing.T) {
	users, _, st, _ := newServices(t)
	for _, name := range []string{"zoe", "ana", "mario", "lucia", "pedro", "ines", "hugo", "rosa", "tomas", "eva"} {
		if _, err := users.Create(UserInput{
			Username: name, FullName: "Empleado " + name, CedulaNumber: "30000000" + name[:2],
			PassportNumber: "P" + name, MaritalStatus: "SOLTERO/A",
		}); err != nil {
			t.Fatal(err)
		}
	}
	ov, err := (&DashboardService{store: st}).Overview()
	if err != nil {
		t.Fatal(err)
	}
	if len(ov.AttentionEmployees) != dashboardAttentionLimit {
		t.Fatalf("attention list = %d, want %d", len(ov.AttentionEmployees), dashboardAttentionLimit)
	}
	if ov.AttentionEmployees[0].Username != "ana" || ov.AttentionEmployees[7].Username != "rosa" {
		t.Fatalf("unexpected alphabetical tie order: %+v", ov.AttentionEmployees)
	}
}
