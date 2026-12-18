package main

import (
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// failStartup records a fatal startup error, shows it to the user when a
// native dialog is available, and exits. This keeps Windows GUI builds from
// disappearing silently when the database, storage or portal cannot start.
func failStartup(dataDir, format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	logStartupError(dataDir, msg)
	showStartupError(msg)
	os.Exit(1)
}

func logStartupError(dataDir, msg string) {
	line := time.Now().UTC().Format(time.RFC3339) + " " + msg + "\n"
	if dataDir != "" {
		if err := os.MkdirAll(dataDir, 0o700); err == nil {
			if f, openErr := os.OpenFile(filepath.Join(dataDir, "startup.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600); openErr == nil {
				_, _ = f.WriteString(line)
				_ = f.Close()
				return
			}
		}
	}
	_, _ = fmt.Fprint(os.Stderr, line)
}
