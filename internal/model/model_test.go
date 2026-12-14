package model

import "testing"

func TestIsSingleMaritalStatus(t *testing.T) {
	single := []string{"SOLTERO/A", "soltero/a", " SOLTERA ", "SOLTERO", "SOLTERA/O", "soltero / a"}
	for _, value := range single {
		if !IsSingleMaritalStatus(value) {
			t.Errorf("IsSingleMaritalStatus(%q) = false, want true", value)
		}
	}

	notSingle := []string{"", "CASADO/A", "CASADA", "UNIÓN DE HECHO", "DIVORCIADO/A", "VIUDO/A", "OTRO"}
	for _, value := range notSingle {
		if IsSingleMaritalStatus(value) {
			t.Errorf("IsSingleMaritalStatus(%q) = true, want false", value)
		}
	}
}

func TestMarriageCertificateRequirement(t *testing.T) {
	doc, ok := DocumentByKey("marriage_certificate")
	if !ok {
		t.Fatal("marriage_certificate missing from catalog")
	}
	if !doc.Required || !doc.ExemptIfSingle {
		t.Fatalf("marriage certificate should be conditionally required: %+v", doc)
	}

	single := User{MaritalStatus: "SOLTERO/A"}
	if doc.AppliesTo(single) || doc.IsRequiredFor(single) {
		t.Fatal("single employee should be exempt from marriage certificate")
	}

	married := User{MaritalStatus: "CASADO/A"}
	if !marriedCheck(doc, married) {
		t.Fatal("married employee should require marriage certificate")
	}
}

func marriedCheck(doc DocumentDef, user User) bool {
	return doc.AppliesTo(user) && doc.IsRequiredFor(user)
}
