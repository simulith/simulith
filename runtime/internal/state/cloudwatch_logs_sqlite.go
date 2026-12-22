package state

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

func (s *SQLiteStore) PutLogGroup(ctx context.Context, group StoredCloudWatchLogGroup) error {
	retention := sql.NullInt64{}
	if group.RetentionInDays != nil {
		retention = sql.NullInt64{Int64: int64(*group.RetentionInDays), Valid: true}
	}
	_, err := s.db.ExecContext(ctx, `
INSERT INTO cloudwatch_log_groups (name, arn, retention_in_days, creation_time_ms)
VALUES (?, ?, ?, ?)`,
		group.Name, group.ARN, retention, group.CreationTime,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return ErrCloudWatchLogGroupExists
		}
		return err
	}
	return nil
}

func (s *SQLiteStore) GetLogGroup(ctx context.Context, name string) (*StoredCloudWatchLogGroup, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT name, arn, retention_in_days, creation_time_ms
FROM cloudwatch_log_groups WHERE name = ?`, name)
	return scanCloudWatchLogGroup(row)
}

func (s *SQLiteStore) ListLogGroups(ctx context.Context, prefix string, limit int) ([]StoredCloudWatchLogGroup, error) {
	query := `
SELECT name, arn, retention_in_days, creation_time_ms
FROM cloudwatch_log_groups`
	args := []any{}
	if prefix != "" {
		query += ` WHERE name LIKE ? ESCAPE '\'`
		args = append(args, escapeSQLLike(prefix)+"%")
	}
	query += ` ORDER BY name`
	if limit > 0 {
		query += fmt.Sprintf(` LIMIT %d`, limit)
	}
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StoredCloudWatchLogGroup
	for rows.Next() {
		g, err := scanCloudWatchLogGroupRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *g)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) DeleteLogGroup(ctx context.Context, name string) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `
DELETE FROM cloudwatch_log_events WHERE log_group_name = ?`, name); err != nil {
		return false, err
	}
	if _, err := tx.ExecContext(ctx, `
DELETE FROM cloudwatch_log_streams WHERE log_group_name = ?`, name); err != nil {
		return false, err
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM cloudwatch_log_groups WHERE name = ?`, name)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return n > 0, nil
}

func (s *SQLiteStore) PutLogStream(ctx context.Context, stream StoredCloudWatchLogStream) error {
	_, err := s.db.ExecContext(ctx, `
INSERT INTO cloudwatch_log_streams (
	log_group_name, name, arn, creation_time_ms,
	first_event_timestamp_ms, last_event_timestamp_ms, last_ingestion_time_ms, upload_sequence_token
) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		stream.LogGroupName, stream.Name, stream.ARN, stream.CreationTime,
		stream.FirstEventTimestamp, stream.LastEventTimestamp, stream.LastIngestionTime, stream.UploadSequenceToken,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return ErrCloudWatchLogStreamExists
		}
		return err
	}
	return nil
}

func (s *SQLiteStore) GetLogStream(ctx context.Context, groupName, streamName string) (*StoredCloudWatchLogStream, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT log_group_name, name, arn, creation_time_ms,
	first_event_timestamp_ms, last_event_timestamp_ms, last_ingestion_time_ms, upload_sequence_token
FROM cloudwatch_log_streams WHERE log_group_name = ? AND name = ?`, groupName, streamName)
	return scanCloudWatchLogStream(row)
}

func (s *SQLiteStore) ListLogStreams(ctx context.Context, groupName, prefix string, limit int) ([]StoredCloudWatchLogStream, error) {
	query := `
SELECT log_group_name, name, arn, creation_time_ms,
	first_event_timestamp_ms, last_event_timestamp_ms, last_ingestion_time_ms, upload_sequence_token
FROM cloudwatch_log_streams WHERE log_group_name = ?`
	args := []any{groupName}
	if prefix != "" {
		query += ` AND name LIKE ? ESCAPE '\'`
		args = append(args, escapeSQLLike(prefix)+"%")
	}
	query += ` ORDER BY name`
	if limit > 0 {
		query += fmt.Sprintf(` LIMIT %d`, limit)
	}
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StoredCloudWatchLogStream
	for rows.Next() {
		st, err := scanCloudWatchLogStreamRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *st)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) DeleteLogStream(ctx context.Context, groupName, streamName string) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `
DELETE FROM cloudwatch_log_events WHERE log_group_name = ? AND log_stream_name = ?`,
		groupName, streamName); err != nil {
		return false, err
	}
	res, err := tx.ExecContext(ctx, `
DELETE FROM cloudwatch_log_streams WHERE log_group_name = ? AND name = ?`,
		groupName, streamName)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return n > 0, nil
}

func (s *SQLiteStore) DeleteLogStreamsByGroup(ctx context.Context, groupName string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM cloudwatch_log_events WHERE log_group_name = ?`, groupName); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM cloudwatch_log_streams WHERE log_group_name = ?`, groupName); err != nil {
		return err
	}
	return tx.Commit()
}


func (s *SQLiteStore) AppendLogEvents(ctx context.Context, groupName, streamName string, events []StoredCloudWatchLogEvent, expectedToken string) (string, error) {
	if len(events) == 0 {
		return "", fmt.Errorf("no log events")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback() }()

	stream, err := scanCloudWatchLogStream(tx.QueryRowContext(ctx, `
SELECT log_group_name, name, arn, creation_time_ms,
	first_event_timestamp_ms, last_event_timestamp_ms, last_ingestion_time_ms, upload_sequence_token
FROM cloudwatch_log_streams WHERE log_group_name = ? AND name = ?`, groupName, streamName))
	if err != nil {
		if errors.Is(err, ErrCloudWatchLogStreamNotFound) {
			return "", err
		}
		return "", err
	}

	currentToken := stream.UploadSequenceToken
	if currentToken == "" {
		if expectedToken != "" {
			return "", ErrCloudWatchInvalidSequenceToken
		}
	} else {
		if expectedToken == "" {
			return "", ErrCloudWatchInvalidSequenceToken
		}
		if expectedToken != currentToken {
			return "", ErrCloudWatchInvalidSequenceToken
		}
	}

	var firstTS, lastTS, lastIngest int64
	for i, ev := range events {
		if i == 0 || ev.TimestampMs < firstTS {
			firstTS = ev.TimestampMs
		}
		if ev.TimestampMs > lastTS {
			lastTS = ev.TimestampMs
		}
		if ev.IngestionTime > lastIngest {
			lastIngest = ev.IngestionTime
		}
		if _, err := tx.ExecContext(ctx, `
INSERT INTO cloudwatch_log_events (log_group_name, log_stream_name, timestamp_ms, message, ingestion_time_ms)
VALUES (?, ?, ?, ?, ?)`,
			groupName, streamName, ev.TimestampMs, ev.Message, ev.IngestionTime,
		); err != nil {
			return "", err
		}
	}

	if stream.FirstEventTimestamp == 0 || (firstTS > 0 && firstTS < stream.FirstEventTimestamp) {
		stream.FirstEventTimestamp = firstTS
	}
	if lastTS > stream.LastEventTimestamp {
		stream.LastEventTimestamp = lastTS
	}
	if lastIngest > stream.LastIngestionTime {
		stream.LastIngestionTime = lastIngest
	}
	nextToken := newUploadSequenceToken()
	if _, err := tx.ExecContext(ctx, `
UPDATE cloudwatch_log_streams SET
	first_event_timestamp_ms = ?,
	last_event_timestamp_ms = ?,
	last_ingestion_time_ms = ?,
	upload_sequence_token = ?
WHERE log_group_name = ? AND name = ?`,
		stream.FirstEventTimestamp, stream.LastEventTimestamp, stream.LastIngestionTime, nextToken,
		groupName, streamName,
	); err != nil {
		return "", err
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	return nextToken, nil
}

func (s *SQLiteStore) ListLogEvents(ctx context.Context, groupName, streamName string, limit int) ([]StoredCloudWatchLogEvent, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	return s.GetLogEvents(ctx, groupName, streamName, CloudWatchGetLogEventsParams{
		Limit:         limit,
		StartFromHead: false,
	})
}

func (s *SQLiteStore) GetLogEvents(ctx context.Context, groupName, streamName string, params CloudWatchGetLogEventsParams) ([]StoredCloudWatchLogEvent, error) {
	limit := params.Limit
	if limit <= 0 {
		limit = 10000
	}
	if limit > 10000 {
		limit = 10000
	}
	order := "DESC"
	if params.StartFromHead {
		order = "ASC"
	}
	query := `
SELECT timestamp_ms, message, ingestion_time_ms
FROM cloudwatch_log_events
WHERE log_group_name = ? AND log_stream_name = ?`
	args := []any{groupName, streamName}
	if params.StartTime > 0 {
		query += " AND timestamp_ms >= ?"
		args = append(args, params.StartTime)
	}
	if params.EndTime > 0 {
		query += " AND timestamp_ms <= ?"
		args = append(args, params.EndTime)
	}
	query += " ORDER BY timestamp_ms " + order + " LIMIT ?"
	args = append(args, limit)

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StoredCloudWatchLogEvent
	for rows.Next() {
		var ev StoredCloudWatchLogEvent
		if err := rows.Scan(&ev.TimestampMs, &ev.Message, &ev.IngestionTime); err != nil {
			return nil, err
		}
		out = append(out, ev)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) FilterLogEvents(ctx context.Context, groupName string, params CloudWatchFilterLogEventsParams) ([]StoredCloudWatchFilteredLogEvent, error) {
	limit := params.Limit
	if limit <= 0 {
		limit = 10000
	}
	if limit > 10000 {
		limit = 10000
	}
	query := `
SELECT log_stream_name, timestamp_ms, message, ingestion_time_ms
FROM cloudwatch_log_events
WHERE log_group_name = ?`
	args := []any{groupName}
	if len(params.LogStreamNames) > 0 {
		placeholders := strings.TrimRight(strings.Repeat("?,", len(params.LogStreamNames)), ",")
		query += " AND log_stream_name IN (" + placeholders + ")"
		for _, name := range params.LogStreamNames {
			args = append(args, name)
		}
	}
	if prefix := strings.TrimSpace(params.LogStreamNamePrefix); prefix != "" {
		query += " AND log_stream_name LIKE ? ESCAPE '\\'"
		args = append(args, escapeLike(prefix)+"%")
	}
	if params.StartTime > 0 {
		query += " AND timestamp_ms >= ?"
		args = append(args, params.StartTime)
	}
	if params.EndTime > 0 {
		query += " AND timestamp_ms <= ?"
		args = append(args, params.EndTime)
	}
	query += " ORDER BY timestamp_ms DESC LIMIT ?"
	args = append(args, limit*4)

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	pattern := strings.TrimSpace(params.FilterPattern)
	var out []StoredCloudWatchFilteredLogEvent
	for rows.Next() {
		var ev StoredCloudWatchFilteredLogEvent
		if err := rows.Scan(&ev.LogStreamName, &ev.TimestampMs, &ev.Message, &ev.IngestionTime); err != nil {
			return nil, err
		}
		if pattern != "" && !cloudWatchMessageMatchesFilter(ev.Message, pattern) {
			continue
		}
		out = append(out, ev)
		if len(out) >= limit {
			break
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func cloudWatchMessageMatchesFilter(message, pattern string) bool {
	pattern = strings.TrimSpace(pattern)
	if pattern == "" {
		return true
	}
	if strings.HasPrefix(pattern, `"`) && strings.HasSuffix(pattern, `"`) && len(pattern) >= 2 {
		pattern = pattern[1 : len(pattern)-1]
	}
	return strings.Contains(message, pattern)
}

func escapeLike(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `%`, `\%`)
	s = strings.ReplaceAll(s, `_`, `\_`)
	return s
}

func newUploadSequenceToken() string {
	buf := make([]byte, 16)
	_, _ = rand.Read(buf)
	return hex.EncodeToString(buf)
}

func (s *SQLiteStore) ClearCloudWatchLogs(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, q := range []string{
		`DELETE FROM cloudwatch_log_events`,
		`DELETE FROM cloudwatch_log_streams`,
		`DELETE FROM cloudwatch_log_groups`,
	} {
		if _, err := tx.ExecContext(ctx, q); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func scanCloudWatchLogGroup(row *sql.Row) (*StoredCloudWatchLogGroup, error) {
	return scanCloudWatchLogGroupRow(row)
}

func scanCloudWatchLogGroupRow(scanner interface {
	Scan(dest ...any) error
}) (*StoredCloudWatchLogGroup, error) {
	var g StoredCloudWatchLogGroup
	var retention sql.NullInt64
	if err := scanner.Scan(&g.Name, &g.ARN, &retention, &g.CreationTime); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrCloudWatchLogGroupNotFound
		}
		return nil, err
	}
	if retention.Valid {
		v := int(retention.Int64)
		g.RetentionInDays = &v
	}
	return &g, nil
}

func scanCloudWatchLogStream(row *sql.Row) (*StoredCloudWatchLogStream, error) {
	return scanCloudWatchLogStreamRow(row)
}

func scanCloudWatchLogStreamRow(scanner interface {
	Scan(dest ...any) error
}) (*StoredCloudWatchLogStream, error) {
	var st StoredCloudWatchLogStream
	if err := scanner.Scan(
		&st.LogGroupName, &st.Name, &st.ARN, &st.CreationTime,
		&st.FirstEventTimestamp, &st.LastEventTimestamp, &st.LastIngestionTime, &st.UploadSequenceToken,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrCloudWatchLogStreamNotFound
		}
		return nil, err
	}
	return &st, nil
}
