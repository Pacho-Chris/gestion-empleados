package model

// CaptureMode tells the portal which camera guide to show for a document.
type CaptureMode string

const (
	CaptureDocument CaptureMode = "document" // rectangular guide, rear camera
	CaptureFace     CaptureMode = "face"     // oval guide, front camera
	CaptureFile     CaptureMode = "file"     // no live preview, only pick a file
)

// DocumentDef defines one uploadable document. Adding a new document to the
// system is a single entry in DocumentCatalog: the admin ficha, the portal and
// the API validation all read from this list.
type DocumentDef struct {
	Key            string
	Label          string
	Hint           string
	Required       bool
	ExemptIfSingle bool
	Capture        CaptureMode
	Accept         string
	MimeTypes      []string
	MaxSize        int64
}

// AppliesTo reports whether the document is relevant to the given employee.
func (d DocumentDef) AppliesTo(user User) bool {
	return !(d.ExemptIfSingle && IsSingleMaritalStatus(user.MaritalStatus))
}

// IsRequiredFor reports whether the employee must have this document approved.
func (d DocumentDef) IsRequiredFor(user User) bool {
	return d.Required && d.AppliesTo(user)
}

var imageAccept = "image/*"
var imageMimes = []string{"image/jpeg", "image/png", "image/webp"}
var scanAccept = imageAccept + ",.pdf,application/pdf"
var scanMimes = append(append([]string{}, imageMimes...), "application/pdf")

// DocumentCatalog is the single source of truth for employee documents.
var DocumentCatalog = []DocumentDef{
	{
		Key:       "cedula_front",
		Label:     "Cédula — anverso",
		Hint:      "Toma una foto o sube un archivo escaneado (PDF o imagen) del anverso.",
		Required:  true,
		Capture:   CaptureDocument,
		Accept:    scanAccept,
		MimeTypes: scanMimes,
		MaxSize:   MaxPdfDocumentSize,
	},
	{
		Key:       "cedula_back",
		Label:     "Cédula — reverso",
		Hint:      "Toma una foto o sube un archivo escaneado (PDF o imagen) del reverso.",
		Required:  true,
		Capture:   CaptureDocument,
		Accept:    scanAccept,
		MimeTypes: scanMimes,
		MaxSize:   MaxPdfDocumentSize,
	},
	{
		Key:       "passport",
		Label:     "Pasaporte",
		Hint:      "Toma una foto o sube un archivo escaneado (PDF o imagen) de la página de datos.",
		Required:  true,
		Capture:   CaptureDocument,
		Accept:    scanAccept,
		MimeTypes: scanMimes,
		MaxSize:   MaxPdfDocumentSize,
	},
	{
		Key:       "profile_photo",
		Label:     "Foto de perfil",
		Hint:      "Centra tu rostro dentro del recuadro, con buena luz.",
		Required:  true,
		Capture:   CaptureFace,
		Accept:    imageAccept,
		MimeTypes: imageMimes,
		MaxSize:   MaxImageDocumentSize,
	},
	{
		Key:            "marriage_certificate",
		Label:          "Acta de matrimonio",
		Hint:           "Sube el acta de matrimonio en PDF (máximo 15 MB).",
		Required:       true,
		ExemptIfSingle: true,
		Capture:        CaptureFile,
		Accept:         ".pdf,application/pdf",
		MimeTypes:      []string{"application/pdf"},
		MaxSize:        MaxPdfDocumentSize,
	},
	{
		Key:       "cv",
		Label:     "Curriculum vitae (CV)",
		Hint:      "Sube tu currículum vitae en PDF (máximo 15 MB).",
		Required:  true,
		Capture:   CaptureFile,
		Accept:    ".pdf,application/pdf",
		MimeTypes: []string{"application/pdf"},
		MaxSize:   MaxPdfDocumentSize,
	},
	{
		Key:       "utility_bill",
		Label:     "Planilla de luz (servicio básico)",
		Hint:      "Sube la planilla de luz o servicio básico en PDF (máximo 15 MB).",
		Required:  true,
		Capture:   CaptureFile,
		Accept:    ".pdf,application/pdf",
		MimeTypes: []string{"application/pdf"},
		MaxSize:   MaxPdfDocumentSize,
	},
}

// FieldKind is the input type used to render and validate a portal field.
type FieldKind string

const (
	FieldText   FieldKind = "text"
	FieldEmail  FieldKind = "email"
	FieldTel    FieldKind = "tel"
	FieldSelect FieldKind = "select"
)

// FieldGroup groups editable fields in the portal form.
type FieldGroup string

const (
	GroupContact   FieldGroup = "contact"
	GroupPersonal  FieldGroup = "personal"
	GroupEmergency FieldGroup = "emergency"
)

// FieldDef defines a user field that the admin may allow the employee to edit
// from the portal. Identity and employment data are intentionally absent.
type FieldDef struct {
	Key     string
	Label   string
	Group   FieldGroup
	Kind    FieldKind
	Options []string
	MaxLen  int
}

// EditableFieldCatalog lists the fields employees can edit when enabled.
var EditableFieldCatalog = []FieldDef{
	{Key: "PersonalEmail", Label: "Mail personal", Group: GroupContact, Kind: FieldEmail, MaxLen: 120},
	{Key: "Phone", Label: "Celular personal", Group: GroupContact, Kind: FieldTel, MaxLen: 30},
	{Key: "HomePhone", Label: "Teléfono casa", Group: GroupContact, Kind: FieldTel, MaxLen: 30},
	{Key: "Address", Label: "Dirección casa", Group: GroupContact, Kind: FieldText, MaxLen: 240},
	{Key: "City", Label: "Ciudad", Group: GroupContact, Kind: FieldText, MaxLen: 80},
	{Key: "MaritalStatus", Label: "Estado civil", Group: GroupPersonal, Kind: FieldSelect, Options: []string{
		"SOLTERO/A", "CASADO/A", "DIVORCIADO/A", "VIUDO/A", "UNIÓN DE HECHO", "OTRO",
	}},
	{Key: "Profession", Label: "Profesión", Group: GroupPersonal, Kind: FieldText, MaxLen: 100},
	{Key: "EducationLevel", Label: "Nivel de educación", Group: GroupPersonal, Kind: FieldText, MaxLen: 100},
	{Key: "EmergencyName", Label: "Contacto de emergencia", Group: GroupEmergency, Kind: FieldText, MaxLen: 160},
	{Key: "EmergencyPhone", Label: "Número de emergencia", Group: GroupEmergency, Kind: FieldTel, MaxLen: 30},
}

// Review statuses for an uploaded document.
const (
	ReviewPending  = "pending"
	ReviewApproved = "approved"
	ReviewRejected = "rejected"
)

// PortalPolicy is the admin-configured visibility/edition policy for the
// employee portal. It is stored as JSON in app_meta.
type PortalPolicy struct {
	EditableFields  []string
	VisibleDocs     []string
	AllowUploadDocs []string
	UpdatedAt       string
}

// Catalog exposes both catalogs to the admin UI through a Wails binding.
type Catalog struct {
	Documents []DocumentDef
	Fields    []FieldDef
}

// DocumentByKey finds a catalog document.
func DocumentByKey(key string) (DocumentDef, bool) {
	for _, doc := range DocumentCatalog {
		if doc.Key == key {
			return doc, true
		}
	}
	return DocumentDef{}, false
}

// FieldByKey finds a catalog field.
func FieldByKey(key string) (FieldDef, bool) {
	for _, field := range EditableFieldCatalog {
		if field.Key == key {
			return field, true
		}
	}
	return FieldDef{}, false
}

// DefaultPortalPolicy enables every editable field and shows every required
// document (optional documents start hidden until enabled). Every document
// allows choosing a file by default except camera-only face documents.
func DefaultPortalPolicy() PortalPolicy {
	fields := make([]string, 0, len(EditableFieldCatalog))
	for _, field := range EditableFieldCatalog {
		fields = append(fields, field.Key)
	}
	docs := make([]string, 0, len(DocumentCatalog))
	uploads := make([]string, 0, len(DocumentCatalog))
	for _, doc := range DocumentCatalog {
		if doc.Capture != CaptureFace {
			uploads = append(uploads, doc.Key)
		}
		if doc.Required {
			docs = append(docs, doc.Key)
		}
	}
	return PortalPolicy{EditableFields: fields, VisibleDocs: docs, AllowUploadDocs: uploads}
}

// NormalizePortalPolicy drops unknown keys and always keeps required documents
// visible. It returns the sanitized policy.
func NormalizePortalPolicy(policy PortalPolicy) PortalPolicy {
	// Policies saved before AllowUploadDocs existed must keep the previous
	// behaviour (file upload allowed) instead of silently becoming live-only.
	if policy.AllowUploadDocs == nil {
		policy.AllowUploadDocs = make([]string, 0, len(DocumentCatalog))
		for _, doc := range DocumentCatalog {
			if doc.Capture != CaptureFace {
				policy.AllowUploadDocs = append(policy.AllowUploadDocs, doc.Key)
			}
		}
	}
	fields := make([]string, 0, len(policy.EditableFields))
	seenFields := map[string]bool{}
	for _, key := range policy.EditableFields {
		if seenFields[key] {
			continue
		}
		if _, ok := FieldByKey(key); !ok {
			continue
		}
		seenFields[key] = true
		fields = append(fields, key)
	}
	docs := make([]string, 0, len(policy.VisibleDocs))
	seenDocs := map[string]bool{}
	for _, key := range policy.VisibleDocs {
		if _, ok := DocumentByKey(key); !ok || seenDocs[key] {
			continue
		}
		seenDocs[key] = true
		docs = append(docs, key)
	}
	for _, doc := range DocumentCatalog {
		if doc.Required && !seenDocs[doc.Key] {
			seenDocs[doc.Key] = true
			docs = append(docs, doc.Key)
		}
	}
	uploads := make([]string, 0, len(policy.AllowUploadDocs))
	seenUploads := map[string]bool{}
	for _, key := range policy.AllowUploadDocs {
		doc, ok := DocumentByKey(key)
		if !ok || seenUploads[key] || !seenDocs[key] {
			continue
		}
		if doc.Capture == CaptureFile || doc.Capture == CaptureFace {
			continue // file-only documents are uploads; face documents are camera-only
		}
		seenUploads[key] = true
		uploads = append(uploads, key)
	}
	return PortalPolicy{
		EditableFields:  fields,
		VisibleDocs:     docs,
		AllowUploadDocs: uploads,
		UpdatedAt:       policy.UpdatedAt,
	}
}

// AllowsField reports whether the policy lets the employee edit a field.
func (p PortalPolicy) AllowsField(key string) bool {
	for _, allowed := range p.EditableFields {
		if allowed == key {
			return true
		}
	}
	return false
}

// ShowsDocument reports whether the policy exposes a document in the portal.
func (p PortalPolicy) ShowsDocument(key string) bool {
	for _, visible := range p.VisibleDocs {
		if visible == key {
			return true
		}
	}
	return false
}

// AllowsUpload reports whether the employee may choose a file for a document.
// File-only documents always allow it (they have no camera option).
func (p PortalPolicy) AllowsUpload(key string) bool {
	doc, ok := DocumentByKey(key)
	if !ok {
		return false
	}
	if doc.Capture == CaptureFile {
		return true
	}
	if doc.Capture == CaptureFace {
		return false
	}
	for _, allowed := range p.AllowUploadDocs {
		if allowed == key {
			return true
		}
	}
	return false
}
