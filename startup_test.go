package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLogStartupErrorCreatesFile(t *testing.T) {
	dir := t.TempDir()
	logStartupError(dir, "no se pudo abrir la base de datos de prueba")
	raw, err := os.ReadFile(filepath.Join(dir, "startup.log"))
	if err != nil {
		t.Fatalf("startup.log was not written: %v", err)
	}
	if !strings.Contains(string(raw), "no se pudo abrir la base de datos de prueba") {
		t.Fatalf("startup.log = %q", string(raw))
	}
}
