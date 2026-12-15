package main

import (
	_ "embed"
	"strings"
)

//go:embed build/config.yml
var buildConfigYAML []byte

// appVersion reads the application version from the Wails build config. This
// keeps build/config.yml as the single source of truth for the version.
func appVersion() string {
	version := parseBuildVersion(buildConfigYAML)
	if version == "" {
		return "0.0.0"
	}
	return version
}

func parseBuildVersion(data []byte) string {
	inInfo := false
	for _, raw := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if raw[0] != ' ' && raw[0] != '\t' {
			inInfo = strings.HasPrefix(line, "info:")
			continue
		}
		if !inInfo || !strings.HasPrefix(line, "version:") {
			continue
		}
		value := strings.TrimSpace(strings.TrimPrefix(line, "version:"))
		if idx := strings.IndexByte(value, '#'); idx >= 0 {
			value = strings.TrimSpace(value[:idx])
		}
		value = strings.Trim(value, `"'`)
		if value != "" {
			return value
		}
	}
	return ""
}
