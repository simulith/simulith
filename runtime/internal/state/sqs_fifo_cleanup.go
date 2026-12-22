package state

import (
	"context"
	"database/sql"
)

func clearFIFOStateForQueue(ctx context.Context, tx *sql.Tx, queueName string) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM sqs_fifo_dedup WHERE queue_name = ?`, queueName); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM sqs_fifo_sequences WHERE queue_name = ?`, queueName); err != nil {
		return err
	}
	return nil
}

func clearAllFIFOState(ctx context.Context, tx *sql.Tx) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM sqs_fifo_dedup`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM sqs_fifo_sequences`); err != nil {
		return err
	}
	return nil
}
