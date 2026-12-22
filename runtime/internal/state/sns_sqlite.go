package state

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

// ErrSNSTopicNotFound is returned when a topic ARN is unknown.
var ErrSNSTopicNotFound = errors.New("sns topic not found")

func (s *SQLiteStore) CreateTopic(ctx context.Context, topicName, topicARN, createdAt string) error {
	_, err := s.db.ExecContext(ctx, `
INSERT INTO sns_topics (topic_arn, topic_name, created_at)
VALUES (?, ?, ?)
ON CONFLICT(topic_arn) DO UPDATE SET topic_name = excluded.topic_name`,
		topicARN, topicName, createdAt)
	return err
}

func (s *SQLiteStore) UpdateTopicFIFO(ctx context.Context, topicARN string, fifo, contentBasedDedup bool) error {
	fifoVal, dedupVal := 0, 0
	if fifo {
		fifoVal = 1
	}
	if contentBasedDedup {
		dedupVal = 1
	}
	res, err := s.db.ExecContext(ctx, `
UPDATE sns_topics
SET fifo = ?, content_based_dedup = ?
WHERE topic_arn = ?`, fifoVal, dedupVal, topicARN)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrSNSTopicNotFound
	}
	return nil
}

func (s *SQLiteStore) UpdateTopicDisplayName(ctx context.Context, topicARN, displayName string) error {
	res, err := s.db.ExecContext(ctx, `
UPDATE sns_topics SET display_name = ? WHERE topic_arn = ?`, displayName, topicARN)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrSNSTopicNotFound
	}
	return nil
}

func (s *SQLiteStore) GetTopicByARN(ctx context.Context, topicARN string) (*StoredSNSTopic, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT topic_arn, topic_name, created_at, fifo, content_based_dedup, display_name
FROM sns_topics
WHERE topic_arn = ?`, topicARN)
	var item StoredSNSTopic
	var fifo, contentBased int
	if err := row.Scan(&item.TopicARN, &item.TopicName, &item.CreatedAt, &fifo, &contentBased, &item.DisplayName); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrSNSTopicNotFound
		}
		return nil, err
	}
	item.Fifo = fifo != 0
	item.ContentBasedDeduplication = contentBased != 0
	return &item, nil
}

func (s *SQLiteStore) ListTopics(ctx context.Context) ([]StoredSNSTopic, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT topic_arn, topic_name, created_at, fifo, content_based_dedup, display_name
FROM sns_topics
ORDER BY topic_name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StoredSNSTopic
	for rows.Next() {
		var item StoredSNSTopic
		var fifo, contentBased int
		if err := rows.Scan(&item.TopicARN, &item.TopicName, &item.CreatedAt, &fifo, &contentBased, &item.DisplayName); err != nil {
			return nil, err
		}
		item.Fifo = fifo != 0
		item.ContentBasedDeduplication = contentBased != 0
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) DeleteTopic(ctx context.Context, topicARN string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM sns_subscriptions WHERE topic_arn = ?`, topicARN); err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM sns_messages WHERE topic_arn = ?`, topicARN); err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx, `DELETE FROM sns_topics WHERE topic_arn = ?`, topicARN)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrSNSTopicNotFound
	}
	return nil
}

func (s *SQLiteStore) PublishMessage(ctx context.Context, topicARN, messageID, subject, body, publishedAt string) error {
	_, err := s.db.ExecContext(ctx, `
INSERT INTO sns_messages (topic_arn, message_id, subject, body, published_at)
VALUES (?, ?, ?, ?, ?)`,
		topicARN, messageID, subject, body, publishedAt)
	return err
}

func (s *SQLiteStore) PublishTrackedMessage(ctx context.Context, topicARN, messageID, subject, body, publishedAt, groupID, dedupID string) error {
	_, err := s.db.ExecContext(ctx, `
INSERT INTO sns_messages (topic_arn, message_id, subject, body, published_at, message_group_id, dedup_id)
VALUES (?, ?, ?, ?, ?, ?, ?)`,
		topicARN, messageID, subject, body, publishedAt, groupID, dedupID)
	return err
}

func (s *SQLiteStore) FindMessageIDByDedup(ctx context.Context, topicARN, dedupID string) (string, bool, error) {
	if strings.TrimSpace(dedupID) == "" {
		return "", false, nil
	}
	var messageID string
	err := s.db.QueryRowContext(ctx, `
SELECT message_id FROM sns_messages
WHERE topic_arn = ? AND dedup_id = ?
LIMIT 1`, topicARN, dedupID).Scan(&messageID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", false, nil
		}
		return "", false, err
	}
	return messageID, true, nil
}

func (s *SQLiteStore) ListRecentMessages(ctx context.Context, topicARN string, limit int) ([]StoredSNSMessage, error) {
	if limit < 1 {
		limit = 50
	}
	var (
		rows *sql.Rows
		err  error
	)
	if topicARN != "" {
		rows, err = s.db.QueryContext(ctx, `
SELECT topic_arn, message_id, subject, body, published_at
FROM sns_messages
WHERE topic_arn = ?
ORDER BY id DESC
LIMIT ?`, topicARN, limit)
	} else {
		rows, err = s.db.QueryContext(ctx, `
SELECT topic_arn, message_id, subject, body, published_at
FROM sns_messages
ORDER BY id DESC
LIMIT ?`, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StoredSNSMessage
	for rows.Next() {
		var item StoredSNSMessage
		if err := rows.Scan(&item.TopicARN, &item.MessageID, &item.Subject, &item.Body, &item.PublishedAt); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) ListMessagesByTopicARN(ctx context.Context, topicARN string) ([]StoredSNSMessage, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT topic_arn, message_id, subject, body, published_at
FROM sns_messages
WHERE topic_arn = ?
ORDER BY id`, topicARN)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StoredSNSMessage
	for rows.Next() {
		var item StoredSNSMessage
		if err := rows.Scan(&item.TopicARN, &item.MessageID, &item.Subject, &item.Body, &item.PublishedAt); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) ClearSNS(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM sns_messages`); err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM sns_subscriptions`); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, `DELETE FROM sns_topics`)
	return err
}
