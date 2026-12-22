package contracts

import (
	"fmt"
	"sync"
)

// Registry maps X-Amz-Target values to Smithy-derived operations.
type Registry struct {
	byTarget map[string]Operation
}

var (
	defaultRegistry *Registry
	registryOnce    sync.Once
	registryErr     error
)

// DefaultRegistry loads the embedded MVP Smithy models once.
func DefaultRegistry() (*Registry, error) {
	registryOnce.Do(func() {
		defaultRegistry, registryErr = LoadRegistry(
			[]ModelSource{
				{Name: "dynamodb-2012-08-10", Data: dynamoDBModel},
				{Name: "ssm-2014-11-06", Data: ssmModel},
				{Name: "sqs-2012-11-05", Data: sqsModel},
			},
		)
	})
	return defaultRegistry, registryErr
}

// ModelSource is a vendored Smithy JSON AST payload.
type ModelSource struct {
	Name string
	Data []byte
}

// LoadRegistry builds a target index from one or more Smithy models.
func LoadRegistry(sources []ModelSource) (*Registry, error) {
	byTarget := make(map[string]Operation)

	for _, src := range sources {
		ops, err := parseSmithyModel(src.Data)
		if err != nil {
			return nil, fmt.Errorf("parse model %q: %w", src.Name, err)
		}
		for _, op := range ops {
			if existing, dup := byTarget[op.Target]; dup {
				return nil, fmt.Errorf("duplicate X-Amz-Target %q in models %q and %q", op.Target, existing.ServiceID, op.ServiceID)
			}
			byTarget[op.Target] = op
		}
	}

	return &Registry{byTarget: byTarget}, nil
}

// Lookup returns the operation for an X-Amz-Target header value.
func (r *Registry) Lookup(target string) (Operation, bool) {
	op, ok := r.byTarget[target]
	return op, ok
}

// OperationCount returns the number of indexed operations (for tests).
func (r *Registry) OperationCount() int {
	return len(r.byTarget)
}
