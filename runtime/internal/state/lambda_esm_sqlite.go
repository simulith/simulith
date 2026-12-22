package state

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

func scanESM(row interface {
	Scan(dest ...any) error
}) (EventSourceMapping, error) {
	var m EventSourceMapping
	var enabled int
	var lastMod string
	err := row.Scan(&m.UUID, &m.FunctionName, &m.EventSourceArn, &m.BatchSize, &enabled, &m.State, &lastMod, &m.LastStreamSequence)
	if err != nil {
		return EventSourceMapping{}, err
	}
	m.Enabled = enabled != 0
	ts, err := parseSQLiteTime(lastMod)
	if err != nil {
		return EventSourceMapping{}, err
	}
	m.LastModified = ts.UTC()
	return m, nil
}

// CreateEventSourceMapping persists a new mapping.
func (s *SQLiteStore) CreateEventSourceMapping(ctx context.Context, m EventSourceMapping) error {
	enabled := 0
	if m.Enabled {
		enabled = 1
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO lambda_event_source_mappings
			(uuid, function_name, event_source_arn, batch_size, enabled, state, last_modified, last_stream_sequence)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		m.UUID, m.FunctionName, m.EventSourceArn, m.BatchSize, enabled, m.State,
		m.LastModified.UTC().Format("2006-01-02T15:04:05.000Z0700"), m.LastStreamSequence,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return ErrESMExists
		}
		return err
	}
	return nil
}

// GetEventSourceMapping returns a mapping by UUID.
func (s *SQLiteStore) GetEventSourceMapping(ctx context.Context, uuid string) (EventSourceMapping, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT uuid, function_name, event_source_arn, batch_size, enabled, state, last_modified, last_stream_sequence
		 FROM lambda_event_source_mappings WHERE uuid = ?`, uuid,
	)
	m, err := scanESM(row)
	if errors.Is(err, sql.ErrNoRows) {
		return EventSourceMapping{}, ErrESMNotFound
	}
	return m, err
}

// ListEventSourceMappings returns mappings, optionally filtered by function name.
func (s *SQLiteStore) ListEventSourceMappings(ctx context.Context, functionName string) ([]EventSourceMapping, error) {
	var rows *sql.Rows
	var err error
	if strings.TrimSpace(functionName) == "" {
		rows, err = s.db.QueryContext(ctx,
			`SELECT uuid, function_name, event_source_arn, batch_size, enabled, state, last_modified, last_stream_sequence
			 FROM lambda_event_source_mappings ORDER BY function_name, uuid`,
		)
	} else {
		rows, err = s.db.QueryContext(ctx,
			`SELECT uuid, function_name, event_source_arn, batch_size, enabled, state, last_modified, last_stream_sequence
			 FROM lambda_event_source_mappings WHERE function_name = ? ORDER BY uuid`, functionName,
		)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []EventSourceMapping
	for rows.Next() {
		m, err := scanESM(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// ListEnabledEventSourceMappings returns enabled mappings for the background poller.
func (s *SQLiteStore) ListEnabledEventSourceMappings(ctx context.Context) ([]EventSourceMapping, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT uuid, function_name, event_source_arn, batch_size, enabled, state, last_modified, last_stream_sequence
		 FROM lambda_event_source_mappings WHERE enabled = 1 AND state = 'Enabled' ORDER BY uuid`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []EventSourceMapping
	for rows.Next() {
		m, err := scanESM(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// DeleteEventSourceMapping removes a mapping by UUID.
func (s *SQLiteStore) DeleteEventSourceMapping(ctx context.Context, uuid string) error {
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM lambda_event_source_mappings WHERE uuid = ?`, uuid,
	)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrESMNotFound
	}
	return nil
}

// DeleteEventSourceMappingsForFunction removes all mappings for a function.
func (s *SQLiteStore) DeleteEventSourceMappingsForFunction(ctx context.Context, functionName string) error {
	_, err := s.db.ExecContext(ctx,
		`DELETE FROM lambda_event_source_mappings WHERE function_name = ?`, functionName,
	)
	return err
}

// UpdateEventSourceMappingLastStreamSequence stores the DynamoDB Streams poller checkpoint.
func (s *SQLiteStore) UpdateEventSourceMappingLastStreamSequence(ctx context.Context, uuid, sequence string) error {
	res, err := s.db.ExecContext(ctx,
		`UPDATE lambda_event_source_mappings SET last_stream_sequence = ? WHERE uuid = ?`,
		sequence, uuid,
	)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrESMNotFound
	}
	return nil
}
