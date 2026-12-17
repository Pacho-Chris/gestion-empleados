package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
)

// PortalTokenBytes is the entropy of a fixed per-employee portal token.
// Hex encoding produces a 32-character URL-safe suffix.
const PortalTokenBytes = 16

// NewToken returns a URL-safe random token used for session cookies.
func NewToken() (string, error) {
	return randomHex(32)
}

// NewPortalToken returns the fixed token that identifies an employee's
// personal portal link. It carries 128 bits of entropy.
func NewPortalToken() (string, error) {
	return randomHex(PortalTokenBytes)
}

func randomHex(size int) (string, error) {
	if size <= 0 {
		return "", errors.New("invalid token size")
	}
	b := make([]byte, size)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// HashToken hashes a bearer token before it is stored or looked up.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// ValidPortalToken reports whether token has the expected lowercase hex
// format of a generated portal token.
func ValidPortalToken(token string) bool {
	if len(token) != PortalTokenBytes*2 {
		return false
	}
	for i := 0; i < len(token); i++ {
		c := token[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}
