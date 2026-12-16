package app

import (
	"log"
	"os"
	"path/filepath"

	"github.com/Pacho-Chris/gestion-empleados/internal/brand"
)

// ResolveDataDir returns the generic data directory, migrating the legacy
// Hipertronics folder on first launch. If the rename fails it keeps using the
// legacy path so no data is lost.
func ResolveDataDir(configDir string) string {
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
