//go:build windows

package state

import "context"

func (s *SQLiteStore) s3MaybeMigrateLinuxLiteralLayout(ctx context.Context) error {
	_ = ctx
	return nil
}