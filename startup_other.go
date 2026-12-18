//go:build !windows

package main

import (
	"fmt"
	"os"
)

func showStartupError(msg string) {
	_, _ = fmt.Fprintln(os.Stderr, msg)
}
