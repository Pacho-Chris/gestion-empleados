package tunnel

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/Pacho-Chris/gestion-empleados/internal/model"
)

// CheckBinary inspects the cloudflared binary available in the PATH.
func (m *Manager) CheckBinary() model.TunnelBinaryStatus {
	status := model.TunnelBinaryStatus{}
	path, err := exec.LookPath("cloudflared")
	if err != nil {
		status.Message = "cloudflared no está instalado o no está en el PATH. Instálalo manualmente y vuelve a comprobar."
		return status
	}
	version, err := runVersion(path)
	if err != nil {
		status.Message = "cloudflared no se pudo ejecutar: " + err.Error()
		return status
	}
	status.Installed = true
	status.Path = path
	status.Version = version
	status.Message = "cloudflared disponible."
	return status
}

func runVersion(path string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, path, "--version").CombinedOutput()
	if err != nil {
		return "", err
	}
	line := strings.TrimSpace(string(out))
	if idx := strings.IndexByte(line, '\n'); idx >= 0 {
		line = strings.TrimSpace(line[:idx])
	}
	if line == "" {
		return "", fmt.Errorf("salida vacía de cloudflared --version")
	}
	return line, nil
}
