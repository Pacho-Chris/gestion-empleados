package importer

import (
	"strings"
	"testing"
)

const sampleHeader = "# DE IDENTIFICACION;APELLIDOS Y NOMBRES ;ESTATUS;GENERO;FECHA DE NACIMIENTO;EDAD;NACIONALIDAD;NIVEL DE EDUCACION;PROFESION;TELEFONO CASA;TELEFONO CELULAR PERSONAL;MAIL PERSONAL;DIRECCION CASA;ESTADO CIVIL;FECHA MATRIMONIO O UNION DE HECHO;HIJOS ;edad ;fecha de nacimiento 1;edad 2;fecha de nacimiento 2;edad 3;fecha de nacimiento 3;edad 4;fecha de nacimiento 4;NÚMERO EN CASO DE EMERGENCIA ;NOMBRES CONTACTO EN CASO DE EMERGENCIA ;CARNET CONADIS;AREA FUNCIONAL;CARGO;JEFE DIRECTO;CONTACTO JEFE DIRECTO;FECHA DE INGRESO;TIEMPO EN LA EMPRESA;NUMERO EMPRESARIAL;MAIL EMPRESARIAL;CIUDAD;DIRECCION OFICINA"

const sampleRow1 = "102605946;ABRIL BUSTOS ALBA ANDREA;ACTIVO;FEMENINO;24/1/1979;47;ECUATORIANA;SUPERIOR ;LICENCIADA;NA;992222223;aabril@hotmail.com;PRADO ALTO 2;CASADA;NA;3;26;22/3/2000;21;19/1/2005;15 AÑOS;6/9/2010;NA;NA;999115543;HENRY AGUILAR;NA;ADMINISTRATIVO;ADMINISTRADOR GENERAL;HENRY AGUILAR;999115543;1/6/2023;3 AÑOS 1 MES;;aabril@hipertronics.us;CUENCA;Circunvalacion Sur ySubida a Turi, Edificio Cardeca Of. 407"

const sampleRow2 = "105852818;AGUILAR ABRIL ANDREA ESTEFANIA;ACTIVO;FEMENINO;22/3/2000;26;ECUATORIANA;SUPERIOR ;ABOGADA;NA;998121416;eaguilar@hipertronics.us ;QUITO;SOLTERA ;NA;0;NA;NA;NA;NA;NA;NA;NA;NA;987878393;Mateo Delgado;NA;ADMINISTRATIVO;JEFE DE ADMINISTRACION;HENRY AGUILAR;999115543;1/4/2024;2 AÑOS 3 MESES;998121416;eaguilar@hipertronics.us;QUITO;Av Naciones Unidas y Nuñez de vela edificio Metropolitan"

func sampleCSV() string {
	return sampleHeader + "\n" + sampleRow1 + "\n" + sampleRow2 + "\n"
}

func TestParseSampleCSV(t *testing.T) {
	preview := Parse([]byte(sampleCSV()))
	if len(preview.Errors) != 0 {
		t.Fatalf("errors = %+v", preview.Errors)
	}
	if len(preview.Warnings) != 1 || !strings.Contains(preview.Warnings[0].Message, "pasaporte pendiente") {
		t.Fatalf("warnings = %+v", preview.Warnings)
	}
	if len(preview.Employees) != 2 {
		t.Fatalf("employees = %d, want 2", len(preview.Employees))
	}

	first := preview.Employees[0]
	if first.FullName != "ABRIL BUSTOS ALBA ANDREA" {
		t.Errorf("full name = %q", first.FullName)
	}
	if first.CedulaNumber != "102605946" || first.Row != 2 {
		t.Errorf("doc/row = %q/%d", first.CedulaNumber, first.Row)
	}
	if first.BirthDate != "1979-01-24" {
		t.Errorf("birth date = %q, want 1979-01-24", first.BirthDate)
	}
	if first.MarriageDate != "" {
		t.Errorf("NA marriage date should be empty, got %q", first.MarriageDate)
	}
	if first.HireDate != "2023-06-01" {
		t.Errorf("hire date = %q", first.HireDate)
	}
	if first.HomePhone != "" {
		t.Errorf("NA home phone should be empty, got %q", first.HomePhone)
	}
	if first.Phone != "992222223" || first.Email != "aabril@hipertronics.us" {
		t.Errorf("phone/email = %q/%q", first.Phone, first.Email)
	}
	if first.Position != "ADMINISTRADOR GENERAL" || first.ManagerName != "HENRY AGUILAR" {
		t.Errorf("work data = %q/%q", first.Position, first.ManagerName)
	}
	if first.City != "CUENCA" || first.OfficeAddress == "" {
		t.Errorf("office data = %q/%q", first.City, first.OfficeAddress)
	}
	if len(first.Dependents) != 3 {
		t.Fatalf("dependents = %d, want 3", len(first.Dependents))
	}
	if first.Dependents[2].BirthDate != "2010-09-06" || first.Dependents[2].DeclaredAge != 15 {
		t.Errorf("child 3 = %+v", first.Dependents[2])
	}

	second := preview.Employees[1]
	if len(second.Dependents) != 0 {
		t.Errorf("second employee dependents = %d", len(second.Dependents))
	}
	if second.PersonalEmail != "eaguilar@hipertronics.us" {
		t.Errorf("personal email should be trimmed, got %q", second.PersonalEmail)
	}
}

func TestParseCommaDelimitedWithBOM(t *testing.T) {
	csv := "\uFEFF# DE IDENTIFICACION,APELLIDOS Y NOMBRES,HIJOS\n0102030405,PEREZ JUAN,0\n"
	preview := Parse([]byte(csv))
	if len(preview.Errors) != 0 {
		t.Fatalf("errors = %+v", preview.Errors)
	}
	if len(preview.Employees) != 1 || preview.Employees[0].FullName != "PEREZ JUAN" {
		t.Fatalf("employees = %+v", preview.Employees)
	}
}

func TestParseDuplicateDocNumber(t *testing.T) {
	csv := "IDENTIFICACION;APELLIDOS Y NOMBRES\n1;UNO\n1;DOS\n"
	preview := Parse([]byte(csv))
	if len(preview.Errors) != 1 {
		t.Fatalf("errors = %+v", preview.Errors)
	}
	if len(preview.Employees) != 1 {
		t.Fatalf("employees = %d, want 1", len(preview.Employees))
	}
}

func TestParseMissingHeader(t *testing.T) {
	preview := Parse([]byte("FOO;BAR\n1;2\n"))
	if len(preview.Errors) == 0 {
		t.Fatal("expected missing header errors")
	}
}

func TestParseInvalidDate(t *testing.T) {
	csv := "IDENTIFICACION;APELLIDOS Y NOMBRES;FECHA DE NACIMIENTO\n1;UNO;32/13/1990\n"
	preview := Parse([]byte(csv))
	if len(preview.Errors) != 1 || preview.Errors[0].Row != 2 {
		t.Fatalf("errors = %+v", preview.Errors)
	}
}

func TestParseChildrenCountWarning(t *testing.T) {
	csv := "IDENTIFICACION;APELLIDOS Y NOMBRES;HIJOS;edad ;fecha de nacimiento 1\n1;UNO;3;10;1/1/2015\n"
	preview := Parse([]byte(csv))
	if len(preview.Errors) != 0 {
		t.Fatalf("errors = %+v", preview.Errors)
	}
	if len(preview.Warnings) != 2 {
		t.Fatalf("warnings = %+v", preview.Warnings)
	}
	foundCount := false
	for _, warning := range preview.Warnings {
		if strings.Contains(warning.Message, "HIJOS indica 3") {
			foundCount = true
		}
	}
	if !foundCount {
		t.Fatalf("missing children count warning: %+v", preview.Warnings)
	}
}
