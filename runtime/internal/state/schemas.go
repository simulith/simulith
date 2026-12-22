package state

import (
	"context"
	"errors"
)

const ManagedSchemasRegistryName = "aws.events"

var (
	ErrSchemasRegistryNotFound  = errors.New("schemas registry not found")
	ErrSchemasRegistryExists    = errors.New("schemas registry already exists")
	ErrSchemasRegistryProtected = errors.New("schemas registry is managed")
	ErrSchemaNotFound           = errors.New("schema not found")
	ErrSchemaExists             = errors.New("schema already exists")
	ErrSchemaDiscovererNotFound = errors.New("schema discoverer not found")
	ErrSchemaDiscovererExists   = errors.New("schema discoverer already exists")
)

// StoredSchemasRegistry is a schema registry.
type StoredSchemasRegistry struct {
	Name        string
	ARN         string
	Description string
	CreatedAt   string
}

// StoredSchema is a schema definition in a registry.
type StoredSchema struct {
	RegistryName  string
	SchemaName    string
	ARN           string
	Type          string // OpenApi3 | JSONSchemaDraft4
	Description   string
	Content       string
	SchemaVersion string
	VersionCount  int64
	LastModified  string
}

// StoredSchemaDiscoverer watches an event bus for schema discovery.
type StoredSchemaDiscoverer struct {
	DiscovererID   string
	DiscovererARN  string
	SourceARN      string
	EventBusName   string
	Description    string
	State          string // STARTED | STOPPED
	CrossAccount   bool
	CreatedAt      string
}

// SchemasStore persists EventBridge schema registries and discoverers.
type SchemasStore interface {
	EnsureManagedRegistry(ctx context.Context, arn, createdAt string) error

	PutRegistry(ctx context.Context, reg StoredSchemasRegistry) error
	GetRegistry(ctx context.Context, name string) (*StoredSchemasRegistry, error)
	ListRegistries(ctx context.Context) ([]StoredSchemasRegistry, error)
	DeleteRegistry(ctx context.Context, name string) (bool, error)

	PutSchema(ctx context.Context, schema StoredSchema) error
	GetSchema(ctx context.Context, registryName, schemaName string) (*StoredSchema, error)
	ListSchemas(ctx context.Context, registryName, namePrefix string) ([]StoredSchema, error)
	UpdateSchema(ctx context.Context, schema StoredSchema) error
	DeleteSchema(ctx context.Context, registryName, schemaName string) (bool, error)

	PutDiscoverer(ctx context.Context, d StoredSchemaDiscoverer) error
	GetDiscoverer(ctx context.Context, id string) (*StoredSchemaDiscoverer, error)
	ListDiscoverers(ctx context.Context) ([]StoredSchemaDiscoverer, error)
	UpdateDiscoverer(ctx context.Context, d StoredSchemaDiscoverer) error
	DeleteDiscoverer(ctx context.Context, id string) (bool, error)
	ListStartedDiscoverersForBus(ctx context.Context, busName string) ([]StoredSchemaDiscoverer, error)

	ClearSchemas(ctx context.Context) error
}
