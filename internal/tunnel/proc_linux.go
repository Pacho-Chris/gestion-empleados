//go:build linux

package tunnel

import (
	"os/exec"
	"syscall"
)

// setProcAttrs makes cloudflared die with the app and puts it in its own
// process group so a crash does not leave a public tunnel orphaned.
func setProcAttrs(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Setpgid:   true,
		Pdeathsig: syscall.SIGKILL,
	}
}
