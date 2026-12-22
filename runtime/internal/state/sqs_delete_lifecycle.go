package state

import (
	"context"
	"os"
	"strconv"
	"time"
)

const defaultSQSDeleteGraceSeconds = 60

func sqsDeleteGracePeriod() time.Duration {
	raw := os.Getenv("SIMULITH_SQS_DELETE_GRACE_SECONDS")
	if raw == "" {
		return defaultSQSDeleteGraceSeconds * time.Second
	}
	seconds, err := strconv.Atoi(raw)
	if err != nil || seconds < 0 {
		return defaultSQSDeleteGraceSeconds * time.Second
	}
	return time.Duration(seconds) * time.Second
}

func parseDeletedAt(value string) (time.Time, bool) {
	if value == "" {
		return time.Time{}, false
	}
	if ts, err := time.Parse(time.RFC3339, value); err == nil {
		return ts, true
	}
	if ts, err := time.Parse("2006-01-02 15:04:05", value); err == nil {
		return ts.UTC(), true
	}
	return time.Time{}, false
}

func (s *SQLiteStore) purgeExpiredDeletingQueues(ctx context.Context) error {
	grace := sqsDeleteGracePeriod()
	if grace == 0 {
		_, err := s.db.ExecContext(ctx,
			`DELETE FROM sqs_queues WHERE deleted_at IS NOT NULL AND deleted_at != ''`)
		return err
	}

	rows, err := s.db.QueryContext(ctx,
		`SELECT name, deleted_at FROM sqs_queues WHERE deleted_at IS NOT NULL AND deleted_at != ''`)
	if err != nil {
		return err
	}
	defer rows.Close()

	now := time.Now().UTC()
	var expired []string
	for rows.Next() {
		var name, deletedAt string
		if err := rows.Scan(&name, &deletedAt); err != nil {
			return err
		}
		ts, ok := parseDeletedAt(deletedAt)
		if !ok {
			expired = append(expired, name)
			continue
		}
		if !now.Before(ts.Add(grace)) {
			expired = append(expired, name)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, name := range expired {
		if _, err := s.db.ExecContext(ctx, `DELETE FROM sqs_queues WHERE name = ?`, name); err != nil {
			return err
		}
	}
	return nil
}
