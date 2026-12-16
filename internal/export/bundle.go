package export

import (
	"github.com/xuri/excelize/v2"

	"github.com/Pacho-Chris/gestion-empleados/internal/model"
)

// ExportDocumentLinksRow holds the relative folder paths for one employee.
// They are appended as hyperlink columns to the Empleados sheet; empty paths
// render as "—".
type ExportDocumentLinksRow struct {
	EmployeeID             int64
	Employee               string
	DocumentsPath          string
	DependentDocumentsPath string
	RolesPath              string
}

// ExportWorkbook groups the data for the admin export workbook.
type ExportWorkbook struct {
	Users         []model.User
	Dependents    map[int64][]model.Dependent
	DocumentLinks []ExportDocumentLinksRow
}

// BuildExportXLSX creates the admin export workbook with two sheets:
// "Empleados" (with folder hyperlink columns) and "Cargas".
func BuildExportXLSX(w ExportWorkbook) ([]byte, error) {
	f := excelize.NewFile()
	defer f.Close()

	if err := f.SetSheetName("Sheet1", sheetEmployees); err != nil {
		return nil, err
	}
	if _, err := f.NewSheet(sheetDependents); err != nil {
		return nil, err
	}

	headerStyle, err := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Color: "FFFFFF", Size: 10},
		Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"1F4E78"}},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center", WrapText: true},
	})
	if err != nil {
		return nil, err
	}
	bodyStyle, err := f.NewStyle(&excelize.Style{
		Alignment: &excelize.Alignment{Vertical: "top", WrapText: true},
	})
	if err != nil {
		return nil, err
	}
	linkStyle, err := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Color: "0563C1", Underline: "single"},
	})
	if err != nil {
		return nil, err
	}

	links := make(map[int64]ExportDocumentLinksRow, len(w.DocumentLinks))
	for _, link := range w.DocumentLinks {
		links[link.EmployeeID] = link
	}
	if err := writeEmployeesSheet(f, w.Users, links, headerStyle, bodyStyle, linkStyle); err != nil {
		return nil, err
	}
	if err := writeDependentsSheet(f, w.Users, w.Dependents, headerStyle, bodyStyle); err != nil {
		return nil, err
	}

	f.SetActiveSheet(0)
	buf, err := f.WriteToBuffer()
	if err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func folderLabel(rel string) string {
	if rel == "" {
		return "—"
	}
	return "Abrir carpeta"
}
