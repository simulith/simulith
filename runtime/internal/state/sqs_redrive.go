package state

import (
	"context"
	"time"
)

// MoveVisibleMessages moves available messages from sourceQueue to destQueue.
// Available messages have visible_after <= now (not in flight).
func (s *SQLiteStore) MoveVisibleMessages(ctx context.Context, sourceQueue, destQueue string) (int64, error) {
	nowStr := time.Now().UTC().Format(time.RFC3339)
	res, err := s.db.ExecContext(ctx,
		`UPDATE sqs_messages
		 SET queue_name = ?, receive_count = 0, receipt_handle = NULL, first_received_at = NULL, visible_after = ?
		 WHERE queue_name = ? AND visible_after <= ?
		   AND (receipt_handle IS NULL OR receipt_handle = '')`,
		destQueue, nowStr, sourceQueue, nowStr,
	)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
