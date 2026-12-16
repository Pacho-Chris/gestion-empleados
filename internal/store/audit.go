package store

import (
	"time"
)

// --- audit ---

func (s *Store) AddAudit(actorType, action, entity, detail string) error {
	_, err := s.db.Exec(`INSERT INTO audit_events (actor_type, action, entity, detail, created_at)
		VALUES (?, ?, ?, ?, ?)`, actorType, action, entity, detail, time.Now().Unix())
	return err
}
