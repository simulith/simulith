package state

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

func (s *SQLiteStore) CreateCertificate(ctx context.Context, cert StoredACMCertificate) error {
	clientToken := sql.NullString{String: cert.ClientToken, Valid: strings.TrimSpace(cert.ClientToken) != ""}
	_, err := s.db.ExecContext(ctx, `
INSERT INTO acm_certificates (
	certificate_arn, certificate_id, domain_name, subject_alternative_names_json,
	validation_method, status, client_token, validation_options_json, created_at, issued_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		cert.CertificateARN, cert.CertificateID, cert.DomainName, cert.SubjectAlternativeNamesJSON,
		cert.ValidationMethod, cert.Status, clientToken, cert.ValidationOptionsJSON, cert.CreatedAt, cert.IssuedAt,
	)
	if err != nil && isUniqueViolation(err) {
		if cert.ClientToken != "" {
			return ErrACMCertificateNotFound // caller checks idempotency before insert
		}
	}
	return err
}

func scanACMCertificate(row scanner) (*StoredACMCertificate, error) {
	var cert StoredACMCertificate
	var clientToken sql.NullString
	if err := row.Scan(
		&cert.CertificateARN, &cert.CertificateID, &cert.DomainName, &cert.SubjectAlternativeNamesJSON,
		&cert.ValidationMethod, &cert.Status, &clientToken, &cert.ValidationOptionsJSON, &cert.CreatedAt, &cert.IssuedAt,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrACMCertificateNotFound
		}
		return nil, err
	}
	if clientToken.Valid {
		cert.ClientToken = clientToken.String
	}
	return &cert, nil
}

const acmCertificateSelect = `
SELECT certificate_arn, certificate_id, domain_name, subject_alternative_names_json,
	validation_method, status, client_token, validation_options_json, created_at, issued_at
FROM acm_certificates`

func (s *SQLiteStore) GetCertificate(ctx context.Context, certificateARN string) (*StoredACMCertificate, error) {
	arn := strings.TrimSpace(certificateARN)
	if arn == "" {
		return nil, ErrACMCertificateNotFound
	}
	row := s.db.QueryRowContext(ctx, acmCertificateSelect+` WHERE certificate_arn = ?`, arn)
	return scanACMCertificate(row)
}

func (s *SQLiteStore) GetCertificateByClientToken(ctx context.Context, clientToken string) (*StoredACMCertificate, error) {
	token := strings.TrimSpace(clientToken)
	if token == "" {
		return nil, ErrACMCertificateNotFound
	}
	row := s.db.QueryRowContext(ctx, acmCertificateSelect+` WHERE client_token = ?`, token)
	return scanACMCertificate(row)
}

func (s *SQLiteStore) ListCertificates(ctx context.Context) ([]StoredACMCertificate, error) {
	rows, err := s.db.QueryContext(ctx, acmCertificateSelect+` ORDER BY created_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]StoredACMCertificate, 0)
	for rows.Next() {
		var cert StoredACMCertificate
		var clientToken sql.NullString
		if err := rows.Scan(
			&cert.CertificateARN, &cert.CertificateID, &cert.DomainName, &cert.SubjectAlternativeNamesJSON,
			&cert.ValidationMethod, &cert.Status, &clientToken, &cert.ValidationOptionsJSON, &cert.CreatedAt, &cert.IssuedAt,
		); err != nil {
			return nil, err
		}
		if clientToken.Valid {
			cert.ClientToken = clientToken.String
		}
		out = append(out, cert)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) UpdateCertificateStatus(ctx context.Context, certificateARN, status, issuedAt string) error {
	res, err := s.db.ExecContext(ctx, `
UPDATE acm_certificates SET status = ?, issued_at = ? WHERE certificate_arn = ?`,
		status, issuedAt, certificateARN,
	)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrACMCertificateNotFound
	}
	return nil
}

func (s *SQLiteStore) DeleteCertificate(ctx context.Context, certificateARN string) error {
	arn := strings.TrimSpace(certificateARN)
	if arn == "" {
		return ErrACMCertificateNotFound
	}
	res, err := s.db.ExecContext(ctx, `DELETE FROM acm_certificates WHERE certificate_arn = ?`, arn)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrACMCertificateNotFound
	}
	return nil
}

func (s *SQLiteStore) ClearACM(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM acm_certificates`)
	return err
}
