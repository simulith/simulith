package state

import (
	"context"
	"errors"
	"time"
)

// LambdaVpcConfig holds VPC attachment metadata for a function.
type LambdaVpcConfig struct {
	SubnetIds        []string
	SecurityGroupIds []string
}

// LambdaFunction holds persisted metadata for a Lambda function.
type LambdaFunction struct {
	FunctionName  string
	FunctionArn   string
	Runtime       string
	Handler       string
	Role          string
	Description   string
	CodeSize      int64
	CodeSha256    string
	Timeout       int
	MemorySize    int
	Environment   map[string]string
	Layers        []string
	VpcConfig     *LambdaVpcConfig
	State         string
	RevisionID    string
	LastModified  time.Time
}

// LambdaFunctionURL holds persisted Function URL configuration for a function.
type LambdaFunctionURL struct {
	FunctionName string
	URLID        string
	AuthType     string
	CreatedAt    time.Time
}

// LambdaLayerVersion holds one published layer version.
type LambdaLayerVersion struct {
	LayerName          string
	Version            int
	LayerArn           string
	CompatibleRuntimes []string
	Description        string
	CodeSize           int64
	CodeSha256         string
	CreatedAt          time.Time
}

// EventSourceMapping holds a Lambda event source mapping (SQS or DynamoDB Streams).
type EventSourceMapping struct {
	UUID                 string
	FunctionName         string
	EventSourceArn       string
	BatchSize            int
	Enabled              bool
	State                string
	LastModified         time.Time
	LastStreamSequence   string // DynamoDB Streams poller checkpoint
}

// LambdaPermission holds a resource-based policy statement for invoke access.
type LambdaPermission struct {
	FunctionName string
	StatementID  string
	Action       string
	Principal    string
	SourceArn    string
}

// LambdaStore defines persistence operations for Lambda functions.
type LambdaStore interface {
	CreateFunction(ctx context.Context, fn LambdaFunction) error
	GetFunction(ctx context.Context, name string) (LambdaFunction, error)
	ListFunctions(ctx context.Context) ([]LambdaFunction, error)
	DeleteFunction(ctx context.Context, name string) error
	UpdateFunction(ctx context.Context, fn LambdaFunction) error
	LambdaDataDir() string
	EnsureLambdaLayout(ctx context.Context) error
	ClearLambda(ctx context.Context) error

	CreateEventSourceMapping(ctx context.Context, m EventSourceMapping) error
	GetEventSourceMapping(ctx context.Context, uuid string) (EventSourceMapping, error)
	ListEventSourceMappings(ctx context.Context, functionName string) ([]EventSourceMapping, error)
	ListEnabledEventSourceMappings(ctx context.Context) ([]EventSourceMapping, error)
	DeleteEventSourceMapping(ctx context.Context, uuid string) error
	DeleteEventSourceMappingsForFunction(ctx context.Context, functionName string) error
	UpdateEventSourceMappingLastStreamSequence(ctx context.Context, uuid, sequence string) error

	CreateFunctionURL(ctx context.Context, url LambdaFunctionURL) error
	GetFunctionURL(ctx context.Context, functionName string) (LambdaFunctionURL, error)
	DeleteFunctionURL(ctx context.Context, functionName string) error

	PublishLayerVersion(ctx context.Context, layer LambdaLayerVersion, zipBytes []byte) (LambdaLayerVersion, error)
	GetLayerVersion(ctx context.Context, layerName string, version int) (LambdaLayerVersion, error)
	ListLayerNames(ctx context.Context) ([]string, error)
	ListLayerVersions(ctx context.Context, layerName string) ([]LambdaLayerVersion, error)
	DeleteLayerVersion(ctx context.Context, layerName string, version int) error
	SetLayerVersionArn(ctx context.Context, layerName string, version int, layerArn string) error
	LayerZipPath(layerName string, version int) string

	PublishFunctionVersion(ctx context.Context, functionName, description string) (LambdaFunctionVersion, error)
	DeleteFunctionVersion(ctx context.Context, functionName string, version int) error
	ListFunctionVersions(ctx context.Context, functionName string) ([]LambdaFunctionVersion, error)

	PutPermission(ctx context.Context, perm LambdaPermission) error
	DeletePermission(ctx context.Context, functionName, statementID string) error
	ListPermissions(ctx context.Context, functionName string) ([]LambdaPermission, error)
}

var (
	ErrFunctionNotFound = errors.New("lambda function not found")
	ErrFunctionExists   = errors.New("lambda function already exists")
	ErrESMNotFound      = errors.New("event source mapping not found")
	ErrESMExists        = errors.New("event source mapping already exists")
	ErrFunctionURLNotFound = errors.New("function url not found")
	ErrFunctionURLExists   = errors.New("function url already exists")
	ErrLayerNotFound       = errors.New("lambda layer not found")
	ErrPermissionNotFound  = errors.New("lambda permission not found")
	ErrFunctionVersionNotFound = errors.New("lambda function version not found")
)
