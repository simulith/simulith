package state

import (
	"context"
	"fmt"
	"strconv"
)

const listQueuesDefaultMax = 1000

// ListQueues returns queue URLs matching the filter (ordered by name).
func (s *SQLiteStore) ListQueues(ctx context.Context, filter ListQueuesFilter) (*ListQueuesPage, error) {
	if err := s.purgeExpiredDeletingQueues(ctx); err != nil {
		return nil, err
	}

	prefix := filter.NamePrefix
	var likePattern string
	if prefix != "" {
		likePattern = prefix + "%"
	}

	rows, err := s.db.QueryContext(ctx,
		`SELECT queue_url FROM sqs_queues
		 WHERE (deleted_at IS NULL OR deleted_at = '')
		   AND (? = '' OR name LIKE ?)
		 ORDER BY name ASC`,
		prefix, likePattern,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var all []string
	for rows.Next() {
		var url string
		if err := rows.Scan(&url); err != nil {
			return nil, err
		}
		all = append(all, url)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return paginateQueueURLs(all, filter), nil
}

func paginateQueueURLs(all []string, filter ListQueuesFilter) *ListQueuesPage {
	if filter.MaxResults <= 0 {
		if len(all) > listQueuesDefaultMax {
			all = all[:listQueuesDefaultMax]
		}
		return &ListQueuesPage{QueueURLs: all}
	}

	offset := filter.Offset
	if offset < 0 {
		offset = 0
	}
	if offset >= len(all) {
		return &ListQueuesPage{QueueURLs: nil}
	}
	end := offset + filter.MaxResults
	var next string
	if end < len(all) {
		next = strconv.Itoa(end)
	} else {
		end = len(all)
	}
	return &ListQueuesPage{
		QueueURLs: all[offset:end],
		NextToken: next,
	}
}

// ParseListQueuesOffset parses a Simulith MVP ListQueues NextToken (decimal offset).
func ParseListQueuesOffset(token string) (int, error) {
	if token == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(token)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("invalid NextToken")
	}
	return n, nil
}
