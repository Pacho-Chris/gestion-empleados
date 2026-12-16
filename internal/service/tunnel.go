package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/Pacho-Chris/gestion-empleados/internal/model"
	"github.com/Pacho-Chris/gestion-empleados/internal/portal"
	"github.com/Pacho-Chris/gestion-empleados/internal/store"
	"github.com/Pacho-Chris/gestion-empleados/internal/tunnel"
)

type TunnelService struct {
	store  *store.Store
	tunnel *tunnel.Manager
	portal *portal.Server
	share  *ShareService
}

func NewTunnelService(st *store.Store, tunnelMgr *tunnel.Manager, portalSrv *portal.Server, share *ShareService) *TunnelService {
	return &TunnelService{store: st, tunnel: tunnelMgr, portal: portalSrv, share: share}
}

func (s *TunnelService) settings() model.TunnelSettings {
	cfg := loadTunnelConfig(s.store)
	return model.TunnelSettings{
		Mode:      cfg.Mode,
		PublicURL: cfg.PublicURL,
		HasToken:  cfg.NamedToken != "",
		Binary:    s.tunnel.CheckBinary(),
	}
}

// Settings returns the saved tunnel mode plus the cloudflared binary status.
func (s *TunnelService) Settings() (model.TunnelSettings, error) {
	return s.settings(), nil
}

// SaveConfig normalizes and persists the tunnel selection. An empty token
// keeps the token that was already stored.
func (s *TunnelService) SaveConfig(input model.TunnelConfigInput) (model.TunnelSettings, error) {
	current := loadTunnelConfig(s.store)
	token := strings.TrimSpace(input.NamedToken)
	if token == "" {
		token = current.NamedToken
	}
	cfg, err := normalizeTunnelConfig(model.TunnelConfig{
		Mode:       input.Mode,
		NamedToken: token,
		PublicURL:  input.PublicURL,
	})
	if err != nil {
		return s.settings(), err
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		return s.settings(), err
	}
	if err := s.store.SetMeta(tunnelConfigKey, string(raw)); err != nil {
		return s.settings(), err
	}
	detail := "modo rápido"
	if cfg.Mode == model.TunnelModeNamed {
		detail = "túnel nombrado · " + cfg.PublicURL
	}
	_ = s.store.AddAudit("admin", "settings.tunnel", "settings", detail)
	return s.settings(), nil
}

// TestConfig starts the saved tunnel briefly and verifies the public URL
// reaches the portal. It refuses to run while a share is active.
func (s *TunnelService) TestConfig() (string, error) {
	if st := s.share.State(); st.Active || st.Connecting {
		return "", fmt.Errorf("deja de compartir antes de probar la configuración")
	}
	cfg, err := normalizeTunnelConfig(loadTunnelConfig(s.store))
	if err != nil {
		return "", err
	}
	s.tunnel.Stop()
	if err := s.tunnel.Start(s.portal.URL(), cfg); err != nil {
		return "", err
	}
	defer s.tunnel.Stop()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	link, err := s.tunnel.WaitForReady(ctx)
	if err != nil {
		return "", err
	}
	return strings.TrimRight(link, "/"), nil
}
