//go:build !linux

package tunnel

import "os/exec"

func setProcAttrs(cmd *exec.Cmd) {}
