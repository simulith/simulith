package state

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

func (s *SQLiteStore) CreateOAC(ctx context.Context, oac StoredCloudFrontOAC) error {
	_, err := s.db.ExecContext(ctx, `
INSERT INTO cloudfront_oacs (id, name, description, origin_type, signing_behavior, signing_protocol, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?)`,
		oac.ID, oac.Name, oac.Description, oac.OriginType, oac.SigningBehavior, oac.SigningProtocol, oac.CreatedAt,
	)
	return err
}

func (s *SQLiteStore) GetOAC(ctx context.Context, id string) (*StoredCloudFrontOAC, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT id, name, description, origin_type, signing_behavior, signing_protocol, created_at
FROM cloudfront_oacs WHERE id = ?`, id)
	var oac StoredCloudFrontOAC
	if err := row.Scan(&oac.ID, &oac.Name, &oac.Description, &oac.OriginType, &oac.SigningBehavior, &oac.SigningProtocol, &oac.CreatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrCloudFrontOACNotFound
		}
		return nil, err
	}
	return &oac, nil
}

func (s *SQLiteStore) CreateDistribution(ctx context.Context, dist StoredCloudFrontDistribution) error {
	_, err := s.db.ExecContext(ctx, `
INSERT INTO cloudfront_distributions (
	id, arn, domain_name, status, caller_reference, config_json, etag, created_at, last_modified_time, tags_json
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		dist.ID, dist.ARN, dist.DomainName, dist.Status, dist.CallerReference, dist.ConfigJSON, dist.ETag, dist.CreatedAt, dist.LastModifiedTime, tagsJSONOrEmpty(dist.TagsJSON),
	)
	return err
}

func (s *SQLiteStore) GetDistribution(ctx context.Context, id string) (*StoredCloudFrontDistribution, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT id, arn, domain_name, status, caller_reference, config_json, etag, created_at, last_modified_time, tags_json
FROM cloudfront_distributions WHERE id = ?`, id)
	var dist StoredCloudFrontDistribution
	if err := row.Scan(
		&dist.ID, &dist.ARN, &dist.DomainName, &dist.Status, &dist.CallerReference,
		&dist.ConfigJSON, &dist.ETag, &dist.CreatedAt, &dist.LastModifiedTime, &dist.TagsJSON,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrCloudFrontDistributionNotFound
		}
		return nil, err
	}
	return &dist, nil
}

func (s *SQLiteStore) UpdateDistribution(ctx context.Context, dist StoredCloudFrontDistribution) error {
	res, err := s.db.ExecContext(ctx, `
UPDATE cloudfront_distributions
SET status = ?, caller_reference = ?, config_json = ?, etag = ?, last_modified_time = ?, tags_json = ?
WHERE id = ?`,
		dist.Status, dist.CallerReference, dist.ConfigJSON, dist.ETag, dist.LastModifiedTime, tagsJSONOrEmpty(dist.TagsJSON), dist.ID,
	)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrCloudFrontDistributionNotFound
	}
	return nil
}

func (s *SQLiteStore) DeleteDistribution(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM cloudfront_distributions WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrCloudFrontDistributionNotFound
	}
	return nil
}

func (s *SQLiteStore) DeleteOAC(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM cloudfront_oacs WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrCloudFrontOACNotFound
	}
	return nil
}

func (s *SQLiteStore) ListDistributions(ctx context.Context) ([]StoredCloudFrontDistribution, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT id, arn, domain_name, status, caller_reference, config_json, etag, created_at, last_modified_time, tags_json
FROM cloudfront_distributions ORDER BY created_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []StoredCloudFrontDistribution
	for rows.Next() {
		var dist StoredCloudFrontDistribution
		if err := rows.Scan(
			&dist.ID, &dist.ARN, &dist.DomainName, &dist.Status, &dist.CallerReference,
			&dist.ConfigJSON, &dist.ETag, &dist.CreatedAt, &dist.LastModifiedTime, &dist.TagsJSON,
		); err != nil {
			return nil, err
		}
		out = append(out, dist)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) ClearCloudFront(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM cloudfront_distributions`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM cloudfront_oacs`); err != nil {
		return err
	}
	return tx.Commit()
}

func tagsJSONOrEmpty(raw string) string {
	if strings.TrimSpace(raw) == "" {
		return "[]"
	}
	return raw
}
