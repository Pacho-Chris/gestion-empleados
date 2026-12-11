package main

import (
	"os"
	"path/filepath"
	"testing"

	"wailsangular/internal/brand"
)

func TestResolveDataDirMigratesLegacy(t *testing.T) {
	base := t.TempDir()
	legacy := filepath.Join(base, "hipertronics-usuarios")
	if err := os.MkdirAll(legacy, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacy, "data.db"), []byte("datos"), 0o600); err != nil {
		t.Fatal(err)
	}

	got := resolveDataDir(base)
	target := filepath.Join(base, brand.DataDir)
	if got != target {
		t.Fatalf("resolveDataDir = %q, want %q", got, target)
	}
	if _, err := os.Stat(legacy); !os.IsNotExist(err) {
		t.Fatalf("legacy directory still exists: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(target, "data.db"))
	if err != nil || string(data) != "datos" {
		t.Fatalf("migrated data = %q, err = %v", data, err)
	}
}

func TestResolveDataDirPrefersExistingTarget(t *testing.T) {
	base := t.TempDir()
	target := filepath.Join(base, brand.DataDir)
	legacy := filepath.Join(base, "hipertronics-usuarios")
	if err := os.MkdirAll(target, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(legacy, 0o700); err != nil {
		t.Fatal(err)
	}
	if got := resolveDataDir(base); got != target {
		t.Fatalf("resolveDataDir = %q, want %q", got, target)
	}
	if _, err := os.Stat(legacy); err != nil {
		t.Fatalf("legacy directory should be left untouched: %v", err)
	}
}

func TestResolveDataDirWithoutLegacy(t *testing.T) {
	base := t.TempDir()
	want := filepath.Join(base, brand.DataDir)
	if got := resolveDataDir(base); got != want {
		t.Fatalf("resolveDataDir = %q, want %q", got, want)
	}
}
