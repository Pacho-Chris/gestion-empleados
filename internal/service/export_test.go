package service

import (
	"testing"
)

func TestExportFilename(t *testing.T) {
	if got := exportFilename(" 0102030405 "); got != "0102030405" {
		t.Fatalf("unexpected filename: %q", got)
	}
	if got := exportFilename("Ana Pérez"); got != "ana-perez" {
		t.Fatalf("unexpected filename: %q", got)
	}
	if got := exportFilename("///"); got != "empleado" {
		t.Fatalf("unexpected fallback filename: %q", got)
	}
}
