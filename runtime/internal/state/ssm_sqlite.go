package state

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// PutParameter inserts or updates a parameter, incrementing version on overwrite.
func (s *SQLiteStore) PutParameter(ctx context.Context, param StoredParameter) error {
	now := time.Now().UTC().Format(time.RFC3339)
	version := 1
	existing, err := s.GetParameter(ctx, param.Name)
	if err != nil && !errors.Is(err, ErrParameterNotFound) {
		return err
	}
	if existing != nil {
		version = existing.Version + 1
	}
	if param.LastModified != "" {
		now = param.LastModified
	}
	if param.Type == "" {
		param.Type = "String"
	}
	if param.Tier == "" {
		param.Tier = "Standard"
	}
	return s.putParameterRow(ctx, param.Name, param.Type, param.Value, version, now, param.DataType, param.Tier, param.TagsJSON)
}

// PutStoredParameter inserts a parameter row with exact persisted fields (snapshot restore).
func (s *SQLiteStore) PutStoredParameter(ctx context.Context, param StoredParameter) error {
	lastMod := param.LastModified
	if lastMod == "" {
		lastMod = time.Now().UTC().Format(time.RFC3339)
	}
	typ := param.Type
	if typ == "" {
		typ = "String"
	}
	version := param.Version
	if version < 1 {
		version = 1
	}
	tier := param.Tier
	if tier == "" {
		tier = "Standard"
	}
	return s.putParameterRow(ctx, param.Name, typ, param.Value, version, lastMod, param.DataType, tier, param.TagsJSON)
}

func (s *SQLiteStore) putParameterRow(ctx context.Context, name, typ, value string, version int, lastMod, dataType, tier string, tagsJSON []byte) error {
	tags := ""
	if len(tagsJSON) > 0 {
		tags = string(tagsJSON)
	}
	if tier == "" {
		tier = "Standard"
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO ssm_parameters (name, type, value, version, last_modified, data_type, tier, tags_json)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(name) DO UPDATE SET
		   type = excluded.type,
		   value = excluded.value,
		   version = excluded.version,
		   last_modified = excluded.last_modified,
		   data_type = excluded.data_type,
		   tier = excluded.tier,
		   tags_json = excluded.tags_json`,
		name, typ, value, version, lastMod, nullIfEmpty(dataType), tier, nullIfEmpty(tags),
	)
	return err
}

// GetParameter loads a parameter by full name.
func (s *SQLiteStore) GetParameter(ctx context.Context, name string) (*StoredParameter, error) {
	var p StoredParameter
	var dataType, tags sql.NullString
	err := s.db.QueryRowContext(ctx,
		`SELECT name, type, value, version, last_modified, data_type, tier, tags_json
		 FROM ssm_parameters WHERE name = ?`, name,
	).Scan(&p.Name, &p.Type, &p.Value, &p.Version, &p.LastModified, &dataType, &p.Tier, &tags)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrParameterNotFound
	}
	if err != nil {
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
	return &p, nil
}

// DeleteParameter removes a parameter by name.
func (s *SQLiteStore) DeleteParameter(ctx context.Context, name string) (bool, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM ssm_parameters WHERE name = ?`, name)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// ListParameterNames returns all parameter names in sorted order.
func (s *SQLiteStore) ListParameterNames(ctx context.Context) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT name FROM ssm_parameters ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		names = append(names, name)
	}
	return names, rows.Err()
}

// ClearSSM removes all SSM parameter rows.
func (s *SQLiteStore) ClearSSM(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM ssm_parameters`)
	return err
}
