package tunnel

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/Pacho-Chris/gestion-empleados/internal/model"
)

var urlPattern = regexp.MustCompile(`https://[a-z0-9-]+\.trycloudflare\.com`)

// Manager owns the single cloudflared child process while the admin is
// sharing. It supports both quick tunnels and token-based named tunnels.
type Manager struct {
	mu         sync.RWMutex
	status     model.TunnelStatus
	cmd        *exec.Cmd
	stopping   bool
	lastLines  []string
	configPath string
	probeGen   int
}

// New creates a tunnel manager. configPath should point to an empty YAML file
// so a named-tunnel config in ~/.cloudflared does not hijack the quick tunnel.
func New(configPath string) *Manager {
	return &Manager{
		status:     model.TunnelStatus{State: "stopped"},
		configPath: configPath,
	}
}

func (m *Manager) Status() model.TunnelStatus {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.status
}

// Start launches cloudflared in the background. It returns as soon as the
// process is spawned; the public URL is discovered and verified asynchronously.
func (m *Manager) Start(portalURL string, cfg model.TunnelConfig) error {
	m.mu.Lock()
	if m.cmd != nil {
		m.mu.Unlock()
		return nil
	}
	binary, err := exec.LookPath("cloudflared")
	if err != nil {
		m.status = model.TunnelStatus{
			State:   "not_installed",
			Message: "cloudflared no está instalado o no está en el PATH.",
		}
		m.mu.Unlock()
		return err
	}

	mode := strings.ToLower(strings.TrimSpace(cfg.Mode))
	if mode == "" {
		mode = model.TunnelModeQuick
	}
	named := mode == model.TunnelModeNamed
	token := strings.TrimSpace(cfg.NamedToken)
	publicURL := strings.TrimRight(strings.TrimSpace(cfg.PublicURL), "/")
	if named {
		if token == "" {
			m.mu.Unlock()
			return fmt.Errorf("falta el token del túnel nombrado")
		}
		if publicURL == "" {
			m.mu.Unlock()
			return fmt.Errorf("falta la URL pública del túnel nombrado")
		}
	}

	pr, pw, err := os.Pipe()
	if err != nil {
		m.mu.Unlock()
		return err
	}

	var args []string
	if named {
		args = []string{"tunnel", "--no-autoupdate", "run"}
	} else {
		args = []string{"tunnel"}
		if m.configPath != "" {
			args = append(args, "--config", m.configPath)
		}
		args = append(args, "--url", portalURL, "--no-autoupdate")
	}
	cmd := exec.Command(binary, args...)
	setProcAttrs(cmd)
	if named {
		// Passing the token through the environment keeps it out of the
		// process command line shown by ps.
		cmd.Env = append(os.Environ(), "TUNNEL_TOKEN="+token)
	}
	cmd.Stdout = pw
	cmd.Stderr = pw
	if err := cmd.Start(); err != nil {
		pw.Close()
		pr.Close()
		m.status = model.TunnelStatus{State: "error", Message: err.Error(), BinaryPath: binary}
		m.mu.Unlock()
		return err
	}
	pw.Close()

	m.cmd = cmd
	m.stopping = false
	m.lastLines = nil
	m.probeGen++
	gen := m.probeGen
	m.status = model.TunnelStatus{
		State:      "starting",
		Message:    "Conectando con Cloudflare…",
		BinaryPath: binary,
	}
	if named {
		m.status.URL = publicURL
	}
	m.mu.Unlock()

	if named {
		log.Printf("tunnel: named %s", publicURL)
		go m.verify(publicURL, gen)
	}
	go m.scan(pr)
	go m.wait(cmd)
	return nil
}

func (m *Manager) scan(pr *os.File) {
	defer pr.Close()
	scanner := bufio.NewScanner(pr)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		m.mu.Lock()
		m.lastLines = append(m.lastLines, line)
		if len(m.lastLines) > 8 {
			m.lastLines = m.lastLines[len(m.lastLines)-8:]
		}
		if m.status.URL == "" {
			if found := urlPattern.FindString(line); found != "" {
				m.status.URL = found
				m.status.State = "starting"
				m.status.Message = "URL asignada. Comprobando acceso público…"
				m.probeGen++
				gen := m.probeGen
				log.Printf("tunnel: %s", found)
				go m.verify(found, gen)
			}
		}
		m.mu.Unlock()
	}
}

// verify waits until Cloudflare actually serves the tunnel URL and the request
// reaches this portal. This prevents handing out a link before its DNS record
// is alive or when Cloudflare is still returning an error page.
func (m *Manager) verify(url string, gen int) {
	client := &http.Client{Timeout: 5 * time.Second}
	target := strings.TrimRight(url, "/") + "/__health"
	for i := 0; i < 300; i++ {
		m.mu.RLock()
		current, state, currentGen := m.status.URL, m.status.State, m.probeGen
		m.mu.RUnlock()
		if current != url || currentGen != gen || state == "stopped" {
			return
		}
		resp, err := client.Get(target)
		if err == nil {
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 16))
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK && strings.TrimSpace(string(body)) == "ok" {
				m.mu.Lock()
				if m.status.URL == url && m.probeGen == gen {
					m.status.State = "running"
					m.status.Message = "Túnel activo"
				}
				m.mu.Unlock()
				return
			}
		}
		time.Sleep(time.Second)
	}
	m.mu.Lock()
	if m.status.URL == url && m.probeGen == gen {
		m.status.State = "error"
		m.status.Message = "La URL pública no responde todavía. Inténtalo de nuevo en unos segundos."
	}
	m.mu.Unlock()
}

// WaitForReady blocks until the public URL answers or the context expires.
func (m *Manager) WaitForReady(ctx context.Context) (string, error) {
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		st := m.Status()
		switch st.State {
		case "running":
			if st.URL != "" {
				return st.URL, nil
			}
		case "error":
			return "", errors.New(st.Message)
		case "stopped", "not_installed":
			return "", errors.New(st.Message)
		}
		select {
		case <-ctx.Done():
			return "", fmt.Errorf("tiempo de espera agotado esperando la URL de Cloudflare")
		case <-ticker.C:
		}
	}
}

func (m *Manager) wait(cmd *exec.Cmd) {
	_ = cmd.Wait()
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.cmd != cmd {
		return
	}
	m.cmd = nil
	if m.stopping {
		m.status = model.TunnelStatus{State: "stopped", Message: "Túnel detenido."}
		return
	}
	msg := "cloudflared terminó inesperadamente."
	if len(m.lastLines) > 0 {
		msg += " " + m.lastLines[len(m.lastLines)-1]
	}
	m.status = model.TunnelStatus{State: "error", Message: msg}
}

func (m *Manager) Stop() {
	m.mu.Lock()
	cmd := m.cmd
	m.probeGen++
	m.stopping = true
	m.mu.Unlock()

	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
	m.mu.Lock()
	m.cmd = nil
	m.status = model.TunnelStatus{State: "stopped", Message: "Túnel detenido."}
	m.mu.Unlock()
}
