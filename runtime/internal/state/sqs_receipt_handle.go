package state

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strings"
)

const (
	minOpaqueReceiptHandleLen = 80
	opaqueReceiptHandleBytes  = 60
)

func receiptHandleEmitLegacy() bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv("SIMULITH_SQS_RECEIPT_HANDLE_FORMAT")))
	return v == "legacy" || v == "simulith"
}

func newLegacyReceiptHandle(messageID string, receiveCount int) (string, error) {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return fmt.Sprintf("simulith:%s:%d:%s", messageID, receiveCount, hex.EncodeToString(b)), nil
}

func newOpaqueReceiptHandle() (string, error) {
	b := make([]byte, opaqueReceiptHandleBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func newReceiptHandleForReceive(messageID string, receiveCount int) (string, error) {
	if receiptHandleEmitLegacy() {
		return newLegacyReceiptHandle(messageID, receiveCount)
	}
	return newOpaqueReceiptHandle()
}

func parseLegacyReceiptHandleMessageID(handle string) (messageID string, ok bool) {
	if !strings.HasPrefix(handle, "simulith:") {
		return "", false
	}
	parts := strings.Split(handle, ":")
	if len(parts) < 4 {
		return "", false
	}
	messageID = parts[1]
	if messageID == "" {
		return "", false
	}
	return messageID, true
}

func isOpaqueReceiptHandleFormat(handle string) bool {
	if strings.HasPrefix(handle, "simulith:") || handle == "" {
		return false
	}
	return len(handle) >= minOpaqueReceiptHandleLen
}

func (s *SQLiteStore) getMessageByReceiptHandle(ctx context.Context, queueName, receiptHandle string) (*StoredMessage, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT message_id, queue_name, body, attributes_json, md5_body, delay_seconds, visible_after,
		        receive_count, created_at, receipt_handle, first_received_at,
		        message_group_id, sequence_number, deduplication_id
		 FROM sqs_messages WHERE queue_name = ? AND receipt_handle = ?`,
		queueName, receiptHandle,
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

// resolveMessageForReceipt locates the in-flight message for delete/visibility ops.
// Returns ErrInvalidReceiptHandle for malformed handles; ErrMessageNotFound when legacy
// id is unknown; nil msg with nil err when the handle is stale (superseded or unknown opaque).
func (s *SQLiteStore) resolveMessageForReceipt(ctx context.Context, queueName, receiptHandle string) (*StoredMessage, error) {
	if strings.HasPrefix(receiptHandle, "simulith:") {
		messageID, ok := parseLegacyReceiptHandleMessageID(receiptHandle)
		if !ok {
			return nil, ErrInvalidReceiptHandle
		}
		msg, err := s.GetMessage(ctx, messageID)
		if err != nil {
			if errors.Is(err, ErrMessageNotFound) {
				return nil, ErrInvalidReceiptHandle
			}
			return nil, err
		}
		if msg.QueueName != queueName {
			return nil, ErrInvalidReceiptHandle
		}
		if msg.ReceiptHandle != receiptHandle {
			return nil, nil
		}
		return msg, nil
	}

	if !isOpaqueReceiptHandleFormat(receiptHandle) {
		return nil, ErrInvalidReceiptHandle
	}

	msg, err := s.getMessageByReceiptHandle(ctx, queueName, receiptHandle)
	if errors.Is(err, ErrMessageNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return msg, nil
}
