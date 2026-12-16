package service

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	"github.com/Pacho-Chris/gestion-empleados/internal/model"
	"github.com/Pacho-Chris/gestion-empleados/internal/store"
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

func TestWriteExportToCreatesBundleWithApprovedFilesOnly(t *testing.T) {
	users, files, st, stg := newServices(t)
	created, err := users.Create(UserInput{
		Username:       "exportuser",
		FullName:       "Ana / Pérez: Test",
		CedulaNumber:   "0102030405",
		PassportNumber: "AB123456",
	})
	if err != nil {
		t.Fatal(err)
	}
	userID := created.User.ID
	jpeg := base64.StdEncoding.EncodeToString([]byte{0xFF, 0xD8, 0xFF, 0xDB, 0x00, 0x01})
	if _, err := files.UploadDocument(userID, "cedula_front", "cedula-1.jpg", jpeg); err != nil {
		t.Fatal(err)
	}
	if _, err := files.UploadDocument(userID, "cedula_front", "cedula-2.jpg", jpeg); err != nil {
		t.Fatal(err)
	}
	pendingStored, pendingHash, pendingSize, err := stg.Save(userID, []byte{0xFF, 0xD8, 0xFF, 0xDB, 0x00, 0x02})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.StageDocument(userID, "cedula_front", pendingStored, "pendiente.jpg", "image/jpeg", pendingHash, pendingSize, "portal", model.ReviewPending); err != nil {
		t.Fatal(err)
	}

	dep, err := st.CreateDependent(userID, store.NewDependent{FullName: "Hija Única", Relationship: model.RelationshipChild, BirthDate: "2015-01-01"})
	if err != nil {
		t.Fatal(err)
	}
	frontStored, frontHash, frontSize, err := stg.Save(userID, []byte{0xFF, 0xD8, 0xFF, 0xDB, 0x00, 0x03})
	if err != nil {
		t.Fatal(err)
	}
	backStored, backHash, backSize, err := stg.Save(userID, []byte{0xFF, 0xD8, 0xFF, 0xDB, 0x00, 0x04})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.StageDependentDocument(userID, dep.ID, store.DependentDocumentInput{
		Type: model.DependentDocCedula,
		Front: store.DependentFileInput{
			StoredName: frontStored, OriginalName: "frente.jpg", Mime: "image/jpeg", SHA256: frontHash, Size: frontSize,
		},
		Back: store.DependentFileInput{
			StoredName: backStored, OriginalName: "reverso.jpg", Mime: "image/jpeg", SHA256: backHash, Size: backSize,
		},
		Source: "admin",
		Status: model.ReviewApproved,
	}); err != nil {
		t.Fatal(err)
	}

	pdf := base64.StdEncoding.EncodeToString([]byte("%PDF-1.4 rol aprobado"))
	if _, err := users.UploadRole(userID, "2026-03", "rol-marzo.pdf", pdf); err != nil {
		t.Fatal(err)
	}
	pendingRoleStored, pendingRoleHash, pendingRoleSize, err := stg.Save(userID, []byte("%PDF-1.4 rol pendiente"))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.SaveRoleUpload(userID, "2026-04", pendingRoleStored, "rol-abril.pdf", "application/pdf", pendingRoleHash, pendingRoleSize); err != nil {
		t.Fatal(err)
	}

	exporter := &ExportService{store: st, storage: stg}
	dest := t.TempDir()
	root, err := exporter.writeExportTo(dest)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(filepath.Base(root), "gestion-empleados-") {
		t.Fatalf("unexpected export folder %q", root)
	}
	empFolder := filepath.Join(root, "empleados", "0001 - Ana Pérez Test")
	if _, err := os.Stat(empFolder); err != nil {
		t.Fatalf("employee folder missing: %v", err)
	}

	xlsxPath := filepath.Join(root, "datos.xlsx")
	book, err := excelize.OpenFile(xlsxPath)
	if err != nil {
		t.Fatalf("open workbook: %v", err)
	}
	defer book.Close()
	if sheets := book.GetSheetList(); len(sheets) != 2 {
		t.Fatalf("unexpected sheets: %v", sheets)
	}

	empRows, err := book.GetRows("Empleados")
	if err != nil || len(empRows) != 2 {
		t.Fatalf("expected one employee row, got %v, err = %v", empRows, err)
	}
	headerLen := len(empRows[0])
	if empRows[0][headerLen-3] != "Documentos del empleado" || empRows[0][headerLen-2] != "Documentos de cargas" || empRows[0][headerLen-1] != "Roles" {
		t.Fatalf("unexpected document link headers: %v", empRows[0])
	}
	links := map[string]string{
		"AH2": "empleados/0001 - Ana Pérez Test/documentos",
		"AI2": "empleados/0001 - Ana Pérez Test/cargas",
		"AJ2": "empleados/0001 - Ana Pérez Test/roles",
	}
	for cell, want := range links {
		ok, link, err := book.GetCellHyperLink("Empleados", cell)
		if err != nil || !ok || link != want {
			t.Fatalf("hyperlink %s = %q, ok=%v, err=%v; want %q", cell, link, ok, err, want)
		}
	}

	checkFiles := func(dir string, want ...string) {
		t.Helper()
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatalf("read %s: %v", dir, err)
		}
		var names []string
		for _, entry := range entries {
			if !entry.IsDir() {
				names = append(names, entry.Name())
			}
		}
		if strings.Join(names, ",") != strings.Join(want, ",") {
			t.Fatalf("files in %s = %v, want %v", dir, names, want)
		}
	}
	checkFiles(filepath.Join(empFolder, "documentos", "cedula_front"), "cedula_front_historial_1.jpg", "cedula_front_vigente.jpg")
	checkFiles(filepath.Join(empFolder, "cargas", "0001 - Hija Única", "cedula"), "cedula_anverso_vigente.jpg", "cedula_reverso_vigente.jpg")
	checkFiles(filepath.Join(empFolder, "roles"), "rol_2026-03.pdf")

	// Pending employee, role and discarded uploads must not create files.
	err = filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		lower := strings.ToLower(path)
		if strings.Contains(lower, "pendiente") || strings.Contains(lower, "abril") || strings.Contains(lower, pendingStored) || strings.Contains(lower, pendingRoleStored) {
			t.Errorf("pending file should not be exported: %s", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
