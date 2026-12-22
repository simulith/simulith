package state

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"time"
)

const fifoDedupWindow = 5 * time.Minute

// PutFIFOMessage stores a FIFO message, applying deduplication within the AWS 5-minute window.
func (s *SQLiteStore) PutFIFOMessage(ctx context.Context, msg StoredMessage, deduplicationID string) (messageID, sequenceNumber string, deduplicated bool, err error) {
	if msg.MessageGroupID == "" {
		return "", "", false, fmt.Errorf("message group id is required")
	}
	if deduplicationID == "" {
		return "", "", false, fmt.Errorf("deduplication id is required")
	}

	now := time.Now().UTC()
	nowStr := now.Format(time.RFC3339)
	expiresAt := now.Add(fifoDedupWindow).Format(time.RFC3339)

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", "", false, err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `DELETE FROM sqs_fifo_dedup WHERE expires_at <= ?`, nowStr); err != nil {
		return "", "", false, err
	}

	var existingID, existingSeq sql.NullString
	err = tx.QueryRowContext(ctx,
		`SELECT message_id, sequence_number FROM sqs_fifo_dedup
		 WHERE queue_name = ? AND deduplication_id = ? AND expires_at > ?`,
		msg.QueueName, deduplicationID, nowStr,
	).Scan(&existingID, &existingSeq)
	if err == nil && existingID.Valid {
		return existingID.String, existingSeq.String, true, nil
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", "", false, err
	}

	var nextSeq int64
	err = tx.QueryRowContext(ctx,
		`INSERT INTO sqs_fifo_sequences (queue_name, message_group_id, next_seq)
		 VALUES (?, ?, 1)
		 ON CONFLICT(queue_name, message_group_id) DO UPDATE SET next_seq = next_seq + 1
		 RETURNING next_seq`,
		msg.QueueName, msg.MessageGroupID,
	).Scan(&nextSeq)
	if err != nil {
		return "", "", false, err
	}
	sequenceNumber = strconv.FormatInt(nextSeq, 10)
	messageID = msg.MessageID
	msg.SequenceNumber = sequenceNumber
	msg.DeduplicationID = deduplicationID

	attrs := ""
	if len(msg.Attributes) > 0 {
		attrs = string(msg.Attributes)
	}
	visibleAfter := msg.VisibleAfter
	if visibleAfter == "" {
		visibleAfter = nowStr
	}

	_, err = tx.ExecContext(ctx,
		`INSERT INTO sqs_messages (message_id, queue_name, body, attributes_json, md5_body, delay_seconds, visible_after,
		 message_group_id, sequence_number, deduplication_id)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		msg.MessageID, msg.QueueName, msg.Body, nullIfEmpty(attrs), msg.MD5Body, msg.DelaySeconds, visibleAfter,
		msg.MessageGroupID, msg.SequenceNumber, msg.DeduplicationID,
	)
	if err != nil {
		return "", "", false, err
	}

	_, err = tx.ExecContext(ctx,
		`INSERT INTO sqs_fifo_dedup (queue_name, deduplication_id, message_id, sequence_number, expires_at)
		 VALUES (?, ?, ?, ?, ?)
		 ON CONFLICT(queue_name, deduplication_id) DO UPDATE SET
		   message_id = excluded.message_id,
		   sequence_number = excluded.sequence_number,
		   expires_at = excluded.expires_at`,
		msg.QueueName, deduplicationID, msg.MessageID, sequenceNumber, expiresAt,
	)
	if err != nil {
		return "", "", false, err
	}

	if err := tx.Commit(); err != nil {
		return "", "", false, err
	}
	return messageID, sequenceNumber, false, nil
}
