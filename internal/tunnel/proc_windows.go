//go:build windows

package tunnel

import (
	"os/exec"
	"syscall"
)

// createNoWindow prevents cloudflared (a console executable) from opening a
// console window when launched by this GUI application.
const createNoWindow = 0x08000000

// setProcAttrs hides cloudflared's console window on Windows.
func setProcAttrs(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: createNoWindow,
	}
}
