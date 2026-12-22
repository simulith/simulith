package state

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// DeleteQueue removes all messages and marks the queue deleting until the grace window expires.
func (s *SQLiteStore) DeleteQueue(ctx context.Context, queueName string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var deletedAt sql.NullString
	err = tx.QueryRowContext(ctx,
		`SELECT deleted_at FROM sqs_queues WHERE name = ?`, queueName,
	).Scan(&deletedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrQueueNotFound
	}
	if err != nil {
		return err
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM sqs_messages WHERE queue_name = ?`, queueName); err != nil {
		return err
	}
	if err := clearFIFOStateForQueue(ctx, tx, queueName); err != nil {
		return err
	}

	if deletedAt.Valid && deletedAt.String != "" {
		return tx.Commit()
	}

	now := time.Now().UTC().Format(time.RFC3339)
	res, err := tx.ExecContext(ctx,
		`UPDATE sqs_queues SET deleted_at = ? WHERE name = ?`, now, queueName,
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
