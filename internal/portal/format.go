package portal

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/Pacho-Chris/gestion-empleados/internal/model"
)

var roleMonthNames = []string{
	"Enero", "Febrero", "Marzo", "Abril", "Mayo", "Junio",
	"Julio", "Agosto", "Septiembre", "Octubre", "Noviembre", "Diciembre",
}

func formatRolePeriod(period string) string {
	t, err := time.Parse("2006-01", period)
	if err != nil {
		return period
	}
	return roleMonthNames[t.Month()-1] + " " + strconv.Itoa(t.Year())
}

func roleStatusLabel(status string) string {
	switch status {
	case model.ReviewApproved:
		return "Aprobado"
	case model.ReviewRejected:
		return "Rechazado"
	default:
		return "En revisión"
	}
}

func formatBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for v := n / unit; v >= unit && exp < 3; v /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGT"[exp])
}

func formatDate(value string) string {
	if value == "" {
		return ""
	}
	t, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return value
	}
	return t.Local().Format("02/01/2006 15:04")
}

func formatDay(value string) string {
	if value == "" {
		return ""
	}
	t, err := time.Parse("2006-01-02", value)
	if err != nil {
		return value
	}
	return t.Format("02/01/2006")
}

// shortName returns the first word of a full name, for greetings.
func shortName(value string) string {
	if fields := strings.Fields(value); len(fields) > 0 {
		return fields[0]
	}
	return value
}
