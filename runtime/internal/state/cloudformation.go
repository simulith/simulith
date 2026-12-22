package state

import (
	"context"
	"errors"
)

var (
	ErrCFNStackNotFound      = errors.New("cloudformation stack not found")
	ErrCFNStackAlreadyExists = errors.New("cloudformation stack already exists")
)

// StoredCFNParameter is a stack parameter key/value pair.
type StoredCFNParameter struct {
	Key   string
	Value string
}

// StoredCFNStack is a CloudFormation stack record.
type StoredCFNStack struct {
	StackID       string
	StackName     string
	StackARN      string
	TemplateBody  string
	Parameters    []StoredCFNParameter
	Capabilities  []string
	DisableRollback bool
	Status        string
	StatusReason  string
	CreationTime  string
	LastUpdatedTime string
	// ParentStackName is set when this stack was created as a nested stack resource.
	ParentStackName string
	// RootStackName is the top-level stack name (self for root stacks).
	RootStackName string
	// ParentStackARN and RootStackARN are filled for DescribeStacks responses (not persisted).
	ParentStackARN string
	RootStackARN   string
}

// StoredCFNStackEvent is a stack lifecycle event.
type StoredCFNStackEvent struct {
	EventID              string
	StackID              string
	StackName            string
	Timestamp            string
	ResourceStatus       string
	ResourceType         string
	LogicalResourceID    string
	PhysicalResourceID   string
	ResourceStatusReason string
}

// StoredCFNStackResource is a provisioned stack resource record.
type StoredCFNStackResource struct {
	StackName          string
	LogicalResourceID  string
	PhysicalResourceID string
	ResourceType       string
	Status             string
	StatusReason       string
	PropertiesJSON     string
}

// CloudFormationStore persists CloudFormation stacks and events.
type CloudFormationStore interface {
	CreateStack(ctx context.Context, stack StoredCFNStack) error
	GetStack(ctx context.Context, name string) (*StoredCFNStack, error)
	ListStacks(ctx context.Context, names []string) ([]StoredCFNStack, error)
	UpdateStack(ctx context.Context, name string, templateBody string, parameters []StoredCFNParameter, status, statusReason, lastUpdated string) (*StoredCFNStack, error)
	DeleteStack(ctx context.Context, name string) error

	AppendStackEvent(ctx context.Context, event StoredCFNStackEvent) error
	ListStackEvents(ctx context.Context, stackName string) ([]StoredCFNStackEvent, error)

	PutStackResource(ctx context.Context, res StoredCFNStackResource) error
	ListStackResources(ctx context.Context, stackName string) ([]StoredCFNStackResource, error)
	DeleteStackResources(ctx context.Context, stackName string) error

	ClearCloudFormation(ctx context.Context) error
}
