package store

import (
	"database/sql"
	"errors"
	"time"

	"github.com/Pacho-Chris/gestion-empleados/internal/model"
)

// --- notifications ---

func notificationScope(audience string, userID int64) (string, []any) {
	if audience == model.AudienceAdmin {
		return "audience = ? AND user_id IS NULL", []any{audience}
	}
	return "audience = ? AND user_id = ?", []any{audience, userID}
}

// UpsertNotification creates a notification, or updates the latest unread one
// with the same dedupe key instead of creating duplicates.
func (s *Store) UpsertNotification(n model.NewNotification) (model.Notification, error) {
	now := time.Now().Unix()
	var userID any
	if n.Audience == model.AudienceUser {
		userID = n.UserID
	}

	if n.DedupeKey != "" {
		where, args := notificationScope(n.Audience, n.UserID)
		queryArgs := append(append([]any{}, args...), n.DedupeKey)
		var id int64
		err := s.db.QueryRow(`SELECT id FROM notifications WHERE `+where+
			` AND dedupe_key = ? AND read_at = 0 ORDER BY id DESC LIMIT 1`, queryArgs...).Scan(&id)
		if err == nil {
			if _, err := s.db.Exec(`UPDATE notifications SET kind = ?, title = ?, body = ?, link = ?,
				entity_type = ?, entity_id = ?, created_at = ? WHERE id = ?`,
				n.Kind, n.Title, n.Body, n.Link, n.EntityType, n.EntityID, now, id); err != nil {
				return model.Notification{}, err
			}
			return s.GetNotification(id)
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return model.Notification{}, err
		}
	}

	res, err := s.db.Exec(`INSERT INTO notifications
		(audience, user_id, kind, title, body, link, entity_type, entity_id, dedupe_key, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		n.Audience, userID, n.Kind, n.Title, n.Body, n.Link, n.EntityType, n.EntityID, n.DedupeKey, now)
	if err != nil {
		return model.Notification{}, err
	}
	id, _ := res.LastInsertId()
	return s.GetNotification(id)
}

func (s *Store) GetNotification(id int64) (model.Notification, error) {
	row := s.db.QueryRow(`SELECT id, audience, user_id, kind, title, body, link,
		entity_type, entity_id, read_at, created_at FROM notifications WHERE id = ?`, id)
	return scanNotification(row)
}

func (s *Store) ListNotifications(audience string, userID int64, limit int) ([]model.Notification, error) {
	if limit <= 0 {
		limit = 100
	}
	if limit > 200 {
		limit = 200
	}
	where, args := notificationScope(audience, userID)
	args = append(args, limit)
	rows, err := s.db.Query(`SELECT id, audience, user_id, kind, title, body, link,
		entity_type, entity_id, read_at, created_at FROM notifications WHERE `+where+
		` ORDER BY created_at DESC, id DESC LIMIT ?`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]model.Notification, 0)
	for rows.Next() {
		n, err := scanNotification(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, n)
	}
	return items, rows.Err()
}

func (s *Store) UnreadNotificationCount(audience string, userID int64) (int, error) {
	where, args := notificationScope(audience, userID)
	var count int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM notifications WHERE `+where+` AND read_at = 0`, args...).Scan(&count)
	return count, err
}

func (s *Store) MarkNotificationRead(id int64, audience string, userID int64) error {
	where, scopeArgs := notificationScope(audience, userID)
	args := append([]any{time.Now().Unix(), id}, scopeArgs...)
	res, err := s.db.Exec(`UPDATE notifications SET read_at = ? WHERE id = ? AND `+where, args...)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) MarkAllNotificationsRead(audience string, userID int64) error {
	where, args := notificationScope(audience, userID)
	args = append([]any{time.Now().Unix()}, args...)
	_, err := s.db.Exec(`UPDATE notifications SET read_at = ? WHERE read_at = 0 AND `+where, args...)
	return err
}

func (s *Store) CleanupReadNotifications(olderThan time.Time) error {
	_, err := s.db.Exec(`DELETE FROM notifications WHERE read_at > 0 AND read_at < ?`, olderThan.Unix())
	return err
}

func scanNotification(row scanner) (model.Notification, error) {
	var n model.Notification
	var userID sql.NullInt64
	var readAt, createdAt int64
	err := row.Scan(&n.ID, &n.Audience, &userID, &n.Kind, &n.Title, &n.Body, &n.Link,
		&n.EntityType, &n.EntityID, &readAt, &createdAt)
	if errors.Is(err, sql.ErrNoRows) {
		return n, ErrNotFound
	}
	if err != nil {
		return n, err
	}
	if userID.Valid {
		n.UserID = userID.Int64
	}
	n.Read = readAt > 0
	n.CreatedAt = formatTime(createdAt)
	return n, nil
}
