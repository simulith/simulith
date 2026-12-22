package state

import "errors"

var (
	// ErrTableExists is returned when creating a duplicate DynamoDB table.
	ErrTableExists = errors.New("dynamodb table already exists")
	// ErrTableNotFound is returned when a DynamoDB table is missing.
	ErrTableNotFound = errors.New("dynamodb table not found")
	// ErrItemNotFound is returned when a DynamoDB item is missing.
	ErrItemNotFound = errors.New("dynamodb item not found")
	// ErrStreamNotFound is returned when a DynamoDB stream is missing or not enabled.
	ErrStreamNotFound = errors.New("dynamodb stream not found")
)
