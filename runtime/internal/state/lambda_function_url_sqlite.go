package state

import (
	"context"
	"database/sql"
	"errors"
)

// CreateFunctionURL persists Function URL configuration for a function.
func (s *SQLiteStore) CreateFunctionURL(ctx context.Context, url LambdaFunctionURL) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO lambda_function_urls (function_name, url_id, auth_type, created_at)
		 VALUES (?, ?, ?, ?)`,
		url.FunctionName, url.URLID, url.AuthType,
		url.CreatedAt.UTC().Format("2006-01-02T15:04:05.000Z0700"),
	)
	if err != nil {
		if isUniqueViolation(err) {
			return ErrFunctionURLExists
		}
		return err
	}
	return nil
}

// GetFunctionURL returns Function URL configuration for a function.
func (s *SQLiteStore) GetFunctionURL(ctx context.Context, functionName string) (LambdaFunctionURL, error) {
	var url LambdaFunctionURL
	var createdAt string
	err := s.db.QueryRowContext(ctx,
		`SELECT function_name, url_id, auth_type, created_at
		 FROM lambda_function_urls WHERE function_name = ?`, functionName,
	).Scan(&url.FunctionName, &url.URLID, &url.AuthType, &createdAt)
	if errors.Is(err, sql.ErrNoRows) {
		return LambdaFunctionURL{}, ErrFunctionURLNotFound
	}
	if err != nil {
		return LambdaFunctionURL{}, err
	}
	ts, err := parseSQLiteTime(createdAt)
	if err != nil {
		return LambdaFunctionURL{}, err
	}
	url.CreatedAt = ts.UTC()
	return url, nil
}

// DeleteFunctionURL removes Function URL configuration for a function.
func (s *SQLiteStore) DeleteFunctionURL(ctx context.Context, functionName string) error {
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM lambda_function_urls WHERE function_name = ?`, functionName,
	)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrFunctionURLNotFound
	}
	return nil
}
