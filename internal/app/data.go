package app

import (
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/Pacho-Chris/gestion-empleados/internal/brand"
)

// DataDirEnv overrides the application data directory. wails3 task dev uses
// it to keep development data separate from the installed app.
const DataDirEnv = "GESTION_EMPLEADOS_DATA_DIR"

// ResolveDataDir returns the data directory, migrating the legacy
// Hipertronics folder on first launch. If the rename fails it keeps using the
// legacy path so no data is lost.
func ResolveDataDir(configDir string) string {
	if custom := strings.TrimSpace(os.Getenv(DataDirEnv)); custom != "" {
		if custom == "~" || strings.HasPrefix(custom, "~/") || strings.HasPrefix(custom, `~\`) {
			if home, err := os.UserHomeDir(); err == nil {
				if custom == "~" {
					return home
				}
				return filepath.Join(home, custom[2:])
			}
		}
		return custom
	}
	target := filepath.Join(configDir, brand.DataDir)
	legacy := filepath.Join(configDir, "hipertronics-usuarios")
	if _, err := os.Stat(target); os.IsNotExist(err) {
		if _, legacyErr := os.Stat(legacy); legacyErr == nil {
			if renameErr := os.Rename(legacy, target); renameErr != nil {
				log.Printf("no se pudo migrar %s a %s: %v", legacy, target, renameErr)
				return legacy
			}
			log.Printf("datos migrados de %s a %s", legacy, target)
		}
	}
	return target
}
