package service

import (
	"testing"

	"github.com/Pacho-Chris/gestion-empleados/internal/storage"
	"github.com/Pacho-Chris/gestion-empleados/internal/store"
)

func newServices(t *testing.T) (*UserService, *FileService, *store.Store, *storage.Storage) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(dir + "/data.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	stg, err := storage.New(dir + "/uploads")
	if err != nil {
		t.Fatal(err)
	}
	return &UserService{store: st, storage: stg}, &FileService{store: st, storage: stg}, st, stg
}

const importJSON = `{
  "schemaVersion": 1,
  "employees": [
    {
      "identification": "102605946",
      "fullName": "ABRIL BUSTOS ALBA ANDREA",
      "employmentStatus": "ACTIVO",
      "gender": "FEMENINO",
      "birthDate": "1979-01-24",
      "nationality": "ECUATORIANA",
      "educationLevel": "SUPERIOR",
      "profession": "LICENCIADA",
      "mobilePhone": "992222223",
      "personalEmail": "aabril@hotmail.com",
      "address": "PRADO ALTO 2",
      "maritalStatus": "CASADA",
      "emergencyContactName": "HENRY AGUILAR",
      "emergencyContactPhone": "999115543",
      "functionalArea": "ADMINISTRATIVO",
      "position": "ADMINISTRADOR GENERAL",
      "managerName": "HENRY AGUILAR",
      "managerPhone": "999115543",
      "hireDate": "2023-06-01",
      "workEmail": "aabril@hipertronics.us",
      "city": "CUENCA",
      "officeAddress": "Circunvalacion Sur y Subida a Turi",
      "dependents": [
        {
          "fullName": "HIJO UNO",
          "relationship": "Hijo/a",
          "birthDate": "2000-03-22",
          "declaredAge": 26
        },
        {
          "fullName": "HIJO DOS",
          "relationship": "Hijo/a",
          "birthDate": "2005-01-19",
          "declaredAge": 21
        }
      ]
    },
    {
      "identification": "105852818",
      "fullName": "AGUILAR ABRIL ANDREA ESTEFANIA",
      "employmentStatus": "ACTIVO",
      "gender": "FEMENINO",
      "birthDate": "2000-03-22",
      "nationality": "ECUATORIANA",
      "educationLevel": "SUPERIOR",
      "profession": "ABOGADA",
      "mobilePhone": "998121416",
      "personalEmail": "eaguilar@hipertronics.us",
      "address": "QUITO",
      "maritalStatus": "SOLTERA",
      "emergencyContactName": "Mateo Delgado",
      "emergencyContactPhone": "987878393",
      "functionalArea": "ADMINISTRATIVO",
      "position": "JEFE DE ADMINISTRACION",
      "managerName": "HENRY AGUILAR",
      "managerPhone": "999115543",
      "hireDate": "2024-04-01",
      "workPhone": "998121416",
      "workEmail": "eaguilar@hipertronics.us",
      "city": "QUITO",
      "officeAddress": "Av Naciones Unidas y Nunez de Vela"
    }
  ]
}`

func newImportServices(t *testing.T) (*UserService, *ImportService, *store.Store) {
	t.Helper()
	users, _, st, _ := newServices(t)
	return users, &ImportService{store: st}, st
}

func testUser(username, fullName string) store.NewUser {
	return store.NewUser{Username: username, FullName: fullName, PasswordHash: "x"}
}
