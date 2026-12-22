package state

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

// CreateUserPool inserts a user pool row.
func (s *SQLiteStore) CreateUserPool(ctx context.Context, pool StoredCognitoUserPool) error {
	_, err := s.db.ExecContext(ctx, `
INSERT INTO cognito_user_pools (id, name, arn, config_json, jwks_json, private_key_pem, tags_json, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		pool.ID, pool.Name, pool.ARN, pool.ConfigJSON, pool.JWKSJSON, pool.PrivateKeyPEM, pool.TagsJSON, pool.CreatedAt,
	)
	return err
}

// GetUserPool loads a pool by id.
func (s *SQLiteStore) GetUserPool(ctx context.Context, id string) (*StoredCognitoUserPool, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT id, name, arn, config_json, jwks_json, private_key_pem, tags_json, created_at
FROM cognito_user_pools WHERE id = ?`, id)
	pool, err := scanCognitoPool(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrCognitoPoolNotFound
	}
	if err != nil {
		return nil, err
	}
	return &pool, nil
}

// ListUserPools returns all pools ordered by name.
func (s *SQLiteStore) ListUserPools(ctx context.Context) ([]StoredCognitoUserPool, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT id, name, arn, config_json, jwks_json, private_key_pem, tags_json, created_at
FROM cognito_user_pools ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StoredCognitoUserPool
	for rows.Next() {
		pool, err := scanCognitoPool(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, pool)
	}
	return out, rows.Err()
}

// DeleteUserPool removes a pool and dependent rows.
func (s *SQLiteStore) DeleteUserPool(ctx context.Context, id string) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM cognito_users WHERE user_pool_id = ?`, id); err != nil {
		return false, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM cognito_user_pool_clients WHERE user_pool_id = ?`, id); err != nil {
		return false, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM cognito_user_groups WHERE user_pool_id = ?`, id); err != nil {
		return false, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM cognito_user_pool_domains WHERE user_pool_id = ?`, id); err != nil {
		return false, err
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM cognito_user_pools WHERE id = ?`, id)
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

// UpdateUserPoolConfig replaces config_json for a pool.
func (s *SQLiteStore) UpdateUserPoolConfig(ctx context.Context, id, configJSON string) error {
	res, err := s.db.ExecContext(ctx, `
UPDATE cognito_user_pools SET config_json = ? WHERE id = ?`, configJSON, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrCognitoPoolNotFound
	}
	return nil
}

// UpdateUserPoolTags replaces tags_json for a pool.
func (s *SQLiteStore) UpdateUserPoolTags(ctx context.Context, id, tagsJSON string) error {
	res, err := s.db.ExecContext(ctx, `
UPDATE cognito_user_pools SET tags_json = ? WHERE id = ?`, tagsJSON, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrCognitoPoolNotFound
	}
	return nil
}

// CreateUserPoolClient inserts an app client.
func (s *SQLiteStore) CreateUserPoolClient(ctx context.Context, client StoredCognitoUserPoolClient) error {
	_, err := s.db.ExecContext(ctx, `
INSERT INTO cognito_user_pool_clients (client_id, user_pool_id, client_name, config_json, created_at)
VALUES (?, ?, ?, ?, ?)`,
		client.ClientID, client.UserPoolID, client.ClientName, client.ConfigJSON, client.CreatedAt,
	)
	return err
}

// GetUserPoolClient loads a client.
func (s *SQLiteStore) GetUserPoolClient(ctx context.Context, userPoolID, clientID string) (*StoredCognitoUserPoolClient, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT client_id, user_pool_id, client_name, config_json, created_at
FROM cognito_user_pool_clients WHERE user_pool_id = ? AND client_id = ?`, userPoolID, clientID)
	c, err := scanCognitoClient(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrCognitoClientNotFound
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// ListUserPoolClients lists clients for a pool.
func (s *SQLiteStore) ListUserPoolClients(ctx context.Context, userPoolID string) ([]StoredCognitoUserPoolClient, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT client_id, user_pool_id, client_name, config_json, created_at
FROM cognito_user_pool_clients WHERE user_pool_id = ? ORDER BY client_name`, userPoolID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StoredCognitoUserPoolClient
	for rows.Next() {
		c, err := scanCognitoClient(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// DeleteUserPoolClient removes a client.
func (s *SQLiteStore) DeleteUserPoolClient(ctx context.Context, userPoolID, clientID string) (bool, error) {
	res, err := s.db.ExecContext(ctx, `
DELETE FROM cognito_user_pool_clients WHERE user_pool_id = ? AND client_id = ?`, userPoolID, clientID)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// UpdateUserPoolClient replaces client_name and config_json.
func (s *SQLiteStore) UpdateUserPoolClient(ctx context.Context, client StoredCognitoUserPoolClient) error {
	res, err := s.db.ExecContext(ctx, `
UPDATE cognito_user_pool_clients SET client_name = ?, config_json = ?
WHERE user_pool_id = ? AND client_id = ?`,
		client.ClientName, client.ConfigJSON, client.UserPoolID, client.ClientID,
	)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrCognitoClientNotFound
	}
	return nil
}

// CreateGroup inserts a group.
func (s *SQLiteStore) CreateGroup(ctx context.Context, group StoredCognitoGroup) error {
	var prec any
	if group.Precedence != nil {
		prec = *group.Precedence
	}
	_, err := s.db.ExecContext(ctx, `
INSERT INTO cognito_user_groups (user_pool_id, group_name, description, precedence, created_at)
VALUES (?, ?, ?, ?, ?)`,
		group.UserPoolID, group.GroupName, group.Description, prec, group.CreatedAt,
	)
	if err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed") {
		return err
	}
	return err
}

// GetGroup loads a group.
func (s *SQLiteStore) GetGroup(ctx context.Context, userPoolID, groupName string) (*StoredCognitoGroup, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT user_pool_id, group_name, description, precedence, created_at
FROM cognito_user_groups WHERE user_pool_id = ? AND group_name = ?`, userPoolID, groupName)
	g, err := scanCognitoGroup(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrCognitoGroupNotFound
	}
	if err != nil {
		return nil, err
	}
	return &g, nil
}

// ListGroups lists groups for a pool.
func (s *SQLiteStore) ListGroups(ctx context.Context, userPoolID string) ([]StoredCognitoGroup, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT user_pool_id, group_name, description, precedence, created_at
FROM cognito_user_groups WHERE user_pool_id = ? ORDER BY group_name`, userPoolID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StoredCognitoGroup
	for rows.Next() {
		g, err := scanCognitoGroup(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// DeleteGroup removes a group.
func (s *SQLiteStore) DeleteGroup(ctx context.Context, userPoolID, groupName string) (bool, error) {
	res, err := s.db.ExecContext(ctx, `
DELETE FROM cognito_user_groups WHERE user_pool_id = ? AND group_name = ?`, userPoolID, groupName)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// CreateUserPoolDomain inserts a domain.
func (s *SQLiteStore) CreateUserPoolDomain(ctx context.Context, domain StoredCognitoDomain) error {
	_, err := s.db.ExecContext(ctx, `
INSERT INTO cognito_user_pool_domains (domain, user_pool_id, created_at)
VALUES (?, ?, ?)`, domain.Domain, domain.UserPoolID, domain.CreatedAt)
	return err
}

// GetUserPoolDomain loads a domain by name.
func (s *SQLiteStore) GetUserPoolDomain(ctx context.Context, domain string) (*StoredCognitoDomain, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT domain, user_pool_id, created_at FROM cognito_user_pool_domains WHERE domain = ?`, domain)
	var d StoredCognitoDomain
	err := row.Scan(&d.Domain, &d.UserPoolID, &d.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrCognitoDomainNotFound
	}
	if err != nil {
		return nil, err
	}
	return &d, nil
}

// DeleteUserPoolDomain removes a domain.
func (s *SQLiteStore) DeleteUserPoolDomain(ctx context.Context, domain string) (bool, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM cognito_user_pool_domains WHERE domain = ?`, domain)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// CreateUser inserts a Cognito user.
func (s *SQLiteStore) CreateUser(ctx context.Context, user StoredCognitoUser) error {
	enabled := 0
	if user.Enabled {
		enabled = 1
	}
	_, err := s.db.ExecContext(ctx, `
INSERT INTO cognito_users (
  user_pool_id, username, sub, enabled, user_status, password, attributes_json, created_at, updated_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		user.UserPoolID, user.Username, user.Sub, enabled, user.UserStatus, user.Password,
		user.AttributesJSON, user.CreatedAt, user.UpdatedAt,
	)
	if err != nil && strings.Contains(strings.ToLower(err.Error()), "unique") {
		return ErrCognitoUserExists
	}
	return err
}

// GetUser loads a user by pool + username.
func (s *SQLiteStore) GetUser(ctx context.Context, userPoolID, username string) (*StoredCognitoUser, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT user_pool_id, username, sub, enabled, user_status, password, attributes_json, created_at, updated_at
FROM cognito_users WHERE user_pool_id = ? AND username = ?`, userPoolID, username)
	u, err := scanCognitoUser(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrCognitoUserNotFound
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

// UpdateUser replaces mutable user fields.
func (s *SQLiteStore) UpdateUser(ctx context.Context, user StoredCognitoUser) error {
	enabled := 0
	if user.Enabled {
		enabled = 1
	}
	res, err := s.db.ExecContext(ctx, `
UPDATE cognito_users SET enabled = ?, user_status = ?, password = ?, attributes_json = ?, updated_at = ?
WHERE user_pool_id = ? AND username = ?`,
		enabled, user.UserStatus, user.Password, user.AttributesJSON, user.UpdatedAt,
		user.UserPoolID, user.Username,
	)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrCognitoUserNotFound
	}
	return nil
}

// ListUsers returns users in a pool ordered by username with limit/offset pagination.
func (s *SQLiteStore) ListUsers(ctx context.Context, userPoolID string, limit, offset int) ([]StoredCognitoUser, error) {
	if limit <= 0 {
		limit = 60
	}
	rows, err := s.db.QueryContext(ctx, `
SELECT user_pool_id, username, sub, enabled, user_status, password, attributes_json, created_at, updated_at
FROM cognito_users WHERE user_pool_id = ? ORDER BY username ASC LIMIT ? OFFSET ?`,
		userPoolID, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StoredCognitoUser
	for rows.Next() {
		u, err := scanCognitoUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// ClearCognito removes all Cognito rows.
func (s *SQLiteStore) ClearCognito(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, q := range []string{
		`DELETE FROM cognito_users`,
		`DELETE FROM cognito_user_pool_clients`,
		`DELETE FROM cognito_user_groups`,
		`DELETE FROM cognito_user_pool_domains`,
		`DELETE FROM cognito_user_pools`,
	} {
		if _, err := tx.ExecContext(ctx, q); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func scanCognitoPool(scanner interface {
	Scan(dest ...any) error
}) (StoredCognitoUserPool, error) {
	var p StoredCognitoUserPool
	err := scanner.Scan(&p.ID, &p.Name, &p.ARN, &p.ConfigJSON, &p.JWKSJSON, &p.PrivateKeyPEM, &p.TagsJSON, &p.CreatedAt)
	return p, err
}

func scanCognitoClient(scanner interface {
	Scan(dest ...any) error
}) (StoredCognitoUserPoolClient, error) {
	var c StoredCognitoUserPoolClient
	err := scanner.Scan(&c.ClientID, &c.UserPoolID, &c.ClientName, &c.ConfigJSON, &c.CreatedAt)
	return c, err
}

func scanCognitoGroup(scanner interface {
	Scan(dest ...any) error
}) (StoredCognitoGroup, error) {
	var g StoredCognitoGroup
	var prec sql.NullInt64
	err := scanner.Scan(&g.UserPoolID, &g.GroupName, &g.Description, &prec, &g.CreatedAt)
	if err != nil {
		return g, err
	}
	if prec.Valid {
		v := prec.Int64
		g.Precedence = &v
	}
	return g, nil
}

func scanCognitoUser(scanner interface {
	Scan(dest ...any) error
}) (StoredCognitoUser, error) {
	var u StoredCognitoUser
	var enabled int
	err := scanner.Scan(
		&u.UserPoolID, &u.Username, &u.Sub, &enabled, &u.UserStatus, &u.Password,
		&u.AttributesJSON, &u.CreatedAt, &u.UpdatedAt,
	)
	if err != nil {
		return u, err
	}
	u.Enabled = enabled != 0
	return u, nil
}
