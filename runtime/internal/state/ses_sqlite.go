package state

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

// PutIdentity upserts an SES identity.
func (s *SQLiteStore) PutIdentity(ctx context.Context, id StoredSESIdentity) error {
	_, err := s.db.ExecContext(ctx, `
INSERT INTO ses_identities (identity, verification_status, created_at)
VALUES (?, ?, ?)
ON CONFLICT(identity) DO UPDATE SET verification_status = excluded.verification_status`,
		id.Identity, id.VerificationStatus, id.CreatedAt,
	)
	return err
}

// GetIdentity loads an identity.
func (s *SQLiteStore) GetIdentity(ctx context.Context, identity string) (*StoredSESIdentity, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT identity, verification_status, created_at FROM ses_identities WHERE identity = ?`, identity)
	var out StoredSESIdentity
	if err := row.Scan(&out.Identity, &out.VerificationStatus, &out.CreatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrSESIdentityNotFound
		}
		return nil, err
	}
	return &out, nil
}

// ListIdentities returns all identities ordered by name.
func (s *SQLiteStore) ListIdentities(ctx context.Context) ([]StoredSESIdentity, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT identity, verification_status, created_at FROM ses_identities ORDER BY identity`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StoredSESIdentity
	for rows.Next() {
		var id StoredSESIdentity
		if err := rows.Scan(&id.Identity, &id.VerificationStatus, &id.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// DeleteIdentity removes an identity.
func (s *SQLiteStore) DeleteIdentity(ctx context.Context, identity string) (bool, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM ses_identities WHERE identity = ?`, identity)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// CreateTemplate inserts a template.
func (s *SQLiteStore) CreateTemplate(ctx context.Context, t StoredSESTemplate) error {
	_, err := s.db.ExecContext(ctx, `
INSERT INTO ses_templates (name, subject, html_part, text_part, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?)`,
		t.Name, t.Subject, t.HTML, t.Text, t.CreatedAt, t.UpdatedAt,
	)
	if err != nil && strings.Contains(strings.ToLower(err.Error()), "unique") {
		return ErrSESTemplateExists
	}
	return err
}

// GetTemplate loads a template by name.
func (s *SQLiteStore) GetTemplate(ctx context.Context, name string) (*StoredSESTemplate, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT name, subject, html_part, text_part, created_at, updated_at FROM ses_templates WHERE name = ?`, name)
	var t StoredSESTemplate
	if err := row.Scan(&t.Name, &t.Subject, &t.HTML, &t.Text, &t.CreatedAt, &t.UpdatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrSESTemplateNotFound
		}
		return nil, err
	}
	return &t, nil
}

// UpdateTemplate replaces template content.
func (s *SQLiteStore) UpdateTemplate(ctx context.Context, t StoredSESTemplate) error {
	res, err := s.db.ExecContext(ctx, `
UPDATE ses_templates SET subject = ?, html_part = ?, text_part = ?, updated_at = ? WHERE name = ?`,
		t.Subject, t.HTML, t.Text, t.UpdatedAt, t.Name,
	)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrSESTemplateNotFound
	}
	return nil
}

// DeleteTemplate removes a template.
func (s *SQLiteStore) DeleteTemplate(ctx context.Context, name string) (bool, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM ses_templates WHERE name = ?`, name)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// ListTemplates returns all templates.
func (s *SQLiteStore) ListTemplates(ctx context.Context) ([]StoredSESTemplate, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT name, subject, html_part, text_part, created_at, updated_at FROM ses_templates ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StoredSESTemplate
	for rows.Next() {
		var t StoredSESTemplate
		if err := rows.Scan(&t.Name, &t.Subject, &t.HTML, &t.Text, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// PutOutboxMessage inserts a captured message.
func (s *SQLiteStore) PutOutboxMessage(ctx context.Context, msg StoredSESOutboxMessage) error {
	_, err := s.db.ExecContext(ctx, `
INSERT INTO ses_outbox (
  message_id, source, destinations, subject, html_body, text_body, raw_data, template_name, template_data, created_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		msg.MessageID, msg.Source, msg.Destinations, msg.Subject, msg.HTMLBody, msg.TextBody,
		msg.RawData, msg.TemplateName, msg.TemplateData, msg.CreatedAt,
	)
	return err
}

// ListOutboxMessages returns recent outbox rows (newest first).
func (s *SQLiteStore) ListOutboxMessages(ctx context.Context, limit int) ([]StoredSESOutboxMessage, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.db.QueryContext(ctx, `
SELECT message_id, source, destinations, subject, html_body, text_body, raw_data, template_name, template_data, created_at
FROM ses_outbox ORDER BY created_at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StoredSESOutboxMessage
	for rows.Next() {
		var m StoredSESOutboxMessage
		if err := rows.Scan(
			&m.MessageID, &m.Source, &m.Destinations, &m.Subject, &m.HTMLBody, &m.TextBody,
			&m.RawData, &m.TemplateName, &m.TemplateData, &m.CreatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// DeleteOutboxMessage removes one captured message by id.
func (s *SQLiteStore) DeleteOutboxMessage(ctx context.Context, messageID string) (bool, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM ses_outbox WHERE message_id = ?`, messageID)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// ClearSES removes all SES rows.
func (s *SQLiteStore) ClearSES(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, q := range []string{
		`DELETE FROM ses_outbox`,
		`DELETE FROM ses_templates`,
		`DELETE FROM ses_identities`,
	} {
		if _, err := tx.ExecContext(ctx, q); err != nil {
			return err
		}
	}
	return tx.Commit()
}
