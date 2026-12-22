package state

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

func normalizeRoute53ZoneID(zoneID string) string {
	id := strings.TrimSpace(zoneID)
	id = strings.TrimPrefix(id, "/hostedzone/")
	return id
}

func (s *SQLiteStore) CreateHostedZone(ctx context.Context, zone StoredRoute53HostedZone) error {
	private := 0
	if zone.PrivateZone {
		private = 1
	}
	_, err := s.db.ExecContext(ctx, `
INSERT INTO route53_hosted_zones (zone_id, name, caller_reference, private_zone, comment, created_at)
VALUES (?, ?, ?, ?, ?, ?)`,
		zone.ZoneID, zone.Name, zone.CallerReference, private, zone.Comment, zone.CreatedAt,
	)
	if err != nil && strings.Contains(strings.ToLower(err.Error()), "unique") {
		if strings.Contains(strings.ToLower(err.Error()), "caller_reference") {
			return ErrRoute53ZoneAlreadyExists
		}
	}
	return err
}

func scanRoute53HostedZone(row scanner) (*StoredRoute53HostedZone, error) {
	var zone StoredRoute53HostedZone
	var private int
	if err := row.Scan(&zone.ZoneID, &zone.Name, &zone.CallerReference, &private, &zone.Comment, &zone.CreatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrRoute53ZoneNotFound
		}
		return nil, err
	}
	zone.PrivateZone = private != 0
	return &zone, nil
}

func (s *SQLiteStore) GetHostedZoneByCallerReference(ctx context.Context, callerReference string) (*StoredRoute53HostedZone, error) {
	ref := strings.TrimSpace(callerReference)
	if ref == "" {
		return nil, ErrRoute53ZoneNotFound
	}
	row := s.db.QueryRowContext(ctx, `
SELECT zone_id, name, caller_reference, private_zone, comment, created_at
FROM route53_hosted_zones WHERE caller_reference = ?`, ref)
	return scanRoute53HostedZone(row)
}

func (s *SQLiteStore) GetHostedZone(ctx context.Context, zoneID string) (*StoredRoute53HostedZone, error) {
	id := normalizeRoute53ZoneID(zoneID)
	if id == "" {
		return nil, ErrRoute53ZoneNotFound
	}
	row := s.db.QueryRowContext(ctx, `
SELECT zone_id, name, caller_reference, private_zone, comment, created_at
FROM route53_hosted_zones WHERE zone_id = ?`, id)
	return scanRoute53HostedZone(row)
}

func (s *SQLiteStore) ListHostedZones(ctx context.Context) ([]StoredRoute53HostedZone, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT zone_id, name, caller_reference, private_zone, comment, created_at
FROM route53_hosted_zones ORDER BY name ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StoredRoute53HostedZone
	for rows.Next() {
		var zone StoredRoute53HostedZone
		var private int
		if err := rows.Scan(&zone.ZoneID, &zone.Name, &zone.CallerReference, &private, &zone.Comment, &zone.CreatedAt); err != nil {
			return nil, err
		}
		zone.PrivateZone = private != 0
		out = append(out, zone)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) UpsertRecordSet(ctx context.Context, record StoredRoute53RecordSet) error {
	_, err := s.db.ExecContext(ctx, `
INSERT INTO route53_resource_record_sets (zone_id, name, type, ttl, records_json)
VALUES (?, ?, ?, ?, ?)
ON CONFLICT(zone_id, name, type) DO UPDATE SET ttl = excluded.ttl, records_json = excluded.records_json`,
		record.ZoneID, record.Name, record.Type, record.TTL, record.RecordsJSON,
	)
	return err
}

func (s *SQLiteStore) DeleteRecordSet(ctx context.Context, zoneID, name, recordType string) error {
	id := normalizeRoute53ZoneID(zoneID)
	res, err := s.db.ExecContext(ctx, `
DELETE FROM route53_resource_record_sets WHERE zone_id = ? AND name = ? AND type = ?`,
		id, name, strings.ToUpper(strings.TrimSpace(recordType)),
	)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrRoute53RecordNotFound
	}
	return nil
}

func scanRoute53RecordSet(row scanner) (*StoredRoute53RecordSet, error) {
	var record StoredRoute53RecordSet
	if err := row.Scan(&record.ZoneID, &record.Name, &record.Type, &record.TTL, &record.RecordsJSON); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrRoute53RecordNotFound
		}
		return nil, err
	}
	return &record, nil
}

func (s *SQLiteStore) GetRecordSet(ctx context.Context, zoneID, name, recordType string) (*StoredRoute53RecordSet, error) {
	id := normalizeRoute53ZoneID(zoneID)
	row := s.db.QueryRowContext(ctx, `
SELECT zone_id, name, type, ttl, records_json
FROM route53_resource_record_sets WHERE zone_id = ? AND name = ? AND type = ?`,
		id, name, strings.ToUpper(strings.TrimSpace(recordType)),
	)
	return scanRoute53RecordSet(row)
}

func (s *SQLiteStore) ListRecordSets(ctx context.Context, zoneID string) ([]StoredRoute53RecordSet, error) {
	id := normalizeRoute53ZoneID(zoneID)
	rows, err := s.db.QueryContext(ctx, `
SELECT zone_id, name, type, ttl, records_json
FROM route53_resource_record_sets WHERE zone_id = ? ORDER BY name ASC, type ASC`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StoredRoute53RecordSet
	for rows.Next() {
		var record StoredRoute53RecordSet
		if err := rows.Scan(&record.ZoneID, &record.Name, &record.Type, &record.TTL, &record.RecordsJSON); err != nil {
			return nil, err
		}
		out = append(out, record)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) DeleteHostedZone(ctx context.Context, zoneID string) error {
	id := normalizeRoute53ZoneID(zoneID)
	if id == "" {
		return ErrRoute53ZoneNotFound
	}
	records, err := s.ListRecordSets(ctx, id)
	if err != nil {
		return err
	}
	if len(records) > 0 {
		return ErrRoute53ZoneNotEmpty
	}
	if _, err := s.GetHostedZone(ctx, id); err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx, `DELETE FROM route53_hosted_zones WHERE zone_id = ?`, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrRoute53ZoneNotFound
	}
	return nil
}

func (s *SQLiteStore) ClearRoute53(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM route53_resource_record_sets`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM route53_hosted_zones`); err != nil {
		return err
	}
	return tx.Commit()
}
