package state

import (
	"context"
)

// DeleteTable removes all items for the table and the table metadata row.
func (s *SQLiteStore) DeleteTable(ctx context.Context, tableName string) error {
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
	if _, err := tx.ExecContext(ctx, `DELETE FROM dynamodb_items WHERE table_name = ?`, tableName); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM dynamodb_tables WHERE name = ?`, tableName)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrTableNotFound
	}
	return tx.Commit()
}
