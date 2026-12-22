package state

import (
	"context"
	"time"
)

// ChangeMessageVisibility sets visible_after for an in-flight message matching receiptHandle.
func (s *SQLiteStore) ChangeMessageVisibility(ctx context.Context, queueName, receiptHandle string, visibilitySec int) error {
	msg, err := s.resolveMessageForReceipt(ctx, queueName, receiptHandle)
	if err != nil {
		return err
	}
	if msg == nil || msg.ReceiptHandle == "" {
		return ErrInvalidReceiptHandle
	}

	hideUntil := time.Now().UTC().Add(time.Duration(visibilitySec) * time.Second).Format(time.RFC3339)
	res, err := s.db.ExecContext(ctx,
		`UPDATE sqs_messages SET visible_after = ? WHERE message_id = ? AND receipt_handle = ?`,
		hideUntil, msg.MessageID, receiptHandle,
	)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrInvalidReceiptHandle
	}
	return nil
}
