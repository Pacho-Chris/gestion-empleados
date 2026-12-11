package storage

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Storage keeps uploaded files under the application data directory. Files
// are named with random identifiers; the original name only lives in SQLite.
type Storage struct {
	root string
}

func New(root string) (*Storage, error) {
	if err := os.MkdirAll(root, 0o700); err != nil {
		return nil, err
	}
	return &Storage{root: root}, nil
}

func (s *Storage) Root() string { return s.root }

// Save writes data to uploads/<userID>/<random> and returns the stored name,
// its SHA-256 and its size.
func (s *Storage) Save(userID int64, data []byte) (storedName, hash string, size int64, err error) {
	dir := filepath.Join(s.root, fmt.Sprintf("%d", userID))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", "", 0, err
	}

	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", "", 0, err
	}
	storedName = hex.EncodeToString(b)

	sum := sha256.Sum256(data)
	full := filepath.Join(dir, storedName)
	if err := os.WriteFile(full, data, 0o600); err != nil {
		return "", "", 0, err
	}
	return storedName, hex.EncodeToString(sum[:]), int64(len(data)), nil
}

// Read returns the bytes for a stored name, rejecting path traversal.
func (s *Storage) Read(userID int64, storedName string) ([]byte, error) {
	full, err := s.path(userID, storedName)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(full)
}

func (s *Storage) Delete(userID int64, storedName string) error {
	full, err := s.path(userID, storedName)
	if err != nil {
		return err
	}
	err = os.Remove(full)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

func (s *Storage) DeleteUserDir(userID int64) error {
	err := os.RemoveAll(filepath.Join(s.root, fmt.Sprintf("%d", userID)))
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

func (s *Storage) path(userID int64, storedName string) (string, error) {
	if storedName == "" || strings.ContainsAny(storedName, `/\`) || storedName == "." || storedName == ".." {
		return "", fmt.Errorf("invalid stored file name")
	}
	return filepath.Join(s.root, fmt.Sprintf("%d", userID), storedName), nil
}

// SanitizeName keeps a display name safe for headers and the UI.
func SanitizeName(name string) string {
	name = filepath.Base(strings.TrimSpace(name))
	name = strings.ReplaceAll(name, "\x00", "")
	if name == "" || name == "." || name == "/" {
		return "archivo"
	}
	if len(name) > 180 {
		name = name[:180]
	}
	return name
}
