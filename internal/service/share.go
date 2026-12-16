package service

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/Pacho-Chris/gestion-empleados/internal/model"
	"github.com/Pacho-Chris/gestion-empleados/internal/portal"
	"github.com/Pacho-Chris/gestion-empleados/internal/store"
	"github.com/Pacho-Chris/gestion-empleados/internal/tunnel"
)

type ShareService struct {
	store  *store.Store
	tunnel *tunnel.Manager
	portal *portal.Server

	notify func(model.ShareState)

	opMu sync.Mutex

	mu         sync.RWMutex
	active     bool
	connecting bool
	mode       string
	link       string
	createdAt  time.Time
	expiresAt  time.Time
	timer      *time.Timer
	lastErr    string
	runID      int
}

func NewShareService(st *store.Store, tunnelMgr *tunnel.Manager, portalSrv *portal.Server, notify func(model.ShareState)) *ShareService {
	return &ShareService{store: st, tunnel: tunnelMgr, portal: portalSrv, notify: notify}
}

func (s *ShareService) emit() {
	if s.notify == nil {
		return
	}
	s.notify(s.State())
}

func (s *ShareService) State() model.ShareState {
	s.mu.RLock()
	defer s.mu.RUnlock()
	mode := s.mode
	if mode == "" {
		mode = model.TunnelModeQuick
	}
	if s.active && s.link != "" {
		shareState := model.ShareState{
			Active:    true,
			Mode:      mode,
			Link:      s.link,
			CreatedAt: s.createdAt.UTC().Format(time.RFC3339),
			ExpiresAt: s.expiresAt.UTC().Format(time.RFC3339),
		}

		return shareState
	}

	shareState := model.ShareState{
		Connecting: s.connecting,
		Mode:       mode,
		Error:      s.lastErr,
	}
	return shareState
}

func (s *ShareService) Create(ttlHours int) (model.ShareState, error) {
	s.opMu.Lock()
	s.mu.RLock()
	busy := s.active || s.connecting
	s.mu.RUnlock()
	if busy {
		s.opMu.Unlock()
		return model.ShareState{}, fmt.Errorf("ya hay un enlace generándose o activo")
	}
	if ttlHours <= 0 {
		ttlHours = model.DefaultShareTTLHours
	}
	if ttlHours > model.MaxShareTTLHours {
		ttlHours = model.MaxShareTTLHours
	}
	cfg, err := normalizeTunnelConfig(loadTunnelConfig(s.store))
	if err != nil {
		s.opMu.Unlock()
		return model.ShareState{}, err
	}

	s.mu.Lock()
	s.connecting = true
	s.mode = cfg.Mode
	s.link = ""
	s.lastErr = ""
	s.runID++
	runID := s.runID
	s.mu.Unlock()
	s.opMu.Unlock()

	s.emit()

	s.portal.SetSharing(false)
	_ = s.store.DeleteAllSessions()
	s.tunnel.Stop()

	if err := s.tunnel.Start(s.portal.URL(), cfg); err != nil {
		s.mu.Lock()
		s.connecting = false
		s.lastErr = err.Error()
		s.mu.Unlock()

		s.emit()
		return model.ShareState{}, err
	}

	go s.finishConnect(runID, ttlHours)
	return s.State(), nil
}

func (s *ShareService) finishConnect(runID, ttlHours int) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	link, err := s.tunnel.WaitForReady(ctx)

	s.opMu.Lock()
	defer s.opMu.Unlock()

	s.mu.Lock()
	if s.runID != runID || !s.connecting {
		s.mu.Unlock()
		return
	}
	if err != nil {
		s.connecting = false
		s.lastErr = err.Error()
		s.mu.Unlock()
		s.tunnel.Stop()
		s.portal.SetSharing(false)
		s.emit()
		return
	}

	now := time.Now()
	expires := now.Add(time.Duration(ttlHours) * time.Hour)
	s.active = true
	s.connecting = false
	s.link = strings.TrimRight(link, "/")
	s.createdAt = now
	s.expiresAt = expires
	s.lastErr = ""
	s.timer = time.AfterFunc(expires.Sub(now), func() {
		_ = s.StopSharing()
		_ = s.store.AddAudit("system", "share.expire", "share", "Caducidad automática")
	})
	s.mu.Unlock()

	s.portal.SetSharing(true)
	s.emit()
	_ = s.store.AddAudit("admin", "share.start", "share", fmt.Sprintf("%d h", ttlHours))
}

func (s *ShareService) StopSharing() error {
	s.opMu.Lock()
	defer s.opMu.Unlock()

	s.mu.Lock()
	wasActive := s.active || s.connecting
	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
	s.runID++
	s.active = false
	s.connecting = false
	s.mode = ""
	s.link = ""
	s.createdAt = time.Time{}
	s.expiresAt = time.Time{}
	s.lastErr = ""
	s.mu.Unlock()

	s.portal.SetSharing(false)
	_ = s.store.DeleteAllSessions()
	s.tunnel.Stop()

	s.emit()
	if wasActive {
		_ = s.store.AddAudit("admin", "share.stop", "share", "Dejar de compartir")
	}
	return nil
}

// TunnelService exposes cloudflared binary management and tunnel selection to
// the admin UI.
