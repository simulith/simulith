package state

import (
	"context"
	"database/sql"
	"errors"
)

// ErrSNSSubscriptionNotFound is returned when a subscription ARN is unknown.
var ErrSNSSubscriptionNotFound = errors.New("sns subscription not found")

func (s *SQLiteStore) CreateSubscription(ctx context.Context, sub StoredSNSSubscription) error {
	_, err := s.db.ExecContext(ctx, `
INSERT INTO sns_subscriptions (subscription_arn, topic_arn, protocol, endpoint, owner, created_at, filter_policy)
VALUES (?, ?, ?, ?, ?, ?, ?)`,
		sub.SubscriptionARN, sub.TopicARN, sub.Protocol, sub.Endpoint, sub.Owner, sub.CreatedAt, sub.FilterPolicy)
	return err
}

func (s *SQLiteStore) GetSubscription(ctx context.Context, subscriptionARN string) (*StoredSNSSubscription, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT subscription_arn, topic_arn, protocol, endpoint, owner, created_at, filter_policy
FROM sns_subscriptions
WHERE subscription_arn = ?`, subscriptionARN)
	var item StoredSNSSubscription
	if err := row.Scan(&item.SubscriptionARN, &item.TopicARN, &item.Protocol, &item.Endpoint, &item.Owner, &item.CreatedAt, &item.FilterPolicy); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrSNSSubscriptionNotFound
		}
		return nil, err
	}
	return &item, nil
}

func (s *SQLiteStore) ListSubscriptionsByTopicARN(ctx context.Context, topicARN string) ([]StoredSNSSubscription, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT subscription_arn, topic_arn, protocol, endpoint, owner, created_at, filter_policy
FROM sns_subscriptions
WHERE topic_arn = ?
ORDER BY subscription_arn`, topicARN)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StoredSNSSubscription
	for rows.Next() {
		var item StoredSNSSubscription
		if err := rows.Scan(&item.SubscriptionARN, &item.TopicARN, &item.Protocol, &item.Endpoint, &item.Owner, &item.CreatedAt, &item.FilterPolicy); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) DeleteSubscription(ctx context.Context, subscriptionARN string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM sns_subscriptions WHERE subscription_arn = ?`, subscriptionARN)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrSNSSubscriptionNotFound
	}
	return nil
}
