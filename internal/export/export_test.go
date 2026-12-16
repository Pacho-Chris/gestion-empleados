package export

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/xuri/excelize/v2"

	"github.com/Pacho-Chris/gestion-empleados/internal/model"
)

func TestBuildExportXLSXSheetsAndReferences(t *testing.T) {
	users := []model.User{
		{
			ID: 7, Username: "ana.perez", FullName: "Ana Pérez", CedulaNumber: "0102030405",
			PassportNumber: "AB123", Email: "ana@empresa.com", Position: "Analista",
			Status: model.StatusActive, DependentCount: 1, DocsApproved: 2,
		},
		{
			ID: 9, Username: "luis.gomez", FullName: "Luis Gómez", CedulaNumber: "0908070605",
			Status: model.StatusDisabled, DependentCount: 0,
		},
	}
	workbook := ExportWorkbook{
		Users: users,
		Dependents: map[int64][]model.Dependent{
			7: {{ID: 31, UserID: 7, FullName: "Sofía Pérez", Relationship: model.RelationshipChild, BirthDate: "2018-05-10", Notes: "Sin novedades"}},
		},
		DocumentLinks: []ExportDocumentLinksRow{
			{
				EmployeeID: 7, Employee: "Ana Pérez",
				DocumentsPath:          "empleados/0007 - Ana Pérez/documentos",
				DependentDocumentsPath: "empleados/0007 - Ana Pérez/cargas",
				RolesPath:              "empleados/0007 - Ana Pérez/roles",
			},
			{EmployeeID: 9, Employee: "Luis Gómez"},
		},
	}

	data, err := BuildExportXLSX(workbook)
	if err != nil {
		t.Fatalf("BuildExportXLSX: %v", err)
	}
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("OpenReader: %v", err)
	}
	defer f.Close()

	sheets := f.GetSheetList()
	wantSheets := []string{sheetEmployees, sheetDependents}
	if len(sheets) != len(wantSheets) {
		t.Fatalf("unexpected sheets: %v", sheets)
	}
	for i, want := range wantSheets {
		if sheets[i] != want {
			t.Fatalf("sheet[%d] = %q, want %q", i, sheets[i], want)
		}
	}

	empRows, err := f.GetRows(sheetEmployees)
	if err != nil {
		t.Fatalf("GetRows employees: %v", err)
	}
	if len(empRows) != 3 {
		t.Fatalf("expected 3 rows in employees, got %d", len(empRows))
	}
	if empRows[1][2] != "Ana Pérez" {
		t.Fatalf("unexpected employee row: %v", empRows[1])
	}
	for _, forbidden := range []string{"Estado del portal", "Documentos cargados", "Documentos aprobados", "Documentos pendientes"} {
		for _, h := range empRows[0] {
			if h == forbidden {
				t.Fatalf("portal column %q should not be exported", forbidden)
			}
		}
	}
	headerLen := len(empRows[0])
	if empRows[0][headerLen-3] != "Documentos del empleado" || empRows[0][headerLen-2] != "Documentos de cargas" || empRows[0][headerLen-1] != "Roles" {
		t.Fatalf("unexpected document link headers: %v", empRows[0])
	}
	if empRows[1][headerLen-3] != "Abrir carpeta" || empRows[1][headerLen-2] != "Abrir carpeta" || empRows[1][headerLen-1] != "Abrir carpeta" {
		t.Fatalf("unexpected employee link labels: %v", empRows[1])
	}

	depRows, err := f.GetRows(sheetDependents)
	if err != nil {
		t.Fatalf("GetRows dependents: %v", err)
	}
	if len(depRows) != 2 || depRows[1][0] != "7" || depRows[1][4] != "Sofía Pérez" {
		t.Fatalf("unexpected dependent rows: %v", depRows)
	}

	for col, want := range map[string]string{
		"AH": "empleados/0007 - Ana Pérez/documentos",
		"AI": "empleados/0007 - Ana Pérez/cargas",
		"AJ": "empleados/0007 - Ana Pérez/roles",
	} {
		ok, link, err := f.GetCellHyperLink(sheetEmployees, col+"2")
		if err != nil || !ok || link != want {
			t.Fatalf("hyperlink %s2 = %q, ok=%v, err=%v; want %q", col, link, ok, err, want)
		}
	}
	if empRows[2][headerLen-3] != "—" || empRows[2][headerLen-2] != "—" || empRows[2][headerLen-1] != "—" {
		t.Fatalf("expected empty placeholders for employee without files: %v", empRows[2])
	}
	if ok, _, _ := f.GetCellHyperLink(sheetEmployees, "AH3"); ok {
		t.Fatal("employee without files should not have a hyperlink")
	}
}

func TestBuildExportXLSXWithoutOptionalSheets(t *testing.T) {
	data, err := BuildExportXLSX(ExportWorkbook{
		Users:      []model.User{{ID: 1, FullName: "Sin Cargas"}},
		Dependents: map[int64][]model.Dependent{},
	})
	if err != nil {
		t.Fatalf("BuildExportXLSX: %v", err)
	}
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("OpenReader: %v", err)
	}
	defer f.Close()
	rows, err := f.GetRows(sheetDependents)
	if err != nil {
		t.Fatalf("GetRows: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("expected only header row in %s, got %d rows", sheetDependents, len(rows))
	}
	empRows, err := f.GetRows(sheetEmployees)
	if err != nil || len(empRows) != 2 {
		t.Fatalf("unexpected employee rows: %v, err = %v", empRows, err)
	}
}

func testPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 40, 50))
	for y := 0; y < 50; y++ {
		for x := 0; x < 40; x++ {
			img.Set(x, y, color.RGBA{R: 31, G: 78, B: 120, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("png encode: %v", err)
	}
	return buf.Bytes()
}

const tinyWebP = "UklGRrIBAABXRUJQVlA4TKUBAAAvSsAYAA8w//M///MfeJAkbXvaSG7m8Q3GfYSBJekwQztm/IcZlgwnmWImn2BK7aFmBtnVir6q//8VOkFE/xm4baTIu8c48ArEo6+B3zFKYln3pqClSCKX0begFTAXFOLXHSyF8cCNcZEG4OywuA4KVVfJCiArU7GAgJI8+lJP/OKMT/fBAjevg1cYB7YVkFuWga2lyPi5I0HFy5YTpWIHg0RZpkniRVW9odHAKOwosWuOGdxIyn2OvaCDvhg/we6TwadPBPbqBV58MsLmMJ8yZnOWk8SRz4N+QoyPL+MnamzMvcE1rHNEr91F9GKZPVUcS9w7PhhH36suB9qPeYb/oLk6cuTiJ0wOK3m5h1cKjW6EVZCYMK7dxcKCBdgP9HkKr9gkAO2P8GKZGWVdIAatQa+1IDpt6qyorVwdy01xdW8Jkfk6xjEXmVQQ+HQdFr6OKhIN34dXWq0+0qr6EJSCeeVLH9+gvGTLyqM65PQ44ihzlTXxQKjKbAvshXgir7Lil9w4L2bvMycmjQcqXaMCO6BlY28i+FOLzbfI1vEqxAhotocAAA=="

func testUser() model.User {
	return model.User{
		ID: 1, Username: "ana.perez", FullName: "Ana María Pérez",
		CedulaNumber: "0102030405", PassportNumber: "AB123456",
		Email: "ana@empresa.com", PersonalEmail: "ana@personal.com",
		Phone: "0999999999", BirthDate: "1990-03-15", Gender: "Femenino",
		Nationality: "Ecuatoriana", MaritalStatus: "CASADO/A",
		EducationLevel: "Universitaria", Profession: "Contadora",
		Address: "Av. Siempre Viva 123", City: "Quito",
		EmploymentStatus: "ACTIVO", FunctionalArea: "Finanzas", Position: "Analista contable",
		ManagerName: "Carlos Ruiz", ManagerPhone: "0988888888",
		HireDate: "2020-01-06", WorkPhone: "022222222", OfficeAddress: "Edificio Central",
		Notes: "Sin observaciones", EmergencyName: "Luis Pérez", EmergencyPhone: "0977777777",
		Status: model.StatusActive,
	}
}

func TestBuildFichaPDFVariants(t *testing.T) {
	webpData, err := base64.StdEncoding.DecodeString(tinyWebP)
	if err != nil {
		t.Fatalf("decode webp fixture: %v", err)
	}

	cases := []struct {
		name  string
		photo []byte
	}{
		{"no photo", nil},
		{"png photo", testPNG(t)},
		{"webp photo", webpData},
		{"corrupt photo", []byte("not an image")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			data, err := BuildFichaPDF(testUser(), tc.photo)
			if err != nil {
				t.Fatalf("BuildFichaPDF: %v", err)
			}
			if !bytes.HasPrefix(data, []byte("%PDF")) || len(data) < 1000 {
				t.Fatalf("unexpected PDF output: len=%d prefix=%q", len(data), data[:min(8, len(data))])
			}
		})
	}
}

func TestNormalizePhotoConvertsWebPToPNG(t *testing.T) {
	webpData, err := base64.StdEncoding.DecodeString(tinyWebP)
	if err != nil {
		t.Fatalf("decode webp fixture: %v", err)
	}
	data, ext, ok := normalizePhoto(webpData)
	if !ok || ext != "png" {
		t.Fatalf("expected PNG extension, got ok=%v ext=%q", ok, ext)
	}
	if !bytes.HasPrefix(data, []byte("\x89PNG")) {
		t.Fatalf("expected PNG signature")
	}
}
