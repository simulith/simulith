package state

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

// CreateFunction persists a new Lambda function record.
func (s *SQLiteStore) CreateFunction(ctx context.Context, fn LambdaFunction) error {
	envJSON, err := marshalEnv(fn.Environment)
	if err != nil {
		return err
	}
	layersJSON, err := marshalLayers(fn.Layers)
	if err != nil {
		return err
	}
	vpcJSON, err := marshalVpcConfig(fn.VpcConfig)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx,
		`INSERT INTO lambda_functions
			(function_name, function_arn, runtime, handler, role, description,
			 code_size, code_sha256, timeout, memory_size, environment_json, layers_json,
			 vpc_config_json, state, revision_id, last_modified)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		fn.FunctionName, fn.FunctionArn, fn.Runtime, fn.Handler, fn.Role, fn.Description,
		fn.CodeSize, fn.CodeSha256, fn.Timeout, fn.MemorySize, envJSON, layersJSON, vpcJSON,
		fn.State, fn.RevisionID, fn.LastModified.UTC().Format("2006-01-02T15:04:05.000Z0700"),
	)
	if err != nil {
		if isUniqueViolation(err) {
			return ErrFunctionExists
		}
		return err
	}
	return nil
}

// GetFunction returns function metadata by name.
func (s *SQLiteStore) GetFunction(ctx context.Context, name string) (LambdaFunction, error) {
	var fn LambdaFunction
	var envJSON sql.NullString
	var layersJSON sql.NullString
	var vpcJSON sql.NullString
	var lastMod string

	err := s.db.QueryRowContext(ctx,
		`SELECT function_name, function_arn, runtime, handler, role, description,
		        code_size, code_sha256, timeout, memory_size, environment_json, layers_json,
		        vpc_config_json, state, revision_id, last_modified
		 FROM lambda_functions WHERE function_name = ?`, name,
	).Scan(
		&fn.FunctionName, &fn.FunctionArn, &fn.Runtime, &fn.Handler, &fn.Role, &fn.Description,
		&fn.CodeSize, &fn.CodeSha256, &fn.Timeout, &fn.MemorySize, &envJSON, &layersJSON, &vpcJSON,
		&fn.State, &fn.RevisionID, &lastMod,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return LambdaFunction{}, ErrFunctionNotFound
	}
	if err != nil {
		return LambdaFunction{}, err
	}

	ts, err := parseSQLiteTime(lastMod)
	if err != nil {
		return LambdaFunction{}, err
	}
	fn.LastModified = ts.UTC()

	if envJSON.Valid && envJSON.String != "" {
		if err := json.Unmarshal([]byte(envJSON.String), &fn.Environment); err != nil {
			return LambdaFunction{}, err
		}
	}
	fn.Layers, err = unmarshalLayers(layersJSON)
	if err != nil {
		return LambdaFunction{}, err
	}
	fn.VpcConfig, err = unmarshalVpcConfig(vpcJSON)
	if err != nil {
		return LambdaFunction{}, err
	}
	return fn, nil
}

// ListFunctions returns all function records ordered by name.
func (s *SQLiteStore) ListFunctions(ctx context.Context) ([]LambdaFunction, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT function_name, function_arn, runtime, handler, role, description,
		        code_size, code_sha256, timeout, memory_size, environment_json, layers_json,
		        vpc_config_json, state, revision_id, last_modified
		 FROM lambda_functions ORDER BY function_name`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var fns []LambdaFunction
	for rows.Next() {
		var fn LambdaFunction
		var envJSON sql.NullString
		var layersJSON sql.NullString
		var vpcJSON sql.NullString
		var lastMod string

		if err := rows.Scan(
			&fn.FunctionName, &fn.FunctionArn, &fn.Runtime, &fn.Handler, &fn.Role, &fn.Description,
			&fn.CodeSize, &fn.CodeSha256, &fn.Timeout, &fn.MemorySize, &envJSON, &layersJSON, &vpcJSON,
			&fn.State, &fn.RevisionID, &lastMod,
		); err != nil {
			return nil, err
		}

		ts, err := parseSQLiteTime(lastMod)
		if err != nil {
			return nil, err
		}
		fn.LastModified = ts.UTC()

		if envJSON.Valid && envJSON.String != "" {
			if err := json.Unmarshal([]byte(envJSON.String), &fn.Environment); err != nil {
				return nil, err
			}
		}
		fn.Layers, err = unmarshalLayers(layersJSON)
		if err != nil {
			return nil, err
		}
		fn.VpcConfig, err = unmarshalVpcConfig(vpcJSON)
		if err != nil {
			return nil, err
		}
		fns = append(fns, fn)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return fns, nil
}

// DeleteFunction removes a function record. Returns ErrFunctionNotFound if absent.
func (s *SQLiteStore) DeleteFunction(ctx context.Context, name string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM lambda_permissions WHERE function_name = ?`, name); err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM lambda_function_versions WHERE function_name = ?`, name); err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM lambda_functions WHERE function_name = ?`, name,
	)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrFunctionNotFound
	}
	return nil
}

// LambdaDataDir returns the filesystem root for lambda zip files.
func (s *SQLiteStore) LambdaDataDir() string {
	if s.lambdaDataDir != "" {
		return s.lambdaDataDir
	}
	return filepath.Join(filepath.Dir(s.statePath), "lambda")
}

// EnsureLambdaLayout creates the on-disk lambda root directory if missing.
func (s *SQLiteStore) EnsureLambdaLayout(ctx context.Context) error {
	_ = ctx
	return os.MkdirAll(s.LambdaDataDir(), 0o755)
}

// ClearLambda removes all lambda function records, event source mappings, function URLs, and on-disk zip files.
func (s *SQLiteStore) ClearLambda(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM lambda_event_source_mappings`); err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM lambda_function_urls`); err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM lambda_layer_versions`); err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM lambda_function_versions`); err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM lambda_permissions`); err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM lambda_functions`); err != nil {
		return err
	}
	if err := os.RemoveAll(s.LambdaDataDir()); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// UpdateFunction replaces mutable metadata for an existing function.
func (s *SQLiteStore) UpdateFunction(ctx context.Context, fn LambdaFunction) error {
	envJSON, err := marshalEnv(fn.Environment)
	if err != nil {
		return err
	}
	layersJSON, err := marshalLayers(fn.Layers)
	if err != nil {
		return err
	}
	vpcJSON, err := marshalVpcConfig(fn.VpcConfig)
	if err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx,
		`UPDATE lambda_functions SET
			runtime = ?, handler = ?, role = ?, description = ?,
			code_size = ?, code_sha256 = ?, timeout = ?, memory_size = ?,
			environment_json = ?, layers_json = ?, vpc_config_json = ?,
			state = ?, revision_id = ?, last_modified = ?
		 WHERE function_name = ?`,
		fn.Runtime, fn.Handler, fn.Role, fn.Description,
		fn.CodeSize, fn.CodeSha256, fn.Timeout, fn.MemorySize,
		envJSON, layersJSON, vpcJSON, fn.State, fn.RevisionID,
		fn.LastModified.UTC().Format("2006-01-02T15:04:05.000Z0700"),
		fn.FunctionName,
	)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrFunctionNotFound
	}
	return nil
}

// PutPermission stores or replaces a Lambda resource policy statement.
func (s *SQLiteStore) PutPermission(ctx context.Context, perm LambdaPermission) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO lambda_permissions (function_name, statement_id, action, principal, source_arn)
		 VALUES (?, ?, ?, ?, ?)
		 ON CONFLICT(function_name, statement_id) DO UPDATE SET
		   action = excluded.action,
		   principal = excluded.principal,
		   source_arn = excluded.source_arn`,
		perm.FunctionName, perm.StatementID, perm.Action, perm.Principal, perm.SourceArn,
	)
	return err
}

// DeletePermission removes a policy statement from a function.
func (s *SQLiteStore) DeletePermission(ctx context.Context, functionName, statementID string) error {
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM lambda_permissions WHERE function_name = ? AND statement_id = ?`,
		functionName, statementID,
	)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrPermissionNotFound
	}
	return nil
}

// ListPermissions returns all policy statements for a function.
func (s *SQLiteStore) ListPermissions(ctx context.Context, functionName string) ([]LambdaPermission, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT function_name, statement_id, action, principal, source_arn
		 FROM lambda_permissions WHERE function_name = ? ORDER BY statement_id`,
		functionName,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []LambdaPermission
	for rows.Next() {
		var p LambdaPermission
		if err := rows.Scan(&p.FunctionName, &p.StatementID, &p.Action, &p.Principal, &p.SourceArn); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// marshalEnv serialises an env-vars map to a JSON string (or empty string for nil).
func marshalEnv(env map[string]string) (string, error) {
	if len(env) == 0 {
		return "", nil
	}
	b, err := json.Marshal(env)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func marshalVpcConfig(cfg *LambdaVpcConfig) (string, error) {
	if cfg == nil || (len(cfg.SubnetIds) == 0 && len(cfg.SecurityGroupIds) == 0) {
		return "", nil
	}
	b, err := json.Marshal(cfg)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func unmarshalVpcConfig(raw sql.NullString) (*LambdaVpcConfig, error) {
	if !raw.Valid || raw.String == "" {
		return nil, nil
	}
	var cfg LambdaVpcConfig
	if err := json.Unmarshal([]byte(raw.String), &cfg); err != nil {
		return nil, err
	}
	if len(cfg.SubnetIds) == 0 && len(cfg.SecurityGroupIds) == 0 {
		return nil, nil
	}
	return &cfg, nil
}
