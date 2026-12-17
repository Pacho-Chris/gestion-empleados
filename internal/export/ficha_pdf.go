package export

import (
	"bytes"
	_ "embed"
	"fmt"
	"image/png"
	"net/http"
	"strings"
	"time"
	"unicode"

	"github.com/johnfercher/maroto/v2"
	"github.com/johnfercher/maroto/v2/pkg/components/col"
	"github.com/johnfercher/maroto/v2/pkg/components/image"
	"github.com/johnfercher/maroto/v2/pkg/components/line"
	"github.com/johnfercher/maroto/v2/pkg/components/text"
	"github.com/johnfercher/maroto/v2/pkg/config"
	"github.com/johnfercher/maroto/v2/pkg/consts/align"
	"github.com/johnfercher/maroto/v2/pkg/consts/extension"
	"github.com/johnfercher/maroto/v2/pkg/consts/fontstyle"
	"github.com/johnfercher/maroto/v2/pkg/consts/pagesize"
	"github.com/johnfercher/maroto/v2/pkg/core"
	"github.com/johnfercher/maroto/v2/pkg/fontrepository"
	"github.com/johnfercher/maroto/v2/pkg/props"

	"golang.org/x/image/webp"

	"github.com/Pacho-Chris/gestion-empleados/internal/brand"
	"github.com/Pacho-Chris/gestion-empleados/internal/model"
)

//go:embed fonts/DejaVuSans.ttf
var fontRegular []byte

//go:embed fonts/DejaVuSans-Bold.ttf
var fontBold []byte

const fontFamily = "DejaVuSans"

var (
	colorPrimary = props.Color{Red: 31, Green: 78, Blue: 120}
	colorMuted   = props.Color{Red: 96, Green: 108, Blue: 120}
	colorText    = props.Color{Red: 33, Green: 37, Blue: 41}
	colorWhite   = props.Color{Red: 255, Green: 255, Blue: 255}
)

// BuildFichaPDF renders an employee ficha with personal and employment data
// plus the profile photo. Dependents, documents and portal access links are
// intentionally excluded.
func BuildFichaPDF(user model.User, photo []byte) ([]byte, error) {
	customFonts, err := fontrepository.New().
		AddUTF8FontFromBytes(fontFamily, fontstyle.Normal, fontRegular).
		AddUTF8FontFromBytes(fontFamily, fontstyle.Bold, fontBold).
		Load()
	if err != nil {
		return nil, err
	}

	name := strings.TrimSpace(user.FullName)
	if name == "" {
		name = user.Username
	}

	cfg := config.NewBuilder().
		WithPageSize(pagesize.A4).
		WithLeftMargin(12).
		WithRightMargin(12).
		WithTopMargin(12).
		WithBottomMargin(12).
		WithCustomFonts(customFonts).
		WithDefaultFont(&props.Font{Family: fontFamily, Size: 9, Color: &colorText}).
		WithAuthor(brand.Name, true).
		WithCreator(brand.Name, true).
		WithTitle("Ficha de "+name, true).
		WithCreationDate(time.Now()).
		Build()

	m := maroto.New(cfg)
	addFichaHeader(m, user, name, photo)

	addSection(m, "Datos personales")
	addPair(m, "Cédula", user.CedulaNumber, "Pasaporte", user.PassportNumber)
	addPair(m, "Nacimiento", formatBirthDate(user.BirthDate), "Género", user.Gender)
	addPair(m, "Nacionalidad", user.Nationality, "Estado civil", user.MaritalStatus)
	addPair(m, "Matrimonio", formatISODate(user.MarriageDate), "Nivel de educación", user.EducationLevel)
	addPair(m, "Profesión", user.Profession, "Carnet CONADIS", user.ConadisCard)

	addSection(m, "Contacto personal")
	addPair(m, "Mail empresarial", user.Email, "Mail personal", user.PersonalEmail)
	addPair(m, "Celular personal", user.Phone, "Teléfono casa", user.HomePhone)
	addPair(m, "Ciudad", user.City, "", "")
	addWide(m, "Dirección casa", user.Address)

	addSection(m, "Datos laborales")
	addPair(m, "Estatus", user.EmploymentStatus, "Fecha de ingreso", formatISODate(user.HireDate))
	addPair(m, "Área funcional", user.FunctionalArea, "Cargo", user.Position)
	addPair(m, "Jefe directo", user.ManagerName, "Teléfono del jefe", user.ManagerPhone)
	addPair(m, "Número empresarial", user.WorkPhone, "", "")
	addWide(m, "Dirección oficina", user.OfficeAddress)
	addWide(m, "Notas", user.Notes)

	addSection(m, "Contacto en caso de emergencia")
	addPair(m, "Nombres", user.EmergencyName, "Número", user.EmergencyPhone)

	addFooter(m)

	doc, err := m.Generate()
	if err != nil {
		return nil, err
	}
	return doc.GetBytes(), nil
}

func addFichaHeader(m core.Maroto, user model.User, name string, photo []byte) {
	var photoCol core.Col
	if data, ext, ok := normalizePhoto(photo); ok {
		photoCol = image.NewFromBytesCol(3, data, ext, props.Rect{Center: true, Percent: 100})
	} else {
		photoCol = col.New(3).Add(text.New(initials(user.FullName, user.Username), props.Text{
			Top:   10,
			Size:  28,
			Style: fontstyle.Bold,
			Align: align.Center,
			Color: &colorPrimary,
		}))
	}

	subtitle := strings.TrimSpace(strings.Join(nonEmpty(user.Position, user.FunctionalArea), " · "))
	idLine := "C.I. " + display(user.CedulaNumber)
	if strings.TrimSpace(user.PassportNumber) != "" {
		idLine += " · Pasaporte " + strings.TrimSpace(user.PassportNumber)
	}
	info := col.New(9).Add(
		text.New(name, props.Text{Top: 1, Size: 16, Style: fontstyle.Bold, Color: &colorPrimary}),
		text.New(subtitle, props.Text{Top: 10, Size: 10, Style: fontstyle.Normal, Color: &colorText}),
		text.New(idLine, props.Text{Top: 16, Size: 9, Color: &colorText}),
	)

	m.AddRow(28, photoCol, info)
	m.AddRow(3, col.New(12))
}

func addSection(m core.Maroto, title string) {
	m.AddRow(2, col.New(12))
	m.AddRow(7, col.New(12).WithStyle(&props.Cell{BackgroundColor: &colorPrimary}).Add(
		text.New(strings.ToUpper(title), props.Text{
			Top:   1.8,
			Left:  2,
			Size:  9,
			Style: fontstyle.Bold,
			Color: &colorWhite,
		}),
	))
	m.AddRow(1.5, col.New(12))
}

func addPair(m core.Maroto, label1, value1, label2, value2 string) {
	if strings.TrimSpace(label2) == "" {
		m.AddAutoRow(labelCol(label1), valueCol(3, value1), col.New(6))
		return
	}
	m.AddAutoRow(labelCol(label1), valueCol(3, value1), labelCol(label2), valueCol(3, value2))
}

func addWide(m core.Maroto, label, value string) {
	m.AddAutoRow(labelCol(label), valueCol(9, value))
}

func labelCol(value string) core.Col {
	return col.New(3).Add(text.New(value, props.Text{
		Size:   8,
		Style:  fontstyle.Bold,
		Color:  &colorMuted,
		Bottom: 1.2,
	}))
}

func valueCol(size int, value string) core.Col {
	return col.New(size).Add(text.New(display(value), props.Text{
		Size:   8.5,
		Color:  &colorText,
		Bottom: 1.2,
	}))
}

func addFooter(m core.Maroto) {
	m.AddRow(4, col.New(12))
	m.AddRow(0.2, line.NewCol(12, props.Line{Color: &colorMuted, Thickness: 0.2}))
	m.AddRow(5, col.New(12).Add(text.New(
		fmt.Sprintf("%s · Ficha generada el %s", brand.Name, time.Now().Format("02/01/2006 15:04")),
		props.Text{Top: 1.5, Size: 7.5, Color: &colorMuted},
	)))
}

// normalizePhoto returns bytes Maroto can embed. Profile photos may be WebP,
// which PDF generators do not support directly, so they are re-encoded to PNG.
func normalizePhoto(data []byte) ([]byte, extension.Type, bool) {
	if len(data) == 0 {
		return nil, "", false
	}
	switch http.DetectContentType(data) {
	case "image/jpeg":
		return data, extension.Jpeg, true
	case "image/png":
		return data, extension.Png, true
	case "image/webp":
		img, err := webp.Decode(bytes.NewReader(data))
		if err != nil {
			return nil, "", false
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			return nil, "", false
		}
		return buf.Bytes(), extension.Png, true
	default:
		return nil, "", false
	}
}

func display(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "—"
	}
	return value
}

func nonEmpty(values ...string) []string {
	out := make([]string, 0, len(values))
	for _, v := range values {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}

func formatISODate(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	parsed, err := time.Parse("2006-01-02", value)
	if err != nil {
		return value
	}
	return parsed.Format("02/01/2006")
}

func formatBirthDate(value string) string {
	formatted := formatISODate(value)
	if formatted == "" {
		return ""
	}
	parsed, err := time.Parse("2006-01-02", strings.TrimSpace(value))
	if err != nil {
		return formatted
	}
	now := time.Now()
	age := now.Year() - parsed.Year()
	if now.YearDay() < parsed.YearDay() {
		age--
	}
	if age < 0 {
		age = 0
	}
	return fmt.Sprintf("%s (%d años)", formatted, age)
}

func initials(fullName, username string) string {
	words := strings.Fields(fullName)
	if len(words) >= 2 {
		return strings.ToUpper(string(firstRune(words[0])) + string(firstRune(words[1])))
	}
	if len(words) == 1 {
		runes := []rune(words[0])
		if len(runes) >= 2 {
			return strings.ToUpper(string(runes[:2]))
		}
		return strings.ToUpper(string(runes))
	}
	runes := []rune(strings.TrimSpace(username))
	if len(runes) >= 2 {
		return strings.ToUpper(string(runes[:2]))
	}
	if len(runes) == 1 {
		return strings.ToUpper(string(runes))
	}
	return "?"
}

func firstRune(value string) rune {
	for _, r := range value {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return r
		}
	}
	return '?'
}
