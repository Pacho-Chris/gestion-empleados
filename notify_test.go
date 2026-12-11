package main

import (
	"strings"
	"testing"

	"wailsangular/internal/model"
	"wailsangular/internal/notify"
	"wailsangular/internal/store"
)

func testUser(username, fullName string) store.NewUser {
	return store.NewUser{Username: username, FullName: fullName, PasswordHash: "x"}
}

func TestNotifierAdminEvents(t *testing.T) {
	_, _, st, _ := newServices(t)
	user, err := st.CreateUser(testUser("ana", "Ana Pérez"))
	if err != nil {
		t.Fatal(err)
	}

	notifier := notify.New(st)
	var emitted []model.Notification
	notifier.SetAdminHook(func(item model.Notification) {
		emitted = append(emitted, item)
	})

	passport := model.File{ID: 10, UserID: user.ID, Category: "passport"}
	if err := notifier.DocumentUploaded(user, passport, false); err != nil {
		t.Fatal(err)
	}
	if err := notifier.DocumentUploaded(user, passport, true); err != nil {
		t.Fatal(err)
	}
	items, _ := st.ListNotifications(model.AudienceAdmin, 0, 10)
	if len(items) != 1 {
		t.Fatalf("upload notifications = %d, want 1 (deduped)", len(items))
	}
	if !strings.Contains(items[0].Body, "envió una nueva versión de Pasaporte") {
		t.Fatalf("deduped upload body = %q", items[0].Body)
	}
	if len(emitted) != 2 {
		t.Fatalf("admin hook calls = %d, want 2", len(emitted))
	}

	if err := notifier.ProfileUpdated(user, []string{"Phone", "Address"}); err != nil {
		t.Fatal(err)
	}
	items, _ = st.ListNotifications(model.AudienceAdmin, 0, 10)
	if len(items) != 2 {
		t.Fatalf("admin notifications = %d, want 2", len(items))
	}
	foundProfile := false
	for _, item := range items {
		if item.Kind == model.NotificationProfileUpdated {
			foundProfile = true
			if !strings.Contains(item.Body, "celular personal") || !strings.Contains(item.Body, "dirección casa") {
				t.Fatalf("profile notification body = %q", item.Body)
			}
		}
	}
	if !foundProfile {
		t.Fatalf("profile notification missing: %+v", items)
	}
}

func TestNotifierReviewNotification(t *testing.T) {
	_, _, st, _ := newServices(t)
	user, err := st.CreateUser(testUser("ana", "Ana Pérez"))
	if err != nil {
		t.Fatal(err)
	}
	notifier := notify.New(st)
	passport := model.File{ID: 11, UserID: user.ID, Category: "passport"}

	if err := notifier.DocumentReviewed(user, passport, model.ReviewRejected, "la foto está borrosa"); err != nil {
		t.Fatal(err)
	}
	items, _ := st.ListNotifications(model.AudienceUser, user.ID, 10)
	if len(items) != 1 {
		t.Fatalf("user notifications = %d", len(items))
	}
	if items[0].Kind != model.NotificationDocumentRejected || !strings.Contains(items[0].Body, "la foto está borrosa") {
		t.Fatalf("rejection notification = %+v", items[0])
	}
	if items[0].Link != "/portal/archivos" {
		t.Fatalf("notification link = %q", items[0].Link)
	}

	// Approving the same file replaces the unread rejection notification.
	if err := notifier.DocumentReviewed(user, passport, model.ReviewApproved, ""); err != nil {
		t.Fatal(err)
	}
	items, _ = st.ListNotifications(model.AudienceUser, user.ID, 10)
	if len(items) != 1 || items[0].Kind != model.NotificationDocumentApproved {
		t.Fatalf("deduped review notifications = %+v", items)
	}
}

func TestReviewCreatesUserNotification(t *testing.T) {
	users, files, st, stg := newServices(t)
	files.notifier = notify.New(st)

	created, err := users.Create(UserInput{
		Username:       "ana",
		FullName:       "Ana Pérez",
		CedulaNumber:   "0102030405",
		PassportNumber: "AB123456",
	})
	if err != nil {
		t.Fatal(err)
	}
	stored, hash, size, err := stg.Save(created.User.ID, []byte{0xFF, 0xD8, 0xFF, 0xDB})
	if err != nil {
		t.Fatal(err)
	}
	file, _, err := st.StageDocument(created.User.ID, "passport", stored, "passport.jpg", "image/jpeg", hash, size, "portal", model.ReviewPending)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := files.Review(file.ID, model.ReviewRejected, "no se lee"); err != nil {
		t.Fatal(err)
	}
	items, _ := st.ListNotifications(model.AudienceUser, created.User.ID, 10)
	if len(items) != 1 || items[0].Kind != model.NotificationDocumentRejected {
		t.Fatalf("review notifications = %+v", items)
	}
	if !strings.Contains(items[0].Body, "no se lee") {
		t.Fatalf("review body = %q", items[0].Body)
	}
}

func TestNotificationServiceAdminInbox(t *testing.T) {
	_, _, st, _ := newServices(t)
	service := &NotificationService{store: st}
	if _, err := st.UpsertNotification(model.NewNotification{
		Audience: model.AudienceAdmin,
		Kind:     model.NotificationDocumentUploaded,
		Title:    "Documento cargado",
		Body:     "Ana subió Pasaporte",
	}); err != nil {
		t.Fatal(err)
	}

	items, err := service.List(10)
	if err != nil || len(items) != 1 {
		t.Fatalf("admin inbox = %+v, err = %v", items, err)
	}
	count, err := service.UnreadCount()
	if err != nil || count != 1 {
		t.Fatalf("unread = %d, err = %v", count, err)
	}
	if err := service.MarkRead(items[0].ID); err != nil {
		t.Fatal(err)
	}
	count, _ = service.UnreadCount()
	if count != 0 {
		t.Fatalf("unread after mark = %d", count)
	}
}

func TestUpdateRequestCreatesUserNotification(t *testing.T) {
	users, files, st, stg := newServices(t)
	files.notifier = notify.New(st)

	created, err := users.Create(UserInput{
		Username:       "update.ana",
		FullName:       "Ana Actualización",
		CedulaNumber:   "1111111111",
		PassportNumber: "UP123456",
	})
	if err != nil {
		t.Fatal(err)
	}
	stored, hash, size, err := stg.Save(created.User.ID, []byte{0xFF, 0xD8, 0xFF, 0xDB})
	if err != nil {
		t.Fatal(err)
	}
	file, _, err := st.StageDocument(created.User.ID, "cedula_front", stored, "cedula_front.jpg", "image/jpeg", hash, size, "portal", model.ReviewPending)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := files.Review(file.ID, model.ReviewApproved, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := files.RequestUpdate(created.User.ID, "cedula_front", "La cédula está vencida"); err != nil {
		t.Fatal(err)
	}
	items, _ := st.ListNotifications(model.AudienceUser, created.User.ID, 10)
	if len(items) == 0 || items[0].Kind != model.NotificationDocumentUpdateNeeded {
		t.Fatalf("update request notifications = %+v", items)
	}
	if !strings.Contains(items[0].Body, "La cédula está vencida") {
		t.Fatalf("update request body = %q", items[0].Body)
	}
}
