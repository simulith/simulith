package state

import (
	"context"
	"database/sql"
)

// StoredTable is persisted DynamoDB table metadata.
type StoredTable struct {
	Name       string
	Definition []byte
}

// StoredItemRow is a persisted DynamoDB item with its table name.
type StoredItemRow struct {
	TableName string
	Key       string
	JSON      []byte
}

// ListAllTables returns all DynamoDB table metadata rows.
func (s *SQLiteStore) ListAllTables(ctx context.Context) ([]StoredTable, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT name, definition_json FROM dynamodb_tables ORDER BY name`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []StoredTable
	for rows.Next() {
		var t StoredTable
		var def string
		if err := rows.Scan(&t.Name, &def); err != nil {
			return nil, err
		}
		t.Definition = []byte(def)
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// ListAllItems returns all DynamoDB item rows.
func (s *SQLiteStore) ListAllItems(ctx context.Context) ([]StoredItemRow, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT table_name, item_key, item_json FROM dynamodb_items ORDER BY table_name, item_key`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []StoredItemRow
	for rows.Next() {
		var row StoredItemRow
		var raw string
		if err := rows.Scan(&row.TableName, &row.Key, &raw); err != nil {
			return nil, err
		}
		row.JSON = []byte(raw)
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// ListAllQueues returns all SQS queue metadata rows.
func (s *SQLiteStore) ListAllQueues(ctx context.Context) ([]StoredQueue, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT name, queue_url, attributes_json FROM sqs_queues ORDER BY name`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []StoredQueue
	for rows.Next() {
		var q StoredQueue
		var attrs sql.NullString
		if err := rows.Scan(&q.Name, &q.QueueURL, &attrs); err != nil {
			return nil, err
		}
		if attrs.Valid && attrs.String != "" {
			q.Attributes = []byte(attrs.String)
		}
		out = append(out, q)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// ListAllMessages returns all SQS message rows.
func (s *SQLiteStore) ListAllMessages(ctx context.Context) ([]StoredMessage, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT message_id, queue_name, body, attributes_json, md5_body, delay_seconds, visible_after,
		        receive_count, created_at, receipt_handle, first_received_at,
		        message_group_id, sequence_number, deduplication_id
		 FROM sqs_messages ORDER BY queue_name, created_at, message_id`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []StoredMessage
	for rows.Next() {
		msg, err := scanStoredMessage(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *msg)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// ListAllParameters returns all SSM parameter rows.
func (s *SQLiteStore) ListAllParameters(ctx context.Context) ([]StoredParameter, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT name, type, value, version, last_modified, data_type, tier, tags_json
		 FROM ssm_parameters ORDER BY name`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []StoredParameter
	for rows.Next() {
		var p StoredParameter
		var dataType, tags sql.NullString
		if err := rows.Scan(&p.Name, &p.Type, &p.Value, &p.Version, &p.LastModified, &dataType, &p.Tier, &tags); err != nil {
			return nil, err
		}
		if dataType.Valid {
			p.DataType = dataType.String
		}
		if tags.Valid && tags.String != "" {
			p.TagsJSON = []byte(tags.String)
		}
		if p.Tier == "" {
			p.Tier = "Standard"
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}
