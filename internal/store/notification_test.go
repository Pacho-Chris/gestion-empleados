package store

import (
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/Pacho-Chris/gestion-empleados/internal/model"
)

func openRaw(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	return db
}

func TestNotificationsCRUDAndDedupe(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(filepath.Join(dir, "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	user, err := st.CreateUser(NewUser{Username: "ana", FullName: "Ana Pérez", PasswordHash: "x"})
	if err != nil {
		t.Fatal(err)
	}

	first, err := st.UpsertNotification(model.NewNotification{
		Audience:   model.AudienceAdmin,
		Kind:       model.NotificationDocumentUploaded,
		Title:      "Documento cargado",
		Body:       "Ana subió Pasaporte",
		Link:       "/usuarios/1",
		EntityType: "user",
		EntityID:   user.ID,
		DedupeKey:  "doc:1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if first.UserID != 0 || first.Read {
		t.Fatalf("admin notification = %+v", first)
	}

	second, err := st.UpsertNotification(model.NewNotification{
		Audience:   model.AudienceAdmin,
		Kind:       model.NotificationDocumentUploaded,
		Title:      "Documento reemplazado",
		Body:       "Ana reemplazó Pasaporte",
		Link:       "/usuarios/1",
		EntityType: "user",
		EntityID:   user.ID,
		DedupeKey:  "doc:1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if second.ID != first.ID {
		t.Fatalf("dedupe created a new row: %d != %d", second.ID, first.ID)
	}
	adminItems, err := st.ListNotifications(model.AudienceAdmin, 0, 10)
	if err != nil || len(adminItems) != 1 {
		t.Fatalf("admin items = %+v, err = %v", adminItems, err)
	}
	if adminItems[0].Title != "Documento reemplazado" {
		t.Fatalf("dedupe did not update title: %+v", adminItems[0])
	}

	count, err := st.UnreadNotificationCount(model.AudienceAdmin, 0)
	if err != nil || count != 1 {
		t.Fatalf("unread = %d, err = %v", count, err)
	}
	if err := st.MarkNotificationRead(first.ID, model.AudienceAdmin, 0); err != nil {
		t.Fatal(err)
	}
	count, _ = st.UnreadNotificationCount(model.AudienceAdmin, 0)
	if count != 0 {
		t.Fatalf("unread after read = %d", count)
	}

	userNote, err := st.UpsertNotification(model.NewNotification{
		Audience:  model.AudienceUser,
		UserID:    user.ID,
		Kind:      model.NotificationDocumentRejected,
		Title:     "Documento rechazado",
		Body:      "Tu Pasaporte fue rechazado",
		Link:      "/portal/archivos",
		DedupeKey: "review:1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if userNote.UserID != user.ID {
		t.Fatalf("user notification user = %d", userNote.UserID)
	}
	userItems, err := st.ListNotifications(model.AudienceUser, user.ID, 10)
	if err != nil || len(userItems) != 1 {
		t.Fatalf("user items = %+v, err = %v", userItems, err)
	}
	// Another employee cannot mark it.
	if err := st.MarkNotificationRead(userNote.ID, model.AudienceUser, user.ID+1); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-user mark error = %v, want ErrNotFound", err)
	}
	if err := st.MarkAllNotificationsRead(model.AudienceUser, user.ID); err != nil {
		t.Fatal(err)
	}

	// Read notifications older than the cutoff are cleaned up.
	if _, err := st.db.Exec(`UPDATE notifications SET read_at = ? WHERE id = ?`, time.Now().Add(-100*24*time.Hour).Unix(), userNote.ID); err != nil {
		t.Fatal(err)
	}
	if err := st.CleanupReadNotifications(time.Now().Add(-90 * 24 * time.Hour)); err != nil {
		t.Fatal(err)
	}
	userItems, _ = st.ListNotifications(model.AudienceUser, user.ID, 10)
	if len(userItems) != 0 {
		t.Fatalf("old read notification was not cleaned: %+v", userItems)
	}
}

func TestNotificationsCascadeWithUser(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(filepath.Join(dir, "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	user, err := st.CreateUser(NewUser{Username: "ana", FullName: "Ana Pérez", PasswordHash: "x"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertNotification(model.NewNotification{
		Audience: model.AudienceUser,
		UserID:   user.ID,
		Kind:     model.NotificationDocumentApproved,
		Title:    "Aprobado",
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.DeleteUser(user.ID); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := st.db.QueryRow(`SELECT COUNT(*) FROM notifications WHERE user_id = ?`, user.ID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("notifications survived user deletion: %d", count)
	}
}

func TestNotificationsTableIsAdditive(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "data.db")
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateUser(NewUser{Username: "ana", FullName: "Ana Pérez", PasswordHash: "x"}); err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	// Simulate a v2 database created before notifications existed.
	raw := openRaw(t, path)
	if _, err := raw.Exec(`DROP TABLE notifications`); err != nil {
		t.Fatal(err)
	}
	_ = raw.Close()

	st, err = Open(path)
	if err != nil {
		t.Fatalf("opening old v2 database failed: %v", err)
	}
	defer st.Close()
	users, err := st.ListUsers()
	if err != nil || len(users) != 1 {
		t.Fatalf("users were lost: %+v, err = %v", users, err)
	}
	if _, err := st.ListNotifications(model.AudienceAdmin, 0, 10); err != nil {
		t.Fatalf("notifications table was not created: %v", err)
	}
}
