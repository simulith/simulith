package state

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// StoredDynamoDBStream is one DynamoDB stream and its single shard.
type StoredDynamoDBStream struct {
	StreamArn               string
	TableName               string
	StreamLabel             string
	StreamStatus            string
	StreamViewType          string
	ShardID                 string
	StartingSequence        string
	EndingSequence          string
	NextSequence            int64
	KeySchemaJSON           []byte
	CreationRequestDateTime float64
}

// StoredDynamoDBStreamRecord is one ordered change record.
type StoredDynamoDBStreamRecord struct {
	StreamArn      string
	SequenceNumber string
	RecordJSON     []byte
}

// FormatDynamoDBSequence renders a zero-padded sequence so lexical order matches numeric order.
func FormatDynamoDBSequence(n int64) string {
	if n < 0 {
		n = 0
	}
	return fmt.Sprintf("%021d", n)
}

// PutDynamoDBStream inserts a stream row.
func (s *SQLiteStore) PutDynamoDBStream(ctx context.Context, stream StoredDynamoDBStream) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO dynamodb_streams (
			stream_arn, table_name, stream_label, stream_status, stream_view_type,
			shard_id, starting_sequence, ending_sequence, next_sequence,
			key_schema_json, creation_request_date_time
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		stream.StreamArn,
		stream.TableName,
		stream.StreamLabel,
		stream.StreamStatus,
		stream.StreamViewType,
		stream.ShardID,
		stream.StartingSequence,
		stream.EndingSequence,
		stream.NextSequence,
		string(stream.KeySchemaJSON),
		stream.CreationRequestDateTime,
	)
	if err != nil {
		return err
	}
	return nil
}

// GetDynamoDBStream loads one stream by ARN.
func (s *SQLiteStore) GetDynamoDBStream(ctx context.Context, streamArn string) (StoredDynamoDBStream, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT stream_arn, table_name, stream_label, stream_status, stream_view_type,
			shard_id, starting_sequence, ending_sequence, next_sequence,
			key_schema_json, creation_request_date_time
		FROM dynamodb_streams WHERE stream_arn = ?`, streamArn)
	stream, err := scanDynamoDBStream(row)
	if errors.Is(err, sql.ErrNoRows) {
		return StoredDynamoDBStream{}, ErrStreamNotFound
	}
	return stream, err
}

// ListDynamoDBStreams returns streams ordered by ARN. tableName and exclusiveStartArn are optional filters.
func (s *SQLiteStore) ListDynamoDBStreams(ctx context.Context, tableName, exclusiveStartArn string, limit int) ([]StoredDynamoDBStream, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT stream_arn, table_name, stream_label, stream_status, stream_view_type,
			shard_id, starting_sequence, ending_sequence, next_sequence,
			key_schema_json, creation_request_date_time
		FROM dynamodb_streams
		WHERE (? = '' OR table_name = ?)
		  AND (? = '' OR stream_arn > ?)
		ORDER BY stream_arn
		LIMIT ?`,
		tableName, tableName, exclusiveStartArn, exclusiveStartArn, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []StoredDynamoDBStream
	for rows.Next() {
		stream, err := scanDynamoDBStream(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, stream)
	}
	return out, rows.Err()
}

// ListAllDynamoDBStreams returns every stream for snapshot export.
func (s *SQLiteStore) ListAllDynamoDBStreams(ctx context.Context) ([]StoredDynamoDBStream, error) {
	return s.ListDynamoDBStreams(ctx, "", "", 100000)
}

// CloseDynamoDBStream marks a stream disabled and sets the shard ending sequence.
func (s *SQLiteStore) CloseDynamoDBStream(ctx context.Context, streamArn, endingSequence string) error {
	res, err := s.db.ExecContext(ctx, `
		UPDATE dynamodb_streams
		SET stream_status = 'DISABLED', ending_sequence = ?
		WHERE stream_arn = ?`, endingSequence, streamArn)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrStreamNotFound
	}
	return nil
}

// DeleteDynamoDBStream removes one stream and its records.
func (s *SQLiteStore) DeleteDynamoDBStream(ctx context.Context, streamArn string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `DELETE FROM dynamodb_stream_records WHERE stream_arn = ?`, streamArn); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM dynamodb_streams WHERE stream_arn = ?`, streamArn); err != nil {
		return err
	}
	return tx.Commit()
}

// DeleteDynamoDBStreamsForTable removes every stream for a table.
func (s *SQLiteStore) DeleteDynamoDBStreamsForTable(ctx context.Context, tableName string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `DELETE FROM dynamodb_stream_records WHERE stream_arn IN (SELECT stream_arn FROM dynamodb_streams WHERE table_name = ?)`, tableName); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM dynamodb_streams WHERE table_name = ?`, tableName); err != nil {
		return err
	}
	return tx.Commit()
}

// AppendDynamoDBStreamRecord allocates the next sequence and stores the record built by record.
func (s *SQLiteStore) AppendDynamoDBStreamRecord(ctx context.Context, streamArn string, record func(sequence string) ([]byte, error)) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var status string
	var next int64
	err = tx.QueryRowContext(ctx, `SELECT stream_status, next_sequence FROM dynamodb_streams WHERE stream_arn = ?`, streamArn).Scan(&status, &next)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrStreamNotFound
	}
	if err != nil {
		return err
	}
	if status != "ENABLED" {
		return ErrStreamNotFound
	}

	seq := FormatDynamoDBSequence(next)
	payload, err := record(seq)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO dynamodb_stream_records (stream_arn, sequence_number, record_json)
		VALUES (?, ?, ?)`, streamArn, seq, string(payload)); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE dynamodb_streams SET next_sequence = ? WHERE stream_arn = ?`, next+1, streamArn); err != nil {
		return err
	}
	return tx.Commit()
}

// PutDynamoDBStreamRecord inserts a record with a known sequence (snapshot restore).
func (s *SQLiteStore) PutDynamoDBStreamRecord(ctx context.Context, streamArn, sequenceNumber string, recordJSON []byte) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO dynamodb_stream_records (stream_arn, sequence_number, record_json)
		VALUES (?, ?, ?)`, streamArn, sequenceNumber, string(recordJSON))
	return err
}

// ListDynamoDBStreamRecords returns records with sequence_number greater than afterSequence, in order.
func (s *SQLiteStore) ListDynamoDBStreamRecords(ctx context.Context, streamArn, afterSequence string, limit int) ([]StoredDynamoDBStreamRecord, error) {
	if limit <= 0 {
		limit = 1000
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT stream_arn, sequence_number, record_json
		FROM dynamodb_stream_records
		WHERE stream_arn = ? AND sequence_number > ?
		ORDER BY sequence_number
		LIMIT ?`, streamArn, afterSequence, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []StoredDynamoDBStreamRecord
	for rows.Next() {
		var rec StoredDynamoDBStreamRecord
		var payload string
		if err := rows.Scan(&rec.StreamArn, &rec.SequenceNumber, &payload); err != nil {
			return nil, err
		}
		rec.RecordJSON = []byte(payload)
		out = append(out, rec)
	}
	return out, rows.Err()
}

// ListAllDynamoDBStreamRecords returns every record for a stream.
func (s *SQLiteStore) ListAllDynamoDBStreamRecords(ctx context.Context, streamArn string) ([]StoredDynamoDBStreamRecord, error) {
	return s.ListDynamoDBStreamRecords(ctx, streamArn, "", 1000000)
}

type streamScanner interface {
	Scan(dest ...any) error
}

func scanDynamoDBStream(row streamScanner) (StoredDynamoDBStream, error) {
	var stream StoredDynamoDBStream
	var keySchema string
	err := row.Scan(
		&stream.StreamArn,
		&stream.TableName,
		&stream.StreamLabel,
		&stream.StreamStatus,
		&stream.StreamViewType,
		&stream.ShardID,
		&stream.StartingSequence,
		&stream.EndingSequence,
		&stream.NextSequence,
		&keySchema,
		&stream.CreationRequestDateTime,
	)
	if err != nil {
		return StoredDynamoDBStream{}, err
	}
	stream.KeySchemaJSON = []byte(keySchema)
	return stream, nil
}
