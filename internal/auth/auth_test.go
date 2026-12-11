package auth

import (
	"strings"
	"testing"
)

func TestPasswordHashAndVerify(t *testing.T) {
	hash, err := HashPassword("secreto-123")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(hash, "$argon2id$") {
		t.Fatalf("unexpected hash format: %s", hash)
	}
	if !VerifyPassword("secreto-123", hash) {
		t.Fatal("valid password rejected")
	}
	if VerifyPassword("otra", hash) {
		t.Fatal("invalid password accepted")
	}
}

func TestGeneratePassword(t *testing.T) {
	pw, err := GeneratePassword()
	if err != nil {
		t.Fatal(err)
	}
	if len(pw) != 16 {
		t.Fatalf("length = %d, want 16", len(pw))
	}
	other, _ := GeneratePassword()
	if pw == other {
		t.Fatal("passwords should be random")
	}
}

func TestTokensAndLimiter(t *testing.T) {
	token, err := NewToken()
	if err != nil || len(token) != 64 {
		t.Fatalf("token = %q, err = %v", token, err)
	}
	if HashToken(token) == token {
		t.Fatal("token should be stored hashed")
	}

	l := NewLimiter()
	key := "127.0.0.1|demo"
	for i := 0; i < 5; i++ {
		l.Fail(key)
	}
	if l.Allowed(key) {
		t.Fatal("limiter should block after 5 failures")
	}
	l.Reset(key)
	if !l.Allowed(key) {
		t.Fatal("reset should clear the block")
	}
}
