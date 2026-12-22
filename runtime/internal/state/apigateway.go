package state

import (
	"context"
	"errors"
	"time"
)

// RestAPI holds persisted metadata for an API Gateway REST API.
type RestAPI struct {
	ID             string
	Name           string
	Description    string
	CreatedAt      time.Time
	RootResourceID string
}

// APIGatewayResource holds a resource node in a REST API tree.
type APIGatewayResource struct {
	ID        string
	RestAPIID string
	ParentID  string
	PathPart  string
	Path      string
}

// APIGatewayMethod holds an HTTP method on a resource.
type APIGatewayMethod struct {
	RestAPIID         string
	ResourceID        string
	HTTPMethod        string
	AuthorizationType string
	AuthorizerID      string
	APIKeyRequired    bool
}

// APIGatewayAuthorizer holds a Lambda authorizer on a REST API.
type APIGatewayAuthorizer struct {
	ID                           string
	RestAPIID                    string
	Name                         string
	Type                         string
	AuthorizerURI                string
	IdentitySource               string
	AuthorizerResultTTLInSeconds int
}

// APIGatewayIntegration holds a method integration (e.g. AWS_PROXY → Lambda).
type APIGatewayIntegration struct {
	RestAPIID             string
	ResourceID            string
	HTTPMethod            string
	Type                  string
	IntegrationHTTPMethod string
	URI                   string
}

// APIGatewayDeployment holds a REST API deployment record.
type APIGatewayDeployment struct {
	ID          string
	RestAPIID   string
	Description string
	CreatedAt   time.Time
}

// APIGatewayStage holds a named stage pointing at a deployment.
type APIGatewayStage struct {
	RestAPIID    string
	StageName    string
	DeploymentID string
	CreatedAt    time.Time
}

// APIGatewayDomainName holds a custom domain name (V1 edge or V2 regional).
type APIGatewayDomainName struct {
	DomainName               string
	EndpointType             string
	CertificateARN           string
	SecurityPolicy           string
	RegionalDomainName       string
	RegionalHostedZoneID     string
	DistributionDomainName   string
	DistributionHostedZoneID string
	DomainNameStatus         string
	CreatedAt                time.Time
}

// APIGatewayApiMapping holds a V2 API mapping (regional custom domain → REST/HTTP API).
type APIGatewayApiMapping struct {
	APIMappingID  string
	DomainName    string
	APIID         string
	APIMappingKey string
	Stage         string
}

// APIGatewayBasePathMapping holds a V1 base path mapping (edge REST custom domain).
type APIGatewayBasePathMapping struct {
	DomainName string
	BasePath   string
	RestAPIID  string
	Stage      string
}

// APIGatewayStore defines persistence for API Gateway REST APIs.
type APIGatewayStore interface {
	CreateRestAPI(ctx context.Context, api RestAPI) error
	GetRestAPI(ctx context.Context, id string) (RestAPI, error)
	ListRestAPIs(ctx context.Context) ([]RestAPI, error)
	DeleteRestAPI(ctx context.Context, id string) error
	ClearAPIGateway(ctx context.Context) error

	CreateResource(ctx context.Context, resource APIGatewayResource) error
	GetResource(ctx context.Context, restAPIID, resourceID string) (APIGatewayResource, error)
	ListResources(ctx context.Context, restAPIID string) ([]APIGatewayResource, error)
	DeleteResource(ctx context.Context, restAPIID, resourceID string) error

	PutMethod(ctx context.Context, method APIGatewayMethod) error
	GetMethod(ctx context.Context, restAPIID, resourceID, httpMethod string) (APIGatewayMethod, error)
	DeleteMethod(ctx context.Context, restAPIID, resourceID, httpMethod string) error

	PutIntegration(ctx context.Context, integration APIGatewayIntegration) error
	GetIntegration(ctx context.Context, restAPIID, resourceID, httpMethod string) (APIGatewayIntegration, error)
	DeleteIntegration(ctx context.Context, restAPIID, resourceID, httpMethod string) error

	CreateDeployment(ctx context.Context, deployment APIGatewayDeployment) error
	GetDeployment(ctx context.Context, restAPIID, deploymentID string) (APIGatewayDeployment, error)
	DeleteDeployment(ctx context.Context, restAPIID, deploymentID string) error

	CreateStage(ctx context.Context, stage APIGatewayStage) error
	GetStage(ctx context.Context, restAPIID, stageName string) (APIGatewayStage, error)
	DeleteStage(ctx context.Context, restAPIID, stageName string) error

	CreateAuthorizer(ctx context.Context, authorizer APIGatewayAuthorizer) error
	GetAuthorizer(ctx context.Context, restAPIID, authorizerID string) (APIGatewayAuthorizer, error)
	DeleteAuthorizer(ctx context.Context, restAPIID, authorizerID string) error

	LookupDomainInvoke(ctx context.Context, host, requestPath string) (restAPIID, stage, strippedPath string, ok bool)

	PutDomainName(ctx context.Context, domain APIGatewayDomainName) error
	GetDomainName(ctx context.Context, domainName string) (APIGatewayDomainName, error)
	ListDomainNames(ctx context.Context) ([]APIGatewayDomainName, error)
	DeleteDomainName(ctx context.Context, domainName string) error

	CreateAPIMapping(ctx context.Context, mapping APIGatewayApiMapping) error
	GetAPIMapping(ctx context.Context, domainName, apiMappingID string) (APIGatewayApiMapping, error)
	ListAPIMappings(ctx context.Context, domainName string) ([]APIGatewayApiMapping, error)
	UpdateAPIMapping(ctx context.Context, mapping APIGatewayApiMapping) error
	DeleteAPIMapping(ctx context.Context, domainName, apiMappingID string) error

	PutBasePathMapping(ctx context.Context, mapping APIGatewayBasePathMapping) error
	GetBasePathMapping(ctx context.Context, domainName, basePath string) (APIGatewayBasePathMapping, error)
	ListBasePathMappings(ctx context.Context, domainName string) ([]APIGatewayBasePathMapping, error)
	DeleteBasePathMapping(ctx context.Context, domainName, basePath string) error
}

var (
	ErrRestAPINotFound      = errors.New("apigateway rest api not found")
	ErrRestAPIExists        = errors.New("apigateway rest api already exists")
	ErrResourceNotFound     = errors.New("apigateway resource not found")
	ErrResourceExists       = errors.New("apigateway resource already exists")
	ErrMethodNotFound       = errors.New("apigateway method not found")
	ErrIntegrationNotFound  = errors.New("apigateway integration not found")
	ErrDeploymentNotFound   = errors.New("apigateway deployment not found")
	ErrStageNotFound        = errors.New("apigateway stage not found")
	ErrStageExists          = errors.New("apigateway stage already exists")
	ErrAuthorizerNotFound   = errors.New("apigateway authorizer not found")
	ErrAuthorizerExists     = errors.New("apigateway authorizer already exists")
	ErrDomainNameNotFound   = errors.New("apigateway domain name not found")
	ErrDomainNameExists     = errors.New("apigateway domain name already exists")
	ErrAPIMappingNotFound   = errors.New("apigateway api mapping not found")
	ErrBasePathMappingNotFound = errors.New("apigateway base path mapping not found")
)
