package store

import (
	"database/sql"
	"errors"
	"time"
)

// --- sessions ---

func (s *Store) CreateSession(userID int64, tokenHash, csrf string, expiresAt int64, ip, ua string) error {
	_, err := s.db.Exec(`INSERT INTO sessions
		(user_id, token_hash, csrf_token, expires_at, created_at, ip, user_agent)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		userID, tokenHash, csrf, expiresAt, time.Now().Unix(), ip, ua)
	return err
}

func (s *Store) GetSession(tokenHash string) (SessionInfo, error) {
	var info SessionInfo
	now := time.Now().Unix()
	err := s.db.QueryRow(`SELECT se.id, se.user_id, se.csrf_token, u.username, u.full_name
		FROM sessions se
		JOIN users u ON u.id = se.user_id
		WHERE se.token_hash = ? AND se.expires_at > ? AND u.status = 'active'`, tokenHash, now).
		Scan(&info.SessionID, &info.UserID, &info.CSRF, &info.Username, &info.FullName)
	if errors.Is(err, sql.ErrNoRows) {
		return info, ErrNotFound
	}
	return info, err
}

func (s *Store) DeleteSession(tokenHash string) error {
	_, err := s.db.Exec(`DELETE FROM sessions WHERE token_hash = ?`, tokenHash)
	return err
}

func (s *Store) DeleteSessionsForUser(userID int64) error {
	_, err := s.db.Exec(`DELETE FROM sessions WHERE user_id = ?`, userID)
	return err
}

func (s *Store) DeleteAllSessions() error {
	_, err := s.db.Exec(`DELETE FROM sessions`)
	return err
}
