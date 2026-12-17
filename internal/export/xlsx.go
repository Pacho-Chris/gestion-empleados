// Package export builds downloadable files (Excel workbooks and PDF fichas)
// from the application's data. It never receives or writes portal access tokens.
package export

import (
	"fmt"
	"time"

	"github.com/xuri/excelize/v2"

	"github.com/Pacho-Chris/gestion-empleados/internal/model"
)

const (
	sheetEmployees  = "Empleados"
	sheetDependents = "Cargas"
)

var employeeHeaders = []string{
	"ID", "Usuario", "Nombre completo", "Cédula", "Pasaporte",
	"Correo empresarial", "Correo personal", "Celular personal", "Teléfono casa", "Teléfono trabajo",
	"Fecha de nacimiento", "Género", "Nacionalidad", "Estado civil", "Fecha de matrimonio",
	"Nivel de educación", "Profesión", "Dirección casa", "Ciudad", "Dirección oficina",
	"Carnet CONADIS", "Estatus de empleo", "Área funcional", "Cargo", "Jefe directo",
	"Teléfono del jefe", "Fecha de ingreso", "Contacto de emergencia", "Teléfono de emergencia",
	"Notas", "Cargas familiares", "Creado", "Actualizado",
	"Documentos del empleado", "Documentos de cargas", "Roles",
}

var employeeWidths = []float64{
	6, 18, 30, 15, 15,
	26, 26, 16, 16, 16,
	15, 12, 16, 16, 15,
	20, 22, 32, 14, 32,
	14, 16, 22, 26, 22,
	16, 14, 22, 16,
	32, 12, 20, 20,
	24, 24, 24,
}

var dependentHeaders = []string{
	"EmpleadoID", "Cédula del empleado", "Nombre del empleado", "ID de carga",
	"Nombre completo", "Relación", "Fecha de nacimiento", "Edad", "Notas",
}

var dependentWidths = []float64{11, 15, 30, 11, 30, 18, 15, 8, 32}

func writeEmployeesSheet(f *excelize.File, users []model.User, links map[int64]ExportDocumentLinksRow, headerStyle, bodyStyle, linkStyle int) error {
	rows := make([][]any, 0, len(users)+1)
	header := make([]any, len(employeeHeaders))
	for i, h := range employeeHeaders {
		header[i] = h
	}
	rows = append(rows, header)

	for _, u := range users {
		link := links[u.ID]
		rows = append(rows, []any{
			u.ID, u.Username, u.FullName, u.CedulaNumber, u.PassportNumber,
			u.Email, u.PersonalEmail, u.Phone, u.HomePhone, u.WorkPhone,
			u.BirthDate, u.Gender, u.Nationality, u.MaritalStatus, u.MarriageDate,
			u.EducationLevel, u.Profession, u.Address, u.City, u.OfficeAddress,
			u.ConadisCard, u.EmploymentStatus, u.FunctionalArea, u.Position, u.ManagerName,
			u.ManagerPhone, u.HireDate, u.EmergencyName, u.EmergencyPhone,
			u.Notes, u.DependentCount, u.CreatedAt, u.UpdatedAt,
			folderLabel(link.DocumentsPath), folderLabel(link.DependentDocumentsPath), folderLabel(link.RolesPath),
		})
	}

	if err := writeSheetRows(f, sheetEmployees, rows, headerStyle, bodyStyle); err != nil {
		return err
	}
	applyColumnWidths(f, sheetEmployees, employeeWidths)
	if err := addTable(f, sheetEmployees, "TablaEmpleados", len(employeeHeaders), len(rows)); err != nil {
		return err
	}

	firstLinkCol := len(employeeHeaders) - 2
	for i, u := range users {
		link := links[u.ID]
		paths := []string{link.DocumentsPath, link.DependentDocumentsPath, link.RolesPath}
		for offset, rel := range paths {
			if rel == "" {
				continue
			}
			col, err := excelize.ColumnNumberToName(firstLinkCol + offset)
			if err != nil {
				return err
			}
			cell := fmt.Sprintf("%s%d", col, i+2)
			if err := f.SetCellHyperLink(sheetEmployees, cell, rel, "External"); err != nil {
				return err
			}
			if err := f.SetCellStyle(sheetEmployees, cell, cell, linkStyle); err != nil {
				return err
			}
		}
	}
	return nil
}

func writeDependentsSheet(f *excelize.File, users []model.User, dependents map[int64][]model.Dependent, headerStyle, bodyStyle int) error {
	rows := make([][]any, 0, 1)
	header := make([]any, len(dependentHeaders))
	for i, h := range dependentHeaders {
		header[i] = h
	}
	rows = append(rows, header)

	for _, u := range users {
		for _, d := range dependents[u.ID] {
			rows = append(rows, []any{
				u.ID, u.CedulaNumber, u.FullName, d.ID,
				d.FullName, d.Relationship, d.BirthDate, dependentAge(d), d.Notes,
			})
		}
	}

	if err := writeSheetRows(f, sheetDependents, rows, headerStyle, bodyStyle); err != nil {
		return err
	}
	applyColumnWidths(f, sheetDependents, dependentWidths)
	if len(rows) > 1 {
		return addTable(f, sheetDependents, "TablaCargas", len(dependentHeaders), len(rows))
	}
	return nil
}

func writeSheetRows(f *excelize.File, sheet string, rows [][]any, headerStyle, bodyStyle int) error {
	for i, row := range rows {
		cell, err := excelize.CoordinatesToCellName(1, i+1)
		if err != nil {
			return err
		}
		if err := f.SetSheetRow(sheet, cell, &row); err != nil {
			return err
		}
	}

	lastCol, err := excelize.ColumnNumberToName(len(rows[0]))
	if err != nil {
		return err
	}
	if err := f.SetCellStyle(sheet, "A1", lastCol+"1", headerStyle); err != nil {
		return err
	}
	if err := f.SetRowHeight(sheet, 1, 28); err != nil {
		return err
	}
	if len(rows) > 1 {
		if err := f.SetCellStyle(sheet, "A2", fmt.Sprintf("%s%d", lastCol, len(rows)), bodyStyle); err != nil {
			return err
		}
	}
	return f.SetPanes(sheet, &excelize.Panes{
		Freeze:      true,
		Split:       false,
		XSplit:      0,
		YSplit:      1,
		TopLeftCell: "A2",
		ActivePane:  "bottomLeft",
	})
}

func applyColumnWidths(f *excelize.File, sheet string, widths []float64) {
	for i, width := range widths {
		col, err := excelize.ColumnNumberToName(i + 1)
		if err != nil {
			continue
		}
		_ = f.SetColWidth(sheet, col, col, width)
	}
}

// addTable turns the written range into a native Excel table so the header
// keeps its filter buttons and row stripes.
func addTable(f *excelize.File, sheet, name string, columns, totalRows int) error {
	lastCol, err := excelize.ColumnNumberToName(columns)
	if err != nil {
		return err
	}
	showStripes := true
	return f.AddTable(sheet, &excelize.Table{
		Range:          fmt.Sprintf("A1:%s%d", lastCol, totalRows),
		Name:           name,
		StyleName:      "TableStyleMedium2",
		ShowRowStripes: &showStripes,
	})
}

func dependentAge(d model.Dependent) int {
	if d.BirthDate != "" {
		if birth, err := time.Parse("2006-01-02", d.BirthDate); err == nil {
			now := time.Now()
			age := now.Year() - birth.Year()
			if now.YearDay() < birth.YearDay() {
				age--
			}
			if age < 0 {
				return 0
			}
			return age
		}
	}
	return d.DeclaredAge
}
