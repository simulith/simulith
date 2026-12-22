package state

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// PutQueue stores queue metadata.
func (s *SQLiteStore) PutQueue(ctx context.Context, name, queueURL string, attributesJSON []byte) error {
	attrs := ""
	if len(attributesJSON) > 0 {
		attrs = string(attributesJSON)
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO sqs_queues (name, queue_url, attributes_json) VALUES (?, ?, ?)`,
		name, queueURL, nullIfEmpty(attrs),
	)
	if err != nil {
		if isUniqueViolation(err) {
			return ErrQueueExists
		}
		return err
	}
	return nil
}

// GetQueue loads queue metadata by name, including queues in the deleting tombstone window.
func (s *SQLiteStore) GetQueue(ctx context.Context, name string) (*StoredQueue, error) {
	if err := s.purgeExpiredDeletingQueues(ctx); err != nil {
		return nil, err
	}

	var url string
	var attrs sql.NullString
	var createdAt string
	var updatedAt sql.NullString
	var deletedAt sql.NullString
	err := s.db.QueryRowContext(ctx,
		`SELECT queue_url, attributes_json, created_at, updated_at, deleted_at FROM sqs_queues WHERE name = ?`, name,
	).Scan(&url, &attrs, &createdAt, &updatedAt, &deletedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrQueueNotFound
	}
	if err != nil {
		return nil, err
	}
	q := &StoredQueue{Name: name, QueueURL: url, CreatedAt: createdAt}
	if updatedAt.Valid {
		q.UpdatedAt = updatedAt.String
	}
	if deletedAt.Valid {
		q.DeletedAt = deletedAt.String
	}
	if attrs.Valid && attrs.String != "" {
		q.Attributes = []byte(attrs.String)
	}
	return q, nil
}

// GetQueueMessageCounts returns approximate message counts for GetQueueAttributes.
func (s *SQLiteStore) GetQueueMessageCounts(ctx context.Context, queueName string) (QueueMessageCounts, error) {
	nowStr := time.Now().UTC().Format(time.RFC3339)
	var counts QueueMessageCounts

	err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM sqs_messages
		 WHERE queue_name = ? AND visible_after <= ?
		   AND (receipt_handle IS NULL OR receipt_handle = '')`,
		queueName, nowStr,
	).Scan(&counts.Available)
	if err != nil {
		return counts, err
	}

	err = s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM sqs_messages
		 WHERE queue_name = ? AND receipt_handle IS NOT NULL AND receipt_handle != ''
		   AND visible_after > ?`,
		queueName, nowStr,
	).Scan(&counts.NotVisible)
	if err != nil {
		return counts, err
	}

	err = s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM sqs_messages
		 WHERE queue_name = ? AND visible_after > ?
		   AND (receipt_handle IS NULL OR receipt_handle = '')
		   AND delay_seconds > 0`,
		queueName, nowStr,
	).Scan(&counts.Delayed)
	return counts, err
}

// QueueExists reports whether a queue name is registered.
func (s *SQLiteStore) QueueExists(ctx context.Context, name string) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx,
		`SELECT 1 FROM sqs_queues WHERE name = ? LIMIT 1`, name,
	).Scan(&n)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}
