package state

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

func (s *SQLiteStore) EnsureManagedRegistry(ctx context.Context, arn, createdAt string) error {
	reg := StoredSchemasRegistry{
		Name:      ManagedSchemasRegistryName,
		ARN:       arn,
		CreatedAt: createdAt,
	}
	_, err := s.GetRegistry(ctx, ManagedSchemasRegistryName)
	if err == nil {
		return nil
	}
	if !errors.Is(err, ErrSchemasRegistryNotFound) {
		return err
	}
	return s.PutRegistry(ctx, reg)
}

func (s *SQLiteStore) PutRegistry(ctx context.Context, reg StoredSchemasRegistry) error {
	_, err := s.db.ExecContext(ctx, `
INSERT INTO schemas_registries (name, arn, description, created_at)
VALUES (?, ?, ?, ?)`,
		reg.Name, reg.ARN, reg.Description, reg.CreatedAt,
	)
	if err != nil && strings.Contains(err.Error(), "UNIQUE") {
		return ErrSchemasRegistryExists
	}
	return err
}

func (s *SQLiteStore) GetRegistry(ctx context.Context, name string) (*StoredSchemasRegistry, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT name, arn, description, created_at FROM schemas_registries WHERE name = ?`, name)
	var reg StoredSchemasRegistry
	if err := row.Scan(&reg.Name, &reg.ARN, &reg.Description, &reg.CreatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrSchemasRegistryNotFound
		}
		return nil, err
	}
	return &reg, nil
}

func (s *SQLiteStore) ListRegistries(ctx context.Context) ([]StoredSchemasRegistry, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT name, arn, description, created_at FROM schemas_registries ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StoredSchemasRegistry
	for rows.Next() {
		var reg StoredSchemasRegistry
		if err := rows.Scan(&reg.Name, &reg.ARN, &reg.Description, &reg.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, reg)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) DeleteRegistry(ctx context.Context, name string) (bool, error) {
	if name == ManagedSchemasRegistryName {
		return false, ErrSchemasRegistryProtected
	}
	res, err := s.db.ExecContext(ctx, `DELETE FROM schemas_registries WHERE name = ?`, name)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

func (s *SQLiteStore) PutSchema(ctx context.Context, schema StoredSchema) error {
	_, err := s.db.ExecContext(ctx, `
INSERT INTO schemas_items (
	registry_name, schema_name, arn, type, description, content,
	schema_version, version_count, last_modified
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		schema.RegistryName, schema.SchemaName, schema.ARN, schema.Type, schema.Description,
		schema.Content, schema.SchemaVersion, schema.VersionCount, schema.LastModified,
	)
	if err != nil && strings.Contains(err.Error(), "UNIQUE") {
		return ErrSchemaExists
	}
	return err
}

func (s *SQLiteStore) GetSchema(ctx context.Context, registryName, schemaName string) (*StoredSchema, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT registry_name, schema_name, arn, type, description, content,
	schema_version, version_count, last_modified
FROM schemas_items WHERE registry_name = ? AND schema_name = ?`,
		registryName, schemaName,
	)
	return scanSchemaRow(row)
}

func scanSchemaRow(row *sql.Row) (*StoredSchema, error) {
	var schema StoredSchema
	if err := row.Scan(
		&schema.RegistryName, &schema.SchemaName, &schema.ARN, &schema.Type, &schema.Description,
		&schema.Content, &schema.SchemaVersion, &schema.VersionCount, &schema.LastModified,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrSchemaNotFound
		}
		return nil, err
	}
	return &schema, nil
}

func (s *SQLiteStore) ListSchemas(ctx context.Context, registryName, namePrefix string) ([]StoredSchema, error) {
	q := `
SELECT registry_name, schema_name, arn, type, description, content,
	schema_version, version_count, last_modified
FROM schemas_items WHERE registry_name = ?`
	args := []any{registryName}
	if strings.TrimSpace(namePrefix) != "" {
		q += ` AND schema_name LIKE ?`
		args = append(args, namePrefix+"%")
	}
	q += ` ORDER BY schema_name`
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StoredSchema
	for rows.Next() {
		var schema StoredSchema
		if err := rows.Scan(
			&schema.RegistryName, &schema.SchemaName, &schema.ARN, &schema.Type, &schema.Description,
			&schema.Content, &schema.SchemaVersion, &schema.VersionCount, &schema.LastModified,
		); err != nil {
			return nil, err
		}
		out = append(out, schema)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) UpdateSchema(ctx context.Context, schema StoredSchema) error {
	res, err := s.db.ExecContext(ctx, `
UPDATE schemas_items SET
	type = ?, description = ?, content = ?, schema_version = ?,
	version_count = ?, last_modified = ?
WHERE registry_name = ? AND schema_name = ?`,
		schema.Type, schema.Description, schema.Content, schema.SchemaVersion,
		schema.VersionCount, schema.LastModified, schema.RegistryName, schema.SchemaName,
	)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrSchemaNotFound
	}
	return nil
}

func (s *SQLiteStore) DeleteSchema(ctx context.Context, registryName, schemaName string) (bool, error) {
	res, err := s.db.ExecContext(ctx, `
DELETE FROM schemas_items WHERE registry_name = ? AND schema_name = ?`,
		registryName, schemaName,
	)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

func (s *SQLiteStore) PutDiscoverer(ctx context.Context, d StoredSchemaDiscoverer) error {
	cross := 0
	if d.CrossAccount {
		cross = 1
	}
	_, err := s.db.ExecContext(ctx, `
INSERT INTO schemas_discoverers (
	discoverer_id, discoverer_arn, source_arn, event_bus_name,
	description, state, cross_account, created_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		d.DiscovererID, d.DiscovererARN, d.SourceARN, d.EventBusName,
		d.Description, d.State, cross, d.CreatedAt,
	)
	if err != nil && strings.Contains(err.Error(), "UNIQUE") {
		return ErrSchemaDiscovererExists
	}
	return err
}

func (s *SQLiteStore) GetDiscoverer(ctx context.Context, id string) (*StoredSchemaDiscoverer, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT discoverer_id, discoverer_arn, source_arn, event_bus_name,
	description, state, cross_account, created_at
FROM schemas_discoverers WHERE discoverer_id = ?`, id)
	return scanDiscovererRow(row)
}

func scanDiscovererRow(row *sql.Row) (*StoredSchemaDiscoverer, error) {
	var d StoredSchemaDiscoverer
	var cross int
	if err := row.Scan(
		&d.DiscovererID, &d.DiscovererARN, &d.SourceARN, &d.EventBusName,
		&d.Description, &d.State, &cross, &d.CreatedAt,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrSchemaDiscovererNotFound
		}
		return nil, err
	}
	d.CrossAccount = cross != 0
	return &d, nil
}

func (s *SQLiteStore) ListDiscoverers(ctx context.Context) ([]StoredSchemaDiscoverer, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT discoverer_id, discoverer_arn, source_arn, event_bus_name,
	description, state, cross_account, created_at
FROM schemas_discoverers ORDER BY discoverer_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StoredSchemaDiscoverer
	for rows.Next() {
		d, err := scanDiscovererRowFromRows(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *d)
	}
	return out, rows.Err()
}

func scanDiscovererRowFromRows(rows *sql.Rows) (*StoredSchemaDiscoverer, error) {
	var d StoredSchemaDiscoverer
	var cross int
	if err := rows.Scan(
		&d.DiscovererID, &d.DiscovererARN, &d.SourceARN, &d.EventBusName,
		&d.Description, &d.State, &cross, &d.CreatedAt,
	); err != nil {
		return nil, err
	}
	d.CrossAccount = cross != 0
	return &d, nil
}

func (s *SQLiteStore) UpdateDiscoverer(ctx context.Context, d StoredSchemaDiscoverer) error {
	cross := 0
	if d.CrossAccount {
		cross = 1
	}
	res, err := s.db.ExecContext(ctx, `
UPDATE schemas_discoverers SET
	source_arn = ?, event_bus_name = ?, description = ?, state = ?, cross_account = ?
WHERE discoverer_id = ?`,
		d.SourceARN, d.EventBusName, d.Description, d.State, cross, d.DiscovererID,
	)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrSchemaDiscovererNotFound
	}
	return nil
}

func (s *SQLiteStore) DeleteDiscoverer(ctx context.Context, id string) (bool, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM schemas_discoverers WHERE discoverer_id = ?`, id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

func (s *SQLiteStore) ListStartedDiscoverersForBus(ctx context.Context, busName string) ([]StoredSchemaDiscoverer, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT discoverer_id, discoverer_arn, source_arn, event_bus_name,
	description, state, cross_account, created_at
FROM schemas_discoverers
WHERE event_bus_name = ? AND state = 'STARTED'`, busName)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StoredSchemaDiscoverer
	for rows.Next() {
		d, err := scanDiscovererRowFromRows(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *d)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) ClearSchemas(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM schemas_discoverers`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM schemas_items`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM schemas_registries WHERE name != ?`, ManagedSchemasRegistryName); err != nil {
		return err
	}
	return tx.Commit()
}
