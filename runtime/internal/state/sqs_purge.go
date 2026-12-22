package state

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

const purgeThrottleWindow = 60 * time.Second

// ErrPurgeQueueInProgress is returned when PurgeQueue is called again within the AWS throttle window.
var ErrPurgeQueueInProgress = errors.New("purge queue in progress")

// PurgeQueue deletes all messages in a queue and records the purge time for throttling.
func (s *SQLiteStore) PurgeQueue(ctx context.Context, queueName string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var deletedAt, lastPurgedAt sql.NullString
	err = tx.QueryRowContext(ctx,
		`SELECT deleted_at, last_purged_at FROM sqs_queues WHERE name = ?`, queueName,
	).Scan(&deletedAt, &lastPurgedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrQueueNotFound
	}
	if err != nil {
		return err
	}
	if deletedAt.Valid && deletedAt.String != "" {
		return ErrQueueNotFound
	}
	if lastPurgedAt.Valid && lastPurgedAt.String != "" {
		parsed, parseErr := time.Parse(time.RFC3339, lastPurgedAt.String)
		if parseErr == nil && time.Since(parsed) < purgeThrottleWindow {
			return ErrPurgeQueueInProgress
		}
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM sqs_messages WHERE queue_name = ?`, queueName); err != nil {
		return err
	}
	if err := clearFIFOStateForQueue(ctx, tx, queueName); err != nil {
		return err
	}

	now := time.Now().UTC().Format(time.RFC3339)
	res, err := tx.ExecContext(ctx,
		`UPDATE sqs_queues SET last_purged_at = ? WHERE name = ?`, now, queueName,
	)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrQueueNotFound
	}
	return tx.Commit()
}
