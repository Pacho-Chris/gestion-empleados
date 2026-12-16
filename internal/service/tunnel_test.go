package service

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/Pacho-Chris/gestion-empleados/internal/model"
	"github.com/Pacho-Chris/gestion-empleados/internal/store"
	"github.com/Pacho-Chris/gestion-empleados/internal/tunnel"
)

func newTunnelService(t *testing.T) (*TunnelService, *store.Store) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	cfg := filepath.Join(dir, "cloudflared-quick.yml")
	if err := os.WriteFile(cfg, []byte("# test\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	tm := tunnel.New(cfg)
	return &TunnelService{store: st, tunnel: tm}, st
}

func TestTunnelSettingsDefaultsAndValidation(t *testing.T) {
	svc, st := newTunnelService(t)

	settings, err := svc.Settings()
	if err != nil {
		t.Fatal(err)
	}
	if settings.Mode != model.TunnelModeQuick || settings.HasToken || settings.PublicURL != "" {
		t.Fatalf("unexpected defaults: %+v", settings)
	}

	if _, err := svc.SaveConfig(model.TunnelConfigInput{
		Mode:       model.TunnelModeNamed,
		NamedToken: "token-123",
		PublicURL:  "http://portal.example.com",
	}); err == nil {
		t.Fatal("non-https URL should be rejected")
	}

	saved, err := svc.SaveConfig(model.TunnelConfigInput{
		Mode:       model.TunnelModeNamed,
		NamedToken: "token-123",
		PublicURL:  "https://portal.example.com/",
	})
	if err != nil {
		t.Fatal(err)
	}
	if saved.Mode != model.TunnelModeNamed || !saved.HasToken || saved.PublicURL != "https://portal.example.com" {
		t.Fatalf("saved settings = %+v", saved)
	}

	raw, ok, err := st.GetMeta(tunnelConfigKey)
	if err != nil || !ok {
		t.Fatalf("tunnel config not stored: ok=%v err=%v", ok, err)
	}
	if got := loadTunnelConfig(st); got.NamedToken != "token-123" {
		t.Fatalf("stored token = %q (raw=%s)", got.NamedToken, raw)
	}

	// An empty token in the form must keep the stored token.
	updated, err := svc.SaveConfig(model.TunnelConfigInput{
		Mode:       model.TunnelModeNamed,
		NamedToken: "",
		PublicURL:  "https://otro.example.com",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !updated.HasToken || updated.PublicURL != "https://otro.example.com" {
		t.Fatalf("updated settings = %+v", updated)
	}
	if got := loadTunnelConfig(st); got.NamedToken != "token-123" {
		t.Fatalf("token should be preserved, got %q", got.NamedToken)
	}

	quick, err := svc.SaveConfig(model.TunnelConfigInput{Mode: model.TunnelModeQuick})
	if err != nil {
		t.Fatal(err)
	}
	if quick.Mode != model.TunnelModeQuick {
		t.Fatalf("mode = %q", quick.Mode)
	}
}

func TestCheckBinaryFindsCloudflaredInPath(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script stub is unix-only")
	}
	svc, _ := newTunnelService(t)
	dir := t.TempDir()
	bin := filepath.Join(dir, "cloudflared")
	script := "#!/bin/sh\necho 'cloudflared version test'\n"
	if err := os.WriteFile(bin, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

	status := svc.settings().Binary
	if !status.Installed {
		t.Fatalf("expected cloudflared installed, got %+v", status)
	}
	if status.Version != "cloudflared version test" {
		t.Fatalf("version = %q", status.Version)
	}
}
