package main

import "testing"

func TestParseBuildVersionIgnoresTopLevelVersion(t *testing.T) {
	data := []byte("version: '3'\n\ninfo:\n  productName: \"Demo\"\n  version: \"1.2.3\" # app version\n")
	if got := parseBuildVersion(data); got != "1.2.3" {
		t.Fatalf("parseBuildVersion() = %q, want 1.2.3", got)
	}
}

func TestParseBuildVersionEmpty(t *testing.T) {
	if got := parseBuildVersion([]byte("version: '3'\ninfo:\n  productName: Demo\n")); got != "" {
		t.Fatalf("parseBuildVersion() = %q, want empty", got)
	}
}

func TestAppVersionFromBuildConfig(t *testing.T) {
	if got := appVersion(); got == "" || got == "0.0.0" {
		t.Fatalf("appVersion() = %q, want version from build/config.yml", got)
	}
}
