package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/argon2"
)

const (
	argonMemory      = 64 * 1024
	argonIterations  = 3
	argonParallelism = 2
	argonKeyLen      = 32
	argonSaltLen     = 16
)

var b64 = base64.RawStdEncoding

// HashPassword returns an Argon2id encoded hash.
func HashPassword(password string) (string, error) {
	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	sum := argon2.IDKey([]byte(password), salt, argonIterations, argonMemory, argonParallelism, argonKeyLen)
	return fmt.Sprintf("$argon2id$v=19$m=%d,t=%d,p=%d$%s$%s",
		argonMemory, argonIterations, argonParallelism,
		b64.EncodeToString(salt), b64.EncodeToString(sum)), nil
}

// VerifyPassword checks a plaintext password against an encoded Argon2id hash.
func VerifyPassword(password, encoded string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false
	}
	var memory uint32
	var iterations uint32
	var parallelism uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &iterations, &parallelism); err != nil {
		return false
	}
	salt, err := b64.DecodeString(parts[4])
	if err != nil {
		return false
	}
	want, err := b64.DecodeString(parts[5])
	if err != nil {
		return false
	}
	got := argon2.IDKey([]byte(password), salt, iterations, memory, parallelism, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1
}

const (
	MinPasswordLength       = 6
	generatedPasswordLength = 6
	passwordAlphabet        = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
)

// GeneratePassword creates a readable 6-character password using crypto/rand.
func GeneratePassword() (string, error) {
	const length = generatedPasswordLength
	out := make([]byte, length)
	for i := range out {
		n, err := randInt(len(passwordAlphabet))
		if err != nil {
			return "", err
		}
		out[i] = passwordAlphabet[n]
	}
	return string(out), nil
}

// NewToken returns a URL-safe random token.
func NewToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// HashToken hashes a bearer token before it is stored.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func randInt(max int) (int, error) {
	if max <= 0 {
		return 0, errors.New("invalid range")
	}
	b := make([]byte, 4)
	if _, err := rand.Read(b); err != nil {
		return 0, err
	}
	n := int(b[0])<<24 | int(b[1])<<16 | int(b[2])<<8 | int(b[3])
	if n < 0 {
		n = -n
	}
	return n % max, nil
}

type attempt struct {
	count        int
	first        time.Time
	blockedUntil time.Time
}

// Limiter is a small in-memory login throttle.
type Limiter struct {
	mu       sync.Mutex
	attempts map[string]*attempt
}

func NewLimiter() *Limiter {
	return &Limiter{attempts: map[string]*attempt{}}
}

const (
	maxAttempts   = 5
	attemptWindow = 10 * time.Minute
	blockWindow   = 15 * time.Minute
)

// Allowed reports whether the key may attempt a login now.
func (l *Limiter) Allowed(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	a, ok := l.attempts[key]
	if !ok {
		return true
	}
	now := time.Now()
	if now.Before(a.blockedUntil) {
		return false
	}
	if now.Sub(a.first) > attemptWindow {
		delete(l.attempts, key)
		return true
	}
	return true
}

// Fail records a failed attempt and blocks the key when the limit is reached.
func (l *Limiter) Fail(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	a, ok := l.attempts[key]
	if !ok || now.Sub(a.first) > attemptWindow {
		l.attempts[key] = &attempt{count: 1, first: now}
		return
	}
	a.count++
	if a.count >= maxAttempts {
		a.blockedUntil = now.Add(blockWindow)
	}
}

// Reset clears the failures for a key after a successful login.
func (l *Limiter) Reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.attempts, key)
}
