package state

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

func utcNowRFC3339() string {
	return time.Now().UTC().Format(time.RFC3339)
}

// PutStoredMessage inserts a message row with exact persisted fields (snapshot restore).
func (s *SQLiteStore) PutStoredMessage(ctx context.Context, msg StoredMessage) error {
	attrs := ""
	if len(msg.Attributes) > 0 {
		attrs = string(msg.Attributes)
	}
	visibleAfter := msg.VisibleAfter
	if visibleAfter == "" {
		visibleAfter = utcNowRFC3339()
	}
	createdAt := msg.CreatedAt
	if createdAt == "" {
		createdAt = utcNowRFC3339()
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO sqs_messages (message_id, queue_name, body, attributes_json, md5_body, delay_seconds, visible_after, receive_count, created_at, receipt_handle, first_received_at, message_group_id, sequence_number, deduplication_id)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		msg.MessageID, msg.QueueName, msg.Body, nullIfEmpty(attrs), msg.MD5Body, msg.DelaySeconds, visibleAfter,
		msg.ReceiveCount, createdAt, nullIfEmpty(msg.ReceiptHandle), nullIfEmpty(msg.FirstReceivedAt),
		msg.MessageGroupID, msg.SequenceNumber, msg.DeduplicationID,
	)
	return err
}

// PutMessage stores a message for later receive.
func (s *SQLiteStore) PutMessage(ctx context.Context, msg StoredMessage) error {
	attrs := ""
	if len(msg.Attributes) > 0 {
		attrs = string(msg.Attributes)
	}
	visibleAfter := msg.VisibleAfter
	if visibleAfter == "" {
		visibleAfter = utcNowRFC3339()
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO sqs_messages (message_id, queue_name, body, attributes_json, md5_body, delay_seconds, visible_after)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		msg.MessageID, msg.QueueName, msg.Body, nullIfEmpty(attrs), msg.MD5Body, msg.DelaySeconds, visibleAfter,
	)
	return err
}

// GetMessage loads a message by id.
func (s *SQLiteStore) GetMessage(ctx context.Context, messageID string) (*StoredMessage, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT message_id, queue_name, body, attributes_json, md5_body, delay_seconds, visible_after,
		        receive_count, created_at, receipt_handle, first_received_at,
		        message_group_id, sequence_number, deduplication_id
		 FROM sqs_messages WHERE message_id = ?`, messageID,
	)
	msg, err := scanStoredMessage(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrMessageNotFound
	}
	if err != nil {
		return nil, err
	}
	return msg, nil
}

// ReceiveMessages returns up to max visible messages and hides them for visibilitySec.
func (s *SQLiteStore) ReceiveMessages(ctx context.Context, queueName string, max, visibilitySec int, fifo bool) ([]StoredMessage, error) {
	if max < 1 {
		max = 1
	}
	if max > 10 {
		max = 10
	}
	if visibilitySec < 0 {
		visibilitySec = 0
	}

	now := time.Now().UTC()
	nowStr := now.Format(time.RFC3339)
	hideUntil := now.Add(time.Duration(visibilitySec) * time.Second).Format(time.RFC3339)

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	selectCols := `message_id, queue_name, body, attributes_json, md5_body, delay_seconds, visible_after,
		        receive_count, created_at, receipt_handle, first_received_at,
		        message_group_id, sequence_number, deduplication_id`

	query := fmt.Sprintf(`SELECT %s FROM sqs_messages
		 WHERE queue_name = ? AND visible_after <= ?`, selectCols)
	if fifo {
		query += `
		 AND (
		   message_group_id = '' OR message_group_id IS NULL
		   OR NOT EXISTS (
		     SELECT 1 FROM sqs_messages inflight
		     WHERE inflight.queue_name = sqs_messages.queue_name
		       AND inflight.message_group_id = sqs_messages.message_group_id
		       AND inflight.message_group_id != ''
		       AND inflight.visible_after > ?
		       AND inflight.receive_count > 0
		       AND inflight.message_id != sqs_messages.message_id
		   )
		 )`
	}
	orderBy := ` ORDER BY created_at ASC`
	if fifo {
		orderBy = ` ORDER BY CAST(sequence_number AS INTEGER) ASC, created_at ASC`
	}
	query += orderBy + ` LIMIT ?`

	var rows *sql.Rows
	if fifo {
		rows, err = tx.QueryContext(ctx, query, queueName, nowStr, nowStr, max)
	} else {
		rows, err = tx.QueryContext(ctx, query, queueName, nowStr, max)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var pending []StoredMessage
	for rows.Next() {
		msg, err := scanStoredMessage(rows)
		if err != nil {
			return nil, err
		}
		pending = append(pending, *msg)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	out := make([]StoredMessage, 0, len(pending))
	for _, msg := range pending {
		newCount := msg.ReceiveCount + 1
		handle, err := newReceiptHandleForReceive(msg.MessageID, newCount)
		if err != nil {
			return nil, err
		}
		firstReceived := msg.FirstReceivedAt
		if firstReceived == "" {
			firstReceived = nowStr
		}

		_, err = tx.ExecContext(ctx,
			`UPDATE sqs_messages
			 SET receive_count = ?, visible_after = ?, receipt_handle = ?, first_received_at = ?
			 WHERE message_id = ?`,
			newCount, hideUntil, handle, firstReceived, msg.MessageID,
		)
		if err != nil {
			return nil, err
		}

		msg.ReceiveCount = newCount
		msg.VisibleAfter = hideUntil
		msg.ReceiptHandle = handle
		msg.FirstReceivedAt = firstReceived
		out = append(out, msg)
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return out, nil
}

// DeleteMessage removes a message when receiptHandle matches the stored handle.
// Stale handles return deleted=false without error (AWS no-op semantics).
func (s *SQLiteStore) DeleteMessage(ctx context.Context, queueName, receiptHandle string) (bool, error) {
	msg, err := s.resolveMessageForReceipt(ctx, queueName, receiptHandle)
	if err != nil {
		return false, err
	}
	if msg == nil {
		return false, nil
	}

	res, err := s.db.ExecContext(ctx,
		`DELETE FROM sqs_messages WHERE message_id = ? AND receipt_handle = ?`,
		msg.MessageID, receiptHandle,
	)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

type messageRowScanner interface {
	Scan(dest ...any) error
}

func scanStoredMessage(row messageRowScanner) (*StoredMessage, error) {
	var m StoredMessage
	var attrs, receipt, firstReceived sql.NullString
	var groupID, seqNum, dedupID sql.NullString
	err := row.Scan(
		&m.MessageID, &m.QueueName, &m.Body, &attrs, &m.MD5Body, &m.DelaySeconds, &m.VisibleAfter,
		&m.ReceiveCount, &m.CreatedAt, &receipt, &firstReceived,
		&groupID, &seqNum, &dedupID,
	)
	if err != nil {
		return nil, err
	}
	if attrs.Valid && attrs.String != "" {
		m.Attributes = []byte(attrs.String)
	}
	if receipt.Valid {
		m.ReceiptHandle = receipt.String
	}
	if firstReceived.Valid {
		m.FirstReceivedAt = firstReceived.String
	}
	if groupID.Valid {
		m.MessageGroupID = groupID.String
	}
	if seqNum.Valid {
		m.SequenceNumber = seqNum.String
	}
	if dedupID.Valid {
		m.DeduplicationID = dedupID.String
	}
	return &m, nil
}
