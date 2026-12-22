package state

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"math/big"
	"strings"
)

const apigatewayResourceIDChars = "0123456789abcdefghijklmnopqrstuvwxyz"

func newAPIGatewayResourceID() (string, error) {
	buf := make([]byte, 10)
	max := big.NewInt(int64(len(apigatewayResourceIDChars)))
	for i := range buf {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		buf[i] = apigatewayResourceIDChars[n.Int64()]
	}
	return string(buf), nil
}

func computeResourcePath(parentPath, pathPart string) string {
	if parentPath == "/" {
		return "/" + pathPart
	}
	return parentPath + "/" + pathPart
}

// CreateRestAPI persists a new REST API record and its root resource.
func (s *SQLiteStore) CreateRestAPI(ctx context.Context, api RestAPI) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	createdAt := api.CreatedAt.UTC().Format("2006-01-02T15:04:05.000Z0700")
	_, err = tx.ExecContext(ctx,
		`INSERT INTO apigateway_rest_apis (id, name, description, root_resource_id, created_at)
		 VALUES (?, ?, ?, '', ?)`,
		api.ID, api.Name, api.Description, createdAt,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return ErrRestAPIExists
		}
		return err
	}

	rootID, err := newAPIGatewayResourceID()
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx,
		`INSERT INTO apigateway_resources (id, rest_api_id, parent_id, path_part, path)
		 VALUES (?, ?, ?, '', '/')`,
		rootID, api.ID, rootID,
	)
	if err != nil {
		return err
	}

	_, err = tx.ExecContext(ctx,
		`UPDATE apigateway_rest_apis SET root_resource_id = ? WHERE id = ?`,
		rootID, api.ID,
	)
	if err != nil {
		return err
	}

	return tx.Commit()
}

func scanRestAPI(row scanner) (RestAPI, error) {
	var api RestAPI
	var createdAt string
	if err := row.Scan(&api.ID, &api.Name, &api.Description, &api.RootResourceID, &createdAt); err != nil {
		return RestAPI{}, err
	}
	ts, err := parseSQLiteTime(createdAt)
	if err != nil {
		return RestAPI{}, err
	}
	api.CreatedAt = ts.UTC()
	return api, nil
}

type scanner interface {
	Scan(dest ...any) error
}

// GetRestAPI returns a REST API by id.
func (s *SQLiteStore) GetRestAPI(ctx context.Context, id string) (RestAPI, error) {
	api, err := scanRestAPI(s.db.QueryRowContext(ctx,
		`SELECT id, name, description, root_resource_id, created_at FROM apigateway_rest_apis WHERE id = ?`, id,
	))
	if errors.Is(err, sql.ErrNoRows) {
		return RestAPI{}, ErrRestAPINotFound
	}
	if err != nil {
		return RestAPI{}, err
	}
	return api, nil
}

// ListRestAPIs returns all REST APIs ordered by creation time.
func (s *SQLiteStore) ListRestAPIs(ctx context.Context) ([]RestAPI, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, name, description, root_resource_id, created_at FROM apigateway_rest_apis ORDER BY created_at ASC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []RestAPI
	for rows.Next() {
		api, err := scanRestAPI(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, api)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) deleteAPIGatewayChildren(ctx context.Context, exec sqlExec, restAPIID string) error {
	for _, q := range []string{
		`DELETE FROM apigateway_stages WHERE rest_api_id = ?`,
		`DELETE FROM apigateway_deployments WHERE rest_api_id = ?`,
		`DELETE FROM apigateway_integrations WHERE rest_api_id = ?`,
		`DELETE FROM apigateway_methods WHERE rest_api_id = ?`,
		`DELETE FROM apigateway_authorizers WHERE rest_api_id = ?`,
		`DELETE FROM apigateway_resources WHERE rest_api_id = ?`,
	} {
		if _, err := exec.ExecContext(ctx, q, restAPIID); err != nil {
			return err
		}
	}
	return nil
}

type sqlExec interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// DeleteRestAPI removes a REST API by id and all child resources.
func (s *SQLiteStore) DeleteRestAPI(ctx context.Context, id string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if err := s.deleteAPIGatewayChildren(ctx, tx, id); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM apigateway_rest_apis WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrRestAPINotFound
	}
	return tx.Commit()
}

// ClearAPIGateway removes all API Gateway records.
func (s *SQLiteStore) ClearAPIGateway(ctx context.Context) error {
	for _, q := range []string{
		`DELETE FROM apigateway_api_mappings`,
		`DELETE FROM apigateway_base_path_mappings`,
		`DELETE FROM apigateway_domain_names`,
		`DELETE FROM apigateway_stages`,
		`DELETE FROM apigateway_deployments`,
		`DELETE FROM apigateway_integrations`,
		`DELETE FROM apigateway_methods`,
		`DELETE FROM apigateway_authorizers`,
		`DELETE FROM apigateway_resources`,
		`DELETE FROM apigateway_rest_apis`,
	} {
		if _, err := s.db.ExecContext(ctx, q); err != nil {
			return err
		}
	}
	return nil
}

// CreateResource persists a new resource under a REST API.
func (s *SQLiteStore) CreateResource(ctx context.Context, resource APIGatewayResource) error {
	parent, err := s.GetResource(ctx, resource.RestAPIID, resource.ParentID)
	if err != nil {
		if errors.Is(err, ErrResourceNotFound) {
			return fmt.Errorf("%w: invalid parent id", ErrResourceNotFound)
		}
		return err
	}
	resource.Path = computeResourcePath(parent.Path, resource.PathPart)

	_, err = s.db.ExecContext(ctx,
		`INSERT INTO apigateway_resources (id, rest_api_id, parent_id, path_part, path)
		 VALUES (?, ?, ?, ?, ?)`,
		resource.ID, resource.RestAPIID, resource.ParentID, resource.PathPart, resource.Path,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return ErrResourceExists
		}
		return err
	}
	return nil
}

// GetResource returns a resource by id within a REST API.
func (s *SQLiteStore) GetResource(ctx context.Context, restAPIID, resourceID string) (APIGatewayResource, error) {
	var res APIGatewayResource
	err := s.db.QueryRowContext(ctx,
		`SELECT id, rest_api_id, parent_id, path_part, path FROM apigateway_resources
		 WHERE rest_api_id = ? AND id = ?`,
		restAPIID, resourceID,
	).Scan(&res.ID, &res.RestAPIID, &res.ParentID, &res.PathPart, &res.Path)
	if errors.Is(err, sql.ErrNoRows) {
		return APIGatewayResource{}, ErrResourceNotFound
	}
	if err != nil {
		return APIGatewayResource{}, err
	}
	return res, nil
}

// PutMethod creates or updates a method on a resource.
func (s *SQLiteStore) PutMethod(ctx context.Context, method APIGatewayMethod) error {
	if _, err := s.GetResource(ctx, method.RestAPIID, method.ResourceID); err != nil {
		return err
	}
	authType := method.AuthorizationType
	if authType == "" {
		authType = "NONE"
	}
	apiKeyRequired := 0
	if method.APIKeyRequired {
		apiKeyRequired = 1
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO apigateway_methods (rest_api_id, resource_id, http_method, authorization_type, authorizer_id, api_key_required)
		 VALUES (?, ?, ?, ?, ?, ?)
		 ON CONFLICT(rest_api_id, resource_id, http_method) DO UPDATE SET
		   authorization_type = excluded.authorization_type,
		   authorizer_id = excluded.authorizer_id,
		   api_key_required = excluded.api_key_required`,
		method.RestAPIID, method.ResourceID, strings.ToUpper(method.HTTPMethod), authType, method.AuthorizerID, apiKeyRequired,
	)
	return err
}

// GetMethod returns a method configuration.
func (s *SQLiteStore) GetMethod(ctx context.Context, restAPIID, resourceID, httpMethod string) (APIGatewayMethod, error) {
	var method APIGatewayMethod
	var apiKeyRequired int
	err := s.db.QueryRowContext(ctx,
		`SELECT rest_api_id, resource_id, http_method, authorization_type, authorizer_id, api_key_required
		 FROM apigateway_methods WHERE rest_api_id = ? AND resource_id = ? AND http_method = ?`,
		restAPIID, resourceID, strings.ToUpper(httpMethod),
	).Scan(&method.RestAPIID, &method.ResourceID, &method.HTTPMethod, &method.AuthorizationType, &method.AuthorizerID, &apiKeyRequired)
	if errors.Is(err, sql.ErrNoRows) {
		return APIGatewayMethod{}, ErrMethodNotFound
	}
	if err != nil {
		return APIGatewayMethod{}, err
	}
	method.APIKeyRequired = apiKeyRequired != 0
	return method, nil
}

// PutIntegration creates or updates a method integration.
func (s *SQLiteStore) PutIntegration(ctx context.Context, integration APIGatewayIntegration) error {
	if _, err := s.GetMethod(ctx, integration.RestAPIID, integration.ResourceID, integration.HTTPMethod); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO apigateway_integrations (rest_api_id, resource_id, http_method, type, integration_http_method, uri)
		 VALUES (?, ?, ?, ?, ?, ?)
		 ON CONFLICT(rest_api_id, resource_id, http_method) DO UPDATE SET
		   type = excluded.type,
		   integration_http_method = excluded.integration_http_method,
		   uri = excluded.uri`,
		integration.RestAPIID, integration.ResourceID, strings.ToUpper(integration.HTTPMethod),
		integration.Type, integration.IntegrationHTTPMethod, integration.URI,
	)
	return err
}

// GetIntegration returns a method integration.
func (s *SQLiteStore) GetIntegration(ctx context.Context, restAPIID, resourceID, httpMethod string) (APIGatewayIntegration, error) {
	var integration APIGatewayIntegration
	err := s.db.QueryRowContext(ctx,
		`SELECT rest_api_id, resource_id, http_method, type, integration_http_method, uri
		 FROM apigateway_integrations WHERE rest_api_id = ? AND resource_id = ? AND http_method = ?`,
		restAPIID, resourceID, strings.ToUpper(httpMethod),
	).Scan(
		&integration.RestAPIID, &integration.ResourceID, &integration.HTTPMethod,
		&integration.Type, &integration.IntegrationHTTPMethod, &integration.URI,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return APIGatewayIntegration{}, ErrIntegrationNotFound
	}
	if err != nil {
		return APIGatewayIntegration{}, err
	}
	return integration, nil
}

// ListResources returns all resources for a REST API ordered by path length descending.
func (s *SQLiteStore) ListResources(ctx context.Context, restAPIID string) ([]APIGatewayResource, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, rest_api_id, parent_id, path_part, path FROM apigateway_resources
		 WHERE rest_api_id = ? ORDER BY LENGTH(path) DESC, path ASC`,
		restAPIID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []APIGatewayResource
	for rows.Next() {
		var res APIGatewayResource
		if err := rows.Scan(&res.ID, &res.RestAPIID, &res.ParentID, &res.PathPart, &res.Path); err != nil {
			return nil, err
		}
		out = append(out, res)
	}
	return out, rows.Err()
}

// CreateDeployment persists a deployment record.
func (s *SQLiteStore) CreateDeployment(ctx context.Context, deployment APIGatewayDeployment) error {
	if _, err := s.GetRestAPI(ctx, deployment.RestAPIID); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO apigateway_deployments (id, rest_api_id, description, created_at)
		 VALUES (?, ?, ?, ?)`,
		deployment.ID, deployment.RestAPIID, deployment.Description,
		deployment.CreatedAt.UTC().Format("2006-01-02T15:04:05.000Z0700"),
	)
	if err != nil {
		if isUniqueViolation(err) {
			return fmt.Errorf("deployment already exists")
		}
		return err
	}
	return nil
}

// GetDeployment returns a deployment by id within a REST API.
func (s *SQLiteStore) GetDeployment(ctx context.Context, restAPIID, deploymentID string) (APIGatewayDeployment, error) {
	var dep APIGatewayDeployment
	var createdAt string
	err := s.db.QueryRowContext(ctx,
		`SELECT id, rest_api_id, description, created_at FROM apigateway_deployments
		 WHERE rest_api_id = ? AND id = ?`,
		restAPIID, deploymentID,
	).Scan(&dep.ID, &dep.RestAPIID, &dep.Description, &createdAt)
	if errors.Is(err, sql.ErrNoRows) {
		return APIGatewayDeployment{}, ErrDeploymentNotFound
	}
	if err != nil {
		return APIGatewayDeployment{}, err
	}
	ts, err := parseSQLiteTime(createdAt)
	if err != nil {
		return APIGatewayDeployment{}, err
	}
	dep.CreatedAt = ts.UTC()
	return dep, nil
}

// CreateStage persists a stage record.
func (s *SQLiteStore) CreateStage(ctx context.Context, stage APIGatewayStage) error {
	if _, err := s.GetRestAPI(ctx, stage.RestAPIID); err != nil {
		return err
	}
	if _, err := s.GetDeployment(ctx, stage.RestAPIID, stage.DeploymentID); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO apigateway_stages (rest_api_id, stage_name, deployment_id, created_at)
		 VALUES (?, ?, ?, ?)`,
		stage.RestAPIID, stage.StageName, stage.DeploymentID,
		stage.CreatedAt.UTC().Format("2006-01-02T15:04:05.000Z0700"),
	)
	if err != nil {
		if isUniqueViolation(err) {
			return ErrStageExists
		}
		return err
	}
	return nil
}

// GetStage returns a stage by name within a REST API.
func (s *SQLiteStore) GetStage(ctx context.Context, restAPIID, stageName string) (APIGatewayStage, error) {
	var stage APIGatewayStage
	var createdAt string
	err := s.db.QueryRowContext(ctx,
		`SELECT rest_api_id, stage_name, deployment_id, created_at FROM apigateway_stages
		 WHERE rest_api_id = ? AND stage_name = ?`,
		restAPIID, stageName,
	).Scan(&stage.RestAPIID, &stage.StageName, &stage.DeploymentID, &createdAt)
	if errors.Is(err, sql.ErrNoRows) {
		return APIGatewayStage{}, ErrStageNotFound
	}
	if err != nil {
		return APIGatewayStage{}, err
	}
	ts, err := parseSQLiteTime(createdAt)
	if err != nil {
		return APIGatewayStage{}, err
	}
	stage.CreatedAt = ts.UTC()
	return stage, nil
}

// DeleteStage removes a stage by name.
func (s *SQLiteStore) DeleteStage(ctx context.Context, restAPIID, stageName string) error {
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM apigateway_stages WHERE rest_api_id = ? AND stage_name = ?`,
		restAPIID, stageName,
	)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrStageNotFound
	}
	return nil
}

// DeleteDeployment removes a deployment by id.
func (s *SQLiteStore) DeleteDeployment(ctx context.Context, restAPIID, deploymentID string) error {
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM apigateway_deployments WHERE rest_api_id = ? AND id = ?`,
		restAPIID, deploymentID,
	)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrDeploymentNotFound
	}
	return nil
}

// DeleteIntegration removes an integration for a method.
func (s *SQLiteStore) DeleteIntegration(ctx context.Context, restAPIID, resourceID, httpMethod string) error {
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM apigateway_integrations WHERE rest_api_id = ? AND resource_id = ? AND http_method = ?`,
		restAPIID, resourceID, strings.ToUpper(httpMethod),
	)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrIntegrationNotFound
	}
	return nil
}

// DeleteMethod removes a method and its integration.
func (s *SQLiteStore) DeleteMethod(ctx context.Context, restAPIID, resourceID, httpMethod string) error {
	_ = s.DeleteIntegration(ctx, restAPIID, resourceID, httpMethod)
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM apigateway_methods WHERE rest_api_id = ? AND resource_id = ? AND http_method = ?`,
		restAPIID, resourceID, strings.ToUpper(httpMethod),
	)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrMethodNotFound
	}
	return nil
}

// CreateAuthorizer persists a Lambda authorizer on a REST API.
func (s *SQLiteStore) CreateAuthorizer(ctx context.Context, authorizer APIGatewayAuthorizer) error {
	if _, err := s.GetRestAPI(ctx, authorizer.RestAPIID); err != nil {
		return err
	}
	if authorizer.ID == "" {
		id, err := newAPIGatewayResourceID()
		if err != nil {
			return err
		}
		authorizer.ID = id
	}
	authorizerType := strings.ToUpper(strings.TrimSpace(authorizer.Type))
	if authorizerType == "" {
		return fmt.Errorf("authorizer type is required")
	}
	ttl := authorizer.AuthorizerResultTTLInSeconds
	if ttl <= 0 {
		ttl = 300
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO apigateway_authorizers
		 (id, rest_api_id, name, type, authorizer_uri, identity_source, authorizer_result_ttl_in_seconds)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		authorizer.ID, authorizer.RestAPIID, authorizer.Name, authorizerType,
		authorizer.AuthorizerURI, authorizer.IdentitySource, ttl,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return ErrAuthorizerExists
		}
		return err
	}
	return nil
}

// GetAuthorizer returns an authorizer by id within a REST API.
func (s *SQLiteStore) GetAuthorizer(ctx context.Context, restAPIID, authorizerID string) (APIGatewayAuthorizer, error) {
	var authorizer APIGatewayAuthorizer
	err := s.db.QueryRowContext(ctx,
		`SELECT id, rest_api_id, name, type, authorizer_uri, identity_source, authorizer_result_ttl_in_seconds
		 FROM apigateway_authorizers WHERE rest_api_id = ? AND id = ?`,
		restAPIID, authorizerID,
	).Scan(
		&authorizer.ID, &authorizer.RestAPIID, &authorizer.Name, &authorizer.Type,
		&authorizer.AuthorizerURI, &authorizer.IdentitySource, &authorizer.AuthorizerResultTTLInSeconds,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return APIGatewayAuthorizer{}, ErrAuthorizerNotFound
	}
	if err != nil {
		return APIGatewayAuthorizer{}, err
	}
	return authorizer, nil
}

// DeleteAuthorizer removes an authorizer by id.
func (s *SQLiteStore) DeleteAuthorizer(ctx context.Context, restAPIID, authorizerID string) error {
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM apigateway_authorizers WHERE rest_api_id = ? AND id = ?`,
		restAPIID, authorizerID,
	)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrAuthorizerNotFound
	}
	return nil
}

// DeleteResource removes a non-root resource and its methods.
func (s *SQLiteStore) DeleteResource(ctx context.Context, restAPIID, resourceID string) error {
	var childCount int
	if err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM apigateway_resources WHERE rest_api_id = ? AND parent_id = ?`,
		restAPIID, resourceID,
	).Scan(&childCount); err != nil {
		return err
	}
	if childCount > 0 {
		return fmt.Errorf("resource has children")
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT http_method FROM apigateway_methods WHERE rest_api_id = ? AND resource_id = ?`,
		restAPIID, resourceID,
	)
	if err != nil {
		return err
	}
	var methods []string
	for rows.Next() {
		var m string
		if err := rows.Scan(&m); err != nil {
			rows.Close()
			return err
		}
		methods = append(methods, m)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, m := range methods {
		if err := s.DeleteMethod(ctx, restAPIID, resourceID, m); err != nil {
			return err
		}
	}
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM apigateway_resources WHERE rest_api_id = ? AND id = ?`,
		restAPIID, resourceID,
	)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrResourceNotFound
	}
	return nil
}
