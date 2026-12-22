package state

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
)

const maxSQSQueueTags = 50

// ErrTooManyQueueTags is returned when merging tags would exceed the AWS limit.
var ErrTooManyQueueTags = errors.New("sqs queue too many tags")

func parseQueueTagsJSON(raw string) map[string]string {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "{}" {
		return map[string]string{}
	}
	var tags map[string]string
	if err := json.Unmarshal([]byte(raw), &tags); err != nil || tags == nil {
		return map[string]string{}
	}
	return tags
}

func encodeQueueTagsJSON(tags map[string]string) string {
	if len(tags) == 0 {
		return "{}"
	}
	b, err := json.Marshal(tags)
	if err != nil {
		return "{}"
	}
	return string(b)
}

func mergeTagMaps(existing, incoming map[string]string) map[string]string {
	out := make(map[string]string, len(existing)+len(incoming))
	for k, v := range existing {
		if k != "" {
			out[k] = v
		}
	}
	for k, v := range incoming {
		if k != "" {
			out[k] = v
		}
	}
	return out
}

func removeTagKeys(tags map[string]string, keys []string) map[string]string {
	if len(keys) == 0 {
		return tags
	}
	out := make(map[string]string, len(tags))
	for k, v := range tags {
		out[k] = v
	}
	for _, key := range keys {
		delete(out, key)
	}
	return out
}

// GetQueueTags returns cost-allocation tags for a queue.
func (s *SQLiteStore) GetQueueTags(ctx context.Context, queueName string) (map[string]string, error) {
	if _, err := s.GetQueue(ctx, queueName); err != nil {
		return nil, err
	}
	var raw string
	err := s.db.QueryRowContext(ctx,
		`SELECT COALESCE(tags_json, '{}') FROM sqs_queues WHERE name = ?`, queueName,
	).Scan(&raw)
	if err != nil {
		return nil, err
	}
	return parseQueueTagsJSON(raw), nil
}

// MergeQueueTags merges tag keys onto a queue (overwrite existing keys).
func (s *SQLiteStore) MergeQueueTags(ctx context.Context, queueName string, incoming map[string]string) error {
	if len(incoming) == 0 {
		return nil
	}
	if _, err := ActiveQueue(ctx, s, queueName); err != nil {
		return err
	}
	current, err := s.GetQueueTags(ctx, queueName)
	if err != nil {
		return err
	}
	merged := mergeTagMaps(current, incoming)
	if len(merged) > maxSQSQueueTags {
		return ErrTooManyQueueTags
	}
	_, err = s.db.ExecContext(ctx,
		`UPDATE sqs_queues SET tags_json = ? WHERE name = ?`,
		encodeQueueTagsJSON(merged), queueName,
	)
	return err
}

// RemoveQueueTagKeys deletes tag keys from a queue.
func (s *SQLiteStore) RemoveQueueTagKeys(ctx context.Context, queueName string, keys []string) error {
	if _, err := ActiveQueue(ctx, s, queueName); err != nil {
		return err
	}
	current, err := s.GetQueueTags(ctx, queueName)
	if err != nil {
		return err
	}
	updated := removeTagKeys(current, keys)
	_, err = s.db.ExecContext(ctx,
		`UPDATE sqs_queues SET tags_json = ? WHERE name = ?`,
		encodeQueueTagsJSON(updated), queueName,
	)
	return err
}
