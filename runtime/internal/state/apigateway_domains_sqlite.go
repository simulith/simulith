package state

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

func scanDomainName(row scanner) (APIGatewayDomainName, error) {
	var d APIGatewayDomainName
	var createdAt string
	err := row.Scan(
		&d.DomainName, &d.EndpointType, &d.CertificateARN, &d.SecurityPolicy,
		&d.RegionalDomainName, &d.RegionalHostedZoneID,
		&d.DistributionDomainName, &d.DistributionHostedZoneID,
		&d.DomainNameStatus, &createdAt,
	)
	if err != nil {
		return APIGatewayDomainName{}, err
	}
	if t, parseErr := time.Parse(time.RFC3339Nano, createdAt); parseErr == nil {
		d.CreatedAt = t
	}
	return d, nil
}

// PutDomainName persists or replaces a custom domain name.
func (s *SQLiteStore) PutDomainName(ctx context.Context, domain APIGatewayDomainName) error {
	createdAt := domain.CreatedAt.UTC().Format(time.RFC3339Nano)
	if domain.CreatedAt.IsZero() {
		createdAt = time.Now().UTC().Format(time.RFC3339Nano)
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO apigateway_domain_names (
			domain_name, endpoint_type, certificate_arn, security_policy,
			regional_domain_name, regional_hosted_zone_id,
			distribution_domain_name, distribution_hosted_zone_id,
			domain_name_status, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(domain_name) DO UPDATE SET
			endpoint_type = excluded.endpoint_type,
			certificate_arn = excluded.certificate_arn,
			security_policy = excluded.security_policy,
			regional_domain_name = excluded.regional_domain_name,
			regional_hosted_zone_id = excluded.regional_hosted_zone_id,
			distribution_domain_name = excluded.distribution_domain_name,
			distribution_hosted_zone_id = excluded.distribution_hosted_zone_id,
			domain_name_status = excluded.domain_name_status`,
		domain.DomainName, domain.EndpointType, domain.CertificateARN, domain.SecurityPolicy,
		domain.RegionalDomainName, domain.RegionalHostedZoneID,
		domain.DistributionDomainName, domain.DistributionHostedZoneID,
		domain.DomainNameStatus, createdAt,
	)
	if err != nil {
		return err
	}
	return nil
}

// ListDomainNames returns all custom domain names ordered by domain name.
func (s *SQLiteStore) ListDomainNames(ctx context.Context) ([]APIGatewayDomainName, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT domain_name, endpoint_type, certificate_arn, security_policy,
			regional_domain_name, regional_hosted_zone_id,
			distribution_domain_name, distribution_hosted_zone_id,
			domain_name_status, created_at
		FROM apigateway_domain_names ORDER BY domain_name`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []APIGatewayDomainName
	for rows.Next() {
		d, err := scanDomainName(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// GetDomainName loads a custom domain by name.
func (s *SQLiteStore) GetDomainName(ctx context.Context, domainName string) (APIGatewayDomainName, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT domain_name, endpoint_type, certificate_arn, security_policy,
			regional_domain_name, regional_hosted_zone_id,
			distribution_domain_name, distribution_hosted_zone_id,
			domain_name_status, created_at
		FROM apigateway_domain_names WHERE domain_name = ?`, domainName,
	)
	d, err := scanDomainName(row)
	if errors.Is(err, sql.ErrNoRows) {
		return APIGatewayDomainName{}, ErrDomainNameNotFound
	}
	return d, err
}

// DeleteDomainName removes a custom domain and its mappings.
func (s *SQLiteStore) DeleteDomainName(ctx context.Context, domainName string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM apigateway_api_mappings WHERE domain_name = ?`, domainName); err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM apigateway_base_path_mappings WHERE domain_name = ?`, domainName); err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx, `DELETE FROM apigateway_domain_names WHERE domain_name = ?`, domainName)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrDomainNameNotFound
	}
	return nil
}

// CreateAPIMapping persists a V2 API mapping.
func (s *SQLiteStore) CreateAPIMapping(ctx context.Context, mapping APIGatewayApiMapping) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO apigateway_api_mappings (api_mapping_id, domain_name, api_id, api_mapping_key, stage)
		 VALUES (?, ?, ?, ?, ?)`,
		mapping.APIMappingID, mapping.DomainName, mapping.APIID, mapping.APIMappingKey, mapping.Stage,
	)
	return err
}

// GetAPIMapping loads one V2 API mapping.
func (s *SQLiteStore) GetAPIMapping(ctx context.Context, domainName, apiMappingID string) (APIGatewayApiMapping, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT api_mapping_id, domain_name, api_id, api_mapping_key, stage
		 FROM apigateway_api_mappings WHERE domain_name = ? AND api_mapping_id = ?`,
		domainName, apiMappingID,
	)
	var m APIGatewayApiMapping
	err := row.Scan(&m.APIMappingID, &m.DomainName, &m.APIID, &m.APIMappingKey, &m.Stage)
	if errors.Is(err, sql.ErrNoRows) {
		return APIGatewayApiMapping{}, ErrAPIMappingNotFound
	}
	return m, err
}

// ListAPIMappings returns all V2 API mappings for a domain.
func (s *SQLiteStore) ListAPIMappings(ctx context.Context, domainName string) ([]APIGatewayApiMapping, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT api_mapping_id, domain_name, api_id, api_mapping_key, stage
		 FROM apigateway_api_mappings WHERE domain_name = ? ORDER BY api_mapping_key`, domainName,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []APIGatewayApiMapping
	for rows.Next() {
		var m APIGatewayApiMapping
		if err := rows.Scan(&m.APIMappingID, &m.DomainName, &m.APIID, &m.APIMappingKey, &m.Stage); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// UpdateAPIMapping replaces mutable fields on a V2 API mapping.
func (s *SQLiteStore) UpdateAPIMapping(ctx context.Context, mapping APIGatewayApiMapping) error {
	res, err := s.db.ExecContext(ctx,
		`UPDATE apigateway_api_mappings SET api_id = ?, api_mapping_key = ?, stage = ?
		 WHERE domain_name = ? AND api_mapping_id = ?`,
		mapping.APIID, mapping.APIMappingKey, mapping.Stage, mapping.DomainName, mapping.APIMappingID,
	)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrAPIMappingNotFound
	}
	return nil
}

// DeleteAPIMapping removes a V2 API mapping.
func (s *SQLiteStore) DeleteAPIMapping(ctx context.Context, domainName, apiMappingID string) error {
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM apigateway_api_mappings WHERE domain_name = ? AND api_mapping_id = ?`,
		domainName, apiMappingID,
	)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrAPIMappingNotFound
	}
	return nil
}

// PutBasePathMapping persists a V1 base path mapping.
func (s *SQLiteStore) PutBasePathMapping(ctx context.Context, mapping APIGatewayBasePathMapping) error {
	basePath := normalizeBasePath(mapping.BasePath)
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO apigateway_base_path_mappings (domain_name, base_path, rest_api_id, stage)
		 VALUES (?, ?, ?, ?)
		ON CONFLICT(domain_name, base_path) DO UPDATE SET rest_api_id = excluded.rest_api_id, stage = excluded.stage`,
		mapping.DomainName, basePath, mapping.RestAPIID, mapping.Stage,
	)
	return err
}

// GetBasePathMapping loads a V1 base path mapping.
func (s *SQLiteStore) GetBasePathMapping(ctx context.Context, domainName, basePath string) (APIGatewayBasePathMapping, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT domain_name, base_path, rest_api_id, stage
		 FROM apigateway_base_path_mappings WHERE domain_name = ? AND base_path = ?`,
		domainName, normalizeBasePath(basePath),
	)
	var m APIGatewayBasePathMapping
	err := row.Scan(&m.DomainName, &m.BasePath, &m.RestAPIID, &m.Stage)
	if errors.Is(err, sql.ErrNoRows) {
		return APIGatewayBasePathMapping{}, ErrBasePathMappingNotFound
	}
	if m.BasePath == "(none)" {
		m.BasePath = ""
	}
	return m, err
}

// ListBasePathMappings returns all V1 base path mappings for a domain.
func (s *SQLiteStore) ListBasePathMappings(ctx context.Context, domainName string) ([]APIGatewayBasePathMapping, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT domain_name, base_path, rest_api_id, stage
		 FROM apigateway_base_path_mappings WHERE domain_name = ? ORDER BY base_path`, domainName,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []APIGatewayBasePathMapping
	for rows.Next() {
		var m APIGatewayBasePathMapping
		if err := rows.Scan(&m.DomainName, &m.BasePath, &m.RestAPIID, &m.Stage); err != nil {
			return nil, err
		}
		m.BasePath = displayBasePath(m.BasePath)
		out = append(out, m)
	}
	return out, rows.Err()
}

// DeleteBasePathMapping removes a V1 base path mapping.
func (s *SQLiteStore) DeleteBasePathMapping(ctx context.Context, domainName, basePath string) error {
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM apigateway_base_path_mappings WHERE domain_name = ? AND base_path = ?`,
		domainName, normalizeBasePath(basePath),
	)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrBasePathMappingNotFound
	}
	return nil
}

func normalizeBasePath(basePath string) string {
	if strings.TrimSpace(basePath) == "" {
		return "(none)"
	}
	return basePath
}

func displayBasePath(stored string) string {
	if stored == "(none)" {
		return ""
	}
	return stored
}

// LookupDomainInvoke resolves a custom-domain HTTP request to REST API invoke coordinates.
func (s *SQLiteStore) LookupDomainInvoke(ctx context.Context, host, requestPath string) (restAPIID, stage, strippedPath string, ok bool) {
	host = strings.TrimSpace(strings.ToLower(host))
	if host == "" {
		return "", "", "", false
	}
	if _, err := s.GetDomainName(ctx, host); err != nil {
		return "", "", "", false
	}
	if requestPath == "" {
		requestPath = "/"
	}

	type candidate struct {
		keyLen     int
		restAPIID  string
		stage      string
		stripped   string
	}

	var best *candidate

	consider := func(key, apiID, stg string) {
		if !basePathMatches(requestPath, key) {
			return
		}
		keyLen := len(strings.TrimSpace(key))
		c := candidate{
			keyLen:    keyLen,
			restAPIID: apiID,
			stage:     stg,
			stripped:  stripBasePathPrefix(requestPath, key),
		}
		if best == nil || c.keyLen > best.keyLen {
			copy := c
			best = &copy
		}
	}

	mappings, err := s.ListAPIMappings(ctx, host)
	if err == nil {
		for _, m := range mappings {
			consider(displayBasePath(m.APIMappingKey), m.APIID, m.Stage)
		}
	}

	rows, err := s.db.QueryContext(ctx,
		`SELECT base_path, rest_api_id, stage FROM apigateway_base_path_mappings WHERE domain_name = ?`,
		host,
	)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var basePath, restID, stg string
			if err := rows.Scan(&basePath, &restID, &stg); err != nil {
				continue
			}
			consider(displayBasePath(basePath), restID, stg)
		}
	}

	if best == nil {
		return "", "", "", false
	}
	return best.restAPIID, best.stage, best.stripped, true
}

func basePathMatches(requestPath, basePath string) bool {
	basePath = strings.TrimSpace(basePath)
	if basePath == "" {
		return true
	}
	prefix := "/" + strings.TrimPrefix(basePath, "/")
	if requestPath == prefix {
		return true
	}
	return strings.HasPrefix(requestPath, prefix+"/")
}

func stripBasePathPrefix(requestPath, basePath string) string {
	basePath = strings.TrimSpace(basePath)
	if basePath == "" {
		return requestPath
	}
	prefix := "/" + strings.TrimPrefix(basePath, "/")
	if requestPath == prefix {
		return "/"
	}
	if strings.HasPrefix(requestPath, prefix+"/") {
		stripped := strings.TrimPrefix(requestPath, prefix)
		if stripped == "" {
			return "/"
		}
		return stripped
	}
	return requestPath
}
