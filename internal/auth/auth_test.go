package auth

import (
	"strings"
	"testing"
)

func TestTokens(t *testing.T) {
	token, err := NewToken()
	if err != nil || len(token) != 64 {
		t.Fatalf("token = %q, err = %v", token, err)
	}
	if HashToken(token) == token {
		t.Fatal("token should be stored hashed")
	}

	portal, err := NewPortalToken()
	if err != nil || len(portal) != PortalTokenBytes*2 {
		t.Fatalf("portal token = %q, err = %v", portal, err)
	}
	if !ValidPortalToken(portal) {
		t.Fatalf("generated portal token %q should be valid", portal)
	}
	other, _ := NewPortalToken()
	if portal == other {
		t.Fatal("portal tokens should be random")
	}
}

func TestValidPortalToken(t *testing.T) {
	valid := []string{
		"0123456789abcdef0123456789abcdef",
		"ffffffffffffffffffffffffffffffff",
	}
	for _, token := range valid {
		if !ValidPortalToken(token) {
			t.Errorf("%q should be valid", token)
		}
	}
	invalid := []string{
		"",
		"abc",
		strings.Repeat("g", 32),
		strings.Repeat("A", 32),
		strings.Repeat("a", 31),
		strings.Repeat("a", 33),
		"../../etc/passwd",
	}
	for _, token := range invalid {
		if ValidPortalToken(token) {
			t.Errorf("%q should be invalid", token)
		}
	}
}
