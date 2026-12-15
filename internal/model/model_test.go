package model

import (
	"strings"
	"testing"
)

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

func TestIdentityDocumentsAcceptScannedPDFOrImage(t *testing.T) {
	for _, key := range []string{"cedula_front", "cedula_back", "passport"} {
		doc, ok := DocumentByKey(key)
		if !ok {
			t.Fatalf("%s missing from catalog", key)
		}
		if doc.Capture != CaptureDocument {
			t.Errorf("%s should keep camera capture: %q", key, doc.Capture)
		}
		if !strings.Contains(doc.Accept, ".pdf") || !strings.Contains(doc.Accept, "image/*") {
			t.Errorf("%s accept = %q, want scanned PDF and image support", key, doc.Accept)
		}
		hasPDF, hasJPG := false, false
		for _, mime := range doc.MimeTypes {
			if mime == "application/pdf" {
				hasPDF = true
			}
			if mime == "image/jpeg" {
				hasJPG = true
			}
		}
		if !hasPDF || !hasJPG {
			t.Errorf("%s mime types = %v, want PDF and images", key, doc.MimeTypes)
		}
		if doc.MaxSize != MaxPdfDocumentSize {
			t.Errorf("%s max size = %d, want %d", key, doc.MaxSize, MaxPdfDocumentSize)
		}
	}
}
