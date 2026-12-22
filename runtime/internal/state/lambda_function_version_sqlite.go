package state

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// PublishFunctionVersion creates the next numeric version for a function.
func (s *SQLiteStore) PublishFunctionVersion(ctx context.Context, functionName, description string) (LambdaFunctionVersion, error) {
	fn, err := s.GetFunction(ctx, functionName)
	if err != nil {
		return LambdaFunctionVersion{}, err
	}

	var nextVersion int
	err = s.db.QueryRowContext(ctx,
		`SELECT COALESCE(MAX(version), 0) + 1 FROM lambda_function_versions WHERE function_name = ?`,
		functionName,
	).Scan(&nextVersion)
	if err != nil {
		return LambdaFunctionVersion{}, err
	}

	region, account := parseLambdaARNParts(fn.FunctionArn)
	ver := LambdaFunctionVersion{
		FunctionName: functionName,
		Version:      nextVersion,
		Description:  description,
		Runtime:      fn.Runtime,
		Handler:      fn.Handler,
		Role:         fn.Role,
		CodeSize:     fn.CodeSize,
		CodeSha256:   fn.CodeSha256,
		Timeout:      fn.Timeout,
		MemorySize:   fn.MemorySize,
		CreatedAt:    time.Now().UTC(),
	}
	ver.VersionArn = fmt.Sprintf("arn:aws:lambda:%s:%s:function:%s:%d", region, account, functionName, nextVersion)

	_, err = s.db.ExecContext(ctx,
		`INSERT INTO lambda_function_versions
			(function_name, version, version_arn, description, runtime, handler, role,
			 code_size, code_sha256, timeout, memory_size, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		ver.FunctionName, ver.Version, ver.VersionArn, ver.Description, ver.Runtime, ver.Handler, ver.Role,
		ver.CodeSize, ver.CodeSha256, ver.Timeout, ver.MemorySize,
		ver.CreatedAt.Format("2006-01-02T15:04:05.000Z0700"),
	)
	if err != nil {
		return LambdaFunctionVersion{}, err
	}
	return ver, nil
}

// DeleteFunctionVersion removes a published function version.
func (s *SQLiteStore) DeleteFunctionVersion(ctx context.Context, functionName string, version int) error {
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM lambda_function_versions WHERE function_name = ? AND version = ?`,
		functionName, version,
	)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrFunctionVersionNotFound
	}
	return nil
}

// ListFunctionVersions returns published versions newest first (excludes $LATEST).
func (s *SQLiteStore) ListFunctionVersions(ctx context.Context, functionName string) ([]LambdaFunctionVersion, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT function_name, version, version_arn, description, runtime, handler, role,
		        code_size, code_sha256, timeout, memory_size, created_at
		 FROM lambda_function_versions
		 WHERE function_name = ?
		 ORDER BY version DESC`, functionName,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var versions []LambdaFunctionVersion
	for rows.Next() {
		ver, err := scanFunctionVersion(rows)
		if err != nil {
			return nil, err
		}
		versions = append(versions, ver)
	}
	return versions, rows.Err()
}

func scanFunctionVersion(rows *sql.Rows) (LambdaFunctionVersion, error) {
	var ver LambdaFunctionVersion
	var createdAt string
	if err := rows.Scan(
		&ver.FunctionName, &ver.Version, &ver.VersionArn, &ver.Description, &ver.Runtime, &ver.Handler, &ver.Role,
		&ver.CodeSize, &ver.CodeSha256, &ver.Timeout, &ver.MemorySize, &createdAt,
	); err != nil {
		return LambdaFunctionVersion{}, err
	}
	ts, err := parseSQLiteTime(createdAt)
	if err != nil {
		return LambdaFunctionVersion{}, err
	}
	ver.CreatedAt = ts.UTC()
	return ver, nil
}

func parseLambdaARNParts(arn string) (region, account string) {
	region = "us-east-1"
	account = "000000000000"
	parts := strings.Split(arn, ":")
	if len(parts) >= 5 {
		region = parts[3]
		account = parts[4]
	}
	return region, account
}
