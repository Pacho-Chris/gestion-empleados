package service

import (
	"errors"
	"testing"
	"time"

	"github.com/Pacho-Chris/gestion-empleados/internal/model"
	"github.com/Pacho-Chris/gestion-empleados/internal/store"
)

func TestRoleReviewFlow(t *testing.T) {
	users, _, st, stg := newServices(t)
	created, err := users.Create(UserInput{
		Username:       "roles",
		FullName:       "Ana Roles",
		CedulaNumber:   "0402030405",
		PassportNumber: "AE123456",
	})
	if err != nil {
		t.Fatal(err)
	}
	period := time.Now().Format("2006-01")
	stored, hash, size, err := stg.Save(created.User.ID, []byte("%PDF-1.4 rol"))
	if err != nil {
		t.Fatal(err)
	}
	role, old, err := st.SaveRoleUpload(created.User.ID, period, stored, "rol.pdf", "application/pdf", hash, size)
	if err != nil {
		t.Fatal(err)
	}
	if old != "" || role.ReviewStatus != model.ReviewPending || role.Period != period {
		t.Fatalf("role = %+v, old = %q", role, old)
	}

	stored2, hash2, size2, err := stg.Save(created.User.ID, []byte("%PDF-1.4 rol corregido"))
	if err != nil {
		t.Fatal(err)
	}
	role2, old, err := st.SaveRoleUpload(created.User.ID, period, stored2, "rol2.pdf", "application/pdf", hash2, size2)
	if err != nil {
		t.Fatal(err)
	}
	if old != stored || role2.ID != role.ID || role2.OriginalName != "rol2.pdf" {
		t.Fatalf("replacement = %+v, old = %q", role2, old)
	}
	if _, err := users.ReviewRole(role.ID, model.ReviewRejected, ""); err == nil {
		t.Fatal("reject without note should fail")
	}
	if _, err := users.ReviewRole(role.ID, model.ReviewRejected, "Falta firma"); err != nil {
		t.Fatal(err)
	}
	roles, err := users.ListRoles(created.User.ID)
	if err != nil || len(roles) != 1 || roles[0].ReviewStatus != model.ReviewRejected {
		t.Fatalf("roles after reject = %+v, err = %v", roles, err)
	}

	stored3, hash3, size3, err := stg.Save(created.User.ID, []byte("%PDF-1.4 rol corregido tras rechazo"))
	if err != nil {
		t.Fatal(err)
	}
	role3, old, err := st.SaveRoleUpload(created.User.ID, period, stored3, "rol3.pdf", "application/pdf", hash3, size3)
	if err != nil || old != stored2 || role3.ReviewStatus != model.ReviewPending {
		t.Fatalf("role after rejected reupload = %+v, old = %q, err = %v", role3, old, err)
	}
	approved, err := users.ReviewRole(role3.ID, model.ReviewApproved, "")
	if err != nil || approved.ReviewStatus != model.ReviewApproved {
		t.Fatalf("approve = %+v, err = %v", approved, err)
	}

	stored4, hash4, size4, err := stg.Save(created.User.ID, []byte("%PDF-1.4 rol bloqueado"))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.SaveRoleUpload(created.User.ID, period, stored4, "rol4.pdf", "application/pdf", hash4, size4); !errors.Is(err, store.ErrRoleLocked) {
		t.Fatalf("approved role should be locked, err = %v", err)
	}
	if _, err := users.ReviewRole(role3.ID, model.ReviewRejected, "No permitido"); err == nil {
		t.Fatal("approved role must not be rejected")
	}
}
