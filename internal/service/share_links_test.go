package service

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/Pacho-Chris/gestion-empleados/internal/auth"
	"github.com/Pacho-Chris/gestion-empleados/internal/model"
)

func TestShareLinksComposeCurrentBaseURL(t *testing.T) {
	users, _, st, _ := newServices(t)
	created, err := users.Create(UserInput{
		Username:       "ana.perez",
		FullName:       "Ana Pérez",
		CedulaNumber:   "0102030405",
		PassportNumber: "AB123456",
		Phone:          "0999999999",
	})
	if err != nil {
		t.Fatal(err)
	}
	svc := &ShareService{store: st}

	// Without any base URL the employee still has a fixed personal path.
	links, err := svc.Links()
	if err != nil || len(links) != 1 {
		t.Fatalf("links = %+v, err = %v", links, err)
	}
	link := links[0]
	if link.UserID != created.ID || !auth.ValidPortalToken(link.Token) {
		t.Fatalf("unexpected link = %+v", link)
	}
	if link.Path != "/portal/"+link.Token || link.URL != "" {
		t.Fatalf("path/url = %q / %q", link.Path, link.URL)
	}

	// A configured named tunnel provides a stable base URL even when not sharing.
	cfg, err := normalizeTunnelConfig(model.TunnelConfig{
		Mode:       model.TunnelModeNamed,
		NamedToken: "token",
		PublicURL:  "https://portal.example.com/",
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(cfg)
	if err := st.SetMeta(tunnelConfigKey, string(raw)); err != nil {
		t.Fatal(err)
	}
	links, err = svc.Links()
	if err != nil || len(links) != 1 || links[0].URL != "https://portal.example.com/portal/"+link.Token {
		t.Fatalf("named links = %+v, err = %v", links, err)
	}

	// While a quick tunnel is active its link is the base URL in use.
	svc.mu.Lock()
	svc.active = true
	svc.mode = model.TunnelModeQuick
	svc.link = "https://quick.trycloudflare.com/"
	svc.mu.Unlock()
	links, err = svc.Links()
	if err != nil || len(links) != 1 || links[0].URL != "https://quick.trycloudflare.com/portal/"+link.Token {
		t.Fatalf("active quick links = %+v, err = %v", links, err)
	}
}

func TestRegenerateLinkInvalidatesOldTokenAndSessions(t *testing.T) {
	users, _, st, _ := newServices(t)
	created, err := users.Create(UserInput{
		Username:       "luis.gomez",
		FullName:       "Luis Gómez",
		CedulaNumber:   "0908070605",
		PassportNumber: "CD654321",
	})
	if err != nil {
		t.Fatal(err)
	}
	svc := &ShareService{store: st}
	before, err := svc.Links()
	if err != nil || len(before) != 1 {
		t.Fatalf("links = %+v, err = %v", before, err)
	}
	oldToken := before[0].Token

	sessionRaw := "sesion-abierta"
	sessionHash := auth.HashToken(sessionRaw)
	if err := st.CreateSession(created.ID, sessionHash, "csrf", time.Now().Add(time.Hour).Unix(), "127.0.0.1", "test"); err != nil {
		t.Fatal(err)
	}

	updated, err := svc.RegenerateLink(created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Token == oldToken || !auth.ValidPortalToken(updated.Token) {
		t.Fatalf("new token = %q, old = %q", updated.Token, oldToken)
	}
	if updated.Path != "/portal/"+updated.Token {
		t.Fatalf("path = %q", updated.Path)
	}
	if _, err := st.GetPortalAccess(auth.HashToken(oldToken)); err == nil {
		t.Fatal("old token should stop resolving")
	}
	access, err := st.GetPortalAccess(auth.HashToken(updated.Token))
	if err != nil || access.UserID != created.ID {
		t.Fatalf("new token access = %+v, err = %v", access, err)
	}
	if _, err := st.GetSession(sessionHash); err == nil {
		t.Fatal("open sessions should be closed after regenerating the link")
	}
	if _, err := svc.RegenerateLink(99999); err == nil {
		t.Fatal("regenerating an unknown employee should fail")
	}
}
