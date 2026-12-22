package state

import (
	"context"
	"encoding/json"
)

// UpdateQueueAttributes merges patch into stored queue attributes and sets updated_at.
func (s *SQLiteStore) UpdateQueueAttributes(ctx context.Context, queueName string, patch map[string]string) error {
	queue, err := s.GetQueue(ctx, queueName)
	if err != nil {
		return err
	}
	if queue.IsDeleting() {
		return ErrQueueNotFound
	}
	merged, err := mergeQueueAttributesJSON(queue.Attributes, patch)
	if err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx,
		`UPDATE sqs_queues SET attributes_json = ?, updated_at = datetime('now') WHERE name = ?`,
		nullIfEmpty(string(merged)), queueName,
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
	return nil
}

func mergeQueueAttributesJSON(existing []byte, patch map[string]string) ([]byte, error) {
	attrs := make(map[string]string)
	if len(existing) > 0 {
		if err := json.Unmarshal(existing, &attrs); err != nil {
			return nil, err
		}
	}
	for k, v := range patch {
		attrs[k] = v
	}
	if len(attrs) == 0 {
		return nil, nil
	}
	return json.Marshal(attrs)
}
