package service

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"github.com/Pacho-Chris/gestion-empleados/internal/model"
	"github.com/Pacho-Chris/gestion-empleados/internal/store"
)

const tunnelConfigKey = "tunnel_config"

// loadTunnelConfig reads the saved tunnel selection, defaulting to a quick
// tunnel.
func loadTunnelConfig(st *store.Store) model.TunnelConfig {
	cfg := model.TunnelConfig{Mode: model.TunnelModeQuick}
	raw, ok, err := st.GetMeta(tunnelConfigKey)
	if err != nil || !ok || raw == "" {
		return cfg
	}
	var saved model.TunnelConfig
	if err := json.Unmarshal([]byte(raw), &saved); err != nil {
		return cfg
	}
	cfg = saved
	cfg.Mode = strings.ToLower(strings.TrimSpace(cfg.Mode))
	if cfg.Mode == "" {
		cfg.Mode = model.TunnelModeQuick
	}
	cfg.NamedToken = strings.TrimSpace(cfg.NamedToken)
	cfg.PublicURL = strings.TrimRight(strings.TrimSpace(cfg.PublicURL), "/")
	return cfg
}

func normalizeTunnelConfig(cfg model.TunnelConfig) (model.TunnelConfig, error) {
	cfg.Mode = strings.ToLower(strings.TrimSpace(cfg.Mode))
	if cfg.Mode == "" {
		cfg.Mode = model.TunnelModeQuick
	}
	cfg.NamedToken = strings.TrimSpace(cfg.NamedToken)
	cfg.PublicURL = strings.TrimRight(strings.TrimSpace(cfg.PublicURL), "/")
	switch cfg.Mode {
	case model.TunnelModeQuick:
		return cfg, nil
	case model.TunnelModeNamed:
		if cfg.NamedToken == "" {
			return cfg, fmt.Errorf("indica el token del túnel nombrado")
		}
		if cfg.PublicURL == "" {
			return cfg, fmt.Errorf("indica la URL pública del túnel (por ejemplo https://portal.midominio.com)")
		}
		u, err := url.Parse(cfg.PublicURL)
		if err != nil || u.Scheme != "https" || u.Host == "" {
			return cfg, fmt.Errorf("la URL pública debe ser una dirección https:// válida")
		}
		return cfg, nil
	default:
		return cfg, fmt.Errorf("modo de túnel desconocido: %s", cfg.Mode)
	}
}

// ShareService ties the public link to the lifetime of the cloudflared
// process. Stopping the tunnel removes public access immediately.
