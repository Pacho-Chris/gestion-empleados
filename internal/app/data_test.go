package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Pacho-Chris/gestion-empleados/internal/brand"
)

func TestResolveDataDirMigratesLegacy(t *testing.T) {
	t.Setenv(DataDirEnv, "")
	base := t.TempDir()
	legacy := filepath.Join(base, "hipertronics-usuarios")
	if err := os.MkdirAll(legacy, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacy, "data.db"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	got := ResolveDataDir(base)
	target := filepath.Join(base, brand.DataDir)
	if got != target {
		t.Fatalf("ResolveDataDir = %q, want %q", got, target)
	}
	if _, err := os.Stat(filepath.Join(target, "data.db")); err != nil {
		t.Fatalf("data file was not migrated: %v", err)
	}
	if _, err := os.Stat(legacy); !os.IsNotExist(err) {
		t.Fatalf("legacy directory still exists: %v", err)
	}
}

func TestResolveDataDirPrefersExistingTarget(t *testing.T) {
	t.Setenv(DataDirEnv, "")
	base := t.TempDir()
	target := filepath.Join(base, brand.DataDir)
	legacy := filepath.Join(base, "hipertronics-usuarios")
	for _, dir := range []string{target, legacy} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(target, "new"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacy, "old"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	if got := ResolveDataDir(base); got != target {
		t.Fatalf("ResolveDataDir = %q, want %q", got, target)
	}
	if _, err := os.Stat(filepath.Join(target, "new")); err != nil {
		t.Fatalf("target data missing: %v", err)
	}
}

func TestResolveDataDirWithoutLegacy(t *testing.T) {
	t.Setenv(DataDirEnv, "")
	base := t.TempDir()
	want := filepath.Join(base, brand.DataDir)
	if got := ResolveDataDir(base); got != want {
		t.Fatalf("ResolveDataDir = %q, want %q", got, want)
	}
}

func TestResolveDataDirEnvOverride(t *testing.T) {
	base := t.TempDir()
	custom := filepath.Join(base, "gestion-empleados-dev")
	t.Setenv(DataDirEnv, custom)
	if got := ResolveDataDir(base); got != custom {
		t.Fatalf("ResolveDataDir with override = %q, want %q", got, custom)
	}
}
