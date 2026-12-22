package state

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

// PutArchive inserts or replaces archive metadata.
func (s *SQLiteStore) PutArchive(ctx context.Context, archive StoredEventBridgeArchive) error {
	_, err := s.db.ExecContext(ctx, `
INSERT INTO eventbridge_archives (
	name, arn, event_bus_name, event_source_arn, event_pattern, description, state,
	retention_days, event_count, size_bytes, creation_time
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(name) DO UPDATE SET
	arn = excluded.arn,
	event_bus_name = excluded.event_bus_name,
	event_source_arn = excluded.event_source_arn,
	event_pattern = excluded.event_pattern,
	description = excluded.description,
	state = excluded.state,
	retention_days = excluded.retention_days`,
		archive.Name, archive.ARN, archive.EventBusName, archive.EventSourceARN, archive.EventPattern,
		archive.Description, archive.State, archive.RetentionDays, archive.EventCount, archive.SizeBytes,
		archive.CreationTime,
	)
	if err != nil && strings.Contains(strings.ToLower(err.Error()), "unique") {
		return ErrEventBridgeArchiveExists
	}
	return err
}

// GetArchive loads archive metadata by name.
func (s *SQLiteStore) GetArchive(ctx context.Context, name string) (*StoredEventBridgeArchive, error) {
	name = strings.TrimSpace(name)
	var a StoredEventBridgeArchive
	err := s.db.QueryRowContext(ctx, `
SELECT name, arn, event_bus_name, event_source_arn, event_pattern, description, state,
	retention_days, event_count, size_bytes, creation_time
FROM eventbridge_archives WHERE name = ?`, name).Scan(
		&a.Name, &a.ARN, &a.EventBusName, &a.EventSourceARN, &a.EventPattern, &a.Description, &a.State,
		&a.RetentionDays, &a.EventCount, &a.SizeBytes, &a.CreationTime,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrEventBridgeArchiveNotFound
		}
		return nil, err
	}
	return &a, nil
}

// ListArchives returns archives optionally filtered by event source ARN and name prefix.
func (s *SQLiteStore) ListArchives(ctx context.Context, eventSourceARN, namePrefix string) ([]StoredEventBridgeArchive, error) {
	eventSourceARN = strings.TrimSpace(eventSourceARN)
	namePrefix = strings.TrimSpace(namePrefix)
	query := `
SELECT name, arn, event_bus_name, event_source_arn, event_pattern, description, state,
	retention_days, event_count, size_bytes, creation_time
FROM eventbridge_archives WHERE 1=1`
	args := []any{}
	if eventSourceARN != "" {
		query += ` AND event_source_arn = ?`
		args = append(args, eventSourceARN)
	}
	if namePrefix != "" {
		query += ` AND name LIKE ?`
		args = append(args, namePrefix+"%")
	}
	query += ` ORDER BY name`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StoredEventBridgeArchive
	for rows.Next() {
		var a StoredEventBridgeArchive
		if err := rows.Scan(
			&a.Name, &a.ARN, &a.EventBusName, &a.EventSourceARN, &a.EventPattern, &a.Description, &a.State,
			&a.RetentionDays, &a.EventCount, &a.SizeBytes, &a.CreationTime,
		); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// UpdateArchive updates mutable archive fields.
func (s *SQLiteStore) UpdateArchive(ctx context.Context, archive StoredEventBridgeArchive) error {
	res, err := s.db.ExecContext(ctx, `
UPDATE eventbridge_archives SET
	description = ?, event_pattern = ?, state = ?, retention_days = ?
WHERE name = ?`,
		archive.Description, archive.EventPattern, archive.State, archive.RetentionDays, archive.Name,
	)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrEventBridgeArchiveNotFound
	}
	return nil
}

// DeleteArchive removes an archive and its events.
func (s *SQLiteStore) DeleteArchive(ctx context.Context, name string) (bool, error) {
	name = strings.TrimSpace(name)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM eventbridge_archive_events WHERE archive_name = ?`, name); err != nil {
		return false, err
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM eventbridge_archives WHERE name = ?`, name)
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

// AppendArchiveEvent stores a captured event and updates archive counters.
func (s *SQLiteStore) AppendArchiveEvent(ctx context.Context, ev StoredArchiveEvent) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	payloadLen := int64(len(ev.PayloadJSON))
	if _, err := tx.ExecContext(ctx, `
INSERT INTO eventbridge_archive_events (
	archive_name, event_id, event_time, source, detail_type, detail, payload_json
) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		ev.ArchiveName, ev.EventID, ev.EventTime, ev.Source, ev.DetailType, ev.Detail, ev.PayloadJSON,
	); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
UPDATE eventbridge_archives SET event_count = event_count + 1, size_bytes = size_bytes + ?
WHERE name = ?`, payloadLen, ev.ArchiveName); err != nil {
		return err
	}
	return tx.Commit()
}

// ListArchiveEvents returns events in [startTime, endTime] inclusive (RFC3339 strings).
func (s *SQLiteStore) ListArchiveEvents(ctx context.Context, archiveName, startTime, endTime string) ([]StoredArchiveEvent, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT archive_name, event_id, event_time, source, detail_type, detail, payload_json
FROM eventbridge_archive_events
WHERE archive_name = ? AND event_time >= ? AND event_time <= ?
ORDER BY event_time, event_id`,
		archiveName, startTime, endTime,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StoredArchiveEvent
	for rows.Next() {
		var ev StoredArchiveEvent
		if err := rows.Scan(
			&ev.ArchiveName, &ev.EventID, &ev.EventTime, &ev.Source, &ev.DetailType, &ev.Detail, &ev.PayloadJSON,
		); err != nil {
			return nil, err
		}
		out = append(out, ev)
	}
	return out, rows.Err()
}

// PurgeArchiveEventsBefore deletes archived events older than beforeRFC3339 and adjusts counters.
func (s *SQLiteStore) PurgeArchiveEventsBefore(ctx context.Context, archiveName, beforeRFC3339 string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var removedBytes int64
	row := tx.QueryRowContext(ctx, `
SELECT COALESCE(SUM(LENGTH(payload_json)), 0), COUNT(*)
FROM eventbridge_archive_events
WHERE archive_name = ? AND event_time < ?`, archiveName, beforeRFC3339)
	var removedCount int64
	if err := row.Scan(&removedBytes, &removedCount); err != nil {
		return err
	}
	if removedCount == 0 {
		return tx.Commit()
	}
	if _, err := tx.ExecContext(ctx, `
DELETE FROM eventbridge_archive_events WHERE archive_name = ? AND event_time < ?`,
		archiveName, beforeRFC3339); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
UPDATE eventbridge_archives SET event_count = MAX(0, event_count - ?), size_bytes = MAX(0, size_bytes - ?)
WHERE name = ?`, removedCount, removedBytes, archiveName); err != nil {
		return err
	}
	return tx.Commit()
}

// PutReplay inserts a replay job row.
func (s *SQLiteStore) PutReplay(ctx context.Context, replay StoredEventBridgeReplay) error {
	_, err := s.db.ExecContext(ctx, `
INSERT INTO eventbridge_replays (
	replay_name, replay_arn, archive_name, archive_arn, state, event_start_time, event_end_time,
	destination_bus, creation_time, replay_start, replay_end
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		replay.ReplayName, replay.ReplayARN, replay.ArchiveName, replay.ArchiveARN, replay.State,
		replay.EventStartTime, replay.EventEndTime, replay.DestinationBus, replay.CreationTime,
		replay.ReplayStart, replay.ReplayEnd,
	)
	if err != nil && strings.Contains(strings.ToLower(err.Error()), "unique") {
		return ErrEventBridgeReplayExists
	}
	return err
}

// GetReplay loads a replay by name.
func (s *SQLiteStore) GetReplay(ctx context.Context, name string) (*StoredEventBridgeReplay, error) {
	name = strings.TrimSpace(name)
	var r StoredEventBridgeReplay
	err := s.db.QueryRowContext(ctx, `
SELECT replay_name, replay_arn, archive_name, archive_arn, state, event_start_time, event_end_time,
	destination_bus, creation_time, replay_start, replay_end
FROM eventbridge_replays WHERE replay_name = ?`, name).Scan(
		&r.ReplayName, &r.ReplayARN, &r.ArchiveName, &r.ArchiveARN, &r.State,
		&r.EventStartTime, &r.EventEndTime, &r.DestinationBus, &r.CreationTime, &r.ReplayStart, &r.ReplayEnd,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrEventBridgeReplayNotFound
		}
		return nil, err
	}
	return &r, nil
}

// ListReplays returns replays optionally filtered by archive ARN.
func (s *SQLiteStore) ListReplays(ctx context.Context, eventSourceARN string) ([]StoredEventBridgeReplay, error) {
	eventSourceARN = strings.TrimSpace(eventSourceARN)
	query := `
SELECT replay_name, replay_arn, archive_name, archive_arn, state, event_start_time, event_end_time,
	destination_bus, creation_time, replay_start, replay_end
FROM eventbridge_replays WHERE 1=1`
	args := []any{}
	if eventSourceARN != "" {
		query += ` AND archive_arn = ?`
		args = append(args, eventSourceARN)
	}
	query += ` ORDER BY creation_time DESC`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StoredEventBridgeReplay
	for rows.Next() {
		var r StoredEventBridgeReplay
		if err := rows.Scan(
			&r.ReplayName, &r.ReplayARN, &r.ArchiveName, &r.ArchiveARN, &r.State,
			&r.EventStartTime, &r.EventEndTime, &r.DestinationBus, &r.CreationTime, &r.ReplayStart, &r.ReplayEnd,
		); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// UpdateReplay replaces replay metadata (state and timestamps).
func (s *SQLiteStore) UpdateReplay(ctx context.Context, replay StoredEventBridgeReplay) error {
	res, err := s.db.ExecContext(ctx, `
UPDATE eventbridge_replays SET
	state = ?, replay_start = ?, replay_end = ?
WHERE replay_name = ?`,
		replay.State, replay.ReplayStart, replay.ReplayEnd, replay.ReplayName,
	)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrEventBridgeReplayNotFound
	}
	return nil
}
